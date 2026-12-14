package org

import "time"

// PathAvailability is path Done law for one TaskPathRef on a Job instance:
// once → Submission; many → doneWhen true. startsWhen / readyWhen stay outside.
type PathAvailability struct {
	Done bool
}

// EvaluatePathAvailability is path Done law (Org Config + Domain Submissions / doneWhen).
// Sibling Unlock / unlockFrom are not platform gates — plants use readyWhen.
func EvaluatePathAvailability(cfg OrgConfig, domain Domain, ref TaskPathRef, jobInstanceID string) PathAvailability {
	return evaluatePathAvailability(cfg, configExprDomain(cfg, domain, time.Now()), ref, jobInstanceID)
}

func evaluatePathAvailability(cfg OrgConfig, ev *exprDomain, ref TaskPathRef, jobInstanceID string) PathAvailability {
	jobVal, ok := cfg.Jobs.Get(ref.JobID)
	if !ok {
		return PathAvailability{}
	}
	job, ok := AsJob(jobVal)
	if !ok {
		return PathAvailability{}
	}
	return evaluateFlatPathAvailability(job, ev, ref, jobInstanceID)
}

func evaluateFlatPathAvailability(job Job, ev *exprDomain, ref TaskPathRef, jobInstanceID string) PathAvailability {
	tc, ok := TaskByID(job.Tasks, ref.TaskID)
	if !ok {
		return PathAvailability{}
	}
	many := taskSubmitMany(tc)
	hasSubmission := hasFlatSubmissionOnInstance(ev.Submissions, ref.JobID, ref.TaskID, jobInstanceID)
	doneWhenOk := false
	if many {
		ok, err := evaluateDoneWhen(ev, doneWhenFromTask(taskPayload(tc)), jobInstanceID)
		doneWhenOk = err == nil && ok
	}
	done := (!many && hasSubmission) || (many && doneWhenOk)
	return PathAvailability{Done: done}
}

func hasFlatSubmissionOnInstance(subs []Submission, jobID, taskID, jobInstanceID string) bool {
	for _, s := range subs {
		if s.JobID == jobID && s.TaskID == taskID && s.JobInstanceID == jobInstanceID {
			return true
		}
	}
	return false
}

func sequenceOkForCommit(cfg OrgConfig, domain Domain, jobID, taskID, jobInstanceID string) bool {
	return sequenceOkForPath(cfg, domain, TaskPathRef{JobID: jobID, TaskID: taskID}, jobInstanceID)
}

func sequenceOkForPath(cfg OrgConfig, domain Domain, ref TaskPathRef, jobInstanceID string) bool {
	jobVal, ok := cfg.Jobs.Get(ref.JobID)
	if !ok {
		return false
	}
	job, ok := AsJob(jobVal)
	if !ok {
		return false
	}
	if _, ok := TaskByID(job.Tasks, ref.TaskID); !ok {
		return false
	}
	return !EvaluatePathAvailability(cfg, domain, ref, jobInstanceID).Done && startsWhenOk(cfg, job, domain)
}

func startsWhenOk(cfg OrgConfig, job Job, domain Domain) bool {
	if job.StartsWhen == nil {
		return true
	}
	return IsStartsWhenSatisfied(job.StartsWhen, domain.Submissions, domain.JobInstances, referencedStartsWhenTask(cfg, job.StartsWhen))
}
