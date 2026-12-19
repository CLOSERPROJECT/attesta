package org

// instanceStanding is the Worklist standing of one open stream instance for one viewer:
// every stream step's slots, read once. Act now and the instance timeline both stand
// on it, so a chip cannot disagree with the row it summarizes. It never carries open
// state.
type instanceStanding struct {
	members *streamMembers
	wl      Worklist
	steps   []stepStanding
}

// stepStanding is one cfg.Stream.Steps entry whose Job exists, in stream order.
type stepStanding struct {
	step  StreamStep
	job   Job
	wlJob WorklistJob
	slots []stepSlot
	// virtual marks the one not-started slot of an each step with no members yet: Act now
	// counts the work before the first row exists, the timeline paints no row for it.
	virtual bool
	// repeat marks a Job that already stood at an earlier step: the timeline repeats it,
	// Act now counts its members once.
	repeat bool
}

// standInstance walks the stream's steps once over the instance board: a once step has
// a slot when its Job instance exists, an each step has one per member.
func standInstance(cfg OrgConfig, ev *exprDomain, op OperatorIdentity, instanceID string) instanceStanding {
	board := projectOpenInstanceBoard(cfg, ev, op, instanceID)
	st := instanceStanding{members: board.members, wl: board.wl}
	seen := map[string]bool{}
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
		s := stepStanding{step: step, job: job, wlJob: wlJob, repeat: seen[step.Job]}
		seen[step.Job] = true
		switch {
		case step.Each == nil:
			if inst, ok := worklistInstance(wlJob, instanceID); ok {
				s.slots = []stepSlot{{ID: instanceID, Started: true, Finished: inst.Finished, Tasks: inst.Tasks, Blocked: inst.BlockedReasons}}
			}
		default:
			s.slots = eachStepSlots(ev, job, step, wlJob, op, board.members)
			if len(s.slots) == 0 {
				statuses, blocked := notStartedTaskStatuses(ev, job, wlJob, op, board.members.stream, "")
				s.slots, s.virtual = []stepSlot{{Tasks: statuses, Blocked: blocked}}, true
			}
		}
		st.steps = append(st.steps, s)
	}
	return st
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
	binding := seedBindingOf(job)
	var notStarted map[string]TaskStatus
	var notStartedBlocked map[string]string
	for _, id := range ids {
		if inst, ok := worklistInstance(wlJob, id); ok {
			slots = append(slots, stepSlot{ID: id, Started: true, Finished: inst.Finished, Tasks: inst.Tasks, Blocked: inst.BlockedReasons})
			continue
		}
		if binding.bound() {
			statuses, blocked := notStartedTaskStatuses(ev, job, wlJob, op, members.stream, binding.rowSeed(id))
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
// seed-bound (no instance otherwise) and its start gate, split by role; every
// later Task upcoming. Blocked carries the first Task's blockedReason when readyWhen fails.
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
	readiness, reason := seedBindingOf(job).firstTaskOnRow(ev, projectionSeed, stream)
	if reason != "" {
		blocked = map[string]string{first: reason}
	}
	// Offers sit behind jobStartGate, so a todo without it is a start the Worklist refuses.
	if readiness == taskReady && !wlJob.startGate {
		readiness = taskNotReady
	}
	chrome, _ := worklistTaskByID(wlJob, first)
	statuses[first] = viewerScopedStatus(readiness, rolesIntersect(op.Roles, chrome.Roles), false)
	return statuses, blocked
}

// actNow is the group an instance belongs to for the viewer and the For you titles that
// put it there. An empty kind hides the instance: a role-less viewer who is not RoleBlind
// has nothing to do or wait for.
//
// Now pills are every todo substep. Later pills are, per slot, the first substep the
// viewer's roles can do that is not done, when it is upcoming or idle: what they will
// be asked to do next there.
func (st instanceStanding) actNow(op OperatorIdentity) (ActNowGroupKind, []ActNowTask) {
	if op.RoleBlind {
		return ActNowGroupOpen, nil
	}
	var now, later actNowTally
	for _, step := range st.steps {
		if step.repeat {
			continue
		}
		for _, slot := range step.slots {
			for _, taskID := range step.wlJob.TaskIDs {
				if slot.Tasks[taskID] == TaskStatusTodo {
					now.add(actNowTaskTitle(st.wl, step.step.Job, taskID))
				}
			}
			for _, taskID := range step.wlJob.TaskIDs {
				chrome, _ := worklistTaskByID(step.wlJob, taskID)
				status, ok := slot.Tasks[taskID]
				if !ok {
					status = TaskStatusUpcoming
				}
				if status == TaskStatusDone || !rolesIntersect(op.Roles, chrome.Roles) {
					continue
				}
				if status == TaskStatusUpcoming || status == TaskStatusIdle {
					later.add(actNowTaskTitle(st.wl, step.step.Job, taskID))
				}
				break
			}
		}
	}
	switch {
	case len(now.tasks) > 0:
		return ActNowGroupNow, now.tasks
	case len(later.tasks) > 0:
		return ActNowGroupLater, later.tasks
	}
	return "", nil
}

// memberChip is where one member stands for the viewer, read from its slot:
// done when its Job instance is finished, todo when the viewer has a todo Task on it,
// else upcoming while its Job has not started and active once it has. RoleBlind skips
// the viewer's own todo rollup (no personal work on the chip).
// This is not rollupStatus: a chip is the viewer's standing on a member, a rollup is the
// attention order over a nest's children.
func memberChip(slot stepSlot, roleBlind bool) TaskStatus {
	if slot.Finished {
		return TaskStatusDone
	}
	if !roleBlind {
		for _, status := range slot.Tasks {
			if status == TaskStatusTodo {
				return TaskStatusTodo
			}
		}
	}
	if !slot.Started {
		return TaskStatusUpcoming
	}
	return TaskStatusActive
}

// actNowHint is whether a nest rolled up to this status needs attention on board load.
func actNowHint(status TaskStatus) bool {
	switch status {
	case TaskStatusTodo, TaskStatusActive:
		return true
	default:
		return false
	}
}

// rollupStatus rolls up child statuses attention-first:
// todo → active → upcoming → idle → done.
// ok is false when statuses is empty (no status / omit chip).
func rollupStatus(statuses []TaskStatus) (TaskStatus, bool) {
	if len(statuses) == 0 {
		return "", false
	}
	hasActive := false
	hasUpcoming := false
	hasIdle := false
	allDone := true
	for _, s := range statuses {
		switch s {
		case TaskStatusTodo:
			return TaskStatusTodo, true
		case TaskStatusActive:
			hasActive = true
			allDone = false
		case TaskStatusUpcoming:
			hasUpcoming = true
			allDone = false
		case TaskStatusIdle:
			hasIdle = true
			allDone = false
		case TaskStatusDone:
		default:
			allDone = false
		}
	}
	switch {
	case hasActive:
		return TaskStatusActive, true
	case hasUpcoming:
		return TaskStatusUpcoming, true
	case hasIdle:
		return TaskStatusIdle, true
	case allDone:
		return TaskStatusDone, true
	default:
		return "", false
	}
}

// substepActionable is whether a substep is offered as work: only a todo one on a board
// that is not read-only.
func substepActionable(status TaskStatus, readOnly bool) bool {
	return !readOnly && status == TaskStatusTodo
}
