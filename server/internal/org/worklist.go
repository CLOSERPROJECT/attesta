package org

import (
	"strings"
	"time"
)

// TaskStatus is the one Org Task status vocabulary shared by the Worklist,
// timeline DTO, /my and /app (ADR-0018). Projected per viewer, never persisted.
// Path Done (once Submission, or many doneWhen true) yields done; otherwise
// readyWhen false yields idle (many with history) or upcoming, and a ready
// Task splits by role eligibility into todo vs active.
type TaskStatus string

const (
	TaskStatusTodo     TaskStatus = "todo"
	TaskStatusActive   TaskStatus = "active"
	TaskStatusUpcoming TaskStatus = "upcoming"
	TaskStatusIdle     TaskStatus = "idle"
	TaskStatusDone     TaskStatus = "done"
)

// taskReadiness is the pre-role fold (path Done, then readyWhen). Private so a
// ready-but-unsplit Task never leaks as a public status: active means another
// role's turn, not "ready, role not yet applied".
type taskReadiness int

const (
	taskNotReady taskReadiness = iota
	taskReady
	taskFinished
)

// Worklist is the server-projected operator board for one org.
type Worklist struct {
	Jobs []WorklistJob `json:"jobs"`
}

// WorklistTask is Config-free Task chrome (title + roles + submit) for board display.
type WorklistTask struct {
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	Roles  []string `json:"roles"`
	Submit string   `json:"submit"` // once (default) | many — SPA completion ignores many
}

// WorklistProvisionalStart is a seed-bound each-row first Task the viewer can
// start (todo): no Job instance yet, readyWhen holds with Seed as $instance.id.
// QR and CollectActionableTaskRefs match these; Commit still uses empty
// JobInstanceID + startingNew.
type WorklistProvisionalStart struct {
	TaskID           string            `json:"taskId"`
	Seed             map[string]string `json:"seed"`
	StreamInstanceID string            `json:"streamInstanceId,omitempty"`
}

// WorklistJob is one Job's start affordance and per-instance Task statuses.
// TaskIDs / Title / StartLabel / Color / Repeatable / Tasks are chrome-only (not a second gate body).
type WorklistJob struct {
	JobID             string                     `json:"jobId"`
	CanStart          bool                       `json:"canStart"`
	Repeatable        bool                       `json:"repeatable"`
	Title             string                     `json:"title,omitempty"`
	StartLabel        string                     `json:"startLabel,omitempty"`
	Color             string                     `json:"color,omitempty"`
	TaskIDs           []string                   `json:"taskIds"`
	Tasks             []WorklistTask             `json:"tasks"`
	Instances         []WorklistInstance         `json:"instances"`
	ProvisionalStarts []WorklistProvisionalStart `json:"provisionalStarts,omitempty"`
}

// WorklistInstance is one Job instance's viewer-scoped Task status map.
// SubmissionCounts is Domain Submission N per flat leaf taskId;
// omitted when empty. Overview uses this for many-submit chrome without recap.
// Finished is platform law: every once Task is done and every many doneWhen is true.
// BlockedReasons carries blockedReason text for not-ready (upcoming / idle) leaves only.
type WorklistInstance struct {
	ID               string                `json:"id"`
	Label            string                `json:"label"`
	Tasks            map[string]TaskStatus `json:"tasks"`
	SubmissionCounts map[string]int        `json:"submissionCounts,omitempty"`
	Finished         bool                  `json:"finished"`
	BlockedReasons   map[string]string     `json:"blockedReasons,omitempty"`
}

// openInstanceBoard is membership + viewer Worklist for one open Org stream instance.
// Act now, instance list, and timeline consume this once-per-instance scan.
type openInstanceBoard struct {
	members *streamMembers
	wl      Worklist
}

// projectOpenInstanceBoard resolves stream membership and projects the instance Worklist once.
func projectOpenInstanceBoard(cfg OrgConfig, ev *exprDomain, op OperatorIdentity, streamInstanceID string) openInstanceBoard {
	members := resolveStreamMembers(cfg, ev, streamInstanceID)
	return openInstanceBoard{
		members: members,
		wl:      projectWorklist(cfg, ev, op, members.stream, members),
	}
}

// ProjectWorklist evaluates startsWhen into canStart + Task statuses for one Org
// stream instance, keeping only member Job instances (§3 / §4). canStart first-Task
// readyWhen and leaf readyWhen/blockedReason bind $stream. submit: once (default)
// is done after Submission; submit: many is done when doneWhen is true.
// Not-done leaves fold readyWhen (false ⇒ upcoming, or idle for many with
// history), else split by role eligibility into todo vs active (ADR-0018).
func ProjectWorklist(cfg OrgConfig, domain Domain, op OperatorIdentity, streamInstanceID string) Worklist {
	ev := configExprDomain(cfg, domain, time.Now())
	return projectOpenInstanceBoard(cfg, ev, op, streamInstanceID).wl
}

// ProjectWorklistAll is the unfiltered board (QR resolve, stream list, Play).
// Prefer ProjectWorklist when an instance id is known.
func ProjectWorklistAll(cfg OrgConfig, domain Domain, op OperatorIdentity) Worklist {
	return projectWorklistUnfiltered(cfg, domain, op)
}

func projectWorklistUnfiltered(cfg OrgConfig, domain Domain, op OperatorIdentity) Worklist {
	// Bind $stream.key (no id) so Play / plant-wide projection can still read the stream slug.
	ev := configExprDomain(cfg, domain, time.Now())
	wl := projectWorklist(cfg, ev, op, streamBindingFrom(cfg, ""), nil)
	// Seed-bound provisional each-rows need a stream instance; merge across open
	// anchors so QR (unfiltered) can match Worklist instead of synthesizing.
	return attachUnfilteredProvisionalStarts(cfg, ev, op, wl)
}

// attachUnfilteredProvisionalStarts folds each open stream instance's seed-bound
// provisional first-Task todos into the plant-wide board (QR / Play).
func attachUnfilteredProvisionalStarts(cfg OrgConfig, ev *exprDomain, op OperatorIdentity, wl Worklist) Worklist {
	if cfg.Stream == nil {
		return wl
	}
	anchorJob := cfg.Stream.Instance.Job
	anchors := ev.jobInstancesFor(anchorJob)
	if len(anchors) == 0 {
		return wl
	}
	byJob := make(map[string]int, len(wl.Jobs))
	for i, j := range wl.Jobs {
		byJob[j.JobID] = i
	}
	for _, anchor := range anchors {
		members := resolveStreamMembers(cfg, ev, anchor.ID)
		for jobID, idx := range byJob {
			jobVal, ok := cfg.Jobs.Get(jobID)
			if !ok {
				continue
			}
			job, ok := AsJob(jobVal)
			if !ok {
				continue
			}
			var firstRoles []string
			if len(wl.Jobs[idx].Tasks) > 0 {
				firstRoles = wl.Jobs[idx].Tasks[0].Roles
			}
			starts := provisionalStartsForJob(cfg, ev, jobID, job, firstRoles, op, members.stream, members)
			if len(starts) == 0 {
				continue
			}
			wl.Jobs[idx].ProvisionalStarts = append(wl.Jobs[idx].ProvisionalStarts, starts...)
		}
	}
	return wl
}

// A nil members keeps every Job instance (the unfiltered board).
func projectWorklist(cfg OrgConfig, ev *exprDomain, op OperatorIdentity, stream *streamBinding, members *streamMembers) Worklist {
	out := Worklist{Jobs: make([]WorklistJob, 0, cfg.Jobs.Len())}
	for _, jobID := range cfg.Jobs.Keys {
		jobVal, ok := cfg.Jobs.Get(jobID)
		if !ok {
			continue
		}
		job, ok := AsJob(jobVal)
		if !ok {
			continue
		}
		out.Jobs = append(out.Jobs, projectWorklistJob(cfg, ev, jobID, job, op, stream, members))
	}
	return out
}

func projectWorklistJob(cfg OrgConfig, ev *exprDomain, jobID string, job Job, op OperatorIdentity, stream *streamBinding, members *streamMembers) WorklistJob {
	ordered := OrderedTaskIDs(job.Tasks)
	chrome := projectWorklistTasks(job.Tasks, ordered)
	// RoleBlind canStart skips the first-Task role gate so observer Act now can
	// read the same bit; todo|active still comes from the role split below.
	var firstRoles []string
	if len(chrome) > 0 {
		firstRoles = chrome[0].Roles
	}
	canStart := jobCanStart(cfg, ev, jobID, job, firstRoles, op.Roles, stream, members, op.RoleBlind)

	instances := make([]WorklistInstance, 0)
	for _, inst := range ev.jobInstancesFor(jobID) {
		if members != nil && !members.has(jobID, inst.ID) {
			continue
		}
		tasks := make(map[string]TaskStatus, len(ordered))
		blocked := map[string]string{}
		counts := ev.submissionCounts(jobID, inst.ID)
		for i, taskID := range ordered {
			tc, ok := TaskByID(job.Tasks, taskID)
			readiness := projectTaskReadiness(cfg, ev, jobID, taskID, inst.ID)
			if ok {
				readiness = foldReadyWhen(ev, readiness, tc, inst.ID, stream)
				if readiness == taskNotReady {
					if reason := evaluateBlockedReason(ev, taskPayload(tc), inst.ID, stream); reason != "" {
						blocked[taskID] = reason
					}
				}
			}
			eligible := i < len(chrome) && rolesIntersect(op.Roles, chrome[i].Roles)
			hasManyHistory := ok && taskSubmitMany(tc) && counts[taskID] > 0
			tasks[taskID] = viewerScopedStatus(readiness, eligible, hasManyHistory)
		}
		wlInst := WorklistInstance{
			ID:               inst.ID,
			Label:            inst.Label,
			Tasks:            tasks,
			SubmissionCounts: counts,
		}
		if len(blocked) > 0 {
			wlInst.BlockedReasons = blocked
		}
		wlInst.Finished = jobInstanceFinished(cfg, ev, jobID, inst.ID)
		instances = append(instances, wlInst)
	}

	return WorklistJob{
		JobID:             jobID,
		CanStart:          canStart,
		Repeatable:        job.Repeatable,
		Title:             job.Title,
		StartLabel:        job.StartLabel,
		Color:             job.Color,
		TaskIDs:           ordered,
		Tasks:             chrome,
		Instances:         instances,
		ProvisionalStarts: provisionalStartsForJob(cfg, ev, jobID, job, firstRoles, op, stream, members),
	}
}

// provisionalStartsForJob lists seed-bound each-row first Tasks that are viewer
// todo (roles + readyWhen with row id as $instance.id). Reuses the same seed
// scope as firstTaskReadyWhenAllowsStart / form projection. Nil or unbound
// members yield nothing (unfiltered boards attach via attachUnfilteredProvisionalStarts).
func provisionalStartsForJob(cfg OrgConfig, ev *exprDomain, jobID string, job Job, firstRoles []string, op OperatorIdentity, stream *streamBinding, members *streamMembers) []WorklistProvisionalStart {
	field := orgJobSeedField(job)
	if field == "" || members == nil || members.id == "" || cfg.Stream == nil || ev == nil {
		return nil
	}
	refTask := referencedStartsWhenTask(cfg, job.StartsWhen)
	if !CanStartJob(job, jobID, ev.Submissions, ev.JobInstances, refTask) {
		return nil
	}
	if jobID == members.anchorJob {
		return nil
	}
	ordered := OrderedTaskIDs(job.Tasks)
	if len(ordered) == 0 {
		return nil
	}
	first := ordered[0]
	tc, ok := TaskByID(job.Tasks, first)
	if !ok {
		return nil
	}
	var out []WorklistProvisionalStart
	for _, step := range members.steps {
		if step.Job != jobID || step.Each == nil {
			continue
		}
		ids, err := members.eachIDs(step.Each)
		if err != nil {
			return nil
		}
		for _, id := range ids {
			if hasJobInstance(ev.Domain, jobID, id) {
				continue
			}
			readiness := foldReadyWhen(ev, taskReady, tc, id, stream)
			eligible := rolesIntersect(op.Roles, firstRoles)
			if viewerScopedStatus(readiness, eligible, false) != TaskStatusTodo {
				continue
			}
			out = append(out, WorklistProvisionalStart{
				TaskID:           first,
				Seed:             map[string]string{field: id},
				StreamInstanceID: members.id,
			})
		}
		return out
	}
	return nil
}

// jobCanStart folds startsWhen, instance-scoped anchor suppression, optional
// first-Task role gate, and first-Task readyWhen into the board canStart bit.
// roleBlind skips the role gate (OperatorIdentity.RoleBlind); Play/operators pass false.
// Instance-scoped anchor canStart would open a sibling stream; Play owns that
// affordance (ADR-0014 / #361).
func jobCanStart(cfg OrgConfig, ev *exprDomain, jobID string, job Job, firstTaskRoles, viewerRoles []string, stream *streamBinding, members *streamMembers, roleBlind bool) bool {
	refTask := referencedStartsWhenTask(cfg, job.StartsWhen)
	canStart := CanStartJob(job, jobID, ev.Submissions, ev.JobInstances, refTask)
	if canStart && members != nil && members.id != "" && cfg.Stream != nil && jobID == members.anchorJob {
		canStart = false
	}
	if canStart && !roleBlind && (len(firstTaskRoles) == 0 || !rolesIntersect(viewerRoles, firstTaskRoles)) {
		canStart = false
	}
	ordered := OrderedTaskIDs(job.Tasks)
	if canStart && len(ordered) > 0 {
		if tc, ok := TaskByID(job.Tasks, ordered[0]); ok &&
			!firstTaskReadyWhenAllowsStart(cfg, ev, jobID, job, tc, stream, members) {
			canStart = false
		}
	}
	return canStart
}

// firstTaskReadyWhenAllowsStart folds first-Task readyWhen into board canStart.
// Jobs without SeedField keep the unbound (empty $instance.id) eval. With
// SeedField, readyWhen is seed-scoped: canStart when any provisional each-row
// (no Job instance yet) passes readyWhen with that row id as $instance.id.
// Unfiltered boards (nil members) cannot bind a seed → readyWhen fails closed.
func firstTaskReadyWhenAllowsStart(cfg OrgConfig, ev *exprDomain, jobID string, job Job, tc TaskConfig, stream *streamBinding, members *streamMembers) bool {
	payload := taskPayload(tc)
	if orgJobSeedField(job) == "" {
		return readyWhenOkForCommit(ev, payload, "", stream)
	}
	if members == nil || members.id == "" || cfg.Stream == nil {
		return false
	}
	for _, step := range members.steps {
		if step.Job != jobID || step.Each == nil {
			continue
		}
		ids, err := members.eachIDs(step.Each)
		if err != nil {
			return false
		}
		for _, id := range ids {
			if hasJobInstance(ev.Domain, jobID, id) {
				continue
			}
			if readyWhenOkForCommit(ev, payload, id, stream) {
				return true
			}
		}
		return false
	}
	return readyWhenOkForCommit(ev, payload, "", stream)
}

func projectWorklistTasks(tasks []TaskConfig, ordered []string) []WorklistTask {
	out := make([]WorklistTask, 0, len(ordered))
	for _, taskID := range ordered {
		task, ok := TaskByID(tasks, taskID)
		if !ok {
			out = append(out, WorklistTask{
				ID: taskID, Title: taskID, Roles: []string{}, Submit: submitOnce,
			})
			continue
		}
		payload := taskPayload(task)
		roles := rolesFromTask(task)
		if roles == nil {
			roles = []string{}
		}
		out = append(out, WorklistTask{
			ID:     taskID,
			Title:  taskTitle(payload, taskID),
			Roles:  roles,
			Submit: taskSubmit(task),
		})
	}
	return out
}

func pathReadiness(ev PathAvailability) taskReadiness {
	if ev.Done {
		return taskFinished
	}
	return taskReady
}

// foldReadyWhen applies Task readyWhen after path says not done.
// Same semantics as Commit (readyWhenOkForCommit): omit/blank ⇒ true; fail ⇒ false.
func foldReadyWhen(ev *exprDomain, readiness taskReadiness, task TaskConfig, jobInstanceID string, stream ...*streamBinding) taskReadiness {
	if readiness != taskReady {
		return readiness
	}
	if !readyWhenOkForCommit(ev, taskPayload(task), jobInstanceID, stream...) {
		return taskNotReady
	}
	return readiness
}

func evaluateBlockedReason(ev *exprDomain, task map[string]any, jobInstanceID string, stream *streamBinding) string {
	if task == nil {
		return ""
	}
	raw, ok := task["blockedReason"]
	if !ok || raw == nil {
		return ""
	}
	expr, ok := raw.(string)
	if !ok || strings.TrimSpace(expr) == "" {
		return ""
	}
	value, err := evaluateExpr(expr, nil, ev.bindings(jobInstanceID, stream))
	if err != nil || value == nil {
		return ""
	}
	s, ok := value.(string)
	if !ok {
		return ""
	}
	return s
}

// viewerScopedStatus projects readiness into a Task status. Only a ready Task
// splits by role; a not-ready submit: many Task with Submissions is idle, not
// upcoming, because work already happened there (ADR-0008).
func viewerScopedStatus(readiness taskReadiness, eligible, hasManyHistory bool) TaskStatus {
	switch readiness {
	case taskFinished:
		return TaskStatusDone
	case taskReady:
		if eligible {
			return TaskStatusTodo
		}
		return TaskStatusActive
	}
	if hasManyHistory {
		return TaskStatusIdle
	}
	return TaskStatusUpcoming
}

func projectTaskReadiness(cfg OrgConfig, ev *exprDomain, jobID, taskID, jobInstanceID string) taskReadiness {
	return pathReadiness(evaluatePathAvailability(cfg, ev, TaskPathRef{JobID: jobID, TaskID: taskID}, jobInstanceID))
}

func countFlatLeafSubmissions(subs []Submission, jobID, jobInstanceID string) map[string]int {
	var out map[string]int
	for _, s := range subs {
		if s.JobID != jobID || s.JobInstanceID != jobInstanceID {
			continue
		}
		if out == nil {
			out = map[string]int{}
		}
		out[s.TaskID]++
	}
	return out
}

// rolesIntersect is slug∩roles board chrome (not Cerbos).
func rolesIntersect(viewer, allowed []string) bool {
	if len(viewer) == 0 || len(allowed) == 0 {
		return false
	}
	have := make(map[string]struct{}, len(viewer))
	for _, r := range viewer {
		if r == "" {
			continue
		}
		have[r] = struct{}{}
	}
	for _, r := range allowed {
		if r == "" {
			continue
		}
		if _, ok := have[r]; ok {
			return true
		}
	}
	return false
}

func worklistTaskByID(job WorklistJob, taskID string) (WorklistTask, bool) {
	for _, t := range job.Tasks {
		if t.ID == taskID {
			return t, true
		}
	}
	return WorklistTask{}, false
}

func worklistJobByID(wl Worklist, jobID string) (WorklistJob, bool) {
	for _, j := range wl.Jobs {
		if j.JobID == jobID {
			return j, true
		}
	}
	return WorklistJob{}, false
}

func worklistInstance(job WorklistJob, id string) (WorklistInstance, bool) {
	for _, inst := range job.Instances {
		if inst.ID == id {
			return inst, true
		}
	}
	return WorklistInstance{}, false
}

// worklistInstanceHasRemainingWork is true when any submit: once Task on the
// instance is not done. submit: many leaves are ignored for this navigation
// chrome (Completed / home); Finished still waits on many doneWhen.
func worklistInstanceHasRemainingWork(cfg OrgConfig, wl Worklist, jobID, jobInstanceID string) bool {
	job, ok := worklistJobByID(wl, jobID)
	if !ok {
		return false
	}
	inst, ok := worklistInstance(job, jobInstanceID)
	if !ok {
		return false
	}
	var cfgTasks []TaskConfig
	if jobVal, ok := cfg.Jobs.Get(jobID); ok {
		if j, ok := AsJob(jobVal); ok {
			cfgTasks = j.Tasks
		}
	}
	for _, tid := range job.TaskIDs {
		if tc, ok := TaskByID(cfgTasks, tid); ok && taskSubmitMany(tc) {
			continue
		}
		if inst.Tasks[tid] != TaskStatusDone {
			return true
		}
	}
	return false
}

// ActionableTaskRef addresses one Worklist todo Task on an instance.
type ActionableTaskRef struct {
	JobID            string
	TaskID           string
	JobInstanceID    string
	StreamInstanceID string // HTTP/instance scope; used when ResolveStreamInstanceID is empty (provisional)
	// Seed is ?seed.<field>= from the form open (timeline/QR). Distinct from
	// JobInstanceID: Commit uses empty JobInstanceID + startingNew for provisional
	// starts; ProjectionSeedScopeID may still bind Job.SeedField's seed as
	// projection-only $instance.id (reads / enumReads / chrome).
	Seed map[string]string
}

// ProjectionSeedScopeID is the id bound as $instance.id for form projection
// (reads / enumReads / chrome) and, via the same seed, provisional readyWhen.
// Prefer JobInstanceID. When that is empty (provisional start), Job.SeedField's
// seed value scopes projection — Commit still uses empty JobInstanceID.
// Config keeps $instance.id (no $row / $seed / $scope binding).
func (ref ActionableTaskRef) ProjectionSeedScopeID(job Job) string {
	if id := strings.TrimSpace(ref.JobInstanceID); id != "" {
		return id
	}
	field := orgJobSeedField(job)
	if field == "" || ref.Seed == nil {
		return ""
	}
	return strings.TrimSpace(ref.Seed[field])
}

// CollectActionableTaskRefs walks Worklist in Org Config Job order: seed-bound
// provisional first Tasks from projection (empty jobInstanceId + Seed), else a
// classic canStart provisional when Job has no SeedField; then every todo leaf
// on each instance. canStart / todo / ProvisionalStarts are viewer-scoped by
// ProjectWorklist.
func CollectActionableTaskRefs(cfg OrgConfig, wl Worklist) []ActionableTaskRef {
	byJob := make(map[string]WorklistJob, len(wl.Jobs))
	for _, j := range wl.Jobs {
		byJob[j.JobID] = j
	}
	out := make([]ActionableTaskRef, 0)
	for _, jobID := range cfg.Jobs.Keys {
		jobVal, ok := cfg.Jobs.Get(jobID)
		if !ok {
			continue
		}
		job, ok := AsJob(jobVal)
		if !ok {
			continue
		}
		wlJob, ok := byJob[jobID]
		if !ok {
			continue
		}
		ordered := OrderedTaskIDs(job.Tasks)
		seedField := orgJobSeedField(job)
		if seedField != "" {
			for _, p := range wlJob.ProvisionalStarts {
				out = append(out, ActionableTaskRef{
					JobID:            jobID,
					TaskID:           p.TaskID,
					JobInstanceID:    "",
					StreamInstanceID: p.StreamInstanceID,
					Seed:             p.Seed,
				})
			}
		} else if wlJob.CanStart && len(ordered) > 0 {
			first := ordered[0]
			if _, ok := TaskByID(job.Tasks, first); ok {
				out = append(out, ActionableTaskRef{
					JobID:         jobID,
					TaskID:        first,
					JobInstanceID: "",
				})
			}
		}
		for _, inst := range wlJob.Instances {
			for _, taskID := range ordered {
				if _, ok := TaskByID(job.Tasks, taskID); !ok {
					continue
				}
				if inst.Tasks[taskID] != TaskStatusTodo {
					continue
				}
				out = append(out, ActionableTaskRef{
					JobID:         jobID,
					TaskID:        taskID,
					JobInstanceID: inst.ID,
				})
			}
		}
	}
	return out
}

// FirstActionableTask returns the first CollectActionableTaskRefs entry.
func FirstActionableTask(cfg OrgConfig, wl Worklist) (ActionableTaskRef, bool) {
	refs := CollectActionableTaskRefs(cfg, wl)
	if len(refs) == 0 {
		return ActionableTaskRef{}, false
	}
	return refs[0], true
}

// NormalizeJobInstanceID maps SPA provisional "new" to the empty instance id
// used by CollectActionableTaskRefs / BuildTaskFormBundle.
func NormalizeJobInstanceID(jobInstanceID string) string {
	id := strings.TrimSpace(jobInstanceID)
	if id == "new" {
		return ""
	}
	return id
}

// NextAdvanceTaskRef picks the first projected flat todo Task on
// jobInstanceID that allows advanceTarget (ADR-0006 auto-advance). Empty
// jobInstanceID never advances.
func NextAdvanceTaskRef(cfg OrgConfig, wl Worklist, jobID, jobInstanceID string) (ActionableTaskRef, bool) {
	jobID = strings.TrimSpace(jobID)
	jobInstanceID = strings.TrimSpace(jobInstanceID)
	if jobID == "" || jobInstanceID == "" {
		return ActionableTaskRef{}, false
	}
	job, ok := worklistJobByID(wl, jobID)
	if !ok {
		return ActionableTaskRef{}, false
	}
	inst, ok := worklistInstance(job, jobInstanceID)
	if !ok {
		return ActionableTaskRef{}, false
	}
	var cfgTasks []TaskConfig
	if jobVal, ok := cfg.Jobs.Get(jobID); ok {
		if j, ok := AsJob(jobVal); ok {
			cfgTasks = j.Tasks
		}
	}
	for _, taskID := range job.TaskIDs {
		if inst.Tasks[taskID] != TaskStatusTodo {
			continue
		}
		if leaf, ok := TaskByID(cfgTasks, taskID); ok && !taskAdvanceTarget(map[string]any(leaf)) {
			continue
		}
		return ActionableTaskRef{
			JobID:         jobID,
			TaskID:        taskID,
			JobInstanceID: jobInstanceID,
		}, true
	}
	return ActionableTaskRef{}, false
}

// ViewerMayMountTask reports whether addressed Task form hydrate is in board
// scope (org/stream Worklist), not role mount — role remains Commit law (Cerbos):
// CollectActionableTaskRefs (act-now); upcoming, idle or active on an existing
// instance (schema preview; done forbidden); or provisional
// empty/"new" JobInstanceID for a non-start Task (seeded schema preview —
// BuildTaskFormBundle with empty bindings, no mint). Provisional start stays
// CollectActionable-only.
func ViewerMayMountTask(cfg OrgConfig, wl Worklist, ref ActionableTaskRef, viewerRoles []string) bool {
	ref.JobInstanceID = NormalizeJobInstanceID(ref.JobInstanceID)
	for _, got := range CollectActionableTaskRefs(cfg, wl) {
		if got.JobID == ref.JobID && got.TaskID == ref.TaskID && got.JobInstanceID == ref.JobInstanceID {
			return true
		}
	}
	job, ok := worklistJobByID(wl, ref.JobID)
	if !ok {
		return false
	}
	if ref.JobInstanceID == "" {
		// Provisional seeded preview: start Task stays CollectActionable-only.
		if len(job.TaskIDs) == 0 || job.TaskIDs[0] == ref.TaskID {
			return false
		}
		return containsString(job.TaskIDs, ref.TaskID)
	}
	inst, ok := worklistInstance(job, ref.JobInstanceID)
	if !ok {
		return false
	}
	switch inst.Tasks[ref.TaskID] {
	case TaskStatusUpcoming, TaskStatusIdle, TaskStatusActive:
		return true
	default:
		return false
	}
}

func containsString(ss []string, want string) bool {
	for _, s := range ss {
		if s == want {
			return true
		}
	}
	return false
}
