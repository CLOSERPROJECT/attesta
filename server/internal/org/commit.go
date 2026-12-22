package org

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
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
	HttpErrors         []string        `json:"httpErrors,omitempty"`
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
	// $qrEndpoint. Wired by cmd/server; org does not getenv.
	PublicOrigin string
	// LinkStore persists Commit links[] after HttpPort. Nil skips persist; Put errors
	// never fail Commit or roll back Domain (response still returns links for stay UI).
	LinkStore LinkStore
	// DPPs persists Passport records when onSubmit.passport is set. Required for that hook.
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
}

func (t taskCommit) today() string { return plantDay(t.cfg, t.at) }

func (t taskCommit) submissionID() string { return t.at.Format(time.RFC3339Nano) }

func (t taskCommit) on(domain Domain) *exprDomain {
	return newExprDomain(domain, t.cfg.Catalogs, t.today())
}

func (c *TaskCommitter) Commit(ctx context.Context, scope Scope, op OperatorIdentity, req CommitRequest) (CommitResult, error) {
	asked, err := c.resolve(ctx, scope, op, req)
	if err != nil {
		return CommitResult{}, err
	}
	asked.value, asked.files, err = c.takeFiles(ctx, asked, req.Value)
	if err != nil {
		return CommitResult{}, err
	}

	// The rules run again on each retry, so a concurrent Commit cannot slip past them.
	var applied appliedCommit
	inputs := newInputResolver(c.DPPs)
	_, revision, err := c.Domains.Update(ctx, asked.scope, func(domain Domain) (Domain, error) {
		if err := c.authorize(ctx, asked, domain); err != nil {
			return Domain{}, err
		}
		var err error
		applied, err = c.apply(ctx, asked, domain, inputs)
		return applied.Domain, err
	})
	if err != nil {
		return CommitResult{}, refuseStore(err)
	}
	if c.Changes != nil {
		// Deferred so remote boards refetch after DPP/link side records exist, and
		// still hear about the write if a later step fails.
		defer c.Changes.DomainChanged(asked.scope, revision)
	}

	result, err := c.destination(ctx, asked, applied)
	if err != nil {
		return CommitResult{}, err
	}
	result.Revision = revision
	if err := c.runEffects(ctx, asked, applied, &result); err != nil {
		return CommitResult{}, err
	}
	return result, nil
}

func (c *TaskCommitter) resolve(ctx context.Context, scope Scope, op OperatorIdentity, req CommitRequest) (taskCommit, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return taskCommit{}, refuse(http.StatusForbidden, CodeForbidden, "organization and stream required")
	}
	if c.Domains == nil || c.Configs == nil || c.Authorizer == nil {
		return taskCommit{}, fmt.Errorf("org: commit stores/authorizer required")
	}
	act, err := req.act()
	if err != nil {
		return taskCommit{}, err
	}
	cfg, err := LoadActiveConfig(ctx, c.Configs, scope)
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
		act: act, mint: req.mintKind(), locale: req.Locale, at: c.clock(),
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

// authorize holds the Commit to the instance rules, then to the Authorizer, then to "starts only
// once", which no Authorizer may lift.
func (c *TaskCommitter) authorize(ctx context.Context, t taskCommit, domain Domain) error {
	ev := t.on(domain)
	if err := commitInstanceError(checkTaskInstance(t.cfg, ev, t.job, t.act)); err != nil {
		return err
	}
	ref := t.act.Ref
	at := TaskInstance{
		Ref:           ref,
		JobInstanceID: t.act.JobInstanceID,
		Stream:        streamBindingFrom(t.cfg, EffectiveStreamInstanceID(t.cfg, domain, ref.JobID, t.act.JobInstanceID, t.act.StreamInstanceID)),
	}
	if t.mint == MintKindStartingNew {
		at.StartID = seedBindingOf(t.job).startingNewSeed(ev, t.value, at.Stream)
	}
	gates := EvaluateTaskEligibility(t.cfg, ev, at)
	roles := rolesAllowedForPath(t.cfg, ref)
	allowed, err := c.Authorizer.AllowCommit(ctx, AuthorizeCommit{
		Operator:      t.op,
		Org:           t.scope.Org,
		Stream:        t.scope.Stream,
		TaskPath:      ref.String(),
		JobID:         ref.JobID,
		TaskID:        ref.TaskID,
		JobInstanceID: t.act.JobInstanceID,
		RolesAllowed:  roles,
		SequenceOk:    !gates.Done && gates.StartsWhenOk,
		ReadyWhenOk:   gates.ReadyWhenOk,
	})
	if err != nil {
		return err
	}
	if !allowed {
		return refuseDenied(ev, t, at, gates, roles)
	}
	if t.mint == MintKindStartingNew && jobStartSpent(ev, ref.JobID, t.job) {
		return refuse(http.StatusConflict, CodeJobStartsOnce, "this Job starts only once, and it has started")
	}
	return nil
}

// apply works out the Domain to write and refuses what may not be written.
func (c *TaskCommitter) apply(ctx context.Context, t taskCommit, domain Domain, inputs *inputResolver) (appliedCommit, error) {
	applied, err := applyConfigCommit(domain, t)
	if err != nil {
		return appliedCommit{}, err
	}
	after := t.on(applied.Domain)
	if err := commitInstanceError(checkStartedInstance(t.cfg, after, t.act, applied.JobInstanceID)); err != nil {
		return appliedCommit{}, err
	}
	if err := checkInputWrites(ctx, t.cfg, domain, applied.Domain, touchedSince(applied.Domain, domain), inputs); err != nil {
		return appliedCommit{}, err
	}
	if !taskOnSubmitDPP(t.task) {
		return applied, nil
	}
	if c.DPPs == nil {
		return appliedCommit{}, refuse(http.StatusBadRequest, CodeNotConfigured, "passport store not configured")
	}
	// Fail closed before the Domain write so a second lock does not rewrite Domain then error.
	if _, err := c.DPPs.Get(ctx, t.scope, applied.JobInstanceID); err == nil {
		return appliedCommit{}, refusePassportExists()
	} else if !errors.Is(err, ErrNotFound) {
		return appliedCommit{}, err
	}
	applied.PassportInputs, err = gatherPassportInputs(ctx, t.cfg, after, applied.JobInstanceID, inputs, true)
	if err != nil {
		return appliedCommit{}, err
	}
	return applied, nil
}

func refuseStore(err error) error {
	switch {
	case errors.Is(err, ErrDomainConflict):
		return refuse(http.StatusConflict, CodeDataChanged, "the data changed while saving; please retry")
	case errors.Is(err, ErrFileTaken):
		return refuse(http.StatusConflict, CodeFileTaken, "a file in this form is already part of another submission. Remove it and upload it again.")
	case errors.Is(err, ErrClosedRecord):
		return refuse(http.StatusConflict, CodeAlreadyExists, err.Error())
	default:
		return err
	}
}

// destination is the result of a stored Commit without its effects: where the person goes next, on
// the Worklist they now see.
func (c *TaskCommitter) destination(ctx context.Context, t taskCommit, applied appliedCommit) (CommitResult, error) {
	streamInstanceID := t.act.StreamInstanceID
	if streamInstanceID == "" && t.mint == MintKindStartingNew && isAnchorJob(t.cfg, t.act.Ref.JobID) {
		streamInstanceID = applied.JobInstanceID
	}
	var wl Worklist
	if streamInstanceID == "" {
		wl = projectWorklistUnfiltered(t.cfg, applied.Domain, t.op)
	} else {
		wl = ProjectWorklist(t.cfg, applied.Domain, t.op, streamInstanceID)
	}
	nav, continueNav, nextBundle, err := resolveCommitDestination(ctx, t.cfg, applied.Domain, wl, t.act.Ref, applied.JobInstanceID, t.mint, t.locale, BundleDeps{Passports: c.DPPs, MaxFileBytes: c.MaxFileBytes})
	if err != nil {
		return CommitResult{}, err
	}
	return CommitResult{
		Org:                t.scope.Org,
		JobInstanceID:      applied.JobInstanceID,
		SubmissionID:       t.submissionID(),
		Domain:             applied.Domain,
		Worklist:           wl,
		Navigation:         nav,
		ContinueNavigation: continueNav,
		NextTaskFormBundle: nextBundle,
	}, nil
}

func (c *TaskCommitter) runEffects(ctx context.Context, t taskCommit, applied appliedCommit, result *CommitResult) error {
	if taskOnSubmitDPP(t.task) {
		issued, err := issueDPP(ctx, c.DPPs, t.cfg, t.on(applied.Domain), applied.JobInstanceID, applied.Bindings, t.submissionID(), applied.PassportInputs)
		if err != nil {
			return err
		}
		result.Links = append(result.Links, issued.Links...)
	}
	if c.HttpPort != nil {
		if effects := taskOnSubmitHTTP(t.task); len(effects) > 0 {
			httpBindings := mergeBindings(applied.Bindings, c.SubmitBindings)
			httpBindings = mergeBindings(httpBindings, SubmitBindingsForStream(c.PublicOrigin, t.scope.Stream))
			httpResult := runSubmitHTTPEffects(ctx, c.HttpPort, effects, applied.Facts, httpBindings, t.on(applied.Domain), applied.JobInstanceID, t.scope.Org)
			result.Links = append(result.Links, httpResult.Links...)
			result.HttpErrors = httpResult.Errors
		}
	}
	if c.LinkStore != nil && len(result.Links) > 0 {
		// Side record only — never roll back Domain or fail Commit on store error.
		_ = c.LinkStore.Put(ctx, t.scope, applied.submissionAddress(), t.submissionID(), result.Links)
	}
	return nil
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
	defaultNav, defaultBundle, err := resolveDefaultCommitDestination(ctx, cfg, domain, wl, ref, jobInstanceID, locale, deps)
	if err != nil {
		return "", "", nil, err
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
			b, err := BuildTaskFormBundleWith(ctx, cfg, domain, same, locale, deps)
			if err != nil {
				return "", "", nil, err
			}
			return CommitNextTask, "", b, nil
		}
		return CommitNextStay, defaultNav, defaultBundle, nil
	default:
		return defaultNav, "", defaultBundle, nil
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
	jobID := ref.JobID
	if advance, ok := NextAdvanceTaskRef(cfg, wl, jobID, jobInstanceID); ok {
		b, err := BuildTaskFormBundleWith(ctx, cfg, domain, advance, locale, deps)
		if err != nil {
			return "", nil, err
		}
		return CommitNextTask, b, nil
	}
	return CommitNextHome, nil, nil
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

func refuseDenied(ev *exprDomain, t taskCommit, at TaskInstance, gates TaskEligibility, roles []string) *Refusal {
	code := explainDenial(rolesIntersect(t.op.Roles, roles), gates)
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
