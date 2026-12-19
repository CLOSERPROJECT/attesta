package org

import (
	"fmt"
	"strings"
)

const (
	chromeKindReadonly   = "readonly"
	chromeKindDataReport = "dataReport"
	chromeKindMeasures   = "measures"
)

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
	// Show stays off the wire: the server paints a measures rule, so the SPA never reads its items.
	Show []string `json:"-"`
}

type taskChrome struct {
	cfg     OrgConfig
	payload map[string]any
	rules   []ChromeRule
	// plan is nil when no rule has kind measures and no dataReport reads $measures.
	plan *chromeMeasurePlan
	// raw is the authored chrome map, kept for mergeChromeIntoSchemas.
	raw map[string]any
}

func readChromeRules(payload map[string]any) []ChromeRule {
	raw, _ := payload["chrome"].(map[string]any)
	if len(raw) == 0 {
		return nil
	}
	out := make([]ChromeRule, 0, len(raw))
	for _, id := range sortedStringKeys(raw) {
		entry, _ := raw[id].(map[string]any)
		if entry == nil {
			continue
		}
		kind, _ := entry["kind"].(string)
		after, _ := entry["after"].(string)
		before, _ := entry["before"].(string)
		title, _ := entry["title"].(string)
		hideIfNull, _ := entry["hideIfNull"].(bool)
		placeholder, _ := entry["placeholder"].(string)
		layoutNewRow, _ := entry["layoutNewRow"].(bool)
		switch kind {
		case chromeKindReadonly:
			expr, _ := entry["expr"].(string)
			if expr == "" {
				continue
			}
			out = append(out, ChromeRule{
				ID: id, Kind: kind, Expr: expr,
				Title: title, Before: before, After: after,
				HideIfNull: hideIfNull, Placeholder: placeholder,
				LayoutNewRow: layoutNewRow,
			})
		case chromeKindMeasures:
			show := chromeShowItems(entry["show"])
			if len(show) == 0 {
				continue
			}
			out = append(out, ChromeRule{
				ID: id, Kind: kind, Show: show,
				Title: title, Before: before, After: after,
				HideIfNull: hideIfNull, Placeholder: placeholder,
				LayoutNewRow: layoutNewRow,
			})
		case chromeKindDataReport:
			expr, _ := entry["expr"].(string)
			if strings.TrimSpace(expr) == "" {
				continue
			}
			out = append(out, ChromeRule{
				ID: id, Kind: kind, Expr: expr,
				Title: title, Before: before, After: after,
				HideIfNull: hideIfNull, Placeholder: placeholder,
				LayoutNewRow: layoutNewRow,
			})
		}
	}
	return out
}

func chromeShowItems(v any) []string {
	var out []string
	switch list := v.(type) {
	case []string:
		for _, item := range list {
			if item = strings.TrimSpace(item); item != "" {
				out = append(out, item)
			}
		}
	case []any:
		for _, raw := range list {
			if item, _ := raw.(string); strings.TrimSpace(item) != "" {
				out = append(out, strings.TrimSpace(item))
			}
		}
	}
	return out
}

// jobInstanceID is "" on provisional opens, which have no DPP snapshot subject.
func compileTaskChrome(cfg OrgConfig, payload map[string]any, jobInstanceID string) (taskChrome, error) {
	rules := readChromeRules(payload)
	raw, _ := payload["chrome"].(map[string]any)
	rules, raw = ensureDPPSnapshotChrome(cfg, payload, rules, raw, jobInstanceID)
	plan, err := compileChromeMeasurePlan(cfg, rules)
	if err != nil {
		return taskChrome{}, err
	}
	return taskChrome{cfg: cfg, payload: payload, rules: rules, plan: plan, raw: raw}, nil
}

type chromeSubject struct {
	ev    *exprDomain
	jobID string
	// seedID is the projection seed bound as $instance.id; it differs from jobInstanceID on provisional opens.
	seedID        string
	jobInstanceID string
	bindings      map[string]any
	locale        string
}

// paint returns nil when the Task has no server-painted rule, so the wire omits chromeDisplay.
func (c taskChrome) paint(s chromeSubject) (map[string]any, error) {
	display, err := c.paintDataReports(s)
	if err != nil {
		return nil, err
	}
	if measured := c.paintMeasures(s); measured != nil {
		if display == nil {
			display = map[string]any{}
		}
		for id, dto := range measured {
			display[id] = dto
		}
	}
	snap, ok, err := c.paintDPPSnapshot(s.ev, s.jobInstanceID)
	if err != nil {
		return nil, err
	}
	if ok {
		if display == nil {
			display = map[string]any{}
		}
		display[DPPSnapshotChromeID] = snap
	}
	return display, nil
}

// DPPSnapshotChromeID is skipped: paintDPPSnapshot fills it so display matches what Commit freezes.
// Input `$` is unused; `$domain` / `$catalogs` (and `$instance` when present) come from bindings.
func (c taskChrome) paintDataReports(s chromeSubject) (map[string]any, error) {
	var reports []ChromeRule
	for _, r := range c.rules {
		if r.Kind == chromeKindDataReport && r.ID != DPPSnapshotChromeID {
			reports = append(reports, r)
		}
	}
	if len(reports) == 0 {
		return nil, nil
	}
	bindings := s.bindings
	domainBag, _ := bindings["domain"].(map[string]any)
	vars := ExprBindings{
		"domain":   domainBag,
		"catalogs": catalogsBag(nil),
	}
	if cat, ok := bindings["catalogs"].(map[string]any); ok {
		vars["catalogs"] = cat
	}
	for _, key := range []string{"instance", "stream", "today"} {
		if v, ok := bindings[key]; ok {
			vars[key] = v
		}
	}
	if bound := c.measuresBinding(s); bound != nil {
		vars["measures"] = bound
	}
	display := map[string]any{}
	for _, r := range reports {
		raw, err := evaluateExpr(r.Expr, map[string]any{}, vars)
		if err != nil {
			return nil, fmt.Errorf("org: dataReport %q: %w", r.ID, err)
		}
		dto, ok := raw.(map[string]any)
		if !ok || dto == nil {
			return nil, fmt.Errorf("org: dataReport %q: expected object display DTO", r.ID)
		}
		if _, has := dto["title"]; !has && r.Title != "" {
			dto["title"] = r.Title
		}
		display[r.ID] = dto
	}
	return display, nil
}

// Same gate as ensureDPPSnapshotChrome so the rule and its display stay in lockstep.
func (c taskChrome) paintDPPSnapshot(ev *exprDomain, jobInstanceID string) (any, bool, error) {
	if !taskOnSubmitDPP(c.payload) || c.cfg.DPP == nil {
		return nil, false, nil
	}
	if strings.TrimSpace(jobInstanceID) == "" {
		return nil, false, nil
	}
	snap, err := ev.passportSnapshot(c.cfg.DPP.Snapshot.Expr, jobInstanceID)
	if err != nil {
		return nil, false, fmt.Errorf("org: passport snapshot chrome: %w", err)
	}
	return snap, true, nil
}

// peekNumbering never reserves counters (ADR-0021). The result is nil only when no
// readonly rule names `$next`; kinds that fail to resolve are omitted from a non-nil map.
func (c taskChrome) peekNumbering(domain Domain, draft map[string]any, day string) map[string]int64 {
	var out map[string]int64
	seen := map[string]struct{}{}
	hasNext := false
	for _, r := range c.rules {
		if r.Kind != chromeKindReadonly {
			continue
		}
		for _, m := range nextKindRE.FindAllStringSubmatch(r.Expr, -1) {
			hasNext = true
			kind := m[1]
			if _, ok := seen[kind]; ok {
				continue
			}
			seen[kind] = struct{}{}
			spec := c.cfg.Domain.Entities[kind].Number
			if spec == nil {
				continue
			}
			preview, err := PreviewEntityNumber(domain.Counters, EntityType(kind), *spec, draft, day)
			if err != nil {
				continue
			}
			if out == nil {
				out = map[string]int64{}
			}
			out[kind] = preview.N
		}
	}
	if hasNext && out == nil {
		return map[string]int64{}
	}
	return out
}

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
		chrome[i].Kind = chromeKindDataReport
		chrome[i].Expr = expr
		entry, _ := chromeRaw[DPPSnapshotChromeID].(map[string]any)
		if entry == nil {
			entry = map[string]any{}
		} else {
			entry = cloneMapJSON(entry)
		}
		entry["kind"] = chromeKindDataReport
		entry["expr"] = expr
		chromeRaw[DPPSnapshotChromeID] = entry
		return chrome, chromeRaw
	}
	chrome = append(chrome, ChromeRule{
		ID:   DPPSnapshotChromeID,
		Kind: chromeKindDataReport,
		Expr: expr,
	})
	chromeRaw[DPPSnapshotChromeID] = map[string]any{
		"kind": chromeKindDataReport,
		"expr": expr,
	}
	return chrome, chromeRaw
}

// Same law as BuildTaskFormBundle.Numbering over an arbitrary draft; the re-peek route's port.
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
	tc, err := compileTaskChrome(cfg, payload, "")
	if err != nil {
		return nil, err
	}
	return tc.peekNumbering(domain, draft, day), nil
}
