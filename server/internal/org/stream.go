package org

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/blues/jsonata-go"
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
	Key             string         `json:"key" yaml:"key"`
	Title           string         `json:"title" yaml:"title"`
	Description     string         `json:"description,omitempty" yaml:"description,omitempty"`
	CategorySlug    string         `json:"categorySlug,omitempty" yaml:"categorySlug,omitempty"`
	SubCategorySlug string         `json:"subCategorySlug,omitempty" yaml:"subCategorySlug,omitempty"`
	Instance        StreamInstance `json:"instance" yaml:"instance"`
	Steps           []StreamStep   `json:"steps" yaml:"steps"`
	History         *StreamHistory `json:"history,omitempty" yaml:"history,omitempty"`
}

// StreamHistory is the optional stream.history block (ADR-0020 read-side filter).
type StreamHistory struct {
	Entity     string           `json:"entity" yaml:"entity"`
	ClosedWhen string           `json:"closedWhen" yaml:"closedWhen"`
	Related    []string         `json:"related,omitempty" yaml:"related,omitempty"`
	Measures   []HistoryMeasure `json:"measures,omitempty" yaml:"measures,omitempty"`
	Ratios     []HistoryRatio   `json:"ratios,omitempty" yaml:"ratios,omitempty"`
	Zoom       []HistoryZoom    `json:"zoom,omitempty" yaml:"zoom,omitempty"`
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

// StreamInstance names the anchor Job whose instances are Org stream instances.
type StreamInstance struct {
	Job string `json:"job" yaml:"job"`
}

// StreamStep is one timeline step: a Job, optionally repeated via each.
type StreamStep struct {
	Job  string      `json:"job" yaml:"job"`
	Each *StreamEach `json:"each,omitempty" yaml:"each,omitempty"`
}

// StreamEach selects Domain entities that become repeated step rows.
type StreamEach struct {
	Entity string `json:"entity" yaml:"entity"`
	Where  string `json:"where" yaml:"where"`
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
	return validateStreamHistory(cfg)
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

	if len(h.Zoom) == 0 {
		return fmt.Errorf("org: stream.history.zoom is required")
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

func validateStreamEach(cfg OrgConfig, stepIdx int, each *StreamEach) error {
	entity := strings.TrimSpace(each.Entity)
	if entity == "" {
		return fmt.Errorf("org: stream.steps[%d].each.entity is required", stepIdx)
	}
	kinds := EntityKindsFromConfig(cfg)
	if kinds == nil {
		return fmt.Errorf("org: stream.steps[%d].each.entity %q not in domain.entities", stepIdx, entity)
	}
	if _, ok := kinds[entity]; !ok {
		return fmt.Errorf("org: stream.steps[%d].each.entity %q not in domain.entities", stepIdx, entity)
	}
	where := strings.TrimSpace(each.Where)
	if where == "" {
		return fmt.Errorf("org: stream.steps[%d].each.where is required", stepIdx)
	}
	if _, err := jsonata.Compile(where); err != nil {
		return fmt.Errorf("org: stream.steps[%d].each.where: %w", stepIdx, err)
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
