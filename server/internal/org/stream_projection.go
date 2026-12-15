package org

import (
	"strings"
	"time"
)

const (
	StreamInstanceActive = "active"
	StreamInstanceDone   = "done"
)

// StreamInstanceSummary is one Org stream instance for the /my dashboard.
type StreamInstanceSummary struct {
	ID        string
	Label     string
	CreatedAt string
	Status    string // active | done
	Steps     []StreamStepProgress
}

// StreamStepProgress is per-step done/total counts for a dashboard row.
type StreamStepProgress struct {
	JobID string
	Done  int
	Total int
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

// ListStreamInstances returns one summary per anchor Job instance.
// From PR 4.1, ProjectActNow is the Org home page source; this list remains for
// catalog counts, timeline label/status lookup, and pins until PR 4.3.
func ListStreamInstances(cfg OrgConfig, domain Domain, op OperatorIdentity) []StreamInstanceSummary {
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
		members := resolveStreamMembers(cfg, ev, inst.ID)
		wl := projectWorklist(cfg, ev, op, members.stream, members)
		steps := projectStepProgress(wl, members)
		status := StreamInstanceActive
		if streamInstanceFinished(members, worklistFinished(wl)) {
			status = StreamInstanceDone
		}
		out = append(out, StreamInstanceSummary{
			ID:        inst.ID,
			Label:     inst.Label,
			CreatedAt: firstAnchorSubmissionTime(domain, anchorJob, inst.ID),
			Status:    status,
			Steps:     steps,
		})
	}
	return out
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
	members := resolveStreamMembers(cfg, ev, instanceID)
	wl := projectWorklist(cfg, ev, op, members.stream, members)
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
			tlStep.Rows = projectEachRows(ev, job, step, wlJob, op, members)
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

func projectStepProgress(wl Worklist, members *streamMembers) []StreamStepProgress {
	out := make([]StreamStepProgress, 0, len(members.steps))
	for _, step := range members.steps {
		prog := StreamStepProgress{JobID: step.Job}
		if step.Each != nil {
			ids, err := members.eachIDs(step.Each)
			if err != nil {
				out = append(out, prog)
				continue
			}
			prog.Total = len(ids)
			wlJob, _ := worklistJobByID(wl, step.Job)
			for _, id := range ids {
				if inst, ok := worklistInstance(wlJob, id); ok && inst.Finished {
					prog.Done++
				}
			}
		} else {
			prog.Total = 1
			wlJob, ok := worklistJobByID(wl, step.Job)
			if ok {
				if inst, ok := worklistInstance(wlJob, members.id); ok && inst.Finished {
					prog.Done = 1
				}
			}
		}
		out = append(out, prog)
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
		ids, err := m.eachIDs(step.Each)
		if err != nil {
			return false
		}
		for _, id := range ids {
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

// jobInstanceFinished is worklistFinished for one Job instance without projecting
// a Worklist. Finished means every Task is done, and path readiness alone decides
// that (viewerScopedStatus maps taskFinished to done for every viewer).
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

func projectEachRows(ev *exprDomain, job Job, step StreamStep, wlJob WorklistJob, op OperatorIdentity, members *streamMembers) []StreamTimelineRow {
	ids, err := members.eachIDs(step.Each)
	if err != nil {
		return nil
	}
	ordered := OrderedTaskIDs(job.Tasks)
	rows := make([]StreamTimelineRow, 0, len(ids))
	for _, id := range ids {
		if inst, ok := worklistInstance(wlJob, id); ok {
			rows = append(rows, StreamTimelineRow{
				ID:       id,
				Label:    inst.Label,
				Finished: inst.Finished,
				Tasks:    timelineTasksFromChrome(job, wlJob, inst.Tasks, inst.BlockedReasons),
			})
			continue
		}
		rows = append(rows, StreamTimelineRow{
			ID:       id,
			Label:    labelForPendingEachRow(ev, job, step.Each.Entity, id, members.stream),
			Finished: false,
			Tasks:    provisionalStartTasks(ev, job, ordered, wlJob, op, members.stream),
		})
	}
	return rows
}

func labelForPendingEachRow(ev *exprDomain, job Job, entity, rowID string, stream *streamBinding) string {
	facts := map[string]any{"id": rowID, "lotId": rowID}
	if m := ev.Kind(entity); m != nil {
		if entityFacts, ok := m[rowID]; ok {
			for k, v := range entityFacts {
				facts[k] = v
			}
		}
	}
	facts["id"] = rowID
	facts["lotId"] = rowID
	labelRaw, err := evaluateExpr(job.Label, facts, ev.bindings("", stream))
	if err != nil || labelRaw == nil {
		return rowID
	}
	s, ok := labelRaw.(string)
	if !ok || strings.TrimSpace(s) == "" {
		return rowID
	}
	return s
}

func provisionalStartTasks(ev *exprDomain, job Job, ordered []string, wlJob WorklistJob, op OperatorIdentity, stream *streamBinding) []StreamTimelineTask {
	out := make([]StreamTimelineTask, 0, len(ordered))
	for i, taskID := range ordered {
		chrome, _ := worklistTaskByID(wlJob, taskID)
		title := chrome.Title
		if title == "" {
			title = taskID
		}
		task := StreamTimelineTask{ID: taskID, Title: title, State: TaskStatusUpcoming}
		if i == 0 {
			tc, ok := TaskByID(job.Tasks, taskID)
			readiness := taskReady
			if ok {
				readiness = foldReadyWhen(ev, taskReady, tc, "", stream)
				if readiness == taskNotReady {
					if reason := evaluateBlockedReason(ev, taskPayload(tc), "", stream); reason != "" {
						task.BlockedReason = reason
					}
				}
			}
			eligible := rolesIntersect(op.Roles, chrome.Roles)
			task.State = viewerScopedStatus(readiness, eligible, false)
		}
		out = append(out, task)
	}
	return out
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
