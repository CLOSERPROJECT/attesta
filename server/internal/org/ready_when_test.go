package org

import (
	"testing"
	"time"
)

func TestEvaluateReadyWhenOmitIsTrue(t *testing.T) {
	ok, err := evaluateReadyWhen(newExprDomain(EmptyDomain(), nil, ""), nil, "")
	if err != nil || !ok {
		t.Fatalf("omit → true, got ok=%v err=%v", ok, err)
	}
	ok, err = evaluateReadyWhen(newExprDomain(EmptyDomain(), nil, ""), "", "")
	if err != nil || !ok {
		t.Fatalf("blank → true, got ok=%v err=%v", ok, err)
	}
}

func TestEvaluateReadyWhenLiteralAndDomainExpr(t *testing.T) {
	ok, err := evaluateReadyWhen(newExprDomain(EmptyDomain(), nil, ""), "false", "")
	if err != nil || ok {
		t.Fatalf("false → not ready, got ok=%v err=%v", ok, err)
	}
	ok, err = evaluateReadyWhen(newExprDomain(EmptyDomain(), nil, ""), "true", "")
	if err != nil || !ok {
		t.Fatalf("true → ready, got ok=%v err=%v", ok, err)
	}

	empty := EmptyDomain()
	ok, err = evaluateReadyWhen(newExprDomain(empty, nil, ""), "$count($domain.lot.*) >= 1", "")
	if err != nil || ok {
		t.Fatalf("no loads → false, got ok=%v err=%v", ok, err)
	}
	withLoad := empty
	putKind(&withLoad, "lot", EntityMap{"L1": {"client": "NO"}})
	ok, err = evaluateReadyWhen(newExprDomain(withLoad, nil, ""), "$count($domain.lot.*) >= 1", "")
	if err != nil || !ok {
		t.Fatalf("one load → true, got ok=%v err=%v", ok, err)
	}
}

func TestEvaluateReadyWhenRejectsNonString(t *testing.T) {
	_, err := evaluateReadyWhen(newExprDomain(EmptyDomain(), nil, ""), 1, "")
	if err == nil {
		t.Fatal("expected invalid-readyWhen")
	}
}

func committerWithReadyWhen(t *testing.T, taskID, readyWhen string, auth Authorizer) (*TaskCommitter, *MemoryDomainStore) {
	t.Helper()
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	intake := cfg.Jobs.Values["intake"].(Job)
	task, ok := TaskByID(intake.Tasks, taskID)
	if !ok {
		t.Fatalf("missing task %q", taskID)
	}
	task["readyWhen"] = readyWhen

	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	cfg.Version = DefaultFixtureVersion
	if err := configs.Put(t.Context(), FeragameScope(), cfg.Version, cfg); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(t.Context(), FeragameScope(), cfg.Version); err != nil {
		t.Fatal(err)
	}
	if auth == nil {
		auth = AllowAllAuthorizer{}
	}
	return &TaskCommitter{
		Domains:    domains,
		Configs:    configs,
		Authorizer: auth,
		Now:        func() time.Time { return time.Date(2026, 10, 29, 15, 0, 0, 0, time.UTC) },
	}, domains
}

func TestCommitWeightCheckDeniedViaCerbosWhenReadyWhenFalse(t *testing.T) {
	pdp := policySimulatingPDP(t)
	defer pdp.Close()

	c, domains := committerWithReadyWhen(t, "weightCheck", "false", NewCerbosAuthorizer(pdp.URL, pdp.Client(), time.Now))
	op := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"administration"}}
	truckID, _, _ := commitIntakeThroughLotsClosed(t, c)
	before, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}

	_, err = c.Commit(t.Context(), FeragameScope(), op, CommitRequest{
		TaskPath: "intake/weightCheck", JobInstanceID: truckID,
		Value: map[string]any{},
	})
	var ce *CommitError
	if err == nil || !asCommitError(err, &ce) || ce.Kind != "unauthorized" {
		t.Fatalf("readyWhen false should deny via Cerbos: %v", err)
	}
	after, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Submissions) != len(before.Submissions) {
		t.Fatalf("domain mutated on readyWhen deny: before=%d after=%d", len(before.Submissions), len(after.Submissions))
	}
}

func TestCommitWeightCheckAllowedViaCerbosWhenReadyWhenTrue(t *testing.T) {
	pdp := policySimulatingPDP(t)
	defer pdp.Close()

	c, _ := committerWithReadyWhen(t, "weightCheck", "$count($domain.lot.*) >= 1", NewCerbosAuthorizer(pdp.URL, pdp.Client(), time.Now))
	truckID, _, _ := commitIntakeThroughLotsClosed(t, c)

	result := plantCommitWeightCheck(t, c, truckID)
	last := result.Domain.Submissions[len(result.Domain.Submissions)-1]
	if last.TaskID != "weightCheck" {
		t.Fatalf("submissions = %#v", result.Domain.Submissions)
	}
}

func memoLen(ev *exprDomain) int {
	n := 0
	ev.memo.Range(func(_, _ any) bool { n++; return true })
	return n
}

func TestEvaluateReadyWhenMemoEvaluatesOncePerInstanceAndStream(t *testing.T) {
	const expr = `$count($domain.lot.*) >= 1 and $instance.id = "A" and $stream.id = "S1"`
	ev := newExprDomain(EmptyDomain(), nil, "")
	ev.memoize()
	s1, s2 := &streamBinding{Key: "truck", ID: "S1"}, &streamBinding{Key: "truck", ID: "S2"}

	ok, err := evaluateReadyWhen(ev, expr, "A", s1)
	if err != nil || ok {
		t.Fatalf("empty domain: want not ready, got ok=%v err=%v", ok, err)
	}
	// A changed Domain stays invisible to a memoized ev: the second call must hit the cache.
	putKind(&ev.Domain, "lot", EntityMap{"L1": {"x": 1}})
	ok, _ = evaluateReadyWhen(ev, expr, "A", s1)
	if ok || memoLen(ev) != 1 {
		t.Fatalf("same instance and stream must reuse the result, ok=%v entries=%d", ok, memoLen(ev))
	}

	if ok, _ = evaluateReadyWhen(ev, expr, "A", s1); ok {
		t.Fatal("cached result must not change")
	}
	if ok, _ = evaluateReadyWhen(ev, expr, "A", s2); ok || memoLen(ev) != 2 {
		t.Fatalf("a different stream must evaluate on its own, ok=%v entries=%d", ok, memoLen(ev))
	}
	if ok, _ = evaluateReadyWhen(ev, expr, "B", s1); ok || memoLen(ev) != 3 {
		t.Fatalf("a different instance must evaluate on its own, ok=%v entries=%d", ok, memoLen(ev))
	}
}

func TestEvaluateReadyWhenMemoKeepsDistinctResultsPerInstance(t *testing.T) {
	ev := newExprDomain(EmptyDomain(), nil, "")
	ev.memoize()
	for i := 0; i < 2; i++ {
		if ok, _ := evaluateReadyWhen(ev, `$instance.id = "A"`, "A"); !ok {
			t.Fatal("A must be ready")
		}
		if ok, _ := evaluateReadyWhen(ev, `$instance.id = "A"`, "B"); ok {
			t.Fatal("B must not inherit A's result")
		}
	}
}

func TestEvaluateReadyWhenWithoutMemoSeesDomainChanges(t *testing.T) {
	ev := newExprDomain(EmptyDomain(), nil, "")
	const expr = `$count($domain.lot.*) >= 1`
	if ok, _ := evaluateReadyWhen(ev, expr, ""); ok {
		t.Fatal("empty domain: want not ready")
	}
	putKind(&ev.Domain, "lot", EntityMap{"L1": {"x": 1}})
	// bag is a snapshot, so rebuild it the way a fresh projection would.
	fresh := newExprDomain(ev.Domain, nil, "")
	if ok, _ := evaluateReadyWhen(fresh, expr, ""); !ok {
		t.Fatal("unmemoized ev must evaluate against the current Domain")
	}
	if fresh.memo != nil {
		t.Fatal("memo must be opt-in")
	}
}
