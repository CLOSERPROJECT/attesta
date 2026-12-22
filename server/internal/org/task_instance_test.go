package org

import (
	"context"
	"sync"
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

func (s changedBeforeUpdate) Update(ctx context.Context, scope Scope, fn func(context.Context, Domain) (Domain, error), alongside ...StoreAlongside) (Domain, int64, error) {
	return s.MemoryDomainStore.Update(ctx, scope, func(ctx context.Context, d Domain) (Domain, error) {
		s.change(&d)
		return fn(ctx, d)
	}, alongside...)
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
	wantCommitErr(t, err, CodeWrongInstance, "not a member")
}

func TestInstanceRulesHoldForAllowAllAuthorizer(t *testing.T) {
	op := OperatorIdentity{UserID: "seed", Org: "acme", Roles: operatorOnly}
	h := newRulesHarness(t, rulesConfig(t), AllowAllAuthorizer{}, op, rulesDomain())
	commit := func(req CommitRequest) error {
		_, err := h.api.TaskCommitter.Commit(t.Context(), rulesScope, op, req)
		return err
	}
	wantCommitErr(t, commit(CommitRequest{TaskPath: "visit/once", JobInstanceID: "V0", Value: map[string]any{}}),
		CodeClosed, "job instance is closed or not started")
	wantCommitErr(t, commit(CommitRequest{TaskPath: "visit/ready", JobInstanceID: "V0", StreamInstanceID: "V0", Value: map[string]any{}}),
		CodeClosed, "stream instance is closed or not started")
	wantCommitErr(t, commit(CommitRequest{TaskPath: "visit/once", JobInstanceID: "V2", StreamInstanceID: "V1", Value: map[string]any{}}),
		CodeWrongInstance, "not a member")
	wantCommitErr(t, commit(CommitRequest{TaskPath: "visit/once", Mint: startingNewMint(), StreamInstanceID: "V1", Value: map[string]any{}}),
		CodeBadRequest, "first Task")
}

// The row does not exist before the Commit, so only the Domain after the write says whose it is.
func TestStartStaysInTheInstanceItWasSentFrom(t *testing.T) {
	op := OperatorIdentity{UserID: "olga", Org: "acme", Roles: operatorOnly}
	for _, auth := range []Authorizer{roleAuthorizer{}, AllowAllAuthorizer{}} {
		h := newRulesHarness(t, rulesConfig(t), auth, op, rulesDomain())
		start := func(streamInstance, lot, visit string) error {
			_, err := h.api.TaskCommitter.Commit(t.Context(), rulesScope, op, CommitRequest{
				TaskPath: "deliver/start", Mint: startingNewMint(), StreamInstanceID: streamInstance,
				Value: map[string]any{"lotId": lot, "visitId": visit},
			})
			return err
		}
		before, err := h.domains.Revision(t.Context(), rulesScope)
		if err != nil {
			t.Fatal(err)
		}
		wantCommitErr(t, start("V1", "L8", "V2"), CodeWrongInstance, "not a member")
		wantCommitErr(t, start("V1", "L8", "nowhere"), CodeWrongInstance, "not a member")
		if after, err := h.domains.Revision(t.Context(), rulesScope); err != nil || after != before {
			t.Errorf("revision %d after the refused starts, want %d (%v)", after, before, err)
		}
		if err := start("V1", "L8", "V1"); err != nil {
			t.Errorf("start in its own visit: %v", err)
		}
		if err := start("", "L9", "V2"); err != nil {
			t.Errorf("start with no page: %v", err)
		}
	}
}

func TestJobThatIsNotRepeatableStartsOnce(t *testing.T) {
	testJobStartsOnceUnderConcurrentCommits(t, NewMemoryDomainStore())
}

// testJobStartsOnceUnderConcurrentCommits also covers seeds: AllowAllAuthorizer does not lift the
// rule.
func testJobStartsOnceUnderConcurrentCommits(t *testing.T, domains DomainStore) {
	op := OperatorIdentity{UserID: "seed", Org: "acme", Roles: operatorOnly}
	h := newRulesHarness(t, rulesConfig(t), AllowAllAuthorizer{}, op, rulesDomain())
	if err := domains.Put(t.Context(), rulesScope, rulesDomain()); err != nil {
		t.Fatal(err)
	}
	h.api.TaskCommitter.Domains = domains

	lots := []string{"L1", "L2"}
	errs := make([]error, len(lots))
	var wg sync.WaitGroup
	for i, lot := range lots {
		wg.Go(func() {
			_, errs[i] = h.api.TaskCommitter.Commit(context.Background(), rulesScope, op, CommitRequest{
				TaskPath: "single/start", Mint: startingNewMint(), StreamInstanceID: "V1", Value: map[string]any{"lotId": lot},
			})
		})
	}
	wg.Wait()
	refused := errs[0]
	if refused == nil {
		refused = errs[1]
	} else if errs[1] != nil {
		t.Fatalf("both starts refused: %v, %v", errs[0], errs[1])
	}
	wantCommitErr(t, refused, CodeJobStartsOnce, "starts only once")
	open, err := domains.GetOpen(t.Context(), rulesScope)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(newExprDomain(open, nil, "").jobInstancesFor("single")); n != 1 {
		t.Errorf("%d Job instances, want 1", n)
	}
}
