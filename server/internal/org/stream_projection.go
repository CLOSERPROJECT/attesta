package org

import (
	"strings"
	"time"
)

const (
	StreamInstanceActive = "active"
	StreamInstanceDone   = "done"
)

// StreamInstanceSummary is one Org stream instance for catalog counts and
// timeline label/status chrome (ID / Label / CreatedAt / Status). Full Worklist
// stays on Act now and ProjectStreamTimeline.
type StreamInstanceSummary struct {
	ID        string
	Label     string
	CreatedAt string
	Status    string // active | done
}

// StreamTimeline is the /my instance timeline projection.
type StreamTimeline struct {
	Steps []StreamTimelineStep
}

// StreamTimelineStep is one stream.steps entry: once Tasks, or each Rows.
type StreamTimelineStep struct {
	JobID string
	Title string
	Tasks []StreamTimelineTask // once steps
	Rows  []StreamTimelineRow  // each steps
}

// StreamTimelineRow is one each repetition (entity id = Job instance id).
type StreamTimelineRow struct {
	ID       string
	Label    string
	Finished bool
	Tasks    []StreamTimelineTask
}

// StreamTimelineTask is one Task on a timeline step/row with its Worklist status.
type StreamTimelineTask struct {
	ID            string
	Title         string
	State         TaskStatus
	BlockedReason string
}

// ListStreamInstances returns one status summary per anchor Job instance.
// Status is membership + jobInstanceFinished (same rule as closing / ADR-0020);
// it does not project a Worklist. Org stream pages use ProjectActNow (+ History);
// this list remains for catalog counts, pins, and tests. Timeline label/status
// chrome uses ProjectStreamInstanceSummary.
// op is unused on the status path; kept for caller stability.
func ListStreamInstances(cfg OrgConfig, domain Domain, _ OperatorIdentity) []StreamInstanceSummary {
	if cfg.Stream == nil {
		return nil
	}
	anchorJob := cfg.Stream.Instance.Job
	ev := configExprDomain(cfg, domain, time.Now())
	out := make([]StreamInstanceSummary, 0)
	for _, inst := range domain.JobInstances {
		if inst.JobID != anchorJob {
			continue
		}
		summary, ok := streamInstanceSummary(cfg, domain, ev, anchorJob, inst.ID)
		if !ok {
			continue
		}
		out = append(out, summary)
	}
	return out
}

// ProjectStreamInstanceSummary projects one stream instance summary by anchor id.
// Status is membership + jobInstanceFinished (same path as ListStreamInstances);
// bool is false when id is not an anchor Job instance. op is unused on the status
// path; kept for call-site symmetry with List.
func ProjectStreamInstanceSummary(cfg OrgConfig, domain Domain, _ OperatorIdentity, id string) (StreamInstanceSummary, bool) {
	if cfg.Stream == nil {
		return StreamInstanceSummary{}, false
	}
	anchorJob := cfg.Stream.Instance.Job
	ev := configExprDomain(cfg, domain, time.Now())
	return streamInstanceSummary(cfg, domain, ev, anchorJob, id)
}

// streamInstanceSummary is the shared leaf for List (loop, one ev) and Project
// (one ev): membership + jobInstanceFinished; Label from the anchor kind's One;
// CreatedAt from the first submission.
func streamInstanceSummary(cfg OrgConfig, domain Domain, ev *exprDomain, anchorJob, id string) (StreamInstanceSummary, bool) {
	found := false
	for _, inst := range domain.JobInstances {
		if inst.JobID == anchorJob && inst.ID == id {
			found = true
			break
		}
	}
	if !found {
		return StreamInstanceSummary{}, false
	}
	members := resolveStreamMembers(cfg, ev, id)
	status := StreamInstanceActive
	finished := func(jobID, jobInstanceID string) bool {
		return jobInstanceFinished(cfg, ev, jobID, jobInstanceID)
	}
	if streamInstanceFinished(members, finished) {
		status = StreamInstanceDone
	}
	return StreamInstanceSummary{
		ID:        id,
		Label:     EntityNouns(cfg, cfg.Stream.Instance.Entity).One,
		CreatedAt: firstAnchorSubmissionTime(domain, anchorJob, id),
		Status:    status,
	}, true
}

// ProjectStreamTimeline projects Config.Stream.Steps for one TimelineFocus.
// Boot: blueprint skeleton; anchor once-step from ProjectWorklistAll/canStart; each → no rows.
// BootPreview: same, but each-jobs emit locked chrome Tasks (form-only, no hollow rows).
// Instance: membership-filtered Worklist for the anchor id.
func ProjectStreamTimeline(cfg OrgConfig, domain Domain, op OperatorIdentity, focus TimelineFocus) StreamTimeline {
	if cfg.Stream == nil {
		return StreamTimeline{}
	}
	if focus.IsBoot() {
		return projectStreamTimelineBoot(cfg, domain, op, focus.IsBootPreview())
	}
	instanceID, ok := focus.InstanceID()
	if !ok || instanceID == "" {
		return StreamTimeline{}
	}
	ev := configExprDomain(cfg, domain, time.Now())
	board := projectOpenInstanceBoard(cfg, ev, op, instanceID)
	out := StreamTimeline{Steps: make([]StreamTimelineStep, 0, len(cfg.Stream.Steps))}
	for _, step := range cfg.Stream.Steps {
		jobVal, ok := cfg.Jobs.Get(step.Job)
		if !ok {
			continue
		}
		job, ok := AsJob(jobVal)
		if !ok {
			continue
		}
		wlJob, _ := worklistJobByID(board.wl, step.Job)
		tlStep := StreamTimelineStep{
			JobID: step.Job,
			Title: job.Title,
		}
		if step.Each != nil {
			tlStep.Rows = projectEachRows(cfg, ev, job, step, wlJob, op, board.members)
		} else {
			tlStep.Tasks = projectOnceTasks(job, wlJob, instanceID)
		}
		out.Steps = append(out.Steps, tlStep)
	}
	return out
}

func projectStreamTimelineBoot(cfg OrgConfig, domain Domain, op OperatorIdentity, preview bool) StreamTimeline {
	wl := ProjectWorklistAll(cfg, domain, op)
	anchorJob := cfg.Stream.Instance.Job
	out := StreamTimeline{Steps: make([]StreamTimelineStep, 0, len(cfg.Stream.Steps))}
	for _, step := range cfg.Stream.Steps {
		jobVal, ok := cfg.Jobs.Get(step.Job)
		if !ok {
			continue
		}
		job, ok := AsJob(jobVal)
		if !ok {
			continue
		}
		wlJob, _ := worklistJobByID(wl, step.Job)
		tlStep := StreamTimelineStep{
			JobID: step.Job,
			Title: job.Title,
		}
		if step.Each != nil {
			// Play: empty Rows/Tasks (hollow). Preview: locked chrome Tasks, still no Rows.
			if preview {
				tlStep.Tasks = timelineTasksFromChrome(job, wlJob, nil, nil)
			} else {
				tlStep.Rows = []StreamTimelineRow{}
			}
		} else if step.Job == anchorJob {
			tlStep.Tasks = projectBootAnchorTasks(job, wlJob)
		} else {
			tlStep.Tasks = timelineTasksFromChrome(job, wlJob, nil, nil)
		}
		out.Steps = append(out.Steps, tlStep)
	}
	return out
}

// projectBootAnchorTasks maps Play/unfiltered Worklist canStart onto the once-step
// Task list.
func projectBootAnchorTasks(job Job, wlJob WorklistJob) []StreamTimelineTask {
	ordered := OrderedTaskIDs(job.Tasks)
	out := make([]StreamTimelineTask, 0, len(ordered))
	for i, taskID := range ordered {
		chrome, _ := worklistTaskByID(wlJob, taskID)
		title := chrome.Title
		if title == "" {
			title = taskID
		}
		task := StreamTimelineTask{ID: taskID, Title: title, State: TaskStatusUpcoming}
		if i == 0 && wlJob.CanStart {
			// CanStart already folds startsWhen, first-Task readyWhen, and roles.
			task.State = TaskStatusTodo
		}
		out = append(out, task)
	}
	return out
}

// streamInstanceFinished is the one rule for an Org stream instance being finished
// (ADR-0020): its anchor Job instance and every Job instance its each steps
// select are finished. /my and closing both ask it, so they cannot drift.
func streamInstanceFinished(m *streamMembers, finished func(jobID, jobInstanceID string) bool) bool {
	if !finished(m.anchorJob, m.id) {
		return false
	}
	for _, step := range m.steps {
		if step.Each == nil {
			continue
		}
		for _, id := range m.eachIDs(step) {
			if !finished(step.Job, id) {
				return false
			}
		}
	}
	return true
}

// worklistFinished reads Finished off a projected Worklist.
func worklistFinished(wl Worklist) func(jobID, jobInstanceID string) bool {
	return func(jobID, jobInstanceID string) bool {
		wlJob, ok := worklistJobByID(wl, jobID)
		if !ok {
			return false
		}
		inst, ok := worklistInstance(wlJob, jobInstanceID)
		return ok && inst.Finished
	}
}

// jobInstanceFinished is the one Job-instance finished leaf: every Task's path
// readiness is finished (once done / many doneWhen). Worklist Finished stamps
// and closing both call it so they cannot drift; streamInstanceFinished only
// folds membership over this predicate.
func jobInstanceFinished(cfg OrgConfig, ev *exprDomain, jobID, jobInstanceID string) bool {
	if !hasJobInstance(ev.Domain, jobID, jobInstanceID) {
		return false
	}
	jobVal, ok := cfg.Jobs.Get(jobID)
	if !ok {
		return false
	}
	job, ok := AsJob(jobVal)
	if !ok {
		return false
	}
	ordered := OrderedTaskIDs(job.Tasks)
	if len(ordered) == 0 {
		return false
	}
	for _, taskID := range ordered {
		if projectTaskReadiness(cfg, ev, jobID, taskID, jobInstanceID) != taskFinished {
			return false
		}
	}
	return true
}

func firstAnchorSubmissionTime(domain Domain, jobID, instanceID string) string {
	earliest := ""
	for _, s := range domain.Submissions {
		if s.JobID != jobID || s.JobInstanceID != instanceID {
			continue
		}
		if earliest == "" || s.Timestamp < earliest {
			earliest = s.Timestamp
		}
	}
	return earliest
}

func projectOnceTasks(job Job, wlJob WorklistJob, instanceID string) []StreamTimelineTask {
	inst, ok := worklistInstance(wlJob, instanceID)
	if !ok {
		return timelineTasksFromChrome(job, wlJob, nil, nil)
	}
	return timelineTasksFromChrome(job, wlJob, inst.Tasks, inst.BlockedReasons)
}

func projectEachRows(cfg OrgConfig, ev *exprDomain, job Job, step StreamStep, wlJob WorklistJob, op OperatorIdentity, members *streamMembers) []StreamTimelineRow {
	one := EntityNouns(cfg, step.Each.Kind).One
	slots := eachStepSlots(ev, job, step, wlJob, op, members)
	rows := make([]StreamTimelineRow, 0, len(slots))
	for _, slot := range slots {
		rows = append(rows, StreamTimelineRow{
			ID:       slot.ID,
			Label:    formatEntityInstanceLabel(one, slot.ID),
			Finished: slot.Finished,
			Tasks:    timelineTasksFromChrome(job, wlJob, slot.Tasks, slot.Blocked),
		})
	}
	return rows
}

// stepSlot is one member row of an each step: its Job instance's Worklist row, or the
// not-started statuses when its Job has not started on the member.
type stepSlot struct {
	ID       string
	Started  bool
	Finished bool
	Tasks    map[string]TaskStatus
	Blocked  map[string]string
}

// eachStepSlots lists the step's members in eachIDs order. A seed-bound Job reads its
// first Task's readyWhen with the member bound as $instance.id, so each not-started member
// gets its own statuses; otherwise they are computed once and shared read-only.
func eachStepSlots(ev *exprDomain, job Job, step StreamStep, wlJob WorklistJob, op OperatorIdentity, members *streamMembers) []stepSlot {
	ids := members.eachIDs(step)
	slots := make([]stepSlot, 0, len(ids))
	seedBound := orgJobSeedField(job) != ""
	var notStarted map[string]TaskStatus
	var notStartedBlocked map[string]string
	for _, id := range ids {
		if inst, ok := worklistInstance(wlJob, id); ok {
			slots = append(slots, stepSlot{ID: id, Started: true, Finished: inst.Finished, Tasks: inst.Tasks, Blocked: inst.BlockedReasons})
			continue
		}
		if seedBound {
			statuses, blocked := notStartedTaskStatuses(ev, job, wlJob, op, members.stream, strings.TrimSpace(id))
			slots = append(slots, stepSlot{ID: id, Tasks: statuses, Blocked: blocked})
			continue
		}
		if notStarted == nil {
			notStarted, notStartedBlocked = notStartedTaskStatuses(ev, job, wlJob, op, members.stream, "")
		}
		slots = append(slots, stepSlot{ID: id, Tasks: notStarted, Blocked: notStartedBlocked})
	}
	return slots
}

// notStartedTaskStatuses is what an each-step Job that has not started on a member shows
// the viewer: the first Task's readyWhen with projectionSeed bound as $instance.id when the Job is
// seed-bound (no instance otherwise), split by role; every
// later Task upcoming. Blocked carries the first Task's blockedReason when not ready.
func notStartedTaskStatuses(ev *exprDomain, job Job, wlJob WorklistJob, op OperatorIdentity, stream *streamBinding, projectionSeed string) (statuses map[string]TaskStatus, blocked map[string]string) {
	ordered := OrderedTaskIDs(job.Tasks)
	statuses = make(map[string]TaskStatus, len(ordered))
	for _, taskID := range ordered {
		statuses[taskID] = TaskStatusUpcoming
	}
	if len(ordered) == 0 {
		return statuses, nil
	}
	first := ordered[0]
	readiness := taskReady
	if tc, ok := TaskByID(job.Tasks, first); ok {
		readiness = foldReadyWhen(ev, taskReady, tc, projectionSeed, stream)
		if readiness == taskNotReady {
			if reason := evaluateBlockedReason(ev, taskPayload(tc), projectionSeed, stream); reason != "" {
				blocked = map[string]string{first: reason}
			}
		}
	}
	chrome, _ := worklistTaskByID(wlJob, first)
	statuses[first] = viewerScopedStatus(readiness, rolesIntersect(op.Roles, chrome.Roles), false)
	return statuses, blocked
}

func timelineTasksFromChrome(job Job, wlJob WorklistJob, statuses map[string]TaskStatus, blocked map[string]string) []StreamTimelineTask {
	ordered := OrderedTaskIDs(job.Tasks)
	out := make([]StreamTimelineTask, 0, len(ordered))
	for _, taskID := range ordered {
		chrome, _ := worklistTaskByID(wlJob, taskID)
		title := chrome.Title
		if title == "" {
			title = taskID
		}
		task := StreamTimelineTask{ID: taskID, Title: title, State: TaskStatusUpcoming}
		if statuses != nil {
			if st, ok := statuses[taskID]; ok {
				task.State = st
			}
			if task.State == TaskStatusUpcoming && blocked != nil {
				task.BlockedReason = blocked[taskID]
			}
		}
		out = append(out, task)
	}
	return out
}
