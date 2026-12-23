package org

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"
)

// MintKind selects Job-instance mint behavior on Commit.
type MintKind string

const (
	MintKindNone        MintKind = "none"
	MintKindStartingNew MintKind = "startingNew"
)

// CommitMint is the Commit wire mint knob (omit → none).
type CommitMint struct {
	Kind MintKind `json:"kind"`
}

// CommitRequest is the Commit wire body (no run id).
type CommitRequest struct {
	TaskPath      string         `json:"taskPath"`
	JobInstanceID string         `json:"jobInstanceId"`
	Value         map[string]any `json:"value"`
	Mint          *CommitMint    `json:"mint,omitempty"`
	// Role is the one the person acts in. It may be left out when only one of theirs may complete
	// the Task.
	Role string `json:"role,omitempty"`
	// StreamInstanceID is the Org stream instance scope from the HTTP API (not JSON).
	StreamInstanceID string `json:"-"`
	Locale           string `json:"-"`
}

func (req CommitRequest) mintKind() MintKind {
	if req.Mint == nil || req.Mint.Kind == "" {
		return MintKindNone
	}
	return req.Mint.Kind
}

func startingNewMint() *CommitMint {
	return &CommitMint{Kind: MintKindStartingNew}
}

// CommitNext is the ADR-0006 post-Commit destination (SPA navigates; does not re-derive).
type CommitNext string

const (
	CommitNextTask     CommitNext = "task"
	CommitNextOverview CommitNext = "overview"
	CommitNextHome     CommitNext = "home"
	CommitNextStay     CommitNext = "stay"
)

// CommitResult is the SPA Commit response: viewer-scoped Worklist, explicit
// navigation destination, and optional Task form bundle when advancing (or
// Continue targeting) a Task. Domain stays on the Go value for tests; omitted
// from JSON. Task mounts use addressed GET /api/org/task-form.
type CommitResult struct {
	Org           string `json:"org"`
	JobInstanceID string `json:"jobInstanceId"`
	// SubmissionID is the Domain Submission.Timestamp for this Commit
	// (many-recap / LinkStore row key). Empty when no Submission was written.
	SubmissionID string `json:"submissionId,omitempty"`
	// Revision is the Domain revision this Commit wrote.
	Revision int64    `json:"revision"`
	Domain   Domain   `json:"-"`
	Worklist Worklist `json:"worklist"`
	// Navigation is always set: task, home, or stay (legacy overview → home).
	Navigation CommitNext `json:"navigation"`
	// ContinueNavigation is set only when Navigation is stay (deferred Continue).
	// Never overview — remaining-work / nested defaults map to home.
	ContinueNavigation CommitNext `json:"continueNavigation,omitempty"`
	// NextTaskFormBundle when Navigation or ContinueNavigation is task.
	NextTaskFormBundle *TaskFormBundle `json:"nextTaskFormBundle,omitempty"`
	Links              []HttpLinkItem  `json:"links,omitempty"`
	// FailedEffects is what went wrong after the Commit was stored.
	FailedEffects []FailedEffect `json:"failedEffects,omitempty"`
}

type TaskCommitter struct {
	Domains    OpenDomainStore
	Configs    ConfigStore
	Authorizer Authorizer
	// HttpPort runs onSubmit.http after the Domain write. Nil is always a no-op
	// (no links/errors) even when the Task declares effects; product uses SidecarHttpPort or soft-fail.
	HttpPort HttpPort
	// SubmitBindings are ops/runtime JSONata vars merged into onSubmit.http evaluation.
	// Stream-scoped $qrEndpoint is always merged from PublicOrigin + scope.Stream and
	// wins over any qrEndpoint planted here. Nil/empty is fine.
	SubmitBindings ExprBindings
	// PublicOrigin is the configured absolute origin (PUBLIC_BASE_URL). Empty omits
	// $qrEndpoint, and refuses every Passport if there is a Signer. Wired by cmd/server; org does
	// not getenv.
	PublicOrigin string
	// Signer signs each Passport when it is issued. Nil issues them unsigned.
	Signer Signer
	// Signatures checks the signed Passports that a new one is made from. Nil checks none.
	Signatures SignatureChecker
	// LinkStore persists Commit links[] after HttpPort. Nil skips persist.
	LinkStore LinkStore
	// DPPs persists Passport records when onSubmit.passport is set. Required for that hook, and
	// in the same database as Domains: a Passport is stored with the Domain or not at all.
	DPPs DPPStore
	// Changes hears about Domain writes; nil disables notifications (seeds, tests).
	Changes DomainChangeNotifier
	// Files holds the uploads of File fields. Nil fails a Commit that sends a file.
	Files FileStore
	// MaxFileBytes is the largest file a File field takes. Wired by cmd/server; org does not
	// getenv. 0 is no limit.
	MaxFileBytes int64
	Now          func() time.Time
}

func (c *TaskCommitter) clock() time.Time {
	if c.Now == nil {
		return time.Now().UTC()
	}
	return c.Now().UTC()
}

// taskCommit is what one Commit asks, before any Domain is read.
type taskCommit struct {
	scope     Scope
	op        OperatorIdentity
	cfg       OrgConfig
	job       Job
	task      map[string]any
	transform any
	act       taskAct
	mint      MintKind
	locale    string
	at        time.Time
	// value is req.Value once takeFiles has checked it; files are the uploads it holds.
	value map[string]any
	files []string
	// role is the one the Commit names until authorize has checked it, then the one to record.
	role string
}

func (t taskCommit) today() string { return plantDay(t.cfg, t.at) }

func (t taskCommit) submissionID() string { return t.at.Format(time.RFC3339Nano) }

func (t taskCommit) userName() string {
	return cmp.Or(strings.TrimSpace(t.op.DisplayName), strings.TrimSpace(t.op.UserID))
}

func (t taskCommit) on(domain Domain) *exprDomain {
	return newExprDomain(domain, t.cfg.Catalogs, t.today())
}

// Commit refuses with nothing stored, or stores and succeeds; an effect that fails afterwards is
// named in FailedEffects. The one doubt left is a write whose confirmation is lost: it is reported
// as failed and may be stored.
//
//   - Before the write: the request, the files and, inside Domains.Update, every rule on the Domain
//     it writes to. What those rules look up is read with the Domain, as one state. A lost race runs
//     them again and nothing else, so they have no effects.
//   - The write: Domain and Passport in one transaction (ADR-0019).
//   - After it, once and in this order: next form, HTTP calls, links, change notification. None is
//     tried again.
func (c *TaskCommitter) Commit(ctx context.Context, scope Scope, op OperatorIdentity, req CommitRequest) (CommitResult, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return CommitResult{}, refuse(http.StatusForbidden, CodeForbidden, "organization and stream required")
	}
	if c.Configs == nil {
		return CommitResult{}, errCommitterIncomplete
	}
	cfg, err := LoadActiveConfig(ctx, c.Configs, scope)
	if err != nil {
		return CommitResult{}, err
	}
	return c.commitUnder(ctx, scope, cfg, op, req)
}

var errCommitterIncomplete = errors.New("org: commit stores/authorizer required")

// commitUnder is Commit for a caller that has read the Active Config of a normalized scope.
func (c *TaskCommitter) commitUnder(ctx context.Context, scope Scope, cfg OrgConfig, op OperatorIdentity, req CommitRequest) (CommitResult, error) {
	asked, err := c.resolve(scope, cfg, op, req)
	if err != nil {
		return CommitResult{}, err
	}
	asked.value, asked.files, err = c.takeFiles(ctx, asked, req.Value)
	if err != nil {
		return CommitResult{}, err
	}

	var applied appliedCommit
	var passport *DPPRecord
	effects := c.effects(asked.scope)
	inputs := newInputResolver(c.DPPs)
	inputs.signatures = c.Signatures
	_, revision, err := c.Domains.Update(ctx, asked.scope, func(ctx context.Context, domain Domain) (Domain, error) {
		role, err := c.authorize(ctx, asked, domain)
		if err != nil {
			return Domain{}, err
		}
		if applied, err = asked.actingAs(role).applyTo(ctx, domain, inputs); err != nil {
			return Domain{}, err
		}
		if applied, err = asked.close(domain, applied); err != nil {
			return Domain{}, err
		}
		passport, err = effects.freezePassport(ctx, asked, applied, inputs)
		return applied.Domain, err
	}, func(ctx context.Context) error {
		return effects.storePassport(ctx, passport)
	})
	if err != nil {
		return CommitResult{}, refuseStore(err)
	}
	if c.Changes != nil {
		// Deferred so remote boards refetch once the links are saved.
		defer c.Changes.DomainChanged(asked.scope, revision)
	}

	// Stored work is finished even when the person has left.
	ctx = context.WithoutCancel(ctx)
	result := c.destination(ctx, asked, applied)
	result.Revision = revision
	links, failed := effects.run(ctx, asked, applied, passport)
	result.Links = links
	result.FailedEffects = append(result.FailedEffects, failed...)
	return result, nil
}

func (c *TaskCommitter) resolve(scope Scope, cfg OrgConfig, op OperatorIdentity, req CommitRequest) (taskCommit, error) {
	if c.Domains == nil || c.Authorizer == nil {
		return taskCommit{}, errCommitterIncomplete
	}
	act, err := req.act()
	if err != nil {
		return taskCommit{}, err
	}
	job, task, err := lookupLeafTask(cfg, act.Ref)
	if err != nil {
		return taskCommit{}, refuse(http.StatusBadRequest, CodeTaskNotFound, err.Error())
	}
	transform, ok := taskOnSubmitTransform(task)
	if !ok {
		return taskCommit{}, refuseExpr(fmt.Errorf("Task %q has no onSubmit.transform", act.Ref))
	}
	return taskCommit{
		scope: scope, op: op, cfg: cfg, job: job, task: task, transform: transform,
		act: act, mint: req.mintKind(), locale: req.Locale, at: c.clock(), role: strings.TrimSpace(req.Role),
	}, nil
}

func (req CommitRequest) act() (taskAct, error) {
	malformed := func(message string) (taskAct, error) {
		return taskAct{}, refuse(http.StatusBadRequest, CodeBadRequest, message)
	}
	ref, err := ParseTaskPath(strings.TrimSpace(req.TaskPath))
	if err != nil {
		return malformed(err.Error())
	}
	mint := req.mintKind()
	if mint != MintKindNone && mint != MintKindStartingNew {
		return malformed("mint.kind must be startingNew or none")
	}
	jobInstanceID := strings.TrimSpace(req.JobInstanceID)
	if jobInstanceID == "_new" {
		return malformed("jobInstanceId _new is not allowed; use mint.startingNew with empty jobInstanceId")
	}
	if mint == MintKindStartingNew {
		// The Config names the new Job instance, so the client's id is ignored.
		jobInstanceID = ""
	} else if jobInstanceID == "" {
		return malformed("jobInstanceId required")
	}
	if req.Value == nil {
		return malformed("value required")
	}
	act := taskAct{Ref: ref, JobInstanceID: jobInstanceID, StreamInstanceID: strings.TrimSpace(req.StreamInstanceID)}
	act.Unscoped = act.StreamInstanceID == ""
	return act, nil
}

// authorize returns the role to record. It holds the Commit to its own Organization, then to the
// instance rules, then to the Authorizer, then to "starts only once" and to having acted in one role, which no Authorizer may
// lift. Which role comes last, so nobody is asked to choose one for work that cannot be done.
func (c *TaskCommitter) authorize(ctx context.Context, t taskCommit, domain Domain) (string, error) {
	if strings.TrimSpace(t.op.Org) != t.scope.Org {
		// Neither the roles nor the state of the work are for another Organization to know.
		return "", refuse(http.StatusForbidden, CodeForbidden, denialMessages[CodeForbidden])
	}
	ev := t.on(domain)
	if err := commitInstanceError(checkTaskInstance(t.cfg, ev, t.job, t.act)); err != nil {
		return "", err
	}
	ref, at := t.act.Ref, t.instanceIn(ev)
	gates := EvaluateTaskEligibility(t.cfg, ev, at)
	roles := rolesAllowedForPath(t.cfg, ref)
	matching := matchingRoles(t.op.Roles, roles)
	role := t.role
	if role == "" && len(matching) > 0 {
		// With several, whether the work can be done is asked for one of them: the gates are the same.
		role = matching[0]
	}
	allowed, err := c.Authorizer.AllowCommit(ctx, AuthorizeCommit{
		Operator:      t.op,
		Org:           t.scope.Org,
		Stream:        t.scope.Stream,
		TaskPath:      ref.String(),
		JobID:         ref.JobID,
		TaskID:        ref.TaskID,
		JobInstanceID: t.act.JobInstanceID,
		RolesAllowed:  roles,
		Role:          role,
		SequenceOk:    !gates.Done && gates.StartsWhenOk,
		ReadyWhenOk:   gates.ReadyWhenOk,
	})
	if err != nil {
		return "", err
	}
	hasRole := slices.Contains(matching, role)
	// An Authorizer that allows everything has checked no role, and there is none to record.
	if !allowed || !hasRole {
		return "", refuseDenied(ev, t, at, gates, hasRole, roles)
	}
	if t.mint == MintKindStartingNew && jobStartSpent(ev, ref.JobID, t.job) {
		return "", refuse(http.StatusConflict, CodeJobStartsOnce, "this Job starts only once, and it has started")
	}
	if t.role == "" && len(matching) > 1 {
		refusal := refuse(http.StatusBadRequest, CodeRoleChoiceNeeded, "more than one of your roles can complete this Task: name the one you act in as role")
		refusal.Roles = matching
		return "", refusal
	}
	return role, nil
}

func (t taskCommit) instanceIn(ev *exprDomain) TaskInstance {
	ref := t.act.Ref
	at := TaskInstance{
		Ref:           ref,
		JobInstanceID: t.act.JobInstanceID,
		Stream:        streamBindingFrom(t.cfg, EffectiveStreamInstanceID(t.cfg, ev.Domain, ref.JobID, t.act.JobInstanceID, t.act.StreamInstanceID)),
	}
	if t.mint == MintKindStartingNew {
		at.StartID = seedBindingOf(t.job).startingNewSeed(ev, t.value, at.Stream)
	}
	return at
}

func (t taskCommit) actingAs(role string) taskCommit {
	t.role = role
	return t
}

// matchingRoles are the roles a person may act in, in the order of the Task.
func matchingRoles(held, allowed []string) []string {
	var out []string
	for _, role := range allowed {
		if role != "" && slices.Contains(held, role) && !slices.Contains(out, role) {
			out = append(out, role)
		}
	}
	return out
}

// applyTo works out the Domain to write and refuses what may not be written.
func (t taskCommit) applyTo(ctx context.Context, domain Domain, inputs *inputResolver) (appliedCommit, error) {
	if err := t.checkValue(domain); err != nil {
		return appliedCommit{}, err
	}
	applied, err := applyConfigCommit(domain, t)
	if err != nil {
		return appliedCommit{}, err
	}
	if err := commitInstanceError(checkStartedInstance(t.cfg, t.on(applied.Domain), t.act, applied.JobInstanceID)); err != nil {
		return appliedCommit{}, err
	}
	if err := checkInputWrites(ctx, t.cfg, domain, applied.Domain, touchedSince(applied.Domain, domain), inputs); err != nil {
		return appliedCommit{}, err
	}
	return applied, nil
}

// maxSchemaErrors keeps the answer to a nonsense request small.
const maxSchemaErrors = 50

// checkValue holds the value to the form as it is now: rows and choices follow the Domain. The
// File fields hold what takeFiles put there, which names its own problems better than a schema.
func (t taskCommit) checkValue(domain Domain) error {
	ev := t.on(domain)
	at := t.instanceIn(ev)
	seed := at.JobInstanceID
	if seed == "" && seedBindingOf(t.job).bound() {
		seed = at.StartID
	}
	form, _, err := projectTaskInput(ev, t.task, seed, jobInstanceLabel(domain, at.Ref.JobID, seed), at.Stream, 0)
	if err != nil {
		return refuseExpr(err)
	}
	broken, err := checkFormValue(form.Schema, withoutChrome(t.task, t.value))
	if err != nil {
		return refuseExpr(err)
	}
	if len(broken) == 0 {
		return nil
	}
	first := make([]string, min(len(broken), 3))
	for i := range first {
		first[i] = broken[i].String()
	}
	message := "the data does not fit the form: " + strings.Join(first, "; ")
	if more := len(broken) - len(first); len(broken) > maxSchemaErrors {
		message += " and many more"
	} else if more > 0 {
		message += fmt.Sprintf(" and %d more", more)
	}
	refusal := refuse(http.StatusBadRequest, CodeSchema, message)
	refusal.Fields = broken[:min(len(broken), maxSchemaErrors)]
	return refusal
}

func refuseStore(err error) error {
	switch {
	case errors.Is(err, ErrDomainConflict):
		return refuse(http.StatusConflict, CodeDataChanged, "the data changed while saving; please retry")
	case errors.Is(err, ErrFileTaken):
		return refuse(http.StatusConflict, CodeFileTaken, "a file in this form is already part of another submission. Remove it and upload it again.")
	case errors.Is(err, ErrClosedRecord):
		// The Mongo store wraps its own error, which names the database and collection.
		log.Printf("org: commit: %v", err)
		return refuse(http.StatusConflict, CodeAlreadyExists, "this id belongs to closed work, use another one")
	case errors.Is(err, ErrDPPExists):
		return refusePassportExists()
	default:
		return err
	}
}

// destination is the result of a stored Commit without its effects: where the person goes next, on
// the Worklist they now see. Without a next form that is home. Work ended early still has open
// Tasks, which nobody may do any more, so it leads home and offers none.
func (c *TaskCommitter) destination(ctx context.Context, t taskCommit, applied appliedCommit) CommitResult {
	streamInstanceID := t.act.StreamInstanceID
	if streamInstanceID == "" && t.mint == MintKindStartingNew && isAnchorJob(t.cfg, t.act.Ref.JobID) {
		streamInstanceID = applied.JobInstanceID
	}
	if !applied.Outcome.isZero() {
		wl := Worklist{Jobs: []WorklistJob{}}
		if streamInstanceID == "" {
			wl = projectWorklistUnfiltered(t.cfg, openDomain(applied.Domain), t.op)
		}
		return t.result(applied, wl)
	}
	var wl Worklist
	if streamInstanceID == "" {
		wl = projectWorklistUnfiltered(t.cfg, applied.Domain, t.op)
	} else {
		wl = ProjectWorklist(t.cfg, applied.Domain, t.op, streamInstanceID)
	}
	result := t.result(applied, wl)
	nav, continueNav, nextBundle, err := resolveCommitDestination(ctx, t.cfg, applied.Domain, wl, t.act.Ref, applied.JobInstanceID, t.mint, t.locale, BundleDeps{Passports: c.DPPs, Files: c.Files, MaxFileBytes: c.MaxFileBytes, ReaderRoles: t.op.Roles})
	result.Navigation, result.ContinueNavigation, result.NextTaskFormBundle = nav, continueNav, nextBundle
	if err != nil {
		result.FailedEffects = append(result.FailedEffects, t.effectFailed(EffectNextFormFailed, err))
	}
	return result
}

// result sends the person home.
func (t taskCommit) result(applied appliedCommit, wl Worklist) CommitResult {
	return CommitResult{
		Org:           t.scope.Org,
		JobInstanceID: applied.JobInstanceID,
		SubmissionID:  t.submissionID(),
		Domain:        applied.Domain,
		Worklist:      wl,
		Navigation:    CommitNextHome,
	}
}

// commitInstanceError words an answer given over the Open Domain, where closed work and work that
// never started look the same. instanceRequired is not among them: a Commit that names no
// stream instance is Unscoped, and handleCommit asks for the name.
func commitInstanceError(answer instanceAnswer) error {
	switch answer {
	case instanceOK:
		return nil
	case instanceNotFirstTask:
		return refuse(http.StatusBadRequest, CodeBadRequest, "mint.startingNew requires the first Task in Job order")
	case instanceUnknown:
		return refuse(http.StatusConflict, CodeClosed, "stream instance is closed or not started")
	case instanceWrong:
		return refuse(http.StatusConflict, CodeWrongInstance, "job instance is not a member of the stream instance")
	default:
		return refuse(http.StatusConflict, CodeClosed, "job instance is closed or not started")
	}
}

// resolveCommitDestination evaluates authored onCommit.navigation first, then
// the default nested/advance/home law (ADR-0006 + advanceTarget). Authored
// overview maps to home on the wire (route kept, unlinked).
//
// startingNew + stay lands on the minted same-Task address (navigation=task +
// bundle) so the SPA follows Commit navigation only; stay parks form UX once
// the client holds the real Job instance id (later none+stay Commits).
//
// An error says why the next form is missing; the destination returned with it holds.
func resolveCommitDestination(
	ctx context.Context,
	cfg OrgConfig,
	domain Domain,
	wl Worklist,
	ref TaskPathRef,
	jobInstanceID string,
	mintKind MintKind,
	locale string,
	deps BundleDeps,
) (nav CommitNext, continueNav CommitNext, bundle *TaskFormBundle, err error) {
	authored := commitNavAdvance
	if jobVal, ok := cfg.Jobs.Get(ref.JobID); ok {
		if job, ok := AsJob(jobVal); ok {
			if leaf, ok := TaskByID(job.Tasks, ref.TaskID); ok {
				authored = taskCommitNavigation(map[string]any(leaf))
			}
		}
	}
	switch authored {
	case commitNavHome, commitNavOverview:
		return CommitNextHome, "", nil, nil
	case commitNavStay:
		if mintKind == MintKindStartingNew && strings.TrimSpace(jobInstanceID) != "" {
			same := ActionableTaskRef{
				JobID:         ref.JobID,
				TaskID:        ref.TaskID,
				JobInstanceID: jobInstanceID,
			}
			nav, bundle, err = formOrHome(ctx, cfg, domain, same, locale, deps)
			return nav, "", bundle, err
		}
		continueNav, bundle, err = resolveDefaultCommitDestination(ctx, cfg, domain, wl, ref, jobInstanceID, locale, deps)
		return CommitNextStay, continueNav, bundle, err
	default:
		nav, bundle, err = resolveDefaultCommitDestination(ctx, cfg, domain, wl, ref, jobInstanceID, locale, deps)
		return nav, "", bundle, err
	}
}

// resolveDefaultCommitDestination: auto-advance (skipping !advanceTarget) →
// home when remaining work or finished (ADR-0006 hard cut: overview is not a
// Commit destination).
func resolveDefaultCommitDestination(
	ctx context.Context,
	cfg OrgConfig,
	domain Domain,
	wl Worklist,
	ref TaskPathRef,
	jobInstanceID, locale string,
	deps BundleDeps,
) (CommitNext, *TaskFormBundle, error) {
	if advance, ok := NextAdvanceTaskRef(cfg, wl, ref.JobID, jobInstanceID); ok {
		return formOrHome(ctx, cfg, domain, advance, locale, deps)
	}
	return CommitNextHome, nil, nil
}

func formOrHome(ctx context.Context, cfg OrgConfig, domain Domain, next ActionableTaskRef, locale string, deps BundleDeps) (CommitNext, *TaskFormBundle, error) {
	bundle, err := BuildTaskFormBundleWith(ctx, cfg, domain, next, locale, deps)
	if err != nil {
		return CommitNextHome, nil, err
	}
	return CommitNextTask, bundle, nil
}

// explainDenial says why the Authorizer refused, from what is already known. It decides
// nothing: with every gate open it can only say forbidden. A person without the role is told
// nothing about the gates.
func explainDenial(hasRole bool, gates TaskEligibility) RefusalCode {
	switch {
	case !hasRole:
		return CodeRoleNotAllowed
	case gates.Done:
		return CodeTaskDone
	case !gates.StartsWhenOk:
		return CodeJobNotStarted
	case !gates.ReadyWhenOk:
		return CodeNotReady
	default:
		return CodeForbidden
	}
}

func refuseDenied(ev *exprDomain, t taskCommit, at TaskInstance, gates TaskEligibility, hasRole bool, roles []string) *Refusal {
	code := explainDenial(hasRole, gates)
	refusal := refuse(http.StatusForbidden, code, denialMessages[code])
	switch code {
	case CodeRoleNotAllowed:
		refusal.Roles = roles
	case CodeNotReady:
		refusal.Detail = evaluateBlockedReason(ev, t.task, cmp.Or(at.JobInstanceID, at.StartID), at.Stream)
	}
	return refusal
}

var denialMessages = map[RefusalCode]string{
	CodeRoleNotAllowed: "Your role cannot complete this Task.",
	CodeTaskDone:       "This Task is already done.",
	CodeJobNotStarted:  "This Job cannot start yet.",
	CodeNotReady:       "This Task is not ready yet.",
	CodeForbidden:      "forbidden",
}

func refusePassportExists() *Refusal {
	return refuse(http.StatusConflict, CodePassportExists, "passport already issued for subject")
}

func lookupLeafTask(cfg OrgConfig, ref TaskPathRef) (Job, map[string]any, error) {
	jobVal, ok := cfg.Jobs.Get(ref.JobID)
	if !ok {
		return Job{}, nil, fmt.Errorf("unknown Job %q", ref.JobID)
	}
	job, ok := AsJob(jobVal)
	if !ok {
		return Job{}, nil, fmt.Errorf("invalid Job %q", ref.JobID)
	}
	leaf, ok := TaskByID(job.Tasks, ref.TaskID)
	if !ok {
		return Job{}, nil, fmt.Errorf("unknown Task %q", ref.String())
	}
	return job, map[string]any(leaf), nil
}

func intFromAny(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int32:
		return int(n), true
	case int64:
		return int(n), true
	case float64:
		if n != float64(int(n)) {
			return 0, false
		}
		return int(n), true
	case float32:
		if n != float32(int(n)) {
			return 0, false
		}
		return int(n), true
	default:
		return 0, false
	}
}
