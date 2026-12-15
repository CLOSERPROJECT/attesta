package org

import (
	"testing"
	"time"
)

var lateRomeEvening = time.Date(2026, 11, 2, 23, 30, 0, 0, time.UTC)

func TestExprDomainBindsTodayOnlyWhenGiven(t *testing.T) {
	t.Parallel()
	if got := newExprDomain(EmptyDomain(), nil, "2026-11-03").bindings("", nil)["today"]; got != "2026-11-03" {
		t.Fatalf("today = %#v, want 2026-11-03", got)
	}
	if _, has := newExprDomain(EmptyDomain(), nil, "").bindings("", nil)["today"]; has {
		t.Fatal("empty day must leave $today unbound")
	}
	cfg := OrgConfig{Timezone: "Europe/Rome"}
	if got := configExprDomain(cfg, EmptyDomain(), lateRomeEvening).bindings("", nil)["today"]; got != "2026-11-03" {
		t.Fatalf("configExprDomain today = %#v, want the Rome day 2026-11-03", got)
	}
	if _, has := configExprDomain(OrgConfig{}, EmptyDomain(), lateRomeEvening).bindings("", nil)["today"]; has {
		t.Fatal("a Config without a zone must leave $today unbound, not fall back to UTC")
	}
}

func TestCommitMintsInPlantDay(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	c.Now = func() time.Time { return lateRomeEvening }
	truckID := plantCommitArrive(t, c)
	if want := "261103-1"; truckID != want {
		t.Fatalf("truck id = %q, want %q (Rome day, not UTC)", truckID, want)
	}
}

func TestCommitReadyWhenSeesPlantDay(t *testing.T) {
	scope := Scope{Org: "cardorg", Stream: "card"}
	op := OperatorIdentity{UserID: "ada", Org: "cardorg", Roles: []string{"operator"}}
	for _, tc := range []struct {
		name  string
		today string
		ok    bool
	}{
		{"plant day passes", `$today = "2026-11-03"`, true},
		{"utc day is not the plant day", `$today = "2026-11-02"`, false},
	} {
		c := submitCardinalityCommitter(t, nil)
		c.Now = func() time.Time { return lateRomeEvening }
		cfg := submitCardinalityConfig()
		cfg.Timezone = "Europe/Rome"
		job, _ := AsJob(cfg.Jobs.Values["session"])
		job.Tasks[0]["readyWhen"] = tc.today
		cfg.Jobs.Values["session"] = job
		if err := c.Configs.Put(t.Context(), scope, "v1", cfg); err != nil {
			t.Fatal(err)
		}
		_, err := c.Commit(t.Context(), scope, op, CommitRequest{
			TaskPath: "session/start",
			Value:    map[string]any{},
			Mint:     startingNewMint(),
		})
		if (err == nil) != tc.ok {
			t.Errorf("%s: Commit err = %v, want ok=%v", tc.name, err, tc.ok)
		}
	}
}

func TestTaskFormBundleBindsPlantDay(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID := plantCommitArrive(t, c)
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}

	// Reads use the wall clock, so accept the day on either side of the call.
	before := plantDay(cfg, time.Now())
	bundle, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), adminOp(), "intake", "register", truckID)
	if err != nil {
		t.Fatal(err)
	}
	after := plantDay(cfg, time.Now())
	today, _ := bundle.Bindings["today"].(string)
	if today == "" || (today != before && today != after) {
		t.Fatalf("bindings.today = %q, want plant day %q or %q", today, before, after)
	}

	var expr string
	for _, rule := range bundle.Chrome {
		if rule.ID == "progressiveNumber" {
			expr = rule.Expr
		}
	}
	if expr == "" {
		t.Fatal("progressiveNumber chrome missing")
	}
	got, err := evaluateExpr(expr, map[string]any{"client": "CO"}, ExprBindings(bundle.Bindings))
	if err != nil {
		t.Fatal(err)
	}
	if n, ok := got.(float64); !ok || n < 1 {
		t.Fatalf("progressiveNumber = %#v, want a number from the bundle bindings", got)
	}
}

func TestBootPreviewBindsPlantDay(t *testing.T) {
	scope := Scope{Org: "cardorg", Stream: "card"}
	cfg := submitCardinalityConfig()
	cfg.Timezone = "Europe/Rome"
	job, _ := AsJob(cfg.Jobs.Values["session"])
	job.Tasks[0]["chrome"] = map[string]any{
		"day": map[string]any{"kind": "readonly", "expr": "$today"},
	}
	cfg.Jobs.Values["session"] = job
	domains, configs := NewMemoryDomainStore(), NewMemoryConfigStore()
	if err := configs.Put(t.Context(), scope, "v1", cfg); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(t.Context(), scope, "v1"); err != nil {
		t.Fatal(err)
	}
	loader := &DomainLoader{Domains: domains, Configs: configs}
	bundle, err := loader.LoadTaskBundleForBootPreview(t.Context(), scope, OperatorIdentity{}, "session", "start", "new")
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Chrome) != 1 || bundle.Chrome[0].Expr != "$today" {
		t.Fatalf("chrome = %#v, want $today kept (it resolves) rather than softened to null", bundle.Chrome)
	}
}
