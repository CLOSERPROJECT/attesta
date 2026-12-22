package org

// instanceAnswer says whether a Task may be done on the instance an act names. The zero value
// is yes.
type instanceAnswer string

const (
	instanceOK           instanceAnswer = ""
	instanceNotFirstTask instanceAnswer = "not-first-task"
	instanceRequired     instanceAnswer = "instance-required"
	// instanceUnknown: over the Open Domain this is also a stream instance that has closed.
	instanceUnknown instanceAnswer = "unknown-instance"
	instanceWrong   instanceAnswer = "wrong-instance"
	// instanceClosed is also a Job instance that never started: over the Open Domain the two
	// look the same.
	instanceClosed instanceAnswer = "closed"
)

// taskAct is one attempt to do a Task, or to upload a file for it.
type taskAct struct {
	Ref TaskPathRef
	// JobInstanceID is "" for a start.
	JobInstanceID    string
	StreamInstanceID string
	// Unscoped is for callers with no page, such as seeds: no stream instance is asked for, and
	// none is compared.
	Unscoped bool
}

// checkTaskInstance holds an act to the rules on instances. They are no gate: no role and no
// Authorizer lets an act past them. An anchor start creates its own stream instance, so it
// answers to none, even when it is sent from the page of one.
func checkTaskInstance(cfg OrgConfig, ev *exprDomain, job Job, act taskAct) instanceAnswer {
	start := act.JobInstanceID == ""
	if start {
		if id, _, ok := firstTask(job); !ok || id != act.Ref.TaskID {
			return instanceNotFirstTask
		}
		if act.Unscoped || isAnchorJob(cfg, act.Ref.JobID) {
			return instanceOK
		}
	}
	if !act.Unscoped {
		if answer := checkStreamInstance(cfg, ev, act); answer != instanceOK {
			return answer
		}
	}
	if !start && !jobInstanceOpen(ev, act.Ref.JobID, act.JobInstanceID) {
		return instanceClosed
	}
	return instanceOK
}

func checkStreamInstance(cfg OrgConfig, ev *exprDomain, act taskAct) instanceAnswer {
	if act.StreamInstanceID == "" {
		return instanceRequired
	}
	if !StreamInstanceExists(cfg, ev.Domain, act.StreamInstanceID) {
		return instanceUnknown
	}
	if act.JobInstanceID != "" && !resolveStreamMembers(cfg, ev, act.StreamInstanceID).has(act.Ref.JobID, act.JobInstanceID) {
		return instanceWrong
	}
	if !jobInstanceOpen(ev, cfg.Stream.Instance.Job, act.StreamInstanceID) {
		return instanceClosed
	}
	return instanceOK
}

// checkStartedInstance holds a start to the stream instance it was sent from. It reads the Domain
// after the write: the id of the new Job instance, and at times its row, exist only then. A Job
// on no each step belongs to no stream instance, so it has nothing to compare.
func checkStartedInstance(cfg OrgConfig, after *exprDomain, act taskAct, startedID string) instanceAnswer {
	if act.JobInstanceID != "" || act.Unscoped || isAnchorJob(cfg, act.Ref.JobID) {
		return instanceOK
	}
	members := resolveStreamMembers(cfg, after, act.StreamInstanceID)
	if _, onEach := members.each[act.Ref.JobID]; onEach && !members.has(act.Ref.JobID, startedID) {
		return instanceWrong
	}
	return instanceOK
}

func isAnchorJob(cfg OrgConfig, jobID string) bool {
	return cfg.Stream != nil && jobID == cfg.Stream.Instance.Job
}

func jobInstanceOpen(ev *exprDomain, jobID, id string) bool {
	for _, inst := range ev.jobInstancesFor(jobID) {
		if inst.ID == id {
			return !inst.Closing.Closed()
		}
	}
	return false
}
