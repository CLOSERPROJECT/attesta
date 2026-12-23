package main

import (
	"net/http"
	"slices"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/public"
	"github.com/CLOSERPROJECT/attesta/server/internal/stages"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

// streamsSnapshot builds views from one look at the Catalog, in one site language.
type streamsSnapshot struct {
	overview      streams.Overview
	organizations public.Organizations
	taxonomy      []taxonomy.CategoryNode
	locale        string
}

func (s adminPages) snapshot(r *http.Request) (streamsSnapshot, error) {
	overview, err := s.streams.Overview(r.Context())
	if err != nil {
		return streamsSnapshot{}, err
	}
	tree, err := s.categories.Tree(r.Context(), page.Language(r))
	if err != nil {
		return streamsSnapshot{}, err
	}
	return streamsSnapshot{
		overview:      overview,
		organizations: public.LoadOrganizations(r.Context(), s.people),
		taxonomy:      tree,
		locale:        page.Language(r),
	}, nil
}

type streamListView struct {
	Groups   []streamGroupView
	Unplaced []stageRowView
	Missing  []page.Message
}

type streamGroupView struct {
	HeadingKey string
	HintKey    string
	Rows       []streamRowView
}

type streamRowView struct {
	Href    string
	Summary streamSummaryView
	Note    page.Message
}

type stageRowView struct {
	Href         string
	Title        string
	Organization string
}

func (snap streamsSnapshot) list() streamListView {
	review := streamGroupView{HeadingKey: "admin_streams_group_review"}
	unnamed := streamGroupView{HeadingKey: "admin_streams_group_new"}
	drafts := streamGroupView{HeadingKey: "admin_streams_group_draft"}
	public := streamGroupView{HeadingKey: "admin_streams_group_published"}
	gone := streamGroupView{HeadingKey: "admin_streams_group_gone", HintKey: "admin_streams_group_gone_hint"}
	for _, r := range snap.overview.Reviews {
		row := streamRowView{Href: streamPath(r.Ref()), Summary: snap.summary(r)}
		group := &public
		switch {
		case r.NeedsReview():
			group = &review
			row.Summary.Status = shownStatus(r)
			row.Note = snap.changes(r)[0]
		case r.State == streams.New:
			group = &unnamed
		case r.State == streams.Gone:
			group = &gone
		case r.Record.Status == streams.Draft:
			group = &drafts
			row.Note = page.Say("admin_stream_ready")
			if !snap.hasSubCategory(r.Record.SubCategory) {
				row.Note = page.Say("admin_stream_needs_sub_category")
			}
		}
		group.Rows = append(group.Rows, row)
	}

	view := streamListView{Missing: snap.missing(snap.overview.Missing)}
	for _, group := range []streamGroupView{review, unnamed, drafts, public, gone} {
		if len(group.Rows) > 0 {
			view.Groups = append(view.Groups, group)
		}
	}
	for _, s := range snap.overview.Unplaced {
		view.Unplaced = append(view.Unplaced, stageRowView{
			Href:         stages.ReadOnlyPath(s.Scope),
			Title:        s.Name(),
			Organization: snap.organizations.Mark(s.Scope.Org).Name,
		})
	}
	return view
}

// shownStatus is empty for a stream that is gone: "Published" would say that the
// public sees it.
func shownStatus(r streams.Review) streams.Status {
	if r.State == streams.Gone {
		return ""
	}
	return r.Record.Status
}

// streamSummaryView is what tells one Stream from another.
type streamSummaryView struct {
	Name string
	// Unnamed means that Name is only the title of the final stage.
	Unnamed bool
	// Status is empty where the page already says it.
	Status        streams.Status
	Organizations page.Message
	Stages        page.Message
	Material      string
}

func (snap streamsSnapshot) summary(r streams.Review) streamSummaryView {
	var stages []streams.Stage
	for _, s := range r.Streams {
		for _, stage := range s.Stages {
			if !slices.ContainsFunc(stages, func(have streams.Stage) bool { return have.Scope == stage.Scope }) {
				stages = append(stages, stage)
			}
		}
	}
	view := streamSummaryView{Name: r.Record.Names.In(snap.locale)}
	if len(stages) > 0 {
		view.Organizations = snap.organizationNames(stages)
		view.Stages = page.Count("stream_stages", len(stages))
	}
	if len(r.Streams) == 1 {
		view.Material = r.Streams[0].Material
	}
	if view.Name == "" {
		view.Unnamed = true
		view.Name = finalTitle(r.Streams[0])
	}
	return view
}

func (snap streamsSnapshot) streamSummary(s streams.Stream) streamSummaryView {
	return snap.summary(streams.Review{Streams: []streams.Stream{s}})
}

func finalTitle(s streams.Stream) string {
	var titles []string
	for _, stage := range s.Stages {
		if slices.Contains(s.Finals, stage.Scope) {
			titles = append(titles, stage.Name())
		}
	}
	return strings.Join(titles, ", ")
}

const listedOrganizations = 3

func (snap streamsSnapshot) organizationNames(stages []streams.Stage) page.Message {
	var names []string
	for _, slug := range streams.OrganizationsOf(stages) {
		names = append(names, snap.organizations.Mark(slug).Name)
	}
	if hidden := len(names) - listedOrganizations; hidden > 1 {
		return page.Say("admin_stream_organizations_more", "names", strings.Join(names[:listedOrganizations], ", "), "count", hidden)
	}
	return page.Literal(strings.Join(names, ", "))
}

func (snap streamsSnapshot) stageNames(stages []streams.Stage) string {
	var out []string
	for _, s := range stages {
		out = append(out, snap.organizations.StageName(s))
	}
	return strings.Join(out, ", ")
}

// stage finds a stage that may have moved to another Stream or be gone.
func (snap streamsSnapshot) stage(scope org.Scope) streams.Stage {
	for _, r := range snap.overview.Reviews {
		for _, s := range r.Streams {
			for _, stage := range s.Stages {
				if stage.Scope == scope {
					return stage
				}
			}
		}
	}
	for _, stage := range snap.overview.Unplaced {
		if stage.Scope == scope {
			return stage
		}
	}
	return streams.Stage{Scope: scope}
}

func (snap streamsSnapshot) missing(links []org.BrokenPassportLink) []page.Message {
	keys := map[org.BrokenPassportReason]string{
		org.SourceMissing:           "admin_stream_missing_source",
		org.SourceIssuesNoPassports: "admin_stream_missing_no_passports",
		org.SourceIssuesOtherKind:   "admin_stream_missing_other_kind",
	}
	var out []page.Message
	for _, l := range links {
		source := snap.stage(org.Scope{Org: l.Source.Org, Stream: l.Source.Stream})
		m := page.Say(keys[l.Reason],
			"stage", snap.stageNames([]streams.Stage{snap.stage(l.To)}),
			"source", snap.stageNames([]streams.Stage{source}))
		if !slices.ContainsFunc(out, func(have page.Message) bool { return slices.Equal(have.Args, m.Args) && have.Key == m.Key }) {
			out = append(out, m)
		}
	}
	return out
}

func (snap streamsSnapshot) hasSubCategory(chosen streams.SubCategory) bool {
	return taxonomy.HasPath(snap.taxonomy, chosen.Category, chosen.Slug)
}
