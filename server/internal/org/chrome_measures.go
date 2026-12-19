package org

import (
	"fmt"
	"strings"
)

// chromeMeasurePlan is compiled once per Task open: every measures rule on the Task
// shares one measureSet narrowed to the cells its items read.
type chromeMeasurePlan struct {
	ms    *measureSet
	items map[string][]chromeMeasureItem
}

// chromeMeasureItem is a measure key, or a fraction when num is set.
type chromeMeasureItem struct {
	key      string
	num, den *measureDef
}

func compileChromeMeasurePlan(cfg OrgConfig, rules []ChromeRule) (*chromeMeasurePlan, error) {
	var measured []ChromeRule
	for _, r := range rules {
		if r.Kind == chromeKindMeasures {
			measured = append(measured, r)
		}
	}
	if len(measured) == 0 {
		return nil, nil
	}
	ms, err := compileMeasures(cfg)
	if err != nil {
		return nil, err
	}
	plan := &chromeMeasurePlan{items: map[string][]chromeMeasureItem{}}
	var keys []string
	for _, r := range measured {
		for _, spec := range r.Show {
			if strings.Contains(spec, "/") {
				num, den, err := ms.addFraction(cfg, "chrome "+r.ID+".show", spec)
				if err != nil {
					return nil, err
				}
				plan.items[r.ID] = append(plan.items[r.ID], chromeMeasureItem{num: num, den: den})
				keys = append(keys, num.key, den.key)
				continue
			}
			if ms.defs[spec] == nil {
				return nil, fmt.Errorf("org: chrome %q: %q is not a stream.measures key", r.ID, spec)
			}
			plan.items[r.ID] = append(plan.items[r.ID], chromeMeasureItem{key: spec})
			keys = append(keys, spec)
		}
	}
	plan.ms = ms.need(keys...)
	return plan, nil
}

// paintMeasures returns nil when the Task has no measures rule.
func (c taskChrome) paintMeasures(s chromeSubject) map[string]any {
	if c.plan == nil {
		return nil
	}
	row, ok := c.plan.ms.jobInstanceRow(c.cfg, s.ev, s.jobID, s.seedID)
	display := map[string]any{}
	for _, r := range c.rules {
		if r.Kind != chromeKindMeasures {
			continue
		}
		var rows []any
		add := func(label, value string) {
			rows = append(rows, map[string]any{"label": label, "value": value, "error": nil, "tone": nil})
		}
		for _, item := range c.plan.items[r.ID] {
			switch {
			case item.num != nil:
				value := UndefinedMeasure
				if ok {
					f := c.plan.ms.fraction(row, item.num, item.den)
					value = FormatQuantity(f.Done, "", s.locale, QuantityExact) + "/" + FormatQuantity(f.Total, "", s.locale, QuantityExact)
				}
				add(item.num.label, value)
			case !ok:
				add(c.plan.ms.defs[item.key].label, UndefinedMeasure)
			default:
				mv := c.plan.ms.values(row, []string{item.key})[0]
				if !mv.Defined {
					add(mv.Label, UndefinedMeasure)
					continue
				}
				add(mv.Label, FormatQuantity(mv.Value, mv.Unit, s.locale, QuantityExact))
				for _, slice := range mv.Slices {
					add(slice.Label, FormatQuantity(slice.Value, mv.Unit, s.locale, QuantityExact))
				}
			}
		}
		display[r.ID] = map[string]any{"title": r.Title, "value": nil, "error": nil, "rows": rows}
	}
	return display
}

// validateTaskChrome fails Config load on a chrome rule the server cannot paint, so a
// typo in kind or in a measures item surfaces instead of vanishing.
func validateTaskChrome(cfg OrgConfig) error {
	if cfg.Jobs.Values == nil {
		return nil
	}
	for _, jobID := range cfg.Jobs.Keys {
		job, ok := AsJob(cfg.Jobs.Values[jobID])
		if !ok {
			continue
		}
		for i, t := range job.Tasks {
			chrome, _ := taskPayload(t)["chrome"].(map[string]any)
			for _, id := range sortedStringKeys(chrome) {
				if id == DPPSnapshotChromeID {
					continue
				}
				entry, _ := chrome[id].(map[string]any)
				path := fmt.Sprintf("jobs.%s.tasks[%d].chrome.%s", jobID, i, id)
				kind, _ := entry["kind"].(string)
				switch kind {
				case chromeKindReadonly, chromeKindDataReport:
				case chromeKindMeasures:
					if err := validateMeasuresChrome(cfg, path, jobID, entry); err != nil {
						return err
					}
				default:
					return fmt.Errorf("org: %s.kind %q must be %s, %s or %s",
						path, kind, chromeKindReadonly, chromeKindDataReport, chromeKindMeasures)
				}
			}
		}
	}
	return nil
}

func validateMeasuresChrome(cfg OrgConfig, path, jobID string, entry map[string]any) error {
	show := chromeShowItems(entry["show"])
	if len(show) == 0 {
		return fmt.Errorf("org: %s.show is required", path)
	}
	root, err := resolveStreamMeasureRoot(cfg)
	if err != nil {
		return fmt.Errorf("org: %s: %w", path, err)
	}
	if _, err := measureRootPath(cfg, root, jobID); err != nil {
		return fmt.Errorf("%w (%s)", err, path)
	}
	modes := map[string]string{}
	for key, m := range cfg.Stream.Measures {
		modes[key], _ = streamMeasureMode(m)
	}
	for i, spec := range show {
		itemPath := fmt.Sprintf("%s.show[%d]", path, i)
		if !strings.Contains(spec, "/") {
			if _, ok := cfg.Stream.Measures[spec]; !ok {
				return fmt.Errorf("org: %s %q is not a stream.measures key", itemPath, spec)
			}
			continue
		}
		a, b, err := splitSlashOperands(spec)
		if err != nil {
			return fmt.Errorf("org: %s: %s", itemPath, err.Error())
		}
		for _, operand := range []string{a, b} {
			if err := validateMeasureOperand(cfg, itemPath, operand, root, modes, false); err != nil {
				return err
			}
		}
	}
	return nil
}
