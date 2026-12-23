package main

import (
	"net/url"
	"slices"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"

	"github.com/CLOSERPROJECT/attesta/server/internal/stages"

	"github.com/CLOSERPROJECT/attesta/server/internal/public"
)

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

type streamView struct {
	Summary streamSummaryView
	// Changed means that the admin has to act on State.
	Changed     bool
	State       []page.Message
	Error       page.Message
	Link        *streamLinkView
	Actions     []streamActionView
	Choices     []streamChoiceView
	Maps        []streamMapView
	Missing     []page.Message
	Form        streamFormView
	Breadcrumbs []page.Breadcrumb
}

type streamLinkView struct {
	Href  string
	Label page.Message
}

// streamChoiceView is one way out of a split or a merge.
type streamChoiceView struct {
	Summary streamSummaryView
	Action  streamActionView
}

type streamMapView struct {
	// Heading is zero when the page has one map.
	Heading page.Message
	Map     public.StreamMap
}

// streamActionView is a button that posts Intent. It asks first when Title is set.
type streamActionView struct {
	DialogID  string
	Href      string
	Intent    string
	Seen      streams.Seen
	StreamKey string
	LabelKey  string
	Primary   bool
	Title     page.Message
	Body      []page.Message
	// Organizations is who would appear in public: the admin has to say they agreed.
	Organizations []page.OrganizationMark
	// ShowsProducts means that finished products become easier to find.
	ShowsProducts bool
	// NamesSources means that finished products have Passports. Those name every
	// Organization upstream, whatever the stream page hides (ADR-0025).
	NamesSources bool
}

type streamFormView struct {
	Href                string
	Revision            int64
	Text                textView
	SubCategories       []subCategoryGroupView
	SubCategoryRequired bool
	SubCategoryHintKey  string
	SaveKey             string
	Primary             bool
}

type subCategoryGroupView struct {
	Name    string
	Options []subCategoryOptionView
}

type subCategoryOptionView struct {
	Value    string
	Label    string
	Selected bool
}

// vanishedStreamView gives back text that could not be saved.
type vanishedStreamView struct {
	Texts []vanishedStreamText
}

type vanishedStreamText struct {
	Locale      string
	Name        string
	Description string
}

// streamsSnapshot builds views from one look at the Catalog, in one site language.
type streamsSnapshot struct {
	overview      streams.Overview
	organizations public.Organizations
	taxonomy      []taxonomy.CategoryNode
	locale        string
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

// changes says what happened to a record that needs a review, the gravest first.
func (snap streamsSnapshot) changes(r streams.Review) []page.Message {
	public := r.Record.Status == streams.Published
	var out []page.Message
	switch r.State {
	case streams.Gone:
		return []page.Message{page.Say("admin_stream_change_gone"), page.Say("admin_stream_change_gone_returns")}
	case streams.Split:
		out = append(out, twoOrMore("admin_stream_split", len(r.Streams)))
		if public {
			out = append(out, page.Say("admin_stream_split_choose_public"))
		} else {
			out = append(out, page.Say("admin_stream_split_choose"))
		}
		out = append(out, twoOrMore("admin_stream_split_others", len(r.Streams)))
	case streams.Merged:
		names := 1 + len(r.MergedWith)
		out = append(out, twoOrMore("admin_stream_merge", names), page.Say("admin_stream_merge_choose"), twoOrMore("admin_stream_merge_others", names))
	default:
		if r.Replaced {
			out = append(out, page.Say("admin_stream_change_replaced", "stage", finalTitle(r.Streams[0])),
				page.Say("admin_stream_change_replaced_public"))
		}
		if hidden := streams.OrganizationsOf(r.Hidden); len(hidden) > 0 {
			var names []string
			for _, slug := range hidden {
				names = append(names, snap.organizations.Mark(slug).Name)
			}
			out = append(out, page.Count("admin_stream_change_hidden", len(hidden), "organizations", strings.Join(names, ", ")))
			if issuesFinalPassports(r.Streams[0]) {
				out = append(out, page.Say("admin_stream_passports_name_sources"))
			}
		}
		if len(r.Lost) > 0 {
			var lost []streams.Stage
			for _, scope := range r.Lost {
				lost = append(lost, snap.stage(scope))
			}
			out = append(out, page.Count("admin_stream_change_lost", len(lost), "stages", snap.stageNames(lost)))
		}
		if len(r.Added) > 0 {
			key := "admin_stream_change_added"
			if r.Replaced {
				key = "admin_stream_change_waiting"
			}
			out = append(out, page.Count(key, len(r.Added), "stages", snap.stageNames(r.Added)))
		}
		return out
	}
	if public {
		out = append(out, page.Say("admin_stream_until_you_choose"))
	}
	return out
}

// twoOrMore picks the _two form of key, which reads better than a number.
func twoOrMore(key string, count int) page.Message {
	if count == 2 {
		return page.Say(key + "_two")
	}
	return page.Say(key+"_many", "count", count)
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

func (snap streamsSnapshot) detail(r streams.Review, form streamForm) streamView {
	view := streamView{
		Summary: snap.summary(r),
		Changed: r.NeedsReview(),
		Maps:    snap.maps(r),
		Form:    snap.form(r, form),
	}
	view.Summary.Status = shownStatus(r)
	view.Breadcrumbs = streamBreadcrumbs(r.Ref(), view.Summary.Name)
	for _, s := range r.Streams {
		view.Missing = append(view.Missing, snap.missing(s.Missing)...)
	}
	snap.state(&view, r)
	return view
}

func (snap streamsSnapshot) state(view *streamView, r streams.Review) {
	published := r.Record.Status == streams.Published
	unpublish := streamActionView{
		DialogID: "unpublish-stream", Href: streamPath(r.Ref()), Intent: "unpublish", Seen: r.Seen(),
		LabelKey: "admin_stream_unpublish",
		Title:    page.Say("admin_stream_unpublish_title"),
		Body:     []page.Message{page.Say("admin_stream_unpublish_body")},
	}
	switch {
	case r.State == streams.Gone && published:
		view.State = snap.changes(r)
		unpublish.Body = []page.Message{page.Say("admin_stream_unpublish_gone_body")}
		view.Actions = []streamActionView{unpublish}
	case r.State == streams.Gone:
		view.State = []page.Message{page.Say("admin_stream_state_gone")}
	case r.State == streams.New:
		view.State = []page.Message{page.Say("admin_stream_state_new")}
		view.Link = &streamLinkView{Href: "#stream-text", Label: page.Say("admin_stream_go_to_name")}
	case view.Changed:
		view.State = snap.changes(r)
		snap.resolve(view, r)
	case published:
		view.State = []page.Message{page.Say("admin_stream_state_published")}
		view.Actions = []streamActionView{unpublish}
	case !snap.hasSubCategory(r.Record.SubCategory):
		view.State = []page.Message{page.Say("admin_stream_state_draft_incomplete")}
		view.Link = &streamLinkView{Href: "#stream-text", Label: page.Say("admin_stream_sub_category_choose")}
	default:
		view.State = []page.Message{page.Say("admin_stream_state_draft")}
		publish := snap.consentAction(r, r.Streams[0], "publish")
		publish.DialogID, publish.Primary = "publish-stream", true
		publish.LabelKey, publish.Title = "admin_stream_publish", page.Say("admin_stream_publish_title")
		view.Actions = []streamActionView{publish}
	}
}

func (snap streamsSnapshot) resolve(view *streamView, r streams.Review) {
	switch r.State {
	case streams.Split:
		for _, s := range r.Streams {
			choice := streamChoiceView{Summary: snap.streamSummary(s), Action: snap.consentAction(r, s, "split")}
			choice.Summary.Unnamed = false
			choice.Action.DialogID, choice.Action.StreamKey = "split-"+s.Key(), s.Key()
			choice.Action.LabelKey = "admin_stream_split_keep"
			choice.Action.Title = page.Say("admin_stream_split_keep_title")
			choice.Action.Body = []page.Message{page.Say("admin_stream_split_keep_body",
				"name", r.Record.Names.In(snap.locale), "stage", choice.Summary.Name)}
			view.Choices = append(view.Choices, choice)
		}
	case streams.Merged:
		if r.SplitFirst {
			for _, other := range r.MergedWith {
				if o, err := snap.overview.Find(other.ID); err == nil && o.State == streams.Split {
					view.State = []page.Message{view.State[0], page.Say("admin_stream_merge_split_first")}
					view.Link = &streamLinkView{
						Href:  streamPath(other.ID),
						Label: page.Say("admin_stream_open", "name", other.Names.In(snap.locale)),
					}
				}
			}
			return
		}
		for _, record := range append([]streams.Record{r.Record}, r.MergedWith...) {
			if kept, err := snap.overview.Find(record.ID); err == nil {
				view.Choices = append(view.Choices, snap.mergeChoice(kept))
			}
		}
	default:
		confirm := snap.consentAction(r, r.Streams[0], "confirm")
		confirm.DialogID, confirm.Primary = "confirm-stream", true
		confirm.LabelKey = "admin_stream_accept"
		if len(confirm.Organizations) > 0 || r.Replaced {
			confirm.LabelKey, confirm.Title = "admin_stream_confirm", page.Say("admin_stream_confirm_title")
		}
		if r.Replaced {
			confirm.Body = []page.Message{page.Say("admin_stream_split_keep_body",
				"name", r.Record.Names.In(snap.locale), "stage", finalTitle(r.Streams[0]))}
		}
		view.Actions = []streamActionView{confirm}
	}
}

func (snap streamsSnapshot) mergeChoice(kept streams.Review) streamChoiceView {
	name := kept.Record.Names.In(snap.locale)
	var others []string
	hides := false
	for _, other := range kept.MergedWith {
		others = append(others, "“"+other.Names.In(snap.locale)+"”")
		hides = hides || other.Status == streams.Published
	}
	choice := streamChoiceView{
		Summary: streamSummaryView{Name: name, Status: kept.Record.Status},
		Action:  snap.consentAction(kept, kept.Streams[0], "merge"),
	}
	choice.Action.DialogID = "merge-" + kept.Record.ID
	choice.Action.LabelKey = "admin_stream_merge_keep"
	choice.Action.Title = page.Say("admin_stream_merge_keep_title", "name", name)
	choice.Action.Body = []page.Message{page.Count("admin_stream_merge_keep_body", len(others), "names", strings.Join(others, ", "))}
	if hides && kept.Record.Status == streams.Draft {
		choice.Action.Body = append(choice.Action.Body, page.Say("admin_stream_merge_keep_draft", "name", name))
	}
	return choice
}

// consentAction asks whether the Organizations that would appear in public agreed.
func (snap streamsSnapshot) consentAction(r streams.Review, s streams.Stream, intent string) streamActionView {
	action := streamActionView{Href: streamPath(r.Ref()), Intent: intent, Seen: r.Seen()}
	for _, slug := range organizationsToAsk(r, s, intent) {
		action.Organizations = append(action.Organizations, snap.organizations.Mark(slug))
	}
	if intent != "publish" && r.Record.Status != streams.Published {
		return action
	}
	action.NamesSources = issuesFinalPassports(s)
	action.ShowsProducts = slices.ContainsFunc(s.Stages, func(stage streams.Stage) bool {
		return stage.IssuesPassports && slices.Contains(s.Finals, stage.Scope) &&
			(intent == "publish" || !slices.Contains(r.Record.Confirmed.Stages, stage.Scope))
	})
	return action
}

func issuesFinalPassports(s streams.Stream) bool {
	return slices.ContainsFunc(s.Stages, func(stage streams.Stage) bool {
		return stage.IssuesPassports && slices.Contains(s.Finals, stage.Scope)
	})
}

// organizationsToAsk is who intent could show in public without having agreed. A draft
// shows nobody, and publishing it asks about everybody.
func organizationsToAsk(r streams.Review, s streams.Stream, intent string) []string {
	if intent == "publish" {
		return streams.OrganizationsOf(s.Stages)
	}
	if r.Record.Status != streams.Published {
		return nil
	}
	return slices.DeleteFunc(streams.OrganizationsOf(s.Stages), func(slug string) bool {
		return slices.ContainsFunc(r.Record.Confirmed.Stages, func(scope org.Scope) bool { return scope.Org == slug })
	})
}

func (snap streamsSnapshot) maps(r streams.Review) []streamMapView {
	var out []streamMapView
	for _, s := range r.Streams {
		shown, links := s.Stages, s.Links
		if r.NeedsReview() && r.State == streams.Matched {
			for _, scope := range r.Lost {
				shown = append(slices.Clip(shown), snap.stage(scope))
			}
			for _, l := range r.Record.Confirmed.Links {
				if slices.Contains(r.Lost, l.From) || slices.Contains(r.Lost, l.To) {
					links = append(slices.Clip(links), l)
				}
			}
		}
		view := streamMapView{Map: snap.organizations.Map(shown, links)}
		view.Map.UnderSubheading = true
		if len(r.Streams) > 1 {
			view.Heading = page.Say("admin_stream_map_of", "stage", snap.streamSummary(s).Name)
		}
		for _, row := range view.Map.Rows {
			for i := range row.Stages {
				stage := &row.Stages[i]
				stage.Mark = markOf(r, stage.Scope)
				if stage.Mark != public.MarkGone {
					stage.Href = stages.ReadOnlyPath(stage.Scope)
				}
			}
		}
		out = append(out, view)
	}
	return out
}

func markOf(r streams.Review, scope org.Scope) public.StageMark {
	is := func(s streams.Stage) bool { return s.Scope == scope }
	added, hidden := slices.ContainsFunc(r.Added, is), slices.ContainsFunc(r.Hidden, is)
	switch {
	case !r.NeedsReview():
		return ""
	case r.State == streams.Matched && hidden:
		return public.MarkHidden
	case r.State == streams.Matched && added && !r.Replaced:
		return public.MarkAdded
	case added || hidden:
		return public.MarkUnconfirmed
	case r.State == streams.Matched && slices.Contains(r.Lost, scope):
		return public.MarkGone
	}
	return ""
}

func (snap streamsSnapshot) form(r streams.Review, typed streamForm) streamFormView {
	saved, published := r.Record.Text, r.Record.Status == streams.Published
	view := streamFormView{
		Href:                streamPath(r.Ref()),
		Revision:            r.Record.Revision,
		Text:                newTextView("stream", typed.locale, snap.locale, translations{saved.Names, saved.Descriptions}, typed.text),
		Primary:             r.State == streams.New || r.Record.Status == streams.Draft && !snap.hasSubCategory(saved.SubCategory),
		SaveKey:             "admin_stream_save",
		SubCategoryRequired: published,
	}
	if r.State == streams.New || !published && r.State != streams.Gone {
		view.SaveKey = "admin_stream_save_draft"
	}

	chosen := typed.over(saved).SubCategory
	if typed.subCategory == nil && chosen == (streams.SubCategory{}) {
		if suggested := suggestedSubCategory(r); snap.hasSubCategory(suggested) {
			chosen, view.SubCategoryHintKey = suggested, "admin_stream_sub_category_suggested"
		}
	}
	for _, category := range snap.taxonomy {
		group := subCategoryGroupView{Name: category.Name}
		for _, sub := range category.SubCategories {
			group.Options = append(group.Options, subCategoryOptionView{
				Value:    category.Slug + "/" + sub.Slug,
				Label:    sub.Name,
				Selected: chosen == streams.SubCategory{Category: category.Slug, Slug: sub.Slug},
			})
		}
		if len(group.Options) > 0 {
			view.SubCategories = append(view.SubCategories, group)
		}
	}
	return view
}

func suggestedSubCategory(r streams.Review) streams.SubCategory {
	for _, s := range r.Streams {
		for _, stage := range s.Stages {
			if slices.Contains(s.Finals, stage.Scope) && stage.SubCategorySlug != "" {
				return streams.SubCategory{Category: stage.CategorySlug, Slug: stage.SubCategorySlug}
			}
		}
	}
	return streams.SubCategory{}
}

func (snap streamsSnapshot) hasSubCategory(chosen streams.SubCategory) bool {
	return taxonomy.HasPath(snap.taxonomy, chosen.Category, chosen.Slug)
}

// streamPath takes a streams.Review Ref.
func streamPath(ref string) string {
	return page.AdminPath("streams/calculated/" + url.PathEscape(ref))
}
