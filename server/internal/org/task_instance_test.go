package org

import (
	"context"
	"testing"
)

func TestCheckTaskInstance(t *testing.T) {
	cfg := rulesConfig(t)
	full := rulesDomain()
	started(&full, "lot", "take", "L1")
	started(&full, "lot", "take", "L3")
	started(&full, "loose", "start", "L1")

	act := func(path, instance, stream string) taskAct {
		ref, err := ParseTaskPath(path)
		if err != nil {
			t.Fatal(err)
		}
		return taskAct{Ref: ref, JobInstanceID: instance, StreamInstanceID: stream}
	}
	unscoped := func(path, instance string) taskAct {
		a := act(path, instance, "")
		a.Unscoped = true
		return a
	}
	for _, tc := range []struct {
		name string
		act  taskAct
		// open is the answer over the Open Domain, all over every record.
		open, all instanceAnswer
	}{
		{"the visit itself", act("visit/once", "V1", "V1"), instanceOK, instanceOK},
		{"a row of the visit", act("lot/finish", "L1", "V1"), instanceOK, instanceOK},
		{"a row of another visit", act("lot/finish", "L3", "V1"), instanceWrong, instanceWrong},
		{"another visit", act("visit/once", "V2", "V1"), instanceWrong, instanceWrong},
		{"a row that never started", act("lot/finish", "L2", "V1"), instanceClosed, instanceClosed},
		{"a closed visit", act("visit/once", "V0", "V0"), instanceUnknown, instanceClosed},
		{"an unknown visit", act("visit/once", "V7", "V7"), instanceUnknown, instanceUnknown},
		{"no stream instance", act("lot/finish", "L1", ""), instanceRequired, instanceRequired},
		{"a Job on no step", act("loose/finish", "L1", "V1"), instanceWrong, instanceWrong},

		{"start a visit", act("visit/open", "", ""), instanceOK, instanceOK},
		{"start a visit from a closed one", act("visit/open", "", "V0"), instanceOK, instanceOK},
		{"start a row", act("lot/take", "", "V1"), instanceOK, instanceOK},
		{"start a row, no stream instance", act("lot/take", "", ""), instanceRequired, instanceRequired},
		{"start a row of a closed visit", act("lot/take", "", "V0"), instanceUnknown, instanceClosed},
		{"start at a later Task", act("lot/finish", "", "V1"), instanceNotFirstTask, instanceNotFirstTask},

		{"unscoped, open", unscoped("lot/finish", "L1"), instanceOK, instanceOK},
		{"unscoped, closed", unscoped("visit/once", "V0"), instanceClosed, instanceClosed},
		{"unscoped start", unscoped("lot/take", ""), instanceOK, instanceOK},
		{"unscoped start at a later Task", unscoped("lot/finish", ""), instanceNotFirstTask, instanceNotFirstTask},
	} {
		t.Run(tc.name, func(t *testing.T) {
			job, _, err := lookupLeafTask(cfg, tc.act.Ref)
			if err != nil {
				t.Fatal(err)
			}
			if got := checkTaskInstance(cfg, newExprDomain(openDomain(full), nil, ""), job, tc.act); got != tc.open {
				t.Errorf("over the Open Domain = %q, want %q", got, tc.open)
			}
			if got := checkTaskInstance(cfg, newExprDomain(full, nil, ""), job, tc.act); got != tc.all {
				t.Errorf("over every record = %q, want %q", got, tc.all)
			}
		})
	}
}

// changedBeforeUpdate lets another write land between what a Commit reads first and its Update.
type changedBeforeUpdate struct {
	*MemoryDomainStore
	change func(*Domain)
}

func (s changedBeforeUpdate) Update(ctx context.Context, scope Scope, fn func(Domain) (Domain, error)) (Domain, int64, error) {
	return s.MemoryDomainStore.Update(ctx, scope, func(d Domain) (Domain, error) {
		s.change(&d)
		return fn(d)
	})
}

func TestCommitChecksTheInstanceOnTheDomainItWrites(t *testing.T) {
	op := OperatorIdentity{UserID: "olga", Org: "acme", Roles: operatorOnly}
	domain := rulesDomain()
	started(&domain, "lot", "take", "L1")
	h := newRulesHarness(t, rulesConfig(t), roleAuthorizer{}, op, domain)
	h.api.TaskCommitter.Domains = changedBeforeUpdate{h.domains, setFact("lot", "L1", "visitId", "V2")}
	_, err := h.api.TaskCommitter.Commit(t.Context(), rulesScope, op, CommitRequest{
		TaskPath: "lot/finish", JobInstanceID: "L1", StreamInstanceID: "V1", Value: map[string]any{"lotId": "L1"},
	})
	wantCommitErr(t, err, "conflict", "not a member")
}

func TestInstanceRulesHoldForAllowAllAuthorizer(t *testing.T) {
	op := OperatorIdentity{UserID: "seed", Org: "acme"}
	h := newRulesHarness(t, rulesConfig(t), AllowAllAuthorizer{}, op, rulesDomain())
	commit := func(req CommitRequest) error {
		_, err := h.api.TaskCommitter.Commit(t.Context(), rulesScope, op, req)
		return err
	}
	wantCommitErr(t, commit(CommitRequest{TaskPath: "visit/once", JobInstanceID: "V0", Value: map[string]any{}}),
		"conflict", "job instance is closed or not started")
	wantCommitErr(t, commit(CommitRequest{TaskPath: "visit/ready", JobInstanceID: "V0", StreamInstanceID: "V0", Value: map[string]any{}}),
		"conflict", "stream instance is closed or not started")
	wantCommitErr(t, commit(CommitRequest{TaskPath: "visit/once", JobInstanceID: "V2", StreamInstanceID: "V1", Value: map[string]any{}}),
		"conflict", "not a member")
	wantCommitErr(t, commit(CommitRequest{TaskPath: "visit/once", Mint: startingNewMint(), StreamInstanceID: "V1", Value: map[string]any{}}),
		"prep", "first Task")
}
