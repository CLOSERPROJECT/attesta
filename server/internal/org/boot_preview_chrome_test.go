package org

import (
	"testing"
)

func TestSoftenBootPreviewReadonlyChrome(t *testing.T) {
	// Mongo Active Config shape before fixture coalesce (still what local seed may serve).
	const staleTruckWeightBefore = `$lookup($domain.truck, $instance.id).lastScaleReading`
	chrome := []ChromeRule{
		{ID: "truckWeightBefore", Kind: "readonly", Expr: staleTruckWeightBefore},
		{ID: "progressive", Kind: "readonly", Expr: "1"},
		{ID: "currentOperator", Kind: "readonly", Expr: "$operator.displayName"},
		{ID: "broken", Kind: "readonly", Expr: "$bogus("},
	}
	op := OperatorIdentity{UserID: "u1", DisplayName: "Ada", Org: "feragame", Roles: []string{"administration"}}
	softenBootPreviewReadonlyChrome(chrome, EmptyDomain(), op, "2026-12-12")

	if chrome[0].Expr != "null" {
		t.Fatalf("stale truckWeightBefore = %q, want null (no chrome-failed under BootPreview)", chrome[0].Expr)
	}
	if chrome[1].Expr != "1" {
		t.Fatalf("progressive = %q, want kept", chrome[1].Expr)
	}
	if chrome[2].Expr != "$operator.displayName" {
		t.Fatalf("operator chrome = %q, want kept when op bound", chrome[2].Expr)
	}
	if chrome[3].Expr != "$bogus(" {
		t.Fatalf("broken expr = %q, want left for SPA error paint", chrome[3].Expr)
	}
}

func TestLoadTaskBundleForBootPreviewSoftensRegisterTruckWeightBefore(t *testing.T) {
	_, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	bundle, err := loader.LoadTaskBundleForBootPreview(
		t.Context(), FeragameScope(), adminOp(), "intake", "register", "new",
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
