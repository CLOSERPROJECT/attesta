package org

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// appliedCommit is the Domain outcome of applying one Task Commit
// (prep → transform → mint → Mutate): new Domain, bindings, and Job instance id.
type appliedCommit struct {
	Domain        Domain
	JobInstanceID string
	JobID         string
	TaskID        string
	Facts         map[string]any
	Bindings      ExprBindings
	// PassportInputs are what the Passport this Task issues will name.
	PassportInputs []passportInputView
}

func (a appliedCommit) submissionAddress() SubmissionAddress {
	return SubmissionAddress{
		JobID:         a.JobID,
		JobInstanceID: a.JobInstanceID,
		TaskID:        a.TaskID,
	}
}

// applyConfigCommit is the apply-Task-Commit-to-Domain interface: sealed value +
// Config/Domain context in → Domain + bindings + Job instance id out. Prep,
// transform op parsing, mint.startingNew, and Mutate stay behind this seam;
// callers see Refusals, not TransformError / InstanceExprError / MutateError.
// The caller has asked checkTaskInstance first.
func applyConfigCommit(domain Domain, t taskCommit) (appliedCommit, error) {
	cfg, task := t.cfg, t.task
	jobID, taskID, jobInstanceID := t.act.Ref.JobID, t.act.Ref.TaskID, t.act.JobInstanceID

	stream := streamBindingFrom(cfg, ResolveStreamInstanceID(cfg, domain, jobID, jobInstanceID))
	var rowIDs []string
	if needsRowProjection(task) {
		ids, err := rowIDsForTask(t.on(domain), jobID, task, jobInstanceID, stream)
		if err != nil {
			return appliedCommit{}, refuseExpr(err)
		}
		rowIDs = ids
	}

	prep, err := prepTaskSubmission(task, t.value, rowIDs, cfg.Catalogs)
	if err != nil {
		var refusal *Refusal
		if errors.As(err, &refusal) {
			return appliedCommit{}, refusal
		}
		return appliedCommit{}, refuseExpr(err)
	}

	run, err := RunTransform(domain, RunTransformInput{
		JobID:         jobID,
		TaskID:        taskID,
		JobInstanceID: jobInstanceID,
		UserID:        t.op.UserID,
		Facts:         prep.Facts,
		Transform:     t.transform,
		Entities:      cfg.Domain.Entities,
		Catalogs:      cfg.Catalogs,
		Today:         t.today(),
		Stream:        stream,
	})
	if err != nil {
		return appliedCommit{}, mapApplyCommitError(err)
	}

	req := run.Request
	req.Timestamp = t.submissionID()
	req.CreatedAt = t.at
	req.UserID = t.op.UserID
	req.UserName = cmp.Or(strings.TrimSpace(t.op.DisplayName), strings.TrimSpace(t.op.UserID))
	req.Files = t.files

	resultInstanceID := jobInstanceID
	if t.mint == MintKindStartingNew {
		id, label, err := EvaluateJobInstanceExprs(t.job, prep.Facts, run.Bindings)
		if err != nil {
			return appliedCommit{}, mapApplyCommitError(err)
		}
		if hasJobInstance(domain, jobID, id) {
			refusal := refuse(http.StatusBadRequest, CodeAlreadyExists, fmt.Sprintf("job instance %s/%s already exists", jobID, id))
			refusal.ID = id
			return appliedCommit{}, refusal
		}
		req.NewJobInstance = &JobInstance{JobID: jobID, ID: id, Label: label}
		req.JobInstanceID = id
		resultInstanceID = id
	}

	next, err := Mutate(domain, req)
	if err != nil {
		return appliedCommit{}, mapApplyCommitError(err)
	}
	next, err = closeAfterCommit(cfg, next, domain, jobID, resultInstanceID, t.at)
	if err != nil {
		return appliedCommit{}, mapApplyCommitError(err)
	}
	return appliedCommit{
		Domain:        next,
		JobInstanceID: resultInstanceID,
		JobID:         jobID,
		TaskID:        taskID,
		Facts:         prep.Facts,
		Bindings:      run.Bindings,
	}, nil
}

func mapApplyCommitError(err error) error {
	var refusal *Refusal
	if errors.As(err, &refusal) {
		return refusal
	}
	var te TransformError
	var ie InstanceExprError
	var rule configRuleError
	if errors.As(err, &te) || errors.As(err, &ie) || errors.As(err, &rule) {
		return refuseExpr(err)
	}
	var me MutateError
	if errors.As(err, &me) {
		code := CodeAlreadyExists
		if me.Kind == "missing-id" {
			code = CodeRecordMissing
		}
		r := refuse(http.StatusConflict, code, me.Error())
		r.ID = me.ID
		return r
	}
	return err
}
