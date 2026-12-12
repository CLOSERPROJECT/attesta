package org

import "strings"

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

// WorklistJob is one Job's start affordance and per-instance Task statuses.
// TaskIDs / Title / StartLabel / Color / Repeatable / Tasks are chrome-only (not a second gate body).
type WorklistJob struct {
	JobID      string             `json:"jobId"`
	CanStart   bool               `json:"canStart"`
	Repeatable bool               `json:"repeatable"`
	Title      string             `json:"title,omitempty"`
	StartLabel string             `json:"startLabel,omitempty"`
	Color      string             `json:"color,omitempty"`
	TaskIDs    []string           `json:"taskIds"`
	Tasks      []WorklistTask     `json:"tasks"`
	Instances  []WorklistInstance `json:"instances"`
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

// ProjectWorklist evaluates startsWhen into canStart + Task statuses for one Org
// stream instance, keeping only member Job instances (§3 / §4). canStart first-Task
// readyWhen and leaf readyWhen/blockedReason bind $stream. submit: once (default)
// is done after Submission; submit: many is done when doneWhen is true.
// Not-done leaves fold readyWhen (false ⇒ upcoming, or idle for many with
// history), else split by role eligibility into todo vs active (ADR-0018).
func ProjectWorklist(cfg OrgConfig, domain Domain, op OperatorIdentity, streamInstanceID string) Worklist {
	return projectWorklist(cfg, domain, op, streamBindingFrom(cfg, streamInstanceID), true)
}

// ProjectWorklistAll is the unfiltered board (QR resolve, stream list, Play).
// Prefer ProjectWorklist when an instance id is known.
func ProjectWorklistAll(cfg OrgConfig, domain Domain, op OperatorIdentity) Worklist {
	return projectWorklistUnfiltered(cfg, domain, op)
}

func projectWorklistUnfiltered(cfg OrgConfig, domain Domain, op OperatorIdentity) Worklist {
	// Bind $stream.key (no id) so Play / plant-wide projection can still read the stream slug.
	return projectWorklist(cfg, domain, op, streamBindingFrom(cfg, ""), false)
}

func projectWorklist(cfg OrgConfig, domain Domain, op OperatorIdentity, stream *streamBinding, filterMembers bool) Worklist {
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
		out.Jobs = append(out.Jobs, projectWorklistJob(cfg, domain, jobID, job, op, stream, filterMembers))
	}
	return out
}

func projectWorklistJob(cfg OrgConfig, domain Domain, jobID string, job Job, op OperatorIdentity, stream *streamBinding, filterMembers bool) WorklistJob {
	refTask := referencedStartsWhenTask(cfg, job.StartsWhen)
	canStart := CanStartJob(job, jobID, domain.Submissions, domain.JobInstances, refTask)

	ordered := OrderedTaskIDs(job.Tasks)
	chrome := projectWorklistTasks(job.Tasks, ordered)
	// Provisional start has no instance yet; evaluate first-Task readyWhen over Domain (+ $stream).
	if canStart && len(ordered) > 0 {
		if tc, ok := TaskByID(job.Tasks, ordered[0]); ok &&
			!readyWhenOkForCommit(domain, taskPayload(tc), "", cfg.Catalogs, stream) {
			canStart = false
		}
	}
	if canStart && (len(chrome) == 0 || !rolesIntersect(op.Roles, chrome[0].Roles)) {
		canStart = false
	}
	// Instance-scoped Worklist: anchor canStart would open a sibling stream
	// instance; Play owns that affordance (ADR-0014 / #361).
	if canStart && filterMembers && stream != nil && stream.ID != "" &&
		cfg.Stream != nil && jobID == cfg.Stream.Instance.Job {
		canStart = false
	}

	instances := make([]WorklistInstance, 0)
	for _, inst := range domain.JobInstances {
		if inst.JobID != jobID {
			continue
		}
		if filterMembers {
			streamID := ""
			if stream != nil {
				streamID = stream.ID
			}
			if !JobInstanceBelongsToStream(cfg, domain, jobID, inst.ID, streamID) {
				continue
			}
		}
		tasks := make(map[string]TaskStatus, len(ordered))
		blocked := map[string]string{}
		counts := countFlatLeafSubmissions(domain.Submissions, jobID, inst.ID)
		for i, taskID := range ordered {
			tc, ok := TaskByID(job.Tasks, taskID)
			readiness := projectTaskReadiness(cfg, domain, jobID, taskID, inst.ID)
			if ok {
				readiness = foldReadyWhen(domain, readiness, tc, inst.ID, cfg.Catalogs, stream)
				if readiness == taskNotReady {
					if reason := evaluateBlockedReason(domain, taskPayload(tc), inst.ID, cfg.Catalogs, stream); reason != "" {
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
		wlInst.Finished = worklistInstanceIsFinished(job, wlInst)
		instances = append(instances, wlInst)
	}

	return WorklistJob{
		JobID:      jobID,
		CanStart:   canStart,
		Repeatable: job.Repeatable,
		Title:      job.Title,
		StartLabel: job.StartLabel,
		Color:      job.Color,
		TaskIDs:    ordered,
		Tasks:      chrome,
		Instances:  instances,
	}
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
func foldReadyWhen(domain Domain, readiness taskReadiness, task TaskConfig, jobInstanceID string, catalogs map[string]any, stream ...*streamBinding) taskReadiness {
	if readiness != taskReady {
		return readiness
	}
	if !readyWhenOkForCommit(domain, taskPayload(task), jobInstanceID, catalogs, stream...) {
		return taskNotReady
	}
	return readiness
}

// worklistInstanceIsFinished: every once Task done and every many doneWhen true
// (projected as TaskStatusDone). No Tasks ⇒ not finished.
func worklistInstanceIsFinished(job Job, inst WorklistInstance) bool {
	ordered := OrderedTaskIDs(job.Tasks)
	if len(ordered) == 0 {
		return false
	}
	for _, tid := range ordered {
		if inst.Tasks[tid] != TaskStatusDone {
			return false
		}
	}
	return true
}

func evaluateBlockedReason(domain Domain, task map[string]any, jobInstanceID string, catalogs map[string]any, stream *streamBinding) string {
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
	value, err := evaluateExpr(expr, nil, domainBindingsWith(domain, jobInstanceID, catalogs, "", stream))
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

func projectTaskReadiness(cfg OrgConfig, domain Domain, jobID, taskID, jobInstanceID string) taskReadiness {
	return pathReadiness(EvaluatePathAvailability(cfg, domain, TaskPathRef{JobID: jobID, TaskID: taskID}, jobInstanceID))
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
}

// CollectActionableTaskRefs walks Worklist in Org Config Job order: provisional
// first Task when canStart (empty jobInstanceId), then every todo leaf on
// each instance. canStart / todo statuses are already viewer-scoped by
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
		if wlJob.CanStart && len(ordered) > 0 {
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
