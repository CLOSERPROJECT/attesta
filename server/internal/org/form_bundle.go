package org

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// TaskFormBundle is the minimum payload to mount one Task form without
// client FormPlan compile from full authored Task + full Domain.
type TaskFormBundle struct {
	JobID         string `json:"jobId"`
	TaskID        string `json:"taskId"`
	JobInstanceID string `json:"jobInstanceId"`
	// ProjectionSeedID is the $instance.id used for this form's projection
	// (reads / enumReads / chrome). Distinct from JobInstanceID: provisional
	// opens keep JobInstanceID empty (Commit startingNew) while this field
	// carries the projection seed when Job.SeedField was present on the open.
	ProjectionSeedID string                 `json:"projectionSeedId,omitempty"`
	Title            string                 `json:"title"`
	Surface          string                 `json:"surface"` // live
	Schema           map[string]any         `json:"schema"`
	UiSchema         map[string]any         `json:"uiSchema"`
	InitialData      map[string]any         `json:"initialData"`
	RowIDs           []string               `json:"rowIds,omitempty"`
	Columns          *FormColumns           `json:"columns,omitempty"`
	Chrome           []ChromeRule           `json:"chrome"`
	Derived          map[string]DerivedRule `json:"derived,omitempty"`
	ChromeFieldIDs   []string               `json:"chromeFieldIds"`
	SealFieldIDs     []string               `json:"sealFieldIds"`
	ProjectionKey    string                 `json:"projectionKey,omitempty"`
	Bindings         map[string]any         `json:"bindings"`
	// Scope names the form field the app fills from the active scope tab and hides.
	Scope *TaskFormScope `json:"scope,omitempty"`
	// ActingRoles are the roles the reader may complete this Task in, only when there are several.
	ActingRoles []ActingRole `json:"actingRoles,omitempty"`
	// Numbering is kind → peeked next N for `$next.<kind>` over the seeded draft (ADR-0021: does not reserve).
	// Wire: omit only when chrome has no `$next`; empty map when peeks resolve nothing (omitzero, not omitempty).
	Numbering map[string]int64 `json:"numbering,omitzero"`
}

type ActingRole struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// FormColumns labels for row / map-table Id header.
type FormColumns struct {
	ID    string `json:"id"`
	Value string `json:"value"`
}

// DerivedRule is a Derived key expr (concrete or expanded from map-star).
type DerivedRule struct {
	Expr        string `json:"expr"`
	Overridable *bool  `json:"overridable,omitempty"`
}

// BundleDeps are the stores a bundle reads beyond Config and Domain.
type BundleDeps struct {
	// Passports resolves the Lock preview's `$inputs`. Nil binds none, which only
	// matches what would freeze when the subject holds no inputs.
	Passports DPPStore
	// Files says which files of the Lock preview exist.
	Files FileStore
	// MaxFileBytes is the largest upload; 0 when the reader cannot upload anyway.
	MaxFileBytes int64
	// ReaderRoles are the roles of the person the form is for; nil offers no role choice.
	ReaderRoles []string
}

func BuildTaskFormBundle(cfg OrgConfig, domain Domain, ref ActionableTaskRef, locale string) (*TaskFormBundle, error) {
	return BuildTaskFormBundleWith(context.Background(), cfg, domain, ref, locale, BundleDeps{})
}

// BuildTaskFormBundleWith is BuildTaskFormBundle reading deps, so a Lock form's
// passport snapshot preview evaluates what Commit freezes.
func BuildTaskFormBundleWith(ctx context.Context, cfg OrgConfig, domain Domain, ref ActionableTaskRef, locale string, deps BundleDeps) (*TaskFormBundle, error) {
	jobVal, ok := cfg.Jobs.Get(ref.JobID)
	if !ok {
		return nil, fmt.Errorf("org: unknown job %q", ref.JobID)
	}
	job, ok := AsJob(jobVal)
	if !ok {
		return nil, fmt.Errorf("org: invalid job %q", ref.JobID)
	}
	task, ok := TaskByID(job.Tasks, ref.TaskID)
	if !ok {
		return nil, fmt.Errorf("org: unknown task %s/%s", ref.JobID, ref.TaskID)
	}
	payload := taskPayload(task)
	if payload == nil {
		return nil, fmt.Errorf("org: empty task payload %s/%s", ref.JobID, ref.TaskID)
	}

	streamID := EffectiveStreamInstanceID(cfg, domain, ref.JobID, ref.JobInstanceID, ref.StreamInstanceID)
	stream := streamBindingFrom(cfg, streamID)
	ev := configExprDomain(cfg, domain, time.Now())
	// Projection seed ≠ Commit JobInstanceID: provisional opens keep wire
	// JobInstanceID empty (startingNew) while projection seed binds $instance.id for reads.
	projectionSeedID := ref.ProjectionSeedID(job)
	projected, files, err := projectTaskInput(ev, payload, projectionSeedID, jobInstanceLabel(domain, ref.JobID, projectionSeedID), stream, deps.MaxFileBytes)
	if err != nil {
		return nil, fmt.Errorf("org: task %s/%s: %w", ref.JobID, ref.TaskID, err)
	}
	withoutNoChoices(projected.Schema)
	if err := injectPassportPickers(cfg.Domain.Entities, payload, projected.UiSchema); err != nil {
		return nil, err
	}

	tc := compileTaskChrome(cfg, payload, ref.JobInstanceID)
	chrome := tc.rules
	sealIDs := authoredPropertyKeys(projected.Schema)

	for _, c := range chrome {
		if _, hit := sealIDs[c.ID]; hit {
			return nil, fmt.Errorf("org: chrome id %q collides with authored property", c.ID)
		}
	}

	schema := projected.Schema
	uiSchema := projected.UiSchema
	if len(chrome) > 0 {
		schema, uiSchema = mergeChromeIntoSchemas(schema, uiSchema, chrome, tc.raw)
	}
	chromeFieldIDs := make([]string, len(chrome))
	for i, c := range chrome {
		chromeFieldIDs[i] = c.ID
	}
	paintHideRootFormTitle(uiSchema)
	expandFormLayout(uiSchema)

	derived := compileDerivedRules(payload, projected.RowIDs)

	sealFieldIDs := sortedKeys(sealIDs)
	title := taskTitle(payload, ref.TaskID)
	projectionKey := ""
	if len(projected.RowIDs) > 0 {
		projectionKey = rowsIdentity(projected.RowIDs)
	}

	initial, err := seedInitialData(ev, payload, projected, projectionSeedID, stream)
	if err != nil {
		return nil, err
	}
	initial = withoutFiles(files, initial).(map[string]any)
	if err := withoutCloseReason(payload, initial); err != nil {
		return nil, fmt.Errorf("org: task %s/%s: %w", ref.JobID, ref.TaskID, err)
	}
	bindings := buildFormBindings(ev, ref.JobID, projectionSeedID, stream)
	display, err := tc.paint(ctx, chromeSubject{
		ev: ev, jobID: ref.JobID, projectionSeedID: projectionSeedID, jobInstanceID: ref.JobInstanceID,
		bindings: bindings, locale: locale, passports: deps.Passports, files: deps.Files,
	})
	if err != nil {
		return nil, err
	}
	if display != nil {
		bindings["chromeDisplay"] = display
	}
	day, _ := bindings["today"].(string)

	bundle := &TaskFormBundle{
		JobID:            ref.JobID,
		TaskID:           ref.TaskID,
		JobInstanceID:    ref.JobInstanceID,
		ProjectionSeedID: projectionSeedID,
		Title:            title,
		Surface:          "live",
		Schema:           schema,
		UiSchema:         uiSchema,
		InitialData:      initial,
		RowIDs:           projected.RowIDs,
		Columns:          projected.Columns,
		Chrome:           chrome,
		Derived:          derived,
		ChromeFieldIDs:   chromeFieldIDs,
		SealFieldIDs:     sealFieldIDs,
		ProjectionKey:    projectionKey,
		Bindings:         bindings,
		Numbering:        tc.peekNumbering(domain, initial, day),
	}
	if matching := matchingRoles(deps.ReaderRoles, rolesAllowedForPath(cfg, TaskPathRef{JobID: ref.JobID, TaskID: ref.TaskID})); len(matching) > 1 {
		for _, slug := range matching {
			bundle.ActingRoles = append(bundle.ActingRoles, ActingRole{Slug: slug, Name: roleName(cfg, slug)})
		}
	}
	scope, err := parseTaskScope(task)
	if err != nil {
		return nil, fmt.Errorf("org: task %s/%s: %w", ref.JobID, ref.TaskID, err)
	}
	if scope != nil {
		bundle.Scope, err = scope.formScope(ev.catalogs)
		if err != nil {
			return nil, fmt.Errorf("org: task %s/%s: scope: %w", ref.JobID, ref.TaskID, err)
		}
	}
	return bundle, nil
}

func taskTitle(payload map[string]any, taskID string) string {
	if title, ok := payload["title"].(string); ok && title != "" {
		return title
	}
	return taskID
}

// buildFormBindings builds the DomainSnapshot-shaped bag for Chrome / dataReport
// JSONata. projectionSeedID is bound as $instance.id; it is not Commit JobInstanceID.
func buildFormBindings(ev *exprDomain, jobID, projectionSeedID string, stream *streamBinding) map[string]any {
	bindings := ev.bindings(projectionSeedID, stream)
	bindings["catalogs"] = cloneMapJSON(catalogsBag(ev.catalogs))
	if id := strings.TrimSpace(projectionSeedID); id != "" {
		inst := map[string]any{"id": id}
		if label := jobInstanceLabel(ev.Domain, jobID, id); label != "" {
			inst["label"] = label
		}
		bindings["instance"] = inst
	}
	return bindings
}

// Omit/blank Task initialData ⇒ schema-default path only (plus map seeding).
func seedInitialData(ev *exprDomain, payload map[string]any, projected projectedForm, jobInstanceID string, stream *streamBinding) (map[string]any, error) {
	out := map[string]any{}
	primary, ok := primaryDynamicProperty(payload)
	if ok && len(projected.RowIDs) > 0 {
		add := additionalPropertiesSchema(payload, primary)
		if additionalPropertiesIsCellMap(add) {
			enums := schemaStringEnum(add)
			cells := map[string]any{}
			entities := rowEntityMap(ev.Domain, payload)
			for _, id := range projected.RowIDs {
				facts, hit := entities[id]
				if !hit {
					continue
				}
				p, _ := facts[primary].(string)
				if stringInList(p, enums) {
					cells[id] = p
				}
			}
			if len(cells) > 0 {
				out[primary] = cells
			}
		} else if schemaTypeIs(add["type"], "object") {
			if template := seedRowFromAuthoredDefaults(add); len(template) > 0 {
				rows := map[string]any{}
				for _, id := range projected.RowIDs {
					rows[id] = cloneMapJSON(template)
				}
				out[primary] = rows
			}
		}
	}
	if err := mergeAuthoredInitialData(out, ev, payload, jobInstanceID, stream); err != nil {
		return nil, err
	}
	seedFormDefaultsFromSchema(out, payload)
	return out, nil
}

// Result must be an object; keys overwrite prior seed.
func mergeAuthoredInitialData(out map[string]any, ev *exprDomain, payload map[string]any, jobInstanceID string, stream *streamBinding) error {
	raw, has := payload["initialData"]
	if !has || raw == nil {
		return nil
	}
	expr, ok := raw.(string)
	if !ok {
		return fmt.Errorf("org: initialData must be a JSONata string when present")
	}
	if strings.TrimSpace(expr) == "" {
		return nil
	}
	value, err := evaluateExpr(expr, map[string]any{}, ev.bindings(jobInstanceID, stream))
	if err != nil {
		return fmt.Errorf("org: initialData: %w", err)
	}
	if value == nil {
		return nil
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return fmt.Errorf("org: initialData: expected object, got %T", value)
	}
	for k, v := range obj {
		out[k] = v
	}
	return nil
}

func rowEntityMap(domain Domain, payload map[string]any) EntityMap {
	read, ok, err := rowReadFromTask(payload)
	if err != nil || !ok {
		return EntityMap{}
	}
	m, err := listEntities(domain, read.Entity)
	if err != nil || m == nil {
		return EntityMap{}
	}
	return m
}

// Prefer omit over inventing first-enum values when a row has no authored defaults.
func seedRowFromAuthoredDefaults(rowSchema map[string]any) map[string]any {
	props, _ := rowSchema["properties"].(map[string]any)
	if props == nil {
		return map[string]any{}
	}
	out := map[string]any{}
	for key, raw := range props {
		prop, _ := raw.(map[string]any)
		if prop == nil {
			continue
		}
		if def, ok := prop["default"]; ok {
			out[key] = def
		}
	}
	return out
}

func seedFormDefaultsFromSchema(out map[string]any, payload map[string]any) {
	schema, _ := payload["schema"].(map[string]any)
	props, _ := schema["properties"].(map[string]any)
	if props == nil {
		return
	}
	required := make(map[string]struct{})
	for _, key := range schemaStringList(schema["required"]) {
		required[key] = struct{}{}
	}
	for key, raw := range props {
		if _, exists := out[key]; exists {
			continue
		}
		prop, _ := raw.(map[string]any)
		if prop == nil || schemaTypeIs(prop["type"], "object") || schemaTypeIs(prop["type"], "array") {
			continue
		}
		if def, ok := prop["default"]; ok {
			out[key] = def
			continue
		}
		if _, need := required[key]; !need {
			continue
		}
		// Only seed when the enum is a singleton (constant). Longer lists stay
		// unset so the operator chooses (progressive disclosure / dependencies).
		if enums := schemaStringEnum(prop); len(enums) == 1 {
			out[key] = enums[0]
		}
	}
}

func schemaTypeIs(raw any, want string) bool {
	switch t := raw.(type) {
	case string:
		return t == want
	case []any:
		for _, item := range t {
			if s, ok := item.(string); ok && s == want {
				return true
			}
		}
	}
	return false
}

func rowsIdentity(ids []string) string {
	sorted := append([]string(nil), ids...)
	sort.Strings(sorted)
	return strings.Join(sorted, "|")
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func deepCloneJSON(v any) any {
	if v == nil {
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

func cloneMapJSON(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	cloned := deepCloneJSON(m)
	out, _ := cloned.(map[string]any)
	if out == nil {
		return map[string]any{}
	}
	return out
}
