package org

import "slices"

// passportStatement is what a Passport says beside its facts. Lot and the others are empty when
// they cannot be known before the Commit.
type passportStatement struct {
	ProductName string         `json:"productName,omitempty"`
	Description string         `json:"description,omitempty"`
	Lot         string         `json:"lot,omitempty"`
	Serial      string         `json:"serial,omitempty"`
	UNTP        *DPPUNTPConfig `json:"untp,omitempty"`
}

// statement evaluates the identity one part at a time and leaves out what does not evaluate: the
// Commit gives the reason, and the form must open. A part that reads what the transform of the
// Task binds is left out too, because it would come out wrong rather than empty.
func (c taskChrome) statement(ev *exprDomain, subjectID string, inputs []passportInputView) passportStatement {
	bindings := mergeBindings(ev.passportBindings(subjectID), ExprBindings{inputsBinding: inputsBag(inputs)})
	bound := transformAliases(c.payload)
	part := func(raw any) string {
		expr, _ := raw.(string)
		for _, name := range variableRE.FindAllStringSubmatch(quotedLiteralRE.ReplaceAllString(expr, "''"), -1) {
			if slices.Contains(bound, name[1]) {
				return ""
			}
		}
		text, err := evalDPPString(raw, "", bindings)
		if err != nil {
			return ""
		}
		return text
	}
	id := c.cfg.DPP.Identity
	return passportStatement{
		ProductName: part(id.ProductName),
		Description: part(id.Description),
		Lot:         part(id.Lot),
		Serial:      part(id.Serial),
		UNTP:        c.cfg.DPP.UNTP,
	}
}

func transformAliases(payload map[string]any) []string {
	onSubmit, _ := payload["onSubmit"].(map[string]any)
	ops, _ := onSubmit["transform"].([]any)
	var names []string
	for _, raw := range ops {
		op, _ := raw.(map[string]any)
		if name, _ := op["as"].(string); name != "" {
			names = append(names, name)
		}
	}
	return names
}
