package org

import (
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
	Entity     string           `json:"entity" yaml:"entity"`
	ClosedWhen string           `json:"closedWhen" yaml:"closedWhen"`
	Show       []string         `json:"show,omitempty" yaml:"show,omitempty"`
	Views      *HistoryViews    `json:"views,omitempty" yaml:"views,omitempty"`
	// Related / Measures / Ratios / Zoom: dual-path until r3-2 rejects them.
	Related  []string         `json:"related,omitempty" yaml:"related,omitempty"`
	Measures []HistoryMeasure `json:"measures,omitempty" yaml:"measures,omitempty"`
	Ratios   []HistoryRatio   `json:"ratios,omitempty" yaml:"ratios,omitempty"`
	Zoom     []HistoryZoom    `json:"zoom,omitempty" yaml:"zoom,omitempty"`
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

var historyMeasureVars = []string{"id", "day", "domain"}
var historyTitleVars = []string{"id", "day", "domain"}

// History zoom grouping modes (platform calendar / entity identity — not plant nouns).
const (
	HistoryZoomByEntity = "entity"
	HistoryZoomByDay    = "day"
	HistoryZoomByRange  = "range"
	historyZoomByGroup  = "groupBy"
)

// HistoryZoomGroupMode returns entity, day, range, or groupBy for z.
func HistoryZoomGroupMode(z HistoryZoom) string {
	if strings.TrimSpace(z.GroupBy) != "" {
		return historyZoomByGroup
	}
	switch strings.TrimSpace(z.By) {
	case "", HistoryZoomByEntity:
		return HistoryZoomByEntity
	case HistoryZoomByDay:
		return HistoryZoomByDay
	case HistoryZoomByRange:
		return HistoryZoomByRange
	default:
		return strings.TrimSpace(z.By)
	}
}

// FindHistoryZoom returns the authored zoom with key, or an error if missing.
func FindHistoryZoom(hist *StreamHistory, zoom string) (HistoryZoom, error) {
	zoom = strings.TrimSpace(zoom)
	if hist == nil {
		return HistoryZoom{}, fmt.Errorf("org: history zoom %q is not configured", zoom)
	}
	if zoom == "" {
		return HistoryZoom{}, fmt.Errorf("org: history zoom is required")
	}
	for _, z := range hist.Zoom {
		if strings.TrimSpace(z.Key) == zoom {
			return z, nil
		}
	}
	return HistoryZoom{}, fmt.Errorf("org: history zoom %q is not configured", zoom)
}

// DefaultHistoryZoomKey prefers a by:range zoom, else the first authored zoom key.
func DefaultHistoryZoomKey(hist *StreamHistory) string {
	if hist == nil || len(hist.Zoom) == 0 {
		return ""
	}
	for _, z := range hist.Zoom {
		if HistoryZoomGroupMode(z) == HistoryZoomByRange {
			return strings.TrimSpace(z.Key)
		}
	}
	return strings.TrimSpace(hist.Zoom[0].Key)
}

func historyZoomParent(hist *StreamHistory, childKey string) (HistoryZoom, bool) {
	childKey = strings.TrimSpace(childKey)
	if hist == nil || childKey == "" {
		return HistoryZoom{}, false
	}
	for _, z := range hist.Zoom {
		if strings.TrimSpace(z.Drill) == childKey {
			return z, true
		}
	}
	return HistoryZoom{}, false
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

	seenRelated := map[string]struct{}{}
	for i, raw := range h.Related {
		kind := strings.TrimSpace(raw)
		if kind == "" {
			return fmt.Errorf("org: stream.history.related[%d] is required", i)
		}
		if kind == entity {
			return fmt.Errorf("org: stream.history.related[%d] %q must differ from entity", i, kind)
		}
		if _, ok := kinds[kind]; !ok {
			return fmt.Errorf("org: stream.history.related[%d] %q not in domain.entities", i, kind)
		}
		if len(cfg.Domain.Entities[kind].refsTo(entity)) == 0 {
			return fmt.Errorf("org: stream.history.related[%d] %q declares no ref to %q (domain.entities.%s.refs)", i, kind, entity, kind)
		}
		if _, dup := seenRelated[kind]; dup {
			return fmt.Errorf("org: stream.history.related[%d] %q is duplicated", i, kind)
		}
		seenRelated[kind] = struct{}{}
	}

	measureLabels := map[string]struct{}{}
	for i, m := range h.Measures {
		path := fmt.Sprintf("stream.history.measures[%d]", i)
		label := strings.TrimSpace(m.Label)
		if label == "" {
			return fmt.Errorf("org: %s.label is required", path)
		}
		if _, dup := measureLabels[label]; dup {
			return fmt.Errorf("org: %s.label %q is duplicated", path, label)
		}
		measureLabels[label] = struct{}{}
		if strings.TrimSpace(m.Expr) == "" {
			return fmt.Errorf("org: %s.expr is required", path)
		}
		if err := validateExprVariables(path+".expr", m.Expr, historyMeasureVars); err != nil {
			return err
		}
		by := strings.TrimSpace(m.By)
		over := strings.TrimSpace(m.Over)
		if by != "" && over == "" {
			return fmt.Errorf("org: %s.over is required when by is set", path)
		}
		if over != "" {
			if err := validateExprVariables(path+".over", m.Over, historyMeasureVars); err != nil {
				return err
			}
		}
		if by != "" {
			if err := validateExprVariables(path+".by", m.By, historyMeasureVars); err != nil {
				return err
			}
		}
	}

	for i, r := range h.Ratios {
		path := fmt.Sprintf("stream.history.ratios[%d]", i)
		if strings.TrimSpace(r.Label) == "" {
			return fmt.Errorf("org: %s.label is required", path)
		}
		of := strings.TrimSpace(r.Of)
		over := strings.TrimSpace(r.Over)
		if of == "" {
			return fmt.Errorf("org: %s.of is required", path)
		}
		if over == "" {
			return fmt.Errorf("org: %s.over is required", path)
		}
		if _, ok := measureLabels[of]; !ok {
			return fmt.Errorf("org: %s.of %q is not a measure label", path, of)
		}
		if _, ok := measureLabels[over]; !ok {
			return fmt.Errorf("org: %s.over %q is not a measure label", path, over)
		}
	}

	if err := validateStreamHistoryShowViews(cfg, h); err != nil {
		return err
	}

	hasViews := historyHasViews(h)
	// Zoom required on old-only History; ADR-0022 views may stand alone (r3-2 rejects zoom).
	if len(h.Zoom) == 0 && !hasViews {
		return fmt.Errorf("org: stream.history.zoom is required")
	}
	if len(h.Zoom) == 0 {
		return nil
	}
	seenZoom := map[string]struct{}{}
	for i, z := range h.Zoom {
		path := fmt.Sprintf("stream.history.zoom[%d]", i)
		key := strings.TrimSpace(z.Key)
		if key == "" {
			return fmt.Errorf("org: %s.key is required", path)
		}
		if _, dup := seenZoom[key]; dup {
			return fmt.Errorf("org: %s.key %q is duplicated", path, key)
		}
		seenZoom[key] = struct{}{}
		groupBy := strings.TrimSpace(z.GroupBy)
		by := strings.TrimSpace(z.By)
		if groupBy != "" {
			if by != "" {
				return fmt.Errorf("org: %s.by is forbidden when groupBy is set", path)
			}
			if err := validateExprVariables(path+".groupBy", z.GroupBy, historyMeasureVars); err != nil {
				return err
			}
		} else {
			switch by {
			case "", HistoryZoomByEntity, HistoryZoomByDay, HistoryZoomByRange:
			default:
				return fmt.Errorf("org: %s.by %q must be entity, day, or range", path, by)
			}
		}
		drill := strings.TrimSpace(z.Drill)
		if drill != "" && drill == key {
			return fmt.Errorf("org: %s.drill must not reference itself", path)
		}
		if strings.TrimSpace(z.Title) != "" {
			if err := validateExprVariables(path+".title", z.Title, historyTitleVars); err != nil {
				return err
			}
		}
	}
	for i, z := range h.Zoom {
		drill := strings.TrimSpace(z.Drill)
		if drill == "" {
			continue
		}
		if _, ok := seenZoom[drill]; !ok {
			return fmt.Errorf("org: stream.history.zoom[%d].drill %q is not a zoom key", i, drill)
		}
	}
	return nil
}

func historyHasViews(h *StreamHistory) bool {
	return h != nil && h.Views != nil && (h.Views.Rows != nil || h.Views.Totals != nil)
}

func validateStreamHistoryShowViews(cfg OrgConfig, h *StreamHistory) error {
	showUsed := len(h.Show) > 0
	viewsSet := h.Views != nil
	if !showUsed && !viewsSet {
		return nil
	}
	if !showUsed {
		return fmt.Errorf("org: stream.history.show is required when views is set")
	}
	if !historyHasViews(h) {
		return fmt.Errorf("org: stream.history.views must set rows and/or totals when show is set")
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
			}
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
	if _, ok := modes[operand]; ok {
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
