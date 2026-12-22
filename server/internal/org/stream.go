package org

import (
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/blues/jsonata-go"
	"gopkg.in/yaml.v3"
)

// Reserved /app path segments that must not be used as stream keys.
var reservedStreamKeys = map[string]struct{}{
	"i":   {},
	"new": {},
}

var streamKeySlug = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

// StreamConfig is the Org Config stream section for /my presentation and
// instance scoping (ADR-0014).
type StreamConfig struct {
	Key             string                   `json:"key" yaml:"key"`
	Title           string                   `json:"title" yaml:"title"`
	Description     string                   `json:"description,omitempty" yaml:"description,omitempty"`
	CategorySlug    string                   `json:"categorySlug,omitempty" yaml:"categorySlug,omitempty"`
	SubCategorySlug string                   `json:"subCategorySlug,omitempty" yaml:"subCategorySlug,omitempty"`
	Instance        StreamInstance           `json:"instance" yaml:"instance"`
	Steps           []StreamStep             `json:"steps" yaml:"steps"`
	Measures        map[string]StreamMeasure `json:"measures,omitempty" yaml:"measures,omitempty"`
	Card            *StreamCard              `json:"card,omitempty" yaml:"card,omitempty"`
	History         *StreamHistory           `json:"history,omitempty" yaml:"history,omitempty"`
	// Materials is what the stream is about; empty means it fits every material (ADR-0026).
	Materials []string `json:"materials,omitempty" yaml:"materials,omitempty"`
	// Outcomes are the ways onSubmit.close may end an instance before its work is finished.
	Outcomes map[string]StreamOutcome `json:"outcomes,omitempty" yaml:"outcomes,omitempty"`
}

// StreamOutcome is one named stream.outcomes entry.
type StreamOutcome struct {
	Label string `json:"label" yaml:"label"`
}

// OutcomeLabel falls back to the key: the Config may have dropped an outcome that closed work
// still names.
func (s *StreamConfig) OutcomeLabel(key string) string {
	if s == nil {
		return key
	}
	return cmp.Or(strings.TrimSpace(s.Outcomes[key].Label), key)
}

// StreamMeasure is one named stream.measures entry (ADR-0022).
type StreamMeasure struct {
	Label string `json:"label" yaml:"label"`
	Sum   string `json:"sum,omitempty" yaml:"sum,omitempty"`
	Count string `json:"count,omitempty" yaml:"count,omitempty"`
	Via   string `json:"via,omitempty" yaml:"via,omitempty"`
	Where string `json:"where,omitempty" yaml:"where,omitempty"`
	By    string `json:"by,omitempty" yaml:"by,omitempty"`
	Ratio string `json:"ratio,omitempty" yaml:"ratio,omitempty"`
	Unit  string `json:"unit,omitempty" yaml:"unit,omitempty"`
	Expr  string `json:"expr,omitempty" yaml:"expr,omitempty"`
	// Of makes a `by` measure's shares fractions of another measure, and Rest labels
	// the part of that measure the split leaves out.
	Of   string             `json:"of,omitempty" yaml:"of,omitempty"`
	Rest *StreamMeasureRest `json:"rest,omitempty" yaml:"rest,omitempty"`
}

// StreamMeasureRest names the remainder slice of a `by` measure that sets `of`.
type StreamMeasureRest struct {
	Label string `json:"label" yaml:"label"`
}

// StreamCard is stream.card (Act now totals + each-step items; ADR-0022).
type StreamCard struct {
	Show  []string         `json:"show,omitempty" yaml:"show,omitempty"`
	Items *StreamCardItems `json:"items,omitempty" yaml:"items,omitempty"`
}

// StreamCardItems names the each step listed on the card and its progress ratio.
type StreamCardItems struct {
	Step     string `json:"step" yaml:"step"`
	Progress string `json:"progress" yaml:"progress"`
}

// StreamHistory is the optional stream.history block (ADR-0020 read-side filter).
type StreamHistory struct {
	Entity     string        `json:"entity" yaml:"entity"`
	ClosedWhen string        `json:"closedWhen" yaml:"closedWhen"`
	Show       []string      `json:"show,omitempty" yaml:"show,omitempty"`
	Views      *HistoryViews `json:"views,omitempty" yaml:"views,omitempty"`
	// Related / Measures / Ratios / Zoom: retired (ADR-0022); kept so authored keys unmarshal then reject.
	Related  []string         `json:"related,omitempty" yaml:"related,omitempty" retired:"true"`
	Measures []HistoryMeasure `json:"measures,omitempty" yaml:"measures,omitempty" retired:"true"`
	Ratios   []HistoryRatio   `json:"ratios,omitempty" yaml:"ratios,omitempty" retired:"true"`
	Zoom     []HistoryZoom    `json:"zoom,omitempty" yaml:"zoom,omitempty" retired:"true"`
}

// HistoryViews is stream.history.views (rows|totals; ADR-0022).
type HistoryViews struct {
	Rows   *HistoryView `json:"rows,omitempty" yaml:"rows,omitempty"`
	Totals *HistoryView `json:"totals,omitempty" yaml:"totals,omitempty"`
}

// HistoryView is one History view with a Config label.
type HistoryView struct {
	Label string `json:"label" yaml:"label"`
}

// HistoryMeasure is one summed History measure (optionally broken down by key).
type HistoryMeasure struct {
	Label string `json:"label" yaml:"label"`
	Expr  string `json:"expr" yaml:"expr"`
	Over  string `json:"over,omitempty" yaml:"over,omitempty"`
	By    string `json:"by,omitempty" yaml:"by,omitempty"`
	Unit  string `json:"unit,omitempty" yaml:"unit,omitempty"`
}

// HistoryRatio is Of/Over after group sums; labels name measures.
type HistoryRatio struct {
	Label string `json:"label" yaml:"label"`
	Of    string `json:"of" yaml:"of"`
	Over  string `json:"over" yaml:"over"`
}

// HistoryZoom is one authored History zoom. Key is Config data (not platform law).
// Grouping is by groupBy expr, or by (entity|day|range); drill names the next zoom key.
type HistoryZoom struct {
	Key     string `json:"key" yaml:"key"`
	By      string `json:"by,omitempty" yaml:"by,omitempty"`
	Title   string `json:"title,omitempty" yaml:"title,omitempty"`
	GroupBy string `json:"groupBy,omitempty" yaml:"groupBy,omitempty"`
	Drill   string `json:"drill,omitempty" yaml:"drill,omitempty"`
}

// streamForAnchor builds a minimal required stream section for synthetic Configs.
func streamForAnchor(key, title, job string) *StreamConfig {
	return &StreamConfig{
		Key:      key,
		Title:    title,
		Instance: StreamInstance{Job: job},
		Steps:    []StreamStep{{Job: job}},
	}
}

// StreamInstance names the anchor Job whose instances are Org stream instances,
// and the kind whose entity ids they are (ADR-0022).
type StreamInstance struct {
	Job    string `json:"job" yaml:"job"`
	Entity string `json:"entity,omitempty" yaml:"entity,omitempty"`
}

// StreamStep is one timeline step: a Job, optionally repeated via each.
type StreamStep struct {
	Job  string      `json:"job" yaml:"job"`
	Each *StreamEach `json:"each,omitempty" yaml:"each,omitempty"`
}

// StreamEach selects the entities of Kind that reference the stream instance's
// entity; Via names the ref when Kind has several to it (ADR-0022).
type StreamEach struct {
	Kind string `json:"kind" yaml:"kind"`
	Via  string `json:"via,omitempty" yaml:"via,omitempty"`
}

const streamEachShape = "each is a kind or {kind, via} (ADR-0022)"

func streamEachKeyError(key string) error {
	return fmt.Errorf("each.%s is not a key: %s", key, streamEachShape)
}

// UnmarshalYAML accepts `each: lot` or `each: {kind, via}`.
func (e *StreamEach) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		*e = StreamEach{Kind: n.Value}
		return nil
	case yaml.MappingNode:
		var out StreamEach
		for i := 0; i+1 < len(n.Content); i += 2 {
			key, val := n.Content[i].Value, n.Content[i+1]
			switch key {
			case "kind":
				out.Kind = val.Value
			case "via":
				out.Via = val.Value
			default:
				return streamEachKeyError(key)
			}
		}
		*e = out
		return nil
	}
	return fmt.Errorf("%s", streamEachShape)
}

// UnmarshalJSON accepts the same two forms as UnmarshalYAML.
func (e *StreamEach) UnmarshalJSON(b []byte) error {
	var kind string
	if err := json.Unmarshal(b, &kind); err == nil {
		*e = StreamEach{Kind: kind}
		return nil
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return fmt.Errorf("%s", streamEachShape)
	}
	for key := range raw {
		if key != "kind" && key != "via" {
			return streamEachKeyError(key)
		}
	}
	type plain StreamEach
	var out plain
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	*e = StreamEach(out)
	return nil
}

// ValidateStreamConfig checks the required stream section (§3).
func ValidateStreamConfig(cfg OrgConfig) error {
	if cfg.Stream == nil {
		return fmt.Errorf("org: stream is required")
	}
	s := cfg.Stream
	key := strings.TrimSpace(s.Key)
	if key == "" {
		return fmt.Errorf("org: stream.key is required")
	}
	if !streamKeySlug.MatchString(key) {
		return fmt.Errorf("org: stream.key %q must be a slug", key)
	}
	if _, reserved := reservedStreamKeys[key]; reserved {
		return fmt.Errorf("org: stream.key %q is reserved", key)
	}
	if strings.TrimSpace(s.Title) == "" {
		return fmt.Errorf("org: stream.title is required")
	}
	if err := validateStreamMaterials(s.Materials); err != nil {
		return err
	}
	if err := validateStreamOutcomes(s.Outcomes); err != nil {
		return err
	}
	anchor := strings.TrimSpace(s.Instance.Job)
	if anchor == "" {
		return fmt.Errorf("org: stream.instance.job is required")
	}

	if len(s.Steps) == 0 {
		return fmt.Errorf("org: stream.steps is required")
	}
	if err := validateStreamInstanceEntity(cfg); err != nil {
		return err
	}

	anchorInSteps := false
	for i, step := range s.Steps {
		jobID := strings.TrimSpace(step.Job)
		if jobID == "" {
			return fmt.Errorf("org: stream.steps[%d].job is required", i)
		}
		jobVal, ok := cfg.Jobs.Get(jobID)
		if !ok {
			return fmt.Errorf("org: stream.steps[%d].job %q not found", i, jobID)
		}
		job, ok := AsJob(jobVal)
		if !ok {
			return fmt.Errorf("org: stream.steps[%d].job %q not found", i, jobID)
		}
		if jobID == anchor {
			anchorInSteps = true
			if !job.Repeatable {
				return fmt.Errorf("org: stream.instance.job %q must be repeatable", anchor)
			}
		}
		if step.Each != nil {
			if err := validateStreamEach(cfg, i, step.Each); err != nil {
				return err
			}
			if err := validateJobSeedField(jobID, job); err != nil {
				return err
			}
		}
	}
	if !anchorInSteps {
		return fmt.Errorf("org: stream.instance.job %q must appear in stream.steps", anchor)
	}

	anchorVal, ok := cfg.Jobs.Get(anchor)
	if !ok {
		return fmt.Errorf("org: stream.instance.job %q not found", anchor)
	}
	anchorJob, ok := AsJob(anchorVal)
	if !ok {
		return fmt.Errorf("org: stream.instance.job %q not found", anchor)
	}
	if !anchorJob.Repeatable {
		return fmt.Errorf("org: stream.instance.job %q must be repeatable", anchor)
	}
	if err := validateStreamHistory(cfg); err != nil {
		return err
	}
	if err := validateStreamMeasures(cfg); err != nil {
		return err
	}
	return validateStreamCard(cfg)
}

func validateStreamMaterials(materials []string) error {
	seen := map[string]bool{}
	for i, material := range materials {
		if strings.TrimSpace(material) == "" {
			return fmt.Errorf("org: stream.materials[%d] is blank", i)
		}
		if !streamKeySlug.MatchString(material) {
			return fmt.Errorf("org: stream.materials[%d] %q must be a slug", i, material)
		}
		if seen[material] {
			return fmt.Errorf("org: stream.materials[%d] %q is listed twice", i, material)
		}
		seen[material] = true
	}
	return nil
}

func validateStreamHistory(cfg OrgConfig) error {
	if cfg.Stream == nil || cfg.Stream.History == nil {
		return nil
	}
	h := cfg.Stream.History
	kinds := EntityKindsFromConfig(cfg)
	entity := strings.TrimSpace(h.Entity)
	if entity == "" {
		return fmt.Errorf("org: stream.history.entity is required")
	}
	if kinds == nil {
		return fmt.Errorf("org: stream.history.entity %q not in domain.entities", entity)
	}
	if _, ok := kinds[entity]; !ok {
		return fmt.Errorf("org: stream.history.entity %q not in domain.entities", entity)
	}
	closedWhen := strings.TrimSpace(h.ClosedWhen)
	if closedWhen == "" {
		return fmt.Errorf("org: stream.history.closedWhen is required")
	}
	if err := validateExprVariables("stream.history.closedWhen", closedWhen, nil); err != nil {
		return err
	}
	if err := rejectRetiredHistoryKeys(h); err != nil {
		return err
	}
	return validateStreamHistoryShowViews(cfg, h)
}

func rejectRetiredHistoryKeys(h *StreamHistory) error {
	if len(h.Related) > 0 {
		return fmt.Errorf("org: stream.history.related is retired (ADR-0022)")
	}
	if len(h.Measures) > 0 {
		return fmt.Errorf("org: stream.history.measures is retired (ADR-0022)")
	}
	if len(h.Ratios) > 0 {
		return fmt.Errorf("org: stream.history.ratios is retired (ADR-0022)")
	}
	if len(h.Zoom) > 0 {
		return fmt.Errorf("org: stream.history.zoom is retired (ADR-0022)")
	}
	return nil
}

func historyHasViews(h *StreamHistory) bool {
	return h != nil && h.Views != nil && (h.Views.Rows != nil || h.Views.Totals != nil)
}

func validateStreamHistoryShowViews(cfg OrgConfig, h *StreamHistory) error {
	if len(h.Show) == 0 {
		return fmt.Errorf("org: stream.history.show is required")
	}
	if !historyHasViews(h) {
		return fmt.Errorf("org: stream.history.views must set rows and/or totals")
	}
	for i, raw := range h.Show {
		key := strings.TrimSpace(raw)
		if key == "" {
			return fmt.Errorf("org: stream.history.show[%d] is required", i)
		}
		if _, ok := cfg.Stream.Measures[key]; !ok {
			return fmt.Errorf("org: stream.history.show[%d] %q is not a stream.measures key", i, key)
		}
	}
	if h.Views.Rows != nil && strings.TrimSpace(h.Views.Rows.Label) == "" {
		return fmt.Errorf("org: stream.history.views.rows.label is required")
	}
	if h.Views.Totals != nil && strings.TrimSpace(h.Views.Totals.Label) == "" {
		return fmt.Errorf("org: stream.history.views.totals.label is required")
	}
	return nil
}

var streamMeasureExprVars = []string{"id", "refs"}

var (
	refsReadRE = regexp.MustCompile(`\$refs\s*\.\s*([A-Za-z_]\w*)`)
	refsAnyRE  = regexp.MustCompile(`\$refs\b`)
)

// validateExprRefs requires every `$refs` read to be `$refs.<kind>` for a kind that
// references the root; a bare `$refs` would bind kinds no load covers.
func validateExprRefs(cfg OrgConfig, path, expr, root string) error {
	stripped := quotedLiteralRE.ReplaceAllString(expr, "''")
	reads := refsReadRE.FindAllStringSubmatch(stripped, -1)
	if len(refsAnyRE.FindAllString(stripped, -1)) != len(reads) {
		return fmt.Errorf("org: %s: $refs must be read as $refs.<kind>", path)
	}
	for _, read := range reads {
		kind := read[1]
		if _, ok := cfg.Domain.Entities[kind]; !ok {
			return fmt.Errorf("org: %s: $refs.%s: kind %q not in domain.entities", path, kind, kind)
		}
		if len(cfg.Domain.Entities[kind].refsTo(root)) == 0 {
			return fmt.Errorf("org: %s: $refs.%s: %q declares no ref to %q (domain.entities.%s.refs)", path, kind, kind, root, kind)
		}
	}
	return nil
}

func streamUsesNamedMeasures(cfg OrgConfig) bool {
	s := cfg.Stream
	if s == nil {
		return false
	}
	if len(s.Measures) > 0 || s.Card != nil {
		return true
	}
	return s.History != nil && (len(s.History.Show) > 0 || s.History.Views != nil)
}

// resolveStreamMeasureRoot returns history.entity and/or card.items each-kind (ADR-0022).
func resolveStreamMeasureRoot(cfg OrgConfig) (string, error) {
	var fromHistory, fromCard string
	histSet := cfg.Stream.History != nil
	if histSet {
		fromHistory = strings.TrimSpace(cfg.Stream.History.Entity)
	}
	cardItems := cfg.Stream.Card != nil && cfg.Stream.Card.Items != nil
	if cardItems {
		stepJob := strings.TrimSpace(cfg.Stream.Card.Items.Step)
		for _, step := range cfg.Stream.Steps {
			if strings.TrimSpace(step.Job) != stepJob {
				continue
			}
			if step.Each == nil {
				return "", fmt.Errorf("org: stream measure root: card.items.step %q must name a step with each", stepJob)
			}
			fromCard = strings.TrimSpace(step.Each.Kind)
			break
		}
		if fromCard == "" {
			return "", fmt.Errorf("org: stream measure root: card.items.step %q not found in stream.steps", stepJob)
		}
	}
	switch {
	case histSet && cardItems:
		if fromHistory != fromCard {
			return "", fmt.Errorf("org: stream measure root kind mismatch: history.entity %q and card.items each-kind %q", fromHistory, fromCard)
		}
		return fromHistory, nil
	case histSet:
		return fromHistory, nil
	case cardItems:
		return fromCard, nil
	default:
		return "", fmt.Errorf("org: stream measures/card/history.show require history.entity or card.items.step as root kind")
	}
}

func streamMeasureMode(m StreamMeasure) (string, error) {
	n := 0
	mode := ""
	if strings.TrimSpace(m.Sum) != "" {
		n++
		mode = "sum"
	}
	if strings.TrimSpace(m.Count) != "" {
		n++
		mode = "count"
	}
	if strings.TrimSpace(m.Ratio) != "" {
		n++
		mode = "ratio"
	}
	if strings.TrimSpace(m.Expr) != "" {
		n++
		mode = "expr"
	}
	if n != 1 {
		return "", fmt.Errorf("exactly one of sum, count, ratio, expr is required")
	}
	return mode, nil
}

func parseMeasureSum(sum string) (kind, field string, err error) {
	sum = strings.TrimSpace(sum)
	i := strings.Index(sum, ".")
	if i <= 0 || strings.LastIndex(sum, ".") != i || i == len(sum)-1 {
		return "", "", fmt.Errorf("sum must be kind.field")
	}
	return sum[:i], sum[i+1:], nil
}

func parseMeasureCount(count string) (string, error) {
	count = strings.TrimSpace(count)
	if count == "" || strings.Contains(count, ".") {
		return "", fmt.Errorf("count must be a kind")
	}
	return count, nil
}

func splitSlashOperands(s string) (a, b string, err error) {
	s = strings.TrimSpace(s)
	i := strings.Index(s, "/")
	if i < 0 || strings.LastIndex(s, "/") != i {
		return "", "", fmt.Errorf("must be a / b")
	}
	a, b = strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+1:])
	if a == "" || b == "" {
		return "", "", fmt.Errorf("must be a / b")
	}
	return a, b, nil
}

func kindHasFact(cfg OrgConfig, kind, fact string) bool {
	spec, ok := cfg.Domain.Entities[kind]
	if !ok {
		return false
	}
	for _, name := range spec.factNames() {
		if name == fact {
			return true
		}
	}
	return false
}

func validateStreamMeasureUnit(path, unit string) error {
	switch strings.TrimSpace(unit) {
	case "", "none", "kg", "t":
		return nil
	default:
		return fmt.Errorf("org: %s.unit %q must be kg, t, or none", path, unit)
	}
}

func validateStreamMeasures(cfg OrgConfig) error {
	if !streamUsesNamedMeasures(cfg) {
		return nil
	}
	root, err := resolveStreamMeasureRoot(cfg)
	if err != nil {
		return err
	}
	measures := cfg.Stream.Measures
	modes := map[string]string{}
	for _, key := range sortedKeys(measures) {
		path := "stream.measures." + key
		if strings.TrimSpace(key) == "" {
			return fmt.Errorf("org: stream.measures key is required")
		}
		m := measures[key]
		if strings.TrimSpace(m.Label) == "" {
			return fmt.Errorf("org: %s.label is required", path)
		}
		mode, err := streamMeasureMode(m)
		if err != nil {
			return fmt.Errorf("org: %s: %s", path, err.Error())
		}
		modes[key] = mode
		if err := validateStreamMeasureUnit(path, m.Unit); err != nil {
			return err
		}
		via, where, by := strings.TrimSpace(m.Via), strings.TrimSpace(m.Where), strings.TrimSpace(m.By)
		switch mode {
		case "sum", "count":
			var measureKind string
			if mode == "sum" {
				kind, field, err := parseMeasureSum(m.Sum)
				if err != nil {
					return fmt.Errorf("org: %s.sum: %s", path, err.Error())
				}
				if _, ok := cfg.Domain.Entities[kind]; !ok {
					return fmt.Errorf("org: %s.sum kind %q not in domain.entities", path, kind)
				}
				if !kindHasFact(cfg, kind, field) {
					return fmt.Errorf("org: %s.sum field %q not a fact of %q", path, field, kind)
				}
				measureKind = kind
			} else {
				kind, err := parseMeasureCount(m.Count)
				if err != nil {
					return fmt.Errorf("org: %s.count: %s", path, err.Error())
				}
				if _, ok := cfg.Domain.Entities[kind]; !ok {
					return fmt.Errorf("org: %s.count kind %q not in domain.entities", path, kind)
				}
				measureKind = kind
			}
			if measureKind == root {
				if via != "" {
					return fmt.Errorf("org: %s.via is forbidden when measure kind is the root", path)
				}
			} else if _, err := cfg.Domain.JoinVia(measureKind, root, m.Via); err != nil {
				return fmt.Errorf("org: %s: %w", path, err)
			}
			if where != "" {
				if err := validateExprVariables(path+".where", m.Where, nil); err != nil {
					return err
				}
			}
			if by != "" {
				if _, ok := cfg.Domain.Entities[measureKind].Catalogs[by]; !ok {
					return fmt.Errorf("org: %s.by %q is not catalog-bound on %q", path, by, measureKind)
				}
			}
		case "ratio", "expr":
			if strings.TrimSpace(m.Of) != "" || m.Rest != nil {
				return fmt.Errorf("org: %s.of and .rest need a sum or count measure with by", path)
			}
			if via != "" {
				return fmt.Errorf("org: %s.via is forbidden with %s", path, mode)
			}
			if where != "" {
				return fmt.Errorf("org: %s.where is forbidden with %s", path, mode)
			}
			if by != "" {
				return fmt.Errorf("org: %s.by is forbidden with %s", path, mode)
			}
			if mode == "expr" {
				if err := validateExprVariables(path+".expr", m.Expr, streamMeasureExprVars); err != nil {
					return err
				}
				if err := validateExprRefs(cfg, path+".expr", m.Expr, root); err != nil {
					return err
				}
			}
		}
	}
	for _, key := range sortedKeys(measures) {
		if err := validateMeasureOf(measures, modes, key); err != nil {
			return err
		}
	}
	for _, key := range sortedKeys(measures) {
		if modes[key] != "ratio" {
			continue
		}
		path := "stream.measures." + key
		a, b, err := splitSlashOperands(measures[key].Ratio)
		if err != nil {
			return fmt.Errorf("org: %s.ratio: %s", path, err.Error())
		}
		if err := validateMeasureOperand(cfg, path+".ratio", a, root, modes, false); err != nil {
			return err
		}
		if err := validateMeasureOperand(cfg, path+".ratio", b, root, modes, false); err != nil {
			return err
		}
	}
	return nil
}

// validateMeasureOf vets `of` and `rest` of one measure: the base must be a plain
// figure in the same unit, so the split's shares and remainder are comparable.
func validateMeasureOf(measures map[string]StreamMeasure, modes map[string]string, key string) error {
	m := measures[key]
	of := strings.TrimSpace(m.Of)
	path := "stream.measures." + key
	if of == "" {
		if m.Rest != nil {
			return fmt.Errorf("org: %s.rest requires %s.of", path, path)
		}
		return nil
	}
	if strings.TrimSpace(m.By) == "" {
		return fmt.Errorf("org: %s.of requires by", path)
	}
	base, ok := measures[of]
	if !ok {
		return fmt.Errorf("org: %s.of %q is not a stream.measures key", path, of)
	}
	if of == key || modes[of] == "ratio" || strings.TrimSpace(base.By) != "" {
		return fmt.Errorf("org: %s.of %q must not be a ratio or split measure", path, of)
	}
	if strings.TrimSpace(base.Unit) != strings.TrimSpace(m.Unit) {
		return fmt.Errorf("org: %s.of %q must have the same unit", path, of)
	}
	if m.Rest != nil && strings.TrimSpace(m.Rest.Label) == "" {
		return fmt.Errorf("org: %s.rest.label is required", path)
	}
	return nil
}

// validateMeasureOperand accepts a stream.measures key or a root-kind fact.
// allowRatioMeasure is false for ratio operands (rejects ratio→ratio).
func validateMeasureOperand(cfg OrgConfig, path, operand, root string, modes map[string]string, allowRatioMeasure bool) error {
	if mode, ok := modes[operand]; ok {
		if mode == "ratio" && !allowRatioMeasure {
			return fmt.Errorf("org: %s operand %q must not be a ratio measure", path, operand)
		}
		return nil
	}
	if kindHasFact(cfg, root, operand) {
		return nil
	}
	return fmt.Errorf("org: %s operand %q is not a measure key or root fact", path, operand)
}

func validateStreamCard(cfg OrgConfig) error {
	if cfg.Stream == nil || cfg.Stream.Card == nil {
		return nil
	}
	card := cfg.Stream.Card
	if len(card.Show) == 0 && card.Items == nil {
		return fmt.Errorf("org: stream.card requires show and/or items")
	}
	for i, raw := range card.Show {
		key := strings.TrimSpace(raw)
		if key == "" {
			return fmt.Errorf("org: stream.card.show[%d] is required", i)
		}
		if _, ok := cfg.Stream.Measures[key]; !ok {
			return fmt.Errorf("org: stream.card.show[%d] %q is not a stream.measures key", i, key)
		}
	}
	if card.Items == nil {
		return nil
	}
	stepJob := strings.TrimSpace(card.Items.Step)
	if stepJob == "" {
		return fmt.Errorf("org: stream.card.items.step is required")
	}
	var eachKind string
	found := false
	for _, step := range cfg.Stream.Steps {
		if strings.TrimSpace(step.Job) != stepJob {
			continue
		}
		found = true
		if step.Each == nil {
			return fmt.Errorf("org: stream.card.items.step %q must name a step with each", stepJob)
		}
		eachKind = strings.TrimSpace(step.Each.Kind)
		break
	}
	if !found {
		return fmt.Errorf("org: stream.card.items.step %q not found in stream.steps", stepJob)
	}
	a, b, err := splitSlashOperands(card.Items.Progress)
	if err != nil {
		return fmt.Errorf("org: stream.card.items.progress: %s", err.Error())
	}
	modes := map[string]string{}
	for key, m := range cfg.Stream.Measures {
		mode, modeErr := streamMeasureMode(m)
		if modeErr != nil {
			continue
		}
		modes[key] = mode
	}
	if err := validateCardProgressOperand(cfg, "stream.card.items.progress", a, eachKind, modes); err != nil {
		return err
	}
	return validateCardProgressOperand(cfg, "stream.card.items.progress", b, eachKind, modes)
}

func validateCardProgressOperand(cfg OrgConfig, path, operand, eachKind string, modes map[string]string) error {
	if mode, ok := modes[operand]; ok {
		if mode == "ratio" {
			return fmt.Errorf("org: %s operand %q must not be a ratio measure", path, operand)
		}
		return nil
	}
	if kindHasFact(cfg, eachKind, operand) {
		return nil
	}
	return fmt.Errorf("org: %s operand %q is not a measure key or each-kind fact", path, operand)
}

// validateStreamInstanceEntity checks stream.instance.entity, which each steps
// resolve membership against, so it is required once any step has one.
func validateStreamInstanceEntity(cfg OrgConfig) error {
	entity := cfg.Stream.Instance.Entity
	if entity == "" {
		for _, step := range cfg.Stream.Steps {
			if step.Each != nil {
				return fmt.Errorf("org: stream.instance.entity is required when a step has each")
			}
		}
		return nil
	}
	if _, ok := cfg.Domain.Entities[entity]; !ok {
		return fmt.Errorf("org: stream.instance.entity %q not in domain.entities", entity)
	}
	return nil
}

func validateStreamEach(cfg OrgConfig, stepIdx int, each *StreamEach) error {
	path := fmt.Sprintf("stream.steps[%d].each", stepIdx)
	kind := strings.TrimSpace(each.Kind)
	if kind == "" {
		return fmt.Errorf("org: %s.kind is required", path)
	}
	if _, ok := cfg.Domain.Entities[kind]; !ok {
		return fmt.Errorf("org: %s.kind %q not in domain.entities", path, kind)
	}
	if _, err := cfg.Domain.JoinVia(kind, cfg.Stream.Instance.Entity, each.Via); err != nil {
		return fmt.Errorf("org: %s: %w", path, err)
	}
	return nil
}

func compileCheckExpr(path, expression string) error {
	expression = strings.TrimSpace(expression)
	if expression == "" {
		return fmt.Errorf("%s: empty expression", path)
	}
	if _, err := jsonata.Compile(expression); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
