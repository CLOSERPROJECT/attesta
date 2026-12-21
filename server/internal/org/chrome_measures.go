package org

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	measuresReadRE = regexp.MustCompile(`\$measures\s*\.\s*([A-Za-z_]\w*)`)
	measuresVarRE  = regexp.MustCompile(`\$measures\b`)
	// One pattern so that whichever opens first wins: an apostrophe in a comment
	// opens no literal, and a comment marker in a literal opens no comment.
	exprTokenRE = regexp.MustCompile(`(?s:/\*.*?\*/)|` + quotedLiteralRE.String())
)

// maskExprLiterals blanks the comments of expr and replaces each quoted literal
// with its index in literals, keeping its quote character: '0', "1".
func maskExprLiterals(expr string) (masked string, literals []string) {
	masked = exprTokenRE.ReplaceAllStringFunc(expr, func(token string) string {
		if strings.HasPrefix(token, "/*") {
			return " "
		}
		literals = append(literals, token[1:len(token)-1])
		return token[:1] + strconv.Itoa(len(literals)-1) + token[:1]
	})
	return masked, literals
}

func stripExprLiterals(expr string) string {
	masked, _ := maskExprLiterals(expr)
	return masked
}

// A bare `$measures` is not a read.
func chromeMeasureReads(expr string) []string {
	stripped := stripExprLiterals(expr)
	seen := map[string]bool{}
	var keys []string
	for _, m := range measuresReadRE.FindAllStringSubmatch(stripped, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			keys = append(keys, m[1])
		}
	}
	sort.Strings(keys)
	return keys
}

// chromeMeasurePlan is compiled once per Task open: every measures rule and every
// `$measures` read on the Task shares one measureSet narrowed to the cells they use.
type chromeMeasurePlan struct {
	ms    *measureSet
	items map[string][]chromeMeasureItem
	reads []string
}

// num set means a fraction; key is unused then.
type chromeMeasureItem struct {
	key      string
	num, den *measureDef
}

func compileChromeMeasurePlan(cfg OrgConfig, rules []ChromeRule) (*chromeMeasurePlan, error) {
	var measured []ChromeRule
	readSet := map[string]bool{}
	for _, r := range rules {
		switch r.Kind {
		case chromeKindMeasures:
			measured = append(measured, r)
		case chromeKindDataReport:
			for _, key := range chromeMeasureReads(r.Expr) {
				readSet[key] = true
			}
		}
	}
	if len(measured) == 0 && len(readSet) == 0 {
		return nil, nil
	}
	ms, err := compileMeasures(cfg)
	if err != nil {
		return nil, err
	}
	plan := &chromeMeasurePlan{items: map[string][]chromeMeasureItem{}}
	var keys []string
	for key := range readSet {
		if ms.defs[key] == nil {
			return nil, fmt.Errorf("org: $measures.%s is not a stream.measures key", key)
		}
		plan.reads = append(plan.reads, key)
		keys = append(keys, key)
	}
	sort.Strings(plan.reads)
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

// measureInput is the Task's instance row, evaluated once per paint for both the
// measures rules and the $measures binding.
type measureInput struct {
	plan *chromeMeasurePlan
	row  measureRow
	ok   bool
}

// input is the zero value when the plan is nil or nothing in it needs the row.
func (p *chromeMeasurePlan) input(cfg OrgConfig, s chromeSubject) measureInput {
	if p == nil || (len(p.items) == 0 && len(p.reads) == 0) {
		return measureInput{}
	}
	row, ok := p.ms.jobInstanceRow(cfg, s.ev, s.jobID, s.projectionSeedID)
	return measureInput{plan: p, row: row, ok: ok}
}

// binding is nil when the Task's instance is not yet known, so an expr reading
// $measures sees it absent rather than zero.
func (in measureInput) binding() map[string]any {
	if in.plan == nil || len(in.plan.reads) == 0 || !in.ok {
		return nil
	}
	bound := map[string]any{}
	for _, mv := range in.plan.ms.values(in.row, in.plan.reads) {
		if mv.Defined {
			bound[mv.Key] = mv.Value
		}
	}
	return bound
}

// paintMeasures returns nil when the Task has no measures rule.
func (c taskChrome) paintMeasures(s chromeSubject, in measureInput) map[string]any {
	plan, row, ok := in.plan, in.row, in.ok
	if plan == nil || len(plan.items) == 0 {
		return nil
	}
	display := map[string]any{}
	for _, r := range c.rules {
		if r.Kind != chromeKindMeasures {
			continue
		}
		var rows []any
		add := func(label, value string) {
			rows = append(rows, map[string]any{"label": label, "value": value, "error": nil, "tone": nil})
		}
		for _, item := range plan.items[r.ID] {
			switch {
			case item.num != nil:
				value := UndefinedMeasure
				if ok {
					f := plan.ms.fraction(row, item.num, item.den)
					value = FormatQuantity(f.Done, "", s.locale, QuantityExact) + "/" + FormatQuantity(f.Total, "", s.locale, QuantityExact)
				}
				add(item.num.label, value)
			case !ok:
				add(plan.ms.defs[item.key].label, UndefinedMeasure)
			default:
				mv := plan.ms.values(row, []string{item.key})[0]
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
	if len(display) == 0 {
		return nil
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
					if err := validateMeasuresReads(cfg, path, jobID, kind, entry); err != nil {
						return err
					}
				case chromeKindMeasures:
					if err := validateMeasuresChrome(cfg, path, jobID, entry); err != nil {
						return err
					}
					if err := validateMeasuresReads(cfg, path, jobID, kind, entry); err != nil {
						return err
					}
				default:
					return fmt.Errorf("org: %s.kind %q must be %s, %s or %s",
						path, kind, chromeKindReadonly, chromeKindDataReport, chromeKindMeasures)
				}
			}
		}
	}
	return walkConfigStrings(cfg, func(path, s string) error {
		if !strings.Contains(path, ".chrome.") && measuresVarRE.MatchString(stripExprLiterals(s)) {
			return fmt.Errorf("org: %s: $measures is bound only in dataReport chrome exprs", path)
		}
		return nil
	})
}

// validateMeasuresReads keeps `$measures` to dataReport exprs of Tasks whose Job reaches
// the measure root, and to keys that are measures.
func validateMeasuresReads(cfg OrgConfig, path, jobID, kind string, entry map[string]any) error {
	var uses, reads []string
	var collect func(v any)
	collect = func(v any) {
		switch x := v.(type) {
		case string:
			stripped := stripExprLiterals(x)
			uses = append(uses, measuresVarRE.FindAllString(stripped, -1)...)
			reads = append(reads, chromeMeasureReads(x)...)
		case []any:
			for _, item := range x {
				collect(item)
			}
		case map[string]any:
			for _, item := range x {
				collect(item)
			}
		}
	}
	collect(entry)
	if len(uses) == 0 {
		return nil
	}
	if kind != chromeKindDataReport {
		return fmt.Errorf("org: %s: $measures is bound only in dataReport chrome exprs, not %s", path, kind)
	}
	if len(uses) != len(reads) {
		return fmt.Errorf("org: %s: $measures must be read as $measures.<key>", path)
	}
	for _, key := range reads {
		if cfg.Stream == nil {
			return fmt.Errorf("org: %s: $measures.%s needs stream.measures", path, key)
		}
		if _, ok := cfg.Stream.Measures[key]; !ok {
			return fmt.Errorf("org: %s: $measures.%s is not a stream.measures key", path, key)
		}
	}
	root, err := resolveStreamMeasureRoot(cfg)
	if err != nil {
		return fmt.Errorf("org: %s: %w", path, err)
	}
	if _, err := measureRootPath(cfg, root, jobID); err != nil {
		return fmt.Errorf("%w (%s)", err, path)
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
