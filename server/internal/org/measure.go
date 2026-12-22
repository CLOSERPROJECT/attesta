package org

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// Measures are the named figures of ADR-0022. A measureSet is compiled once per
// projection and evaluates each root entity against the ref index of an exprDomain,
// so a page over n roots costs O(n). It never binds `$domain`. ValidateStreamConfig
// has already vetted the Config; compileMeasures only compiles what it vetted.

// MeasureUnit declares what a figure measures; the page decides how it prints.
type MeasureUnit string

const (
	MeasureUnitKg      MeasureUnit = "kg"
	MeasureUnitTonne   MeasureUnit = "t"
	MeasureUnitPercent MeasureUnit = "%" // ratios only, never a Config value
)

// MeasureValue is one measure over one root, or summed over many.
type MeasureValue struct {
	Key, Label string
	Unit       MeasureUnit
	Value      float64
	// Defined is false for a ratio over a zero denominator.
	Defined bool
	// Slices split a `by` measure: catalog order, keys the catalog lacks last.
	Slices []MeasureSlice
}

// MeasureSlice is one value of a `by` field. Palette is a palette name, empty when
// the catalog gives none.
type MeasureSlice struct {
	Key, Label, Palette string
	Value, Share        float64
	// Rest marks the remainder of the `of` measure, which no catalog value owns.
	Rest bool
}

// MeasureProgress is "Done/Total Label" for one member.
type MeasureProgress struct {
	Done, Total float64
	Label       string
}

// MeasureSplit is a `by` measure's catalog (legend order and colors) and the nouns of its values.
type MeasureSplit struct {
	Rows []CatalogBreakdownRow
	Noun *EntityLabel // nil when the binding names none
	// Rest labels the remainder entry the measure's slices end with, "" when it has none.
	Rest string
}

type MeasureLayout struct {
	Key, Label string
	Split      *MeasureSplit // nil for a measure that does not split
}

// MeasurePlan lays out the shown measures in show order. A blank or undeclared key is
// skipped, as measureSet.values skips it, so columns stay aligned with the values. The
// split flag lives here because a split measure over an empty window has no slices.
func MeasurePlan(cfg OrgConfig, show []string) []MeasureLayout {
	if cfg.Stream == nil {
		return nil
	}
	var plan []MeasureLayout
	for _, key := range show {
		key = strings.TrimSpace(key)
		m, ok := cfg.Stream.Measures[key]
		if key == "" || !ok {
			continue
		}
		layout := MeasureLayout{Key: key, Label: strings.TrimSpace(m.Label)}
		if split, ok := measureCatalog(cfg, key); ok {
			layout.Split = &split
		}
		plan = append(plan, layout)
	}
	return plan
}

func measureCatalog(cfg OrgConfig, key string) (MeasureSplit, bool) {
	if cfg.Stream == nil {
		return MeasureSplit{}, false
	}
	m, ok := cfg.Stream.Measures[key]
	by := strings.TrimSpace(m.By)
	if !ok || by == "" {
		return MeasureSplit{}, false
	}
	kind, _, err := measureSubject(m)
	if err != nil {
		return MeasureSplit{}, false
	}
	split := MeasureSplit{Rows: CatalogBreakdown(cfg, kind, by), Noun: CatalogNoun(cfg, kind, by)}
	if strings.TrimSpace(m.Of) != "" && m.Rest != nil {
		split.Rest = strings.TrimSpace(m.Rest.Label)
	}
	return split, true
}

// measureSubject is the kind a sum or count reads and, for a sum, the field.
func measureSubject(m StreamMeasure) (kind, field string, err error) {
	if strings.TrimSpace(m.Sum) != "" {
		return parseMeasureSum(m.Sum)
	}
	kind, err = parseMeasureCount(m.Count)
	return kind, "", err
}

// measureJoin is the ref through which entities of kind belong to a root.
type measureJoin struct{ kind, via string }

type measureSplitCell struct {
	field string
	rows  []CatalogBreakdownRow
}

// measureCell is one figure a row computes. A ratio has no cell: it divides two.
type measureCell struct {
	// join is nil when the cell reads the root entity itself.
	join  *measureJoin
	field string // summed field; "" counts
	where *compiledExpr
	by    *measureSplitCell
	expr  *compiledExpr
	// refs feed $refs of an expr cell, and refKinds names the kinds they hold.
	refs     []measureJoin
	refKinds []string
}

type measureDef struct {
	key, label string
	unit       MeasureUnit
	cell       int
	// num and den are set for a ratio, and only then.
	num, den *measureDef
	// of and rest are set for a split measure that shares out another measure.
	of   *measureDef
	rest string
}

func (d *measureDef) isRatio() bool { return d.num != nil }

type measureSet struct {
	root   string
	defs   map[string]*measureDef
	cells  []*measureCell
	active []int
	// progNum and progDen are card.items.progress, evaluated per member.
	progNum, progDen *measureDef
}

// measureRow holds one root's cell values, indexed like measureSet.cells. Only cells
// the set was narrowed to by need are filled.
type measureRow []cellValue

type cellValue struct {
	total float64
	by    map[string]float64
}

func (v *cellValue) add(o cellValue) {
	v.total += o.total
	for k, n := range o.by {
		if v.by == nil {
			v.by = map[string]float64{}
		}
		v.by[k] += n
	}
}

const factDefPrefix = "$" // outside a measure key, so a fact operand never collides with one

// compileMeasures compiles every expression of stream.measures and card.items.progress
// once. It returns an empty set when the stream declares nothing to measure.
func compileMeasures(cfg OrgConfig) (*measureSet, error) {
	ms := &measureSet{defs: map[string]*measureDef{}}
	if !streamUsesNamedMeasures(cfg) {
		return ms, nil
	}
	root, err := resolveStreamMeasureRoot(cfg)
	if err != nil {
		return nil, err
	}
	ms.root = root
	c := &measureCompiler{cfg: cfg, ms: ms}
	keys := sortedKeys(cfg.Stream.Measures)
	for _, key := range keys {
		m := cfg.Stream.Measures[key]
		if strings.TrimSpace(m.Ratio) != "" {
			continue
		}
		def, err := c.base(key, m)
		if err != nil {
			return nil, err
		}
		ms.defs[key] = def
	}
	for _, key := range keys {
		m := cfg.Stream.Measures[key]
		if of := strings.TrimSpace(m.Of); of != "" {
			def := ms.defs[key]
			def.of = ms.defs[of]
			if m.Rest != nil {
				def.rest = strings.TrimSpace(m.Rest.Label)
			}
		}
		if strings.TrimSpace(m.Ratio) == "" {
			continue
		}
		path := "stream.measures." + key
		num, den, err := c.operands(path+".ratio", m.Ratio)
		if err != nil {
			return nil, err
		}
		ms.defs[key] = &measureDef{key: key, label: strings.TrimSpace(m.Label), num: num, den: den}
	}
	if card := cfg.Stream.Card; card != nil && card.Items != nil && strings.TrimSpace(card.Items.Progress) != "" {
		num, den, err := c.operands("stream.card.items.progress", card.Items.Progress)
		if err != nil {
			return nil, err
		}
		ms.progNum, ms.progDen = num, den
	}
	return ms, nil
}

type measureCompiler struct {
	cfg OrgConfig
	ms  *measureSet
}

func (c *measureCompiler) base(key string, m StreamMeasure) (*measureDef, error) {
	path := "stream.measures." + key
	cell := &measureCell{}
	var err error
	if strings.TrimSpace(m.Expr) != "" {
		err = c.exprCell(path, m, cell)
	} else {
		err = c.joinedCell(path, key, m, cell)
	}
	if err != nil {
		return nil, err
	}
	return &measureDef{
		key: key, label: strings.TrimSpace(m.Label), unit: measureUnit(m.Unit), cell: c.ms.addCell(cell),
	}, nil
}

func measureUnit(unit string) MeasureUnit {
	switch strings.TrimSpace(unit) {
	case string(MeasureUnitKg):
		return MeasureUnitKg
	case string(MeasureUnitTonne):
		return MeasureUnitTonne
	}
	return ""
}

func (ms *measureSet) addCell(cell *measureCell) int {
	ms.cells = append(ms.cells, cell)
	return len(ms.cells) - 1
}

// joinedCell fills a sum or count over the root itself or over the entities that
// reference it.
func (c *measureCompiler) joinedCell(path, key string, m StreamMeasure, cell *measureCell) error {
	kind, field, err := measureSubject(m)
	if err != nil {
		return fmt.Errorf("org: %s: %w", path, err)
	}
	cell.field = field
	if kind != c.ms.root {
		via, err := c.cfg.Domain.JoinVia(kind, c.ms.root, m.Via)
		if err != nil {
			return fmt.Errorf("org: %s: %w", path, err)
		}
		cell.join = &measureJoin{kind: kind, via: via}
	}
	if strings.TrimSpace(m.Where) != "" {
		where, err := compileExpr(m.Where, nil)
		if err != nil {
			return fmt.Errorf("org: %s.where: %w", path, err)
		}
		cell.where = where
	}
	if split, ok := measureCatalog(c.cfg, key); ok {
		cell.by = &measureSplitCell{field: strings.TrimSpace(m.By), rows: split.Rows}
	}
	return nil
}

// exprCell compiles the escape hatch: one root's facts as `$`, `$id`, and `$refs.<kind>`
// for the entities that reference the root. No `$domain`, so no unindexed scan.
func (c *measureCompiler) exprCell(path string, m StreamMeasure, cell *measureCell) error {
	stripped := quotedLiteralRE.ReplaceAllString(m.Expr, "''")
	for _, read := range refsReadRE.FindAllStringSubmatch(stripped, -1) {
		kind := read[1]
		if containsString(cell.refKinds, kind) {
			continue
		}
		cell.refKinds = append(cell.refKinds, kind)
		for _, field := range c.cfg.Domain.Entities[kind].refsTo(c.ms.root) {
			cell.refs = append(cell.refs, measureJoin{kind: kind, via: field})
		}
	}
	compiled, err := compileExpr(m.Expr, nil)
	if err != nil {
		return fmt.Errorf("org: %s.expr: %w", path, err)
	}
	cell.expr = compiled
	return nil
}

// operands parses "a / b". Each operand is a measure key or a fact of the root.
func (c *measureCompiler) operands(path, spec string) (num, den *measureDef, err error) {
	a, b, err := splitSlashOperands(spec)
	if err != nil {
		return nil, nil, fmt.Errorf("org: %s: %w", path, err)
	}
	return c.operand(a), c.operand(b), nil
}

func (c *measureCompiler) operand(token string) *measureDef {
	if def, ok := c.ms.defs[token]; ok {
		return def
	}
	key := factDefPrefix + token
	if def, ok := c.ms.defs[key]; ok {
		return def
	}
	def := &measureDef{key: key, label: token, cell: c.ms.addCell(&measureCell{field: token})}
	c.ms.defs[key] = def
	return def
}

// need narrows the set to the cells the keys read, so a row computes no more.
func (ms *measureSet) need(keys ...string) *measureSet {
	out := *ms
	seen := map[int]bool{}
	out.active = nil
	add := func(d *measureDef) {
		if d == nil {
			return
		}
		cells := []int{d.cell}
		if d.isRatio() {
			cells = []int{d.num.cell, d.den.cell}
		}
		for _, i := range cells {
			if !seen[i] {
				seen[i] = true
				out.active = append(out.active, i)
			}
		}
	}
	for _, key := range keys {
		def := ms.defs[key]
		add(def)
		if def != nil {
			add(def.of)
		}
	}
	sort.Ints(out.active)
	return &out
}

// progressKeys are the defs card.items.progress reads, for need.
func (ms *measureSet) progressKeys() []string {
	if ms.progNum == nil {
		return nil
	}
	return []string{ms.progNum.key, ms.progDen.key}
}

// joins are the refs a row reads beyond the root itself: what a projection that loads
// records must load, and nothing else.
func (ms *measureSet) joins() []measureJoin {
	var out []measureJoin
	seen := map[measureJoin]bool{}
	add := func(j measureJoin) {
		if !seen[j] {
			seen[j] = true
			out = append(out, j)
		}
	}
	for _, i := range ms.active {
		cell := ms.cells[i]
		if cell.join != nil {
			add(*cell.join)
		}
		for _, j := range cell.refs {
			add(j)
		}
	}
	return out
}

// row evaluates the active cells for one root. It never errors: a failing where
// excludes the entity, and a failing or non-numeric expr or field counts as 0.
// Rows are evaluated serially because an expr cell re-binds its variables in place.
func (ms *measureSet) row(ev *exprDomain, rootID string) measureRow {
	row := make(measureRow, len(ms.cells))
	for _, i := range ms.active {
		row[i] = ms.cells[i].eval(ev, ms.root, rootID)
	}
	return row
}

func (c *measureCell) eval(ev *exprDomain, root, rootID string) cellValue {
	if c.expr != nil {
		return c.evalExpr(ev, root, rootID)
	}
	var out cellValue
	add := func(facts map[string]any) {
		if c.where != nil {
			if keep, err := c.where.eval(facts); err != nil || !truthy(keep) {
				return
			}
		}
		amount := 1.0
		if c.field != "" {
			amount, _ = floatFromAny(facts[c.field])
		}
		out.total += amount
		if c.by != nil {
			if key := measureKeyOf(facts[c.by.field]); key != "" {
				if out.by == nil {
					out.by = map[string]float64{}
				}
				out.by[key] += amount
			}
		}
	}
	if c.join == nil {
		if facts, ok := ev.Entities[root][rootID]; ok {
			add(facts)
		}
		return out
	}
	entities := ev.Entities[c.join.kind]
	for _, id := range ev.idsByEntityFieldValue(c.join.kind, c.join.via, rootID) {
		if facts, ok := entities[id]; ok {
			add(facts)
		}
	}
	return out
}

func (c *measureCell) evalExpr(ev *exprDomain, root, rootID string) cellValue {
	refs := make(map[string]any, len(c.refKinds))
	for _, kind := range c.refKinds {
		refs[kind] = []any{}
	}
	seen := map[string]bool{}
	for _, j := range c.refs {
		for _, id := range ev.idsByEntityFieldValue(j.kind, j.via, rootID) {
			if k := j.kind + "\x00" + id; !seen[k] {
				seen[k] = true
				if facts, ok := ev.Entities[j.kind][id]; ok {
					refs[j.kind] = append(refs[j.kind].([]any), facts)
				}
			}
		}
	}
	if err := c.expr.rebind(ExprBindings{"id": rootID, "refs": refs}); err != nil {
		return cellValue{}
	}
	value, err := c.expr.eval(ev.Entities[root][rootID])
	if err != nil {
		return cellValue{}
	}
	total, _ := floatFromAny(value)
	return cellValue{total: total}
}

func measureKeyOf(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(t)
	}
	if name, ok := fileName(v); ok {
		return name
	}
	return fmt.Sprint(v)
}

// sum adds rows cell by cell. A ratio over the sum is not the sum of ratios.
func (ms *measureSet) sum(rows []measureRow) measureRow {
	out := make(measureRow, len(ms.cells))
	for _, row := range rows {
		for _, i := range ms.active {
			out[i].add(row[i])
		}
	}
	return out
}

// values reads the keys' figures out of a row.
func (ms *measureSet) values(r measureRow, keys []string) []MeasureValue {
	out := make([]MeasureValue, 0, len(keys))
	for _, key := range keys {
		def := ms.defs[key]
		if def == nil {
			continue
		}
		mv := MeasureValue{Key: key, Label: def.label, Unit: def.unit, Defined: true}
		if def.isRatio() {
			den := r[def.den.cell].total
			mv.Unit, mv.Defined = MeasureUnitPercent, den != 0
			if mv.Defined {
				mv.Value = r[def.num.cell].total / den
			}
		} else {
			cell := r[def.cell]
			mv.Value = cell.total
			den := cell.total
			if def.of != nil {
				den = math.Max(r[def.of.cell].total, cell.total)
			}
			mv.Slices = ms.cells[def.cell].slices(cell, den, def.rest)
		}
		out = append(out, mv)
	}
	return out
}

// slices lists the non-zero values of a `by` field: catalog order, then keys the
// catalog lacks alphabetically. Shares are fractions of den; a non-empty rest labels a
// final slice for what the values leave of den.
func (c *measureCell) slices(v cellValue, den float64, rest string) []MeasureSlice {
	if c.by == nil || len(v.by) == 0 {
		return nil
	}
	share := func(n float64) float64 {
		if den == 0 {
			return 0
		}
		return n / den
	}
	var out []MeasureSlice
	known := map[string]bool{}
	for _, row := range c.by.rows {
		known[row.Key] = true
		if n := v.by[row.Key]; n != 0 {
			out = append(out, MeasureSlice{Key: row.Key, Label: row.Label, Palette: row.Palette, Value: n, Share: share(n)})
		}
	}
	var unknown []string
	for key, n := range v.by {
		if !known[key] && n != 0 {
			unknown = append(unknown, key)
		}
	}
	sort.Strings(unknown)
	for _, key := range unknown {
		out = append(out, MeasureSlice{Key: key, Label: key, Value: v.by[key], Share: share(v.by[key])})
	}
	if left := den - v.total; rest != "" && left > 0 {
		out = append(out, MeasureSlice{Label: rest, Value: left, Share: share(left), Rest: true})
	}
	return out
}

// progress is card.items.progress for one member's row.
func (ms *measureSet) progress(r measureRow) (MeasureProgress, bool) {
	if ms.progNum == nil {
		return MeasureProgress{}, false
	}
	p := ms.fraction(r, ms.progNum, ms.progDen)
	return p, p.Total > 0
}

func (ms *measureSet) fraction(r measureRow, num, den *measureDef) MeasureProgress {
	return MeasureProgress{Done: r[num.cell].total, Total: r[den.cell].total, Label: num.label}
}

// addFraction registers an "a / b" operand pair after compileMeasures; it must run
// before need, which narrows the set to the cells already known.
func (ms *measureSet) addFraction(cfg OrgConfig, path, spec string) (num, den *measureDef, err error) {
	return (&measureCompiler{cfg: cfg, ms: ms}).operands(path, spec)
}

// measureRoots is how a Job's instance reaches the measure root: it is the root
// (self), or the root entities are the members of step.
type measureRoots struct {
	self bool
	step StreamStep
}

// measureRootPath resolves, from stream.steps and stream.instance only, how a Job
// instance maps onto root entities, so no plant Job is named in Go.
func measureRootPath(cfg OrgConfig, root, jobID string) (measureRoots, error) {
	fail := fmt.Errorf("org: job %q has no path to measure root %q", jobID, root)
	if cfg.Stream == nil {
		return measureRoots{}, fail
	}
	eachRoot := func(step StreamStep) bool {
		return step.Each != nil && strings.TrimSpace(step.Each.Kind) == root
	}
	for _, step := range cfg.Stream.Steps {
		if step.Job == jobID && eachRoot(step) {
			return measureRoots{self: true}, nil
		}
	}
	if jobID != cfg.Stream.Instance.Job {
		return measureRoots{}, fail
	}
	if strings.TrimSpace(cfg.Stream.Instance.Entity) == root {
		return measureRoots{self: true}, nil
	}
	var found []StreamStep
	for _, step := range cfg.Stream.Steps {
		if !eachRoot(step) {
			continue
		}
		if cfg.Stream.Card != nil && cfg.Stream.Card.Items != nil && step.Job == strings.TrimSpace(cfg.Stream.Card.Items.Step) {
			return measureRoots{step: step}, nil
		}
		found = append(found, step)
	}
	switch len(found) {
	case 0:
		return measureRoots{}, fail
	case 1:
		return measureRoots{step: found[0]}, nil
	}
	return measureRoots{}, fmt.Errorf("org: job %q reaches measure root %q through several each steps; name one in stream.card.items.step", jobID, root)
}

// jobInstanceRow is the Task's instance as measure input; false when it has no
// instance yet or its Job has no path to the root. Members are summed as Act now does.
func (ms *measureSet) jobInstanceRow(cfg OrgConfig, ev *exprDomain, jobID, instanceID string) (measureRow, bool) {
	if instanceID == "" {
		return nil, false
	}
	path, err := measureRootPath(cfg, ms.root, jobID)
	if err != nil {
		return nil, false
	}
	if path.self {
		return ms.row(ev, instanceID), true
	}
	var rows []measureRow
	for _, id := range resolveStreamMembers(cfg, ev, instanceID).eachIDs(path.step) {
		rows = append(rows, ms.row(ev, id))
	}
	return ms.sum(rows), true
}
