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
	// ProjectionSeedScopeID is the $instance.id used for this form's projection
	// (reads / enumReads / chrome). Distinct from JobInstanceID: provisional
	// opens keep JobInstanceID empty (Commit startingNew) while this field
	// carries the seed scope when Job.SeedField was present on the open.
	ProjectionSeedScopeID string                 `json:"projectionSeedScopeId,omitempty"`
	Title                 string                 `json:"title"`
	Surface               string                 `json:"surface"` // live
	Schema                map[string]any         `json:"schema"`
	UiSchema              map[string]any         `json:"uiSchema"`
	InitialData           map[string]any         `json:"initialData"`
	RowIDs                []string               `json:"rowIds,omitempty"`
	Columns               *FormColumns           `json:"columns,omitempty"`
	Chrome                []ChromeRule           `json:"chrome"`
	Derived               map[string]DerivedRule `json:"derived,omitempty"`
	ChromeFieldIDs        []string               `json:"chromeFieldIds"`
	SealFieldIDs          []string               `json:"sealFieldIds"`
	ProjectionKey         string                 `json:"projectionKey,omitempty"`
	Bindings              map[string]any         `json:"bindings"`
	// Scope names the form field the app fills from the active scope tab and hides.
	Scope *TaskFormScope `json:"scope,omitempty"`
	// Numbering is kind → peeked next N for `$next.<kind>` over the seeded draft (ADR-0021: does not reserve).
	// Wire: omit only when chrome has no `$next`; empty map when peeks resolve nothing (omitzero, not omitempty).
	Numbering map[string]int64 `json:"numbering,omitzero"`
}

// TaskFormScope carries the scope tabs so /app paints them before the Recap lands;
// the Recap overlays counts by key.
type TaskFormScope struct {
	Field   string        `json:"field"`
	Options []ScopeOption `json:"options"`
}

// FormColumns labels for row / map-table Id header.
type FormColumns struct {
	ID    string `json:"id"`
	Value string `json:"value"`
}

// ChromeRule is a display chrome entry. dataReport is evaluated server-side into
// bindings.chromeDisplay; readonly stays client-eval for now.
type ChromeRule struct {
	ID           string `json:"id"`
	Kind         string `json:"kind"`
	Expr         string `json:"expr,omitempty"`
	Title        string `json:"title,omitempty"`
	Before       string `json:"before,omitempty"`
	After        string `json:"after,omitempty"`
	HideIfNull   bool   `json:"hideIfNull,omitempty"`
	Placeholder  string `json:"placeholder,omitempty"`
	LayoutNewRow bool   `json:"layoutNewRow,omitempty"`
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
}

// BuildTaskFormBundle projects schema/ui + chrome/derived rules for one Task.
// Living code stays generic (no fixture Task id branches).
func BuildTaskFormBundle(cfg OrgConfig, domain Domain, ref ActionableTaskRef) (*TaskFormBundle, error) {
	return BuildTaskFormBundleWith(context.Background(), cfg, domain, ref, BundleDeps{})
}

// BuildTaskFormBundleWith is BuildTaskFormBundle reading deps, so a Lock form's
// passport snapshot preview evaluates what Commit freezes.
func BuildTaskFormBundleWith(ctx context.Context, cfg OrgConfig, domain Domain, ref ActionableTaskRef, deps BundleDeps) (*TaskFormBundle, error) {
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
	// Projection seed scope ≠ Commit JobInstanceID: provisional opens keep wire
	// JobInstanceID empty (startingNew) while seed scopes $instance.id for reads.
	projScopeID := ref.ProjectionSeedScopeID(job)
	projected, err := projectTaskForm(ev, payload, projScopeID, jobInstanceLabel(domain, ref.JobID, projScopeID), stream)
	if err != nil {
		return nil, err
	}
	if err := injectPassportPickers(cfg.Domain.Entities, payload, projected.UiSchema); err != nil {
		return nil, err
	}

	chrome := readChromeRules(payload)
	chromeRaw, _ := payload["chrome"].(map[string]any)
	chrome, chromeRaw = ensureDPPSnapshotChrome(cfg, payload, chrome, chromeRaw, ref.JobInstanceID)
	sealIDs := authoredPropertyKeys(projected.Schema)

	for _, c := range chrome {
		if _, hit := sealIDs[c.ID]; hit {
			return nil, fmt.Errorf("org: chrome id %q collides with authored property", c.ID)
		}
	}

	schema := projected.Schema
	uiSchema := projected.UiSchema
	if len(chrome) > 0 {
		schema, uiSchema = mergeChromeIntoSchemas(schema, uiSchema, chrome, chromeRaw)
	}
	chromeFieldIDs := make([]string, len(chrome))
	for i, c := range chrome {
		chromeFieldIDs[i] = c.ID
	}
	uiSchema = withDefaultPlaceholders(uiSchema, schema, chromeFieldIDs)
	paintHideRootFormTitle(uiSchema)
	expandFormLayout(uiSchema)

	derived := compileDerivedRules(payload, projected.RowIDs)

	sealFieldIDs := sortedKeys(sealIDs)
	title := taskTitle(payload, ref.TaskID)
	projectionKey := ""
	if len(projected.RowIDs) > 0 {
		projectionKey = rowsIdentity(projected.RowIDs)
	}

	initial, err := seedInitialData(ev, payload, projected, projScopeID, stream)
	if err != nil {
		return nil, err
	}
	bindings := buildFormBindings(ev, ref.JobID, projScopeID, stream)
	if err := evaluateDataReports(chrome, bindings); err != nil {
		return nil, err
	}
	if err := evaluateDPPSnapshotChrome(ctx, cfg, payload, ev, ref, bindings, deps); err != nil {
		return nil, err
	}
	day, _ := bindings["today"].(string)

	bundle := &TaskFormBundle{
		JobID:                 ref.JobID,
		TaskID:                ref.TaskID,
		JobInstanceID:         ref.JobInstanceID,
		ProjectionSeedScopeID: projScopeID,
		Title:                 title,
		Surface:               "live",
		Schema:                schema,
		UiSchema:              uiSchema,
		InitialData:           initial,
		RowIDs:                projected.RowIDs,
		Columns:               projected.Columns,
		Chrome:                chrome,
		Derived:               derived,
		ChromeFieldIDs:        chromeFieldIDs,
		SealFieldIDs:          sealFieldIDs,
		ProjectionKey:         projectionKey,
		Bindings:              bindings,
		Numbering:             numberingForChrome(cfg, domain, chrome, initial, day),
	}
	scope, err := taskScope(task)
	if err != nil {
		return nil, fmt.Errorf("org: task %s/%s: %w", ref.JobID, ref.TaskID, err)
	}
	if scope != nil {
		options, err := scopeOptions(scope, ev.catalogs)
		if err != nil {
			return nil, fmt.Errorf("org: task %s/%s: scope: %w", ref.JobID, ref.TaskID, err)
		}
		bundle.Scope = &TaskFormScope{Field: scope.Field, Options: options}
	}
	return bundle, nil
}

// NumberingForTaskDraft peeks `$next.<kind>` for a Task's readonly chrome over
// an arbitrary draft. Same law as BuildTaskFormBundle.Numbering; does not reserve
// (ADR-0021). Unknown job/task returns an error. Nil only when the Task has no
// `$next` chrome; otherwise a non-nil map (kinds that fail to resolve are omitted
// from the map).
func NumberingForTaskDraft(cfg OrgConfig, domain Domain, jobID, taskID string, draft map[string]any, day string) (map[string]int64, error) {
	jobVal, ok := cfg.Jobs.Get(jobID)
	if !ok {
		return nil, fmt.Errorf("org: unknown job %q", jobID)
	}
	job, ok := AsJob(jobVal)
	if !ok {
		return nil, fmt.Errorf("org: invalid job %q", jobID)
	}
	task, ok := TaskByID(job.Tasks, taskID)
	if !ok {
		return nil, fmt.Errorf("org: unknown task %s/%s", jobID, taskID)
	}
	payload := taskPayload(task)
	if payload == nil {
		return nil, fmt.Errorf("org: empty task payload %s/%s", jobID, taskID)
	}
	if draft == nil {
		draft = map[string]any{}
	}
	return numberingForChrome(cfg, domain, readChromeRules(payload), draft, day), nil
}

// evaluateDataReports runs each dataReport chrome expr into bindings.chromeDisplay[id].
// Input `$` is unused ({}); `$domain` / `$catalogs` (and `$instance` when present) come from bindings.
// DPPSnapshotChromeID is skipped — filled by evaluateDPPSnapshotChrome (freeze parity).
func evaluateDataReports(chrome []ChromeRule, bindings map[string]any) error {
	var reports []ChromeRule
	for _, c := range chrome {
		if c.Kind == "dataReport" && c.ID != DPPSnapshotChromeID {
			reports = append(reports, c)
		}
	}
	if len(reports) == 0 {
		return nil
	}
	domainBag, _ := bindings["domain"].(map[string]any)
	vars := ExprBindings{
		"domain":   domainBag,
		"catalogs": catalogsBag(nil),
	}
	if c, ok := bindings["catalogs"].(map[string]any); ok {
		vars["catalogs"] = c
	}
	if inst, ok := bindings["instance"]; ok {
		vars["instance"] = inst
	}
	if stream, ok := bindings["stream"]; ok {
		vars["stream"] = stream
	}
	if today, ok := bindings["today"]; ok {
		vars["today"] = today
	}
	display := map[string]any{}
	for _, c := range reports {
		raw, err := evaluateExpr(c.Expr, map[string]any{}, vars)
		if err != nil {
			return fmt.Errorf("org: dataReport %q: %w", c.ID, err)
		}
		dto, ok := raw.(map[string]any)
		if !ok || dto == nil {
			return fmt.Errorf("org: dataReport %q: expected object display DTO", c.ID)
		}
		if _, has := dto["title"]; !has && c.Title != "" {
			dto["title"] = c.Title
		}
		display[c.ID] = dto
	}
	bindings["chromeDisplay"] = display
	return nil
}

// ensureDPPSnapshotChrome injects dataReport chrome whose expr is root
// passport.snapshot — one authored projection, no Lock-only recap expr.
// Empty jobInstanceID skips inject (provisional schema preview has no subject;
// evaluateDPPSnapshotChrome uses the same gate so chromeDisplay stays in lockstep).
func ensureDPPSnapshotChrome(
	cfg OrgConfig,
	payload map[string]any,
	chrome []ChromeRule,
	chromeRaw map[string]any,
	jobInstanceID string,
) ([]ChromeRule, map[string]any) {
	if strings.TrimSpace(jobInstanceID) == "" {
		return chrome, chromeRaw
	}
	if !taskOnSubmitDPP(payload) || cfg.DPP == nil {
		return chrome, chromeRaw
	}
	expr := strings.TrimSpace(cfg.DPP.Snapshot.Expr)
	if expr == "" {
		return chrome, chromeRaw
	}
	if chromeRaw == nil {
		chromeRaw = map[string]any{}
	}
	for i, c := range chrome {
		if c.ID != DPPSnapshotChromeID {
			continue
		}
		chrome[i].Kind = "dataReport"
		chrome[i].Expr = expr
		entry, _ := chromeRaw[DPPSnapshotChromeID].(map[string]any)
		if entry == nil {
			entry = map[string]any{}
		} else {
			entry = cloneMapJSON(entry)
		}
		entry["kind"] = "dataReport"
		entry["expr"] = expr
		chromeRaw[DPPSnapshotChromeID] = entry
		return chrome, chromeRaw
	}
	chrome = append(chrome, ChromeRule{
		ID:   DPPSnapshotChromeID,
		Kind: "dataReport",
		Expr: expr,
	})
	chromeRaw[DPPSnapshotChromeID] = map[string]any{
		"kind": "dataReport",
		"expr": expr,
	}
	return chrome, chromeRaw
}

// evaluateDPPSnapshotChrome puts live passport.snapshot into chromeDisplay
// via passportSnapshot — same projection Commit freezes. An input that does not
// resolve shows as the chrome's error: the form must still open so the operator
// can fix the field.
func evaluateDPPSnapshotChrome(
	ctx context.Context,
	cfg OrgConfig,
	payload map[string]any,
	ev *exprDomain,
	ref ActionableTaskRef,
	bindings map[string]any,
	deps BundleDeps,
) error {
	if !taskOnSubmitDPP(payload) || cfg.DPP == nil {
		return nil
	}
	// Provisional schema preview (jobInstance=new): no subject instance to snapshot.
	if strings.TrimSpace(ref.JobInstanceID) == "" {
		return nil
	}
	display, _ := bindings["chromeDisplay"].(map[string]any)
	if display == nil {
		display = map[string]any{}
		bindings["chromeDisplay"] = display
	}
	var inputs []passportInputView
	if deps.Passports != nil {
		var err error
		inputs, err = gatherPassportInputs(ctx, cfg, ev, ref.JobInstanceID, newInputResolver(deps.Passports), false)
		if err != nil {
			display[DPPSnapshotChromeID] = map[string]any{"error": err.Error()}
			return nil
		}
	}
	snap, err := ev.passportSnapshot(cfg.DPP.Snapshot.Expr, ref.JobInstanceID, inputs)
	if err != nil {
		return fmt.Errorf("org: passport snapshot chrome: %w", err)
	}
	display[DPPSnapshotChromeID] = snap
	return nil
}

func taskTitle(payload map[string]any, taskID string) string {
	if title, ok := payload["title"].(string); ok && title != "" {
		return title
	}
	return taskID
}

// buildFormBindings builds the DomainSnapshot-shaped bag for Chrome / dataReport
// JSONata. projectionSeedScopeID is ProjectionSeedScopeID (not Commit JobInstanceID).
func buildFormBindings(ev *exprDomain, jobID, projectionSeedScopeID string, stream *streamBinding) map[string]any {
	bindings := ev.bindings(projectionSeedScopeID, stream)
	bindings["catalogs"] = cloneMapJSON(catalogsBag(ev.catalogs))
	if id := strings.TrimSpace(projectionSeedScopeID); id != "" {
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
