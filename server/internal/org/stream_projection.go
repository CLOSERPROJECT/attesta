package org

import (
	"time"
)

const (
	StreamInstanceActive = "active"
	StreamInstanceDone   = "done"
	// StreamInstanceEnded is an instance closed with an Outcome before its work was finished.
	StreamInstanceEnded = "ended"
)

// StreamInstanceSummary is one Org stream instance for catalog counts and
// timeline label/status chrome (ID / Label / CreatedAt / Status). Full Worklist
// stays on Act now and ProjectStreamTimeline.
type StreamInstanceSummary struct {
	ID        string
	Label     string
	CreatedAt string
	Status    string // active | done | ended
}

type StreamTimeline struct {
	Steps []StreamTimelineStep
	// board is the Worklist the steps were read from.
	board Worklist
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
	anchor, ok := jobInstanceByID(ev.jobInstancesFor(anchorJob), id)
	if !ok {
		return StreamInstanceSummary{}, false
	}
	members := resolveStreamMembers(cfg, ev, id)
	status := StreamInstanceActive
	finished := func(jobID, jobInstanceID string) bool {
		return jobInstanceFinished(cfg, ev, jobID, jobInstanceID)
	}
	switch {
	case !anchor.Outcome.isZero():
		status = StreamInstanceEnded
	case streamInstanceFinished(members, finished):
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
	standing := standInstance(cfg, ev, op, instanceID)
	out := StreamTimeline{Steps: make([]StreamTimelineStep, 0, len(standing.steps)), board: standing.wl}
	for _, st := range standing.steps {
		tlStep := StreamTimelineStep{JobID: st.step.Job, Title: st.job.Title}
		switch {
		case st.step.Each != nil:
			one := EntityNouns(cfg, st.step.Each.Kind).One
			tlStep.Rows = make([]StreamTimelineRow, 0, len(st.slots))
			for _, slot := range st.slots {
				if st.virtual {
					continue
				}
				tlStep.Rows = append(tlStep.Rows, StreamTimelineRow{
					ID:       slot.ID,
					Label:    formatEntityInstanceLabel(one, slot.ID),
					Finished: slot.Finished,
					Tasks:    timelineTasksFromChrome(st.job, st.wlJob, slot.Tasks, slot.Blocked),
				})
			}
		case len(st.slots) > 0:
			tlStep.Tasks = timelineTasksFromChrome(st.job, st.wlJob, st.slots[0].Tasks, st.slots[0].Blocked)
		default:
			tlStep.Tasks = timelineTasksFromChrome(st.job, st.wlJob, nil, nil)
		}
		out.Steps = append(out.Steps, tlStep)
	}
	return out
}

func projectStreamTimelineBoot(cfg OrgConfig, domain Domain, op OperatorIdentity, preview bool) StreamTimeline {
	wl := ProjectWorklistAll(cfg, domain, op)
	anchorJob := cfg.Stream.Instance.Job
	out := StreamTimeline{Steps: make([]StreamTimelineStep, 0, len(cfg.Stream.Steps)), board: wl}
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

// jobInstanceFinished is the one Job-instance finished leaf: every Task is
// done (once Submission / many doneWhen). Worklist Finished stamps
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
	for _, task := range job.Tasks {
		if !taskDone(ev, jobID, task, jobInstanceID) {
			return false
		}
	}
	return len(job.Tasks) > 0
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
