package org

import (
	"fmt"
	"net/http"
)

type prepResult struct {
	Facts map[string]any
}

// prepTaskSubmission filters dynamic-map values into transform facts.
// Chrome ids and ui:options.submit:false peers are stripped here — Commit law, not SPA seal.
func prepTaskSubmission(task map[string]any, value map[string]any, rowIDs []string, catalogs map[string]any) (prepResult, error) {
	value = stripNonFactFields(task, value)
	if needsRowProjection(task) {
		return prepDynamicMapFacts(task, value, rowIDs, catalogs)
	}
	return prepResult{Facts: cloneFacts(value)}, nil
}

func stripNonFactFields(task map[string]any, value map[string]any) map[string]any {
	value = withoutChrome(task, value)
	nonSubmit := nonSubmitFieldIDs(task)
	if len(nonSubmit) == 0 {
		return value
	}
	out := cloneFacts(value)
	for id := range nonSubmit {
		delete(out, id)
	}
	return out
}

func withoutChrome(task map[string]any, value map[string]any) map[string]any {
	rules := readChromeRules(task)
	if len(rules) == 0 && !taskOnSubmitDPP(task) {
		return value
	}
	out := cloneFacts(value)
	for _, rule := range rules {
		delete(out, rule.ID)
	}
	// Injected on Load when onSubmit.passport — not present in authored chrome map.
	if taskOnSubmitDPP(task) {
		delete(out, DPPSnapshotChromeID)
	}
	return out
}

// nonSubmitFieldIDs lists schema/ui property keys authored with ui:options.submit: false
// (hidden bound peers, etc.). Continues ids and operator fields omit the flag and stay in Facts.
func nonSubmitFieldIDs(task map[string]any) map[string]struct{} {
	ui, _ := task["uiSchema"].(map[string]any)
	if len(ui) == 0 {
		return nil
	}
	out := map[string]struct{}{}
	for key, raw := range ui {
		if key == "ui:options" || key == "ui:components" || key == "ui:field" {
			continue
		}
		field, _ := raw.(map[string]any)
		if field == nil {
			continue
		}
		opts, _ := field["ui:options"].(map[string]any)
		if opts == nil {
			continue
		}
		if submit, ok := opts["submit"].(bool); ok && !submit {
			out[key] = struct{}{}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func prepDynamicMapFacts(task map[string]any, value map[string]any, rowIDs []string, catalogs map[string]any) (prepResult, error) {
	primary, ok := primaryDynamicProperty(task)
	if !ok {
		return prepResult{}, fmt.Errorf("dynamic-map Task missing primary property")
	}
	fullMap := schemaRequiresProperty(task, primary)

	if fullMap && len(rowIDs) == 0 {
		return prepResult{Facts: map[string]any{}}, nil
	}

	mapValue := rowMapValue(task, value, primary)
	addSchema := additionalPropertiesSchema(task, primary)
	if enriched, err := cellSchemaWithEnumCatalog(task, primary, addSchema, catalogs); err != nil {
		return prepResult{}, err
	} else if enriched != nil {
		addSchema = enriched
	}

	var facts map[string]any
	if additionalPropertiesIsCellMap(addSchema) {
		filled, err := filterFilledCells(mapValue, addSchema)
		if err != nil {
			return prepResult{}, err
		}
		if r := validateRowIDs(filled, rowIDs); r != nil {
			return prepResult{}, r
		}
		facts = filled
	} else {
		filled, err := filterFilledObjectRows(mapValue, addSchema)
		if err != nil {
			return prepResult{}, err
		}
		if r := validateRowIDs(filled, rowIDs); r != nil {
			return prepResult{}, r
		}
		facts = filled
	}

	if fullMap {
		if r := enforceRequiredMapKeys(facts, rowIDs); r != nil {
			return prepResult{}, r
		}
	}
	return prepResult{Facts: facts}, nil
}

// cellSchemaWithEnumCatalog stamps catalog keys onto a dynamic-map cell template
// when the Task declares enumCatalogs for that property (same source as form projection).
func cellSchemaWithEnumCatalog(task map[string]any, property string, addSchema map[string]any, catalogs map[string]any) (map[string]any, error) {
	enumCatalogs, _ := task["enumCatalogs"].(map[string]any)
	if len(enumCatalogs) == 0 {
		return nil, nil
	}
	spec, ok := enumCatalogs[property]
	if !ok {
		return nil, nil
	}
	keys, _, err := resolveEnumCatalog(spec, catalogs)
	if err != nil {
		return nil, fmt.Errorf("enumCatalogs.%s: %w", property, err)
	}
	return stampSchemaEnum(addSchema, keys), nil
}

func rowMapValue(task map[string]any, value map[string]any, primary string) map[string]any {
	if primary == "" {
		return value
	}
	nested, ok := value[primary].(map[string]any)
	if !ok || nested == nil {
		return map[string]any{}
	}
	return nested
}

// Cell maps use scalar additionalProperties (string enums); clear may allow null via anyOf.
func additionalPropertiesIsCellMap(add map[string]any) bool {
	if add == nil {
		return false
	}
	if schemaTypeIncludesString(add["type"]) {
		return true
	}
	if len(schemaStringEnum(add)) > 0 {
		return true
	}
	for _, b := range anyOfObjectBranches(add) {
		if schemaTypeIncludesString(b["type"]) || len(schemaStringEnum(b)) > 0 {
			return true
		}
	}
	return false
}

func schemaTypeIncludesString(raw any) bool {
	switch t := raw.(type) {
	case string:
		return t == "string"
	case []any:
		for _, item := range t {
			if s, ok := item.(string); ok && s == "string" {
				return true
			}
		}
	}
	return false
}

func enforceRequiredMapKeys(facts map[string]any, rowIDs []string) *Refusal {
	if len(rowIDs) == 0 {
		return nil
	}
	var missing []string
	for _, id := range rowIDs {
		if _, ok := facts[id]; !ok {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	r := refuse(http.StatusBadRequest, CodeRowsMissing, "required map keys missing — "+joinComma(missing))
	r.ID = joinComma(missing)
	return r
}

func joinComma(ids []string) string {
	out := ""
	for i, id := range ids {
		if i > 0 {
			out += ", "
		}
		out += id
	}
	return out
}

func taskOnSubmitTransform(task map[string]any) (any, bool) {
	onSubmit, _ := task["onSubmit"].(map[string]any)
	if onSubmit == nil {
		return nil, false
	}
	transform, ok := onSubmit["transform"]
	return transform, ok
}

func lookupTask(cfg OrgConfig, jobID, taskID string) (Job, map[string]any, error) {
	jobVal, ok := cfg.Jobs.Get(jobID)
	if !ok {
		return Job{}, nil, fmt.Errorf("unknown Job %q", jobID)
	}
	job, ok := AsJob(jobVal)
	if !ok {
		return Job{}, nil, fmt.Errorf("invalid Job %q", jobID)
	}
	task, ok := TaskByID(job.Tasks, taskID)
	if !ok {
		return Job{}, nil, fmt.Errorf("unknown Task %q", jobID+"/"+taskID)
	}
	return job, map[string]any(task), nil
}
