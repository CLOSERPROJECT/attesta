// Package streams calculates the Streams that Org Configs form together (ADR-0026).
package streams

import (
	"cmp"
	"slices"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

// Stage is what a Stream shows of one Org Config.
type Stage struct {
	Scope           org.Scope
	Title           string
	Description     string
	CategorySlug    string
	SubCategorySlug string
	Materials       []string
	IssuesPassports bool
}

// Name is the key of a Stage without a title.
func (s Stage) Name() string {
	return cmp.Or(strings.TrimSpace(s.Title), s.Scope.Stream)
}

// OrganizationsOf names each Organization once, in the order of stages.
func OrganizationsOf(stages []Stage) []string {
	var slugs []string
	for _, s := range stages {
		if !slices.Contains(slugs, s.Scope.Org) {
			slugs = append(slugs, s.Scope.Org)
		}
	}
	return slugs
}

func (s Stage) fits(material string) bool {
	return material == "" || len(s.Materials) == 0 || slices.Contains(s.Materials, material)
}

type Stream struct {
	// Finals has several stages only when they form a loop.
	Finals []org.Scope
	// Material is empty when the final stages list none.
	Material string
	// Stages lists a stage after those it takes Passports from, loops aside.
	Stages []Stage
	Links  []org.PassportLink
	// Missing is the part of Result.Missing that the stages of this Stream declare.
	Missing []org.BrokenPassportLink
}

// Key tells the Streams of one calculation apart. It changes when a stage is
// added after the final one, so it does not identify a Stream over time.
func (s Stream) Key() string {
	key := s.Finals[0].Org + "--" + s.Finals[0].Stream
	if s.Material != "" {
		key += "--" + s.Material
	}
	return key
}

type Result struct {
	// Streams is ordered by Key.
	Streams []Stream
	// Unplaced stages list only materials that no final stage downstream is about,
	// or supply only such stages.
	Unplaced []Stage
	// Missing includes what unplaced stages declare.
	Missing []org.BrokenPassportLink
}

// Calculate gives the same Result whatever the order of configs.
func Calculate(configs []org.OrgConfig) Result {
	flow := newFlow(configs)
	result := Result{Missing: flow.missing}
	placed := scopeSet{}
	for _, g := range groupStages(flow) {
		result.Streams = append(result.Streams, flow.stream(g))
		for s := range g.stages {
			placed[s] = true
		}
	}
	slices.SortFunc(result.Streams, func(a, b Stream) int { return strings.Compare(a.Key(), b.Key()) })
	for _, s := range flow.order {
		if !placed[s] {
			result.Unplaced = append(result.Unplaced, flow.stages[s])
		}
	}
	return result
}

type group struct {
	finals   []org.Scope
	material string
	stages   scopeSet
}

// groupStages is the grouping rule: one Stream per final product and material.
// ADR-0026 expects it to change; nothing else here knows it.
func groupStages(f flow) []group {
	var groups []group
	for _, finals := range ends(f.links, f.order) {
		for _, material := range f.materials(finals) {
			fits := func(s org.Scope) bool { return f.stages[s].fits(material) }
			groups = append(groups, group{
				finals:   keep(finals, fits),
				material: material,
				stages:   sourcesOf(f.links).walkBack(finals, fits),
			})
		}
	}
	return groups
}

// flow is every stage and usable link, in an order that does not depend on the input.
type flow struct {
	stages  map[org.Scope]Stage
	order   []org.Scope // upstream first
	links   []org.PassportLink
	missing []org.BrokenPassportLink
}

func newFlow(configs []org.OrgConfig) flow {
	f := flow{stages: make(map[org.Scope]Stage, len(configs))}
	for _, cfg := range configs {
		s := Stage{
			Scope:           org.Scope{Org: cfg.Org, Stream: cfg.Stream.Key},
			Title:           cfg.Stream.Title,
			Description:     cfg.Stream.Description,
			CategorySlug:    cfg.Stream.CategorySlug,
			SubCategorySlug: cfg.Stream.SubCategorySlug,
			Materials:       cfg.Stream.Materials,
			IssuesPassports: cfg.DPP != nil,
		}
		f.stages[s.Scope] = s
		f.order = append(f.order, s.Scope)
	}

	links, missing := org.PassportLinks(configs)
	f.links = slices.DeleteFunc(links, func(l org.PassportLink) bool { return l.From == l.To })
	slices.SortFunc(f.links, func(a, b org.PassportLink) int {
		return cmp.Or(compareScopes(a.From, b.From), compareScopes(a.To, b.To))
	})
	// Each Config's own inputs already come in a fixed order.
	f.missing = missing
	slices.SortStableFunc(f.missing, func(a, b org.BrokenPassportLink) int { return compareScopes(a.To, b.To) })

	// A stage depends on everything its sources depend on, and on them, so it
	// always counts more stages than they do.
	up := Upstream(f.links, f.order)
	slices.SortFunc(f.order, func(a, b org.Scope) int {
		return cmp.Or(cmp.Compare(len(up[a]), len(up[b])), compareScopes(a, b))
	})
	return f
}

// materials is one empty material when finals list none, so they still make a Stream.
func (f flow) materials(finals []org.Scope) []string {
	var out []string
	for _, s := range finals {
		out = append(out, f.stages[s].Materials...)
	}
	if len(out) == 0 {
		return []string{""}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (f flow) stream(g group) Stream {
	s := Stream{Finals: g.finals, Material: g.material}
	for _, scope := range f.order {
		if g.stages[scope] {
			s.Stages = append(s.Stages, f.stages[scope])
		}
	}
	s.Links = keep(f.links, func(l org.PassportLink) bool { return g.stages[l.From] && g.stages[l.To] })
	s.Missing = keep(f.missing, func(m org.BrokenPassportLink) bool { return g.stages[m.To] })
	return s
}

func compareScopes(a, b org.Scope) int {
	return cmp.Or(strings.Compare(a.Org, b.Org), strings.Compare(a.Stream, b.Stream))
}

func keep[T any](items []T, ok func(T) bool) []T {
	var out []T
	for _, item := range items {
		if ok(item) {
			out = append(out, item)
		}
	}
	return out
}
