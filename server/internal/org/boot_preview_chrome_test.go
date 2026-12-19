package org

import (
	"strings"
	"testing"
)

func TestChromeForBootPreview(t *testing.T) {
	// Mongo Active Config shape before fixture coalesce (still what local seed may serve).
	const staleTruckWeightBefore = `$lookup($domain.truck, $instance.id).lastScaleReading`
	chrome := []ChromeRule{
		{ID: "truckWeightBefore", Kind: "readonly", Expr: staleTruckWeightBefore},
		{ID: "progressive", Kind: "readonly", Expr: "1"},
		{ID: "currentOperator", Kind: "readonly", Expr: "$operator.displayName"},
		{ID: "broken", Kind: "readonly", Expr: "$bogus("},
	}
	op := OperatorIdentity{UserID: "u1", DisplayName: "Ada", Org: "feragame", Roles: []string{"administration"}}
	got := ChromeForBootPreview(chrome, EmptyDomain(), op, "2026-12-12")

	if chrome[0].Expr != staleTruckWeightBefore {
		t.Fatalf("input chrome mutated: truckWeightBefore = %q", chrome[0].Expr)
	}
	if got[0].Expr != "null" {
		t.Fatalf("stale truckWeightBefore = %q, want null (no chrome-failed under BootPreview)", got[0].Expr)
	}
	if got[1].Expr != "1" {
		t.Fatalf("progressive = %q, want kept", got[1].Expr)
	}
	// BootPreview never hydrates OrgSession (no instance) — materialize Gate identity so SPA
	// paints without getOperator / chrome-failed.
	if got[2].Expr != `"Ada"` {
		t.Fatalf("operator chrome = %q, want materialized Gate displayName literal", got[2].Expr)
	}
	val, err := evaluateExpr(got[2].Expr, map[string]any{}, domainBindingsWith(EmptyDomain(), "", nil, "2026-12-12", nil))
	if err != nil {
		t.Fatalf("materialized operator expr %q: %v", got[2].Expr, err)
	}
	if val != "Ada" {
		t.Fatalf("materialized operator eval = %#v, want Ada (no $operator binding)", val)
	}
	if got[3].Expr != "$bogus(" {
		t.Fatalf("broken expr = %q, want left for SPA error paint", got[3].Expr)
	}
}

func TestChromeForBootPreviewOperatorAbsent(t *testing.T) {
	chrome := []ChromeRule{
		{ID: "currentOperator", Kind: "readonly", Expr: "$operator.displayName"},
	}
	got := ChromeForBootPreview(chrome, EmptyDomain(), OperatorIdentity{}, "2026-12-12")
	if got[0].Expr != "null" {
		t.Fatalf("operator chrome without Gate identity = %q, want null", got[0].Expr)
	}
	if chrome[0].Expr != "$operator.displayName" {
		t.Fatalf("input chrome mutated: currentOperator = %q", chrome[0].Expr)
	}
}

func TestLoadTaskBundleForBootPreviewSoftensRegisterTruckWeightBefore(t *testing.T) {
	_, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	bundle, err := loader.LoadTaskBundleForBootPreview(
		t.Context(), FeragameScope(), adminOp(), "intake", "register", "new", "",
	)
	if err != nil {
		t.Fatal(err)
	}
	var expr string
	for _, c := range bundle.Chrome {
		if c.ID == "truckWeightBefore" {
			expr = c.Expr
			break
		}
	}
	if expr == "" {
		t.Fatal("truckWeightBefore chrome missing")
	}
	val, err := evaluateExpr(expr, map[string]any{}, domainBindingsWith(EmptyDomain(), "", nil, "2026-12-12", nil))
	if err != nil {
		t.Fatalf("BootPreview wire expr %q: %v", expr, err)
	}
	if val != nil {
		t.Fatalf("BootPreview truckWeightBefore eval = %#v, want nil (empty paint, not chrome-failed)", val)
	}
}

func TestLoadTaskBundleForBootPreviewMaterializesCurrentOperator(t *testing.T) {
	_, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	op := adminOp()
	bundle, err := loader.LoadTaskBundleForBootPreview(
		t.Context(), FeragameScope(), op, "intake", "weightCheck", "new", "",
	)
	if err != nil {
		t.Fatal(err)
	}
	var expr string
	for _, c := range bundle.Chrome {
		if c.ID == "currentOperator" {
			expr = c.Expr
			break
		}
	}
	if expr == "" {
		t.Fatal("currentOperator chrome missing")
	}
	if strings.Contains(expr, "$operator") {
		t.Fatalf("BootPreview currentOperator still $operator-bound: %q", expr)
	}
	// SPA BootPreview has no OrgSession operator — wire must eval without $operator.
	val, err := evaluateExpr(expr, map[string]any{}, domainBindingsWith(EmptyDomain(), "", nil, "2026-12-12", nil))
	if err != nil {
		t.Fatalf("BootPreview currentOperator expr %q: %v", expr, err)
	}
	want := strings.TrimSpace(op.DisplayName)
	if want == "" {
		want = strings.TrimSpace(op.UserID)
	}
	if val != want {
		t.Fatalf("BootPreview currentOperator = %#v, want %q (Gate identity, not chrome-failed)", val, want)
	}
}
