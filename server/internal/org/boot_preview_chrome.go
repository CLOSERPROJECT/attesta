package org

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ChromeForBootPreview returns paint-ready chrome for BootPreview (blueprint forms).
// Readonly exprs that paint nothing under EmptyDomain (no $instance) become literal
// `null`. SPA formatChromeEvalValue maps JSONata undefined → chrome-failed; live
// TaskForm keeps that map — BootPreview must not share softened failure semantics.
//
// `$operator` is server-only here: BootPreview never hydrates OrgSession (Load needs
// an instance), so SPA getOperator() is missing. When Gate identity is bound and the
// expr resolves, materialize a JSONata literal so Operatore corrente paints. Absent
// identity still softens to `null`. Eval errors are left alone so broken exprs still
// surface; only nil / ErrUndefined results are softened. Live / Play bundles must
// not call this.
func ChromeForBootPreview(chrome []ChromeRule, domain Domain, op OperatorIdentity, today string) []ChromeRule {
	out := make([]ChromeRule, len(chrome))
	copy(out, chrome)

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
	for i := range out {
		if out[i].Kind != chromeKindReadonly {
			continue
		}
		expr := strings.TrimSpace(out[i].Expr)
		if expr == "" || expr == "null" {
			continue
		}
		val, err := evaluateExpr(out[i].Expr, map[string]any{}, bindings)
		if err != nil {
			continue
		}
		if val == nil {
			out[i].Expr = "null"
			continue
		}
		if strings.Contains(expr, "$operator") {
			if lit, ok := bootPreviewChromeLiteral(val); ok {
				out[i].Expr = lit
			}
		}
	}
	return out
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
