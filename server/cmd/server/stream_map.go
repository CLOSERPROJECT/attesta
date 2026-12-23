package main

import (
	"slices"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

// StreamMap shows a Stream from its sources, at the top, to its products.
type StreamMap struct {
	Rows []mapRowView
	// UnderSubheading means that the heading above the map is an h3, not an h2, so
	// that the titles of the stages go one level deeper.
	UnderSubheading bool
}

type mapRowView struct {
	Position int
	Stages   []mapStageView
}

type mapStageView struct {
	Scope        org.Scope
	Organization page.OrganizationMark
	Title        string
	Description  string
	// TakesFrom is set only where the order of the rows does not tell the sources.
	TakesFrom page.Message
	Mark      StageMark
	Href      string
}

// StageMark is the reason why a stage stands out; stream-map.css has a colour for
// each and the catalogs a stream_map_mark_ message.
type StageMark string

const (
	MarkHidden      StageMark = "hidden"
	MarkAdded       StageMark = "added"
	MarkUnconfirmed StageMark = "unconfirmed"
	MarkGone        StageMark = "gone"
)

func (v mapStageView) MarkLabelKey() string { return "stream_map_mark_" + string(v.Mark) }

// Map puts a stage one row below the lowest of its sources. Stages that
// take from each other share a row.
func (o Organizations) Map(stages []streams.Stage, links []org.PassportLink) StreamMap {
	byScope := map[org.Scope]streams.Stage{}
	for _, s := range stages {
		byScope[s.Scope] = s
	}
	sources := map[org.Scope][]org.Scope{}
	var shown []org.PassportLink
	for _, l := range links {
		if _, ok := byScope[l.From]; ok {
			sources[l.To] = append(sources[l.To], l.From)
			shown = append(shown, l)
		}
	}
	depths := stageDepths(stages, shown)
	rows := make([][]streams.Stage, len(stages))
	for _, s := range stages {
		rows[depths[s.Scope]] = append(rows[depths[s.Scope]], s)
	}

	var view StreamMap
	for depth, row := range rows {
		if len(row) == 0 {
			break
		}
		rowView := mapRowView{Position: depth + 1}
		for _, s := range row {
			stageView := mapStageView{
				Scope:        s.Scope,
				Organization: o.Mark(s.Scope.Org),
				Title:        s.Name(),
				Description:  strings.TrimSpace(s.Description),
			}
			from := sources[s.Scope]
			toldByOrder := depth > 0 && len(rows[depth-1]) == 1 && slices.Equal(from, []org.Scope{rows[depth-1][0].Scope})
			if len(from) > 0 && !toldByOrder {
				var names []string
				for _, source := range from {
					names = append(names, o.StageName(byScope[source]))
				}
				stageView.TakesFrom = page.Say("stream_map_takes_from", "sources", strings.Join(names, ", "))
			}
			rowView.Stages = append(rowView.Stages, stageView)
		}
		view.Rows = append(view.Rows, rowView)
	}
	return view
}

// stageDepths is the longest way to each stage from one without sources.
func stageDepths(stages []streams.Stage, links []org.PassportLink) map[org.Scope]int {
	scopes := make([]org.Scope, len(stages))
	for i, s := range stages {
		scopes[i] = s.Scope
	}
	upstream := streams.Upstream(links, scopes)
	depths := map[org.Scope]int{}
	var depth func(org.Scope) int
	depth = func(of org.Scope) int {
		if d, ok := depths[of]; ok {
			return d
		}
		d := 0
		for member := range upstream[of] {
			if !upstream[member][of] {
				d = max(d, depth(member)+1)
			}
		}
		depths[of] = d
		return d
	}
	for _, s := range scopes {
		depth(s)
	}
	return depths
}

// StageName tells apart stages that have the same title.
func (o Organizations) StageName(s streams.Stage) string {
	return s.Name() + " (" + o.Mark(s.Scope.Org).Name + ")"
}
