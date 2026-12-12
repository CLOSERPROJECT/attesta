package org

import "strings"

// softenBootPreviewReadonlyChrome rewrites readonly chrome that paints nothing under
// EmptyDomain (no $instance) to the literal expr `null`. SPA formatChromeEvalValue maps
// JSONata `undefined` to chrome-failed; BootPreview blueprint forms must not surface that
// when Active Config still has instance/domain lookups (stale Mongo vs fixture).
// Live / Play bundles are not passed through here. Eval errors are left alone so broken
// exprs still surface; only nil / ErrUndefined results are softened.
func softenBootPreviewReadonlyChrome(chrome []ChromeRule, domain Domain, op OperatorIdentity, today string) {
	bindings := domainBindingsWith(domain, "", nil, today, nil)
	if strings.TrimSpace(op.UserID) != "" || strings.TrimSpace(op.DisplayName) != "" {
		bindings["operator"] = map[string]any{
			"userId":      op.UserID,
			"displayName": op.DisplayName,
			"org":         op.Org,
			"roles":       op.Roles,
		}
	}
	for i := range chrome {
		if chrome[i].Kind != "readonly" {
			continue
		}
		expr := strings.TrimSpace(chrome[i].Expr)
		if expr == "" || expr == "null" {
			continue
		}
		val, err := evaluateExpr(chrome[i].Expr, map[string]any{}, bindings)
		if err != nil {
			continue
		}
		if val == nil {
			chrome[i].Expr = "null"
		}
	}
}
