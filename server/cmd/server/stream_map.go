package main

import (
	"slices"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
)

// StreamMapView shows a Stream from its sources, at the top, to its products.
type StreamMapView struct {
	Rows []StreamMapRowView
}

type StreamMapRowView struct {
	Position int
	Stages   []StreamMapStageView
}

type StreamMapStageView struct {
	Scope        org.Scope
	Organization OrganizationMarkView
	Title        string
	Description  string
	// TakesFrom is set only where the order of the rows does not tell the sources.
	TakesFrom Message
	Mark      StreamMapMark
	Href      string
}

// StreamMapMark is the reason why a stage stands out; stream-map.css has a colour for
// each and the catalogs a stream_map_mark_ message.
type StreamMapMark string

const (
	StreamMapHidden      StreamMapMark = "hidden"
	StreamMapAdded       StreamMapMark = "added"
	StreamMapUnconfirmed StreamMapMark = "unconfirmed"
	StreamMapGone        StreamMapMark = "gone"
)

func (m StreamMapMark) LabelKey() string { return "stream_map_mark_" + string(m) }

// buildStreamMap puts a stage one row below the lowest of its sources. Stages that
// take from each other share a row.
func buildStreamMap(stages []streams.Stage, links []org.PassportLink, organizations organizationDirectory) StreamMapView {
	byScope := map[org.Scope]streams.Stage{}
	for _, s := range stages {
		byScope[s.Scope] = s
	}
	sources := map[org.Scope][]org.Scope{}
	for _, l := range links {
		if _, ok := byScope[l.From]; ok {
			sources[l.To] = append(sources[l.To], l.From)
		}
	}
	depths := stageDepths(stages, sources)
	rows := make([][]streams.Stage, len(stages))
	for _, s := range stages {
		rows[depths[s.Scope]] = append(rows[depths[s.Scope]], s)
	}

	var view StreamMapView
	for depth, row := range rows {
		if len(row) == 0 {
			break
		}
		rowView := StreamMapRowView{Position: depth + 1}
		for _, s := range row {
			stageView := StreamMapStageView{
				Scope:        s.Scope,
				Organization: organizations.mark(s.Scope.Org),
				Title:        stageTitle(s),
				Description:  strings.TrimSpace(s.Description),
			}
			from := sources[s.Scope]
			toldByOrder := depth > 0 && len(rows[depth-1]) == 1 && slices.Equal(from, []org.Scope{rows[depth-1][0].Scope})
			if len(from) > 0 && !toldByOrder {
				var names []string
				for _, source := range from {
					names = append(names, stageTitle(byScope[source])+" ("+organizations.mark(source.Org).Name+")")
				}
				stageView.TakesFrom = catalogMessage("stream_map_takes_from", "sources", strings.Join(names, ", "))
			}
			rowView.Stages = append(rowView.Stages, stageView)
		}
		view.Rows = append(view.Rows, rowView)
	}
	return view
}

// stageDepths is the longest way to each stage from one without sources.
func stageDepths(stages []streams.Stage, sources map[org.Scope][]org.Scope) map[org.Scope]int {
	upstream := map[org.Scope]map[org.Scope]bool{}
	for _, s := range stages {
		seen := map[org.Scope]bool{}
		for queue := []org.Scope{s.Scope}; len(queue) > 0; queue = queue[1:] {
			if !seen[queue[0]] {
				seen[queue[0]] = true
				queue = append(queue, sources[queue[0]]...)
			}
		}
		upstream[s.Scope] = seen
	}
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
	for _, s := range stages {
		depth(s.Scope)
	}
	return depths
}

func stageTitle(s streams.Stage) string {
	return firstNonEmpty(strings.TrimSpace(s.Title), s.Scope.Stream)
}
