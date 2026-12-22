package org

import (
	"cmp"
	"strings"
)

// TaskEligibility is what Config and Domain say about completing one Task on one Job
// instance. The role is not part of it: the Worklist splits a ready Task by role, and
// Cerbos enforces the role at Commit.
type TaskEligibility struct {
	Done         bool
	StartsWhenOk bool
	// ReadyWhenOk is false, without evaluating readyWhen, once the Task is Done.
	ReadyWhenOk bool
}

// TaskInstance is where a Task's gates are read.
type TaskInstance struct {
	Ref TaskPathRef
	// JobInstanceID is "" for a start: the Job instance does not exist yet.
	JobInstanceID string
	// StartID is the id a start is about to create. Only readyWhen reads it, as
	// $instance.id; nothing can be done yet on an instance that does not exist.
	StartID string
	Stream  *streamBinding
}

// EvaluateTaskEligibility fails closed: a Task that Config does not have, or an expression
// that fails, opens no gate.
func EvaluateTaskEligibility(cfg OrgConfig, ev *exprDomain, at TaskInstance) TaskEligibility {
	job, task, err := lookupLeafTask(cfg, at.Ref)
	if err != nil {
		return TaskEligibility{}
	}
	out := TaskEligibility{
		Done:         taskDone(ev, at.Ref.JobID, task, at.JobInstanceID),
		StartsWhenOk: startsWhenOk(cfg, ev, job),
	}
	if !out.Done {
		out.ReadyWhenOk = readyWhenOk(ev, task, cmp.Or(at.JobInstanceID, at.StartID), at.Stream)
	}
	return out
}

// EvaluateJobStart reports whether the page of one stream instance may start the Job, before
// its first Task's readyWhen and the role. An anchor start there would open a sibling
// stream, and Play owns that affordance (ADR-0014 / #361).
func EvaluateJobStart(cfg OrgConfig, ev *exprDomain, jobID string, job Job, members *streamMembers) bool {
	if jobStartSpent(ev, jobID, job) || members != nil && members.closed() {
		return false
	}
	if members != nil && members.id != "" && cfg.Stream != nil && jobID == members.anchorJob {
		return false
	}
	return startsWhenOk(cfg, ev, job)
}

// jobStartSpent: a Job that is not repeatable starts once among the open instances of the whole
// stream, not once per stream instance. A Commit asks it beside the gates, because no Authorizer
// may lift it.
func jobStartSpent(ev *exprDomain, jobID string, job Job) bool {
	return !job.Repeatable && len(ev.jobInstancesFor(jobID)) > 0
}

// taskDone: a once Task is done by its Submission, a many Task by its doneWhen.
func taskDone(ev *exprDomain, jobID string, task TaskConfig, jobInstanceID string) bool {
	if !taskSubmitMany(task) {
		return ev.hasSubmission(jobID, task.ID(), jobInstanceID)
	}
	done, err := evaluateDoneWhen(ev, doneWhenFromTask(task), jobInstanceID)
	return err == nil && done
}

func readyWhenFromTask(task map[string]any) any {
	if task == nil {
		return nil
	}
	return task["readyWhen"]
}

func readyWhenOk(ev *exprDomain, task map[string]any, instanceID string, stream *streamBinding) bool {
	ok, err := evaluateReadyWhen(ev, readyWhenFromTask(task), instanceID, stream)
	return err == nil && ok
}

// evaluateReadyWhen is true for an absent or blank expression.
func evaluateReadyWhen(ev *exprDomain, expression any, jobInstanceID string, stream ...*streamBinding) (bool, error) {
	if expression == nil {
		return true, nil
	}
	s, ok := expression.(string)
	if !ok {
		return false, exprError{Kind: "invalid-readyWhen", Message: "readyWhen must be a non-empty JSONata string when present"}
	}
	if strings.TrimSpace(s) == "" {
		return true, nil
	}
	var streamRef *streamBinding
	if len(stream) > 0 {
		streamRef = stream[0]
	}
	value, err := ev.memoized("readyWhen", s, jobInstanceID, streamRef, func() (any, error) {
		return evaluateExpr(s, nil, ev.gateBindings(jobInstanceID, streamRef))
	})
	if err != nil {
		return false, err
	}
	return truthy(value), nil
}

// startsWhenOk reads all Submissions, and a page asks it once per Task and instance, so
// the answer is kept on ev.
func startsWhenOk(cfg OrgConfig, ev *exprDomain, job Job) bool {
	if job.StartsWhen == nil {
		return true
	}
	key := *job.StartsWhen
	if met, ok := ev.startsWhen.Load(key); ok {
		return met.(bool)
	}
	met := IsStartsWhenSatisfied(job.StartsWhen, ev.Submissions, ev.JobInstances, referencedStartsWhenTask(cfg, job.StartsWhen))
	ev.startsWhen.Store(key, met)
	return met
}

// IsStartsWhenSatisfied: absent gate always allows. `some` = ≥1 matching Submission;
// `all` = every Job instance of the referenced Job has that Task Submission
// (and at least one instance exists). Eligibility is Submission relations only.
func IsStartsWhenSatisfied(startsWhen *StartsWhen, submissions []Submission, jobInstances []JobInstance, referencedTask any) bool {
	if startsWhen == nil {
		return true
	}
	if referencedTask == nil {
		return false
	}

	jobID := startsWhen.Task.JobID
	taskID := startsWhen.Task.TaskID
	matching := make([]Submission, 0)
	for _, s := range submissions {
		if s.JobID == jobID && s.TaskID == taskID {
			matching = append(matching, s)
		}
	}

	if startsWhen.Quantifier == "all" {
		instances := make([]JobInstance, 0)
		for _, inst := range jobInstances {
			if inst.JobID == jobID {
				instances = append(instances, inst)
			}
		}
		if len(instances) == 0 {
			return false
		}
		for _, inst := range instances {
			found := false
			for _, s := range matching {
				if s.JobInstanceID == inst.ID {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
		return true
	}

	// default / "some"
	return len(matching) > 0
}

func referencedStartsWhenTask(cfg OrgConfig, sw *StartsWhen) any {
	if sw == nil {
		return nil
	}
	jobVal, ok := cfg.Jobs.Get(sw.Task.JobID)
	if !ok {
		return nil
	}
	job, ok := AsJob(jobVal)
	if !ok {
		return nil
	}
	task, ok := TaskByID(job.Tasks, sw.Task.TaskID)
	if !ok {
		return nil
	}
	return task
}
