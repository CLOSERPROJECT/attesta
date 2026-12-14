package org

import (
	"encoding/json"
	"fmt"
	"strings"
)

// softenBootPreviewReadonlyChrome rewrites readonly chrome that paints nothing under
// EmptyDomain (no $instance) to the literal expr `null`. SPA formatChromeEvalValue maps
// JSONata `undefined` to chrome-failed; BootPreview blueprint forms must not surface that
// when Active Config still has instance/domain lookups (stale Mongo vs fixture).
// Live / Play bundles are not passed through here. Eval errors are left alone so broken
// exprs still surface; only nil / ErrUndefined results are softened.
//
// `$operator` chrome is special: BootPreview never hydrates OrgSession (Load requires an
// instance), so SPA getOperator() is always missing. When Gate identity is bound and the
// expr resolves, materialize a JSONata literal so Operatore corrente paints without
// chrome-failed. Absent identity still softens to `null`.
func softenBootPreviewReadonlyChrome(chrome []ChromeRule, domain Domain, op OperatorIdentity, today string) {
	bindings := domainBindingsWith(domain, "", nil, today, nil)
	userID := strings.TrimSpace(op.UserID)
	displayName := strings.TrimSpace(op.DisplayName)
	if displayName == "" {
		displayName = userID
	}
	if userID != "" || displayName != "" {
		bindings["operator"] = map[string]any{
			"userId":      userID,
			"displayName": displayName,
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
			continue
		}
		if strings.Contains(expr, "$operator") {
			if lit, ok := bootPreviewChromeLiteral(val); ok {
				chrome[i].Expr = lit
			}
		}
	}
}

// bootPreviewChromeLiteral encodes a soften-time eval result as a JSONata literal so the
// SPA can paint without re-binding. Complex values are left for SPA error paint.
func bootPreviewChromeLiteral(val any) (string, bool) {
	switch v := val.(type) {
	case string:
		b, err := json.Marshal(v)
		if err != nil {
			return "", false
		}
		return string(b), true
	case bool:
		if v {
			return "true", true
		}
		return "false", true
	case json.Number:
		s := v.String()
		if s == "" {
			return "", false
		}
		return s, true
	case float64:
		return fmt.Sprintf("%v", v), true
	case float32:
		return fmt.Sprintf("%v", v), true
	case int:
		return fmt.Sprintf("%d", v), true
	case int64:
		return fmt.Sprintf("%d", v), true
	case int32:
		return fmt.Sprintf("%d", v), true
	default:
		return "", false
	}
}
