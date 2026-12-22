package main

import (
	"slices"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
)

// AdminStreamsView is the list of calculated Streams for the Platform Admin.
type AdminStreamsView struct {
	Groups   []AdminStreamGroupView
	Unplaced []AdminStageRowView
	Missing  []Message
}

type AdminStreamGroupView struct {
	HeadingKey string
	HintKey    string
	Rows       []AdminStreamRowView
}

type AdminStreamRowView struct {
	Href    string
	Summary AdminStreamSummaryView
	Note    Message
}

type AdminStageRowView struct {
	Href         string
	Title        string
	Organization string
}

// AdminStreamSummaryView is what tells one Stream from another.
type AdminStreamSummaryView struct {
	Name string
	// Unnamed means that Name is only the title of the final stage.
	Unnamed bool
	// Status is empty where the page already says it.
	Status        streams.Status
	Organizations Message
	Stages        Message
	Material      string
}

// AdminStreamView is the page of one Stream.
type AdminStreamView struct {
	Summary AdminStreamSummaryView
	// Changed means that the admin has to act on State.
	Changed     bool
	State       []Message
	Error       Message
	Link        *AdminStreamLinkView
	Actions     []AdminStreamActionView
	Choices     []AdminStreamChoiceView
	Maps        []AdminStreamMapView
	Missing     []Message
	Form        AdminStreamFormView
	Breadcrumbs BreadcrumbsView
}

type AdminStreamLinkView struct {
	Href  string
	Label Message
}

// AdminStreamChoiceView is one way out of a split or a merge.
type AdminStreamChoiceView struct {
	Summary AdminStreamSummaryView
	Action  AdminStreamActionView
}

type AdminStreamMapView struct {
	// Heading is zero when the page has one map.
	Heading Message
	Map     StreamMapView
}

// AdminStreamActionView is a button that posts Intent. It asks first when Title is set.
type AdminStreamActionView struct {
	DialogID  string
	Href      string
	Intent    string
	Seen      streams.Seen
	StreamKey string
	LabelKey  string
	Primary   bool
	Title     Message
	Body      []Message
	// Organizations is who would appear in public: the admin has to say they agreed.
	Organizations []OrganizationMarkView
	// ShowsProducts means that finished products become easier to find.
	ShowsProducts bool
	// NamesSources means that finished products have Passports. Those name every
	// Organization upstream, whatever the stream page hides (ADR-0025).
	NamesSources bool
}

type AdminStreamFormView struct {
	Href     string
	Revision int64
	Locale   string
	Locales  []TemplateLocale
	Primary  bool
	HintKey  string
	Required bool // the name, because Locale is the primary one
	Name     string
	// Description belongs to Locale, as Name does.
	Description string
	// Typed is text in other languages that is not saved yet.
	Typed               []AdminTypedText
	SubCategories       []AdminSubCategoryGroupView
	SubCategoryRequired bool
	SubCategoryHintKey  string
	SaveKey             string
}

type AdminSubCategoryGroupView struct {
	Name    string
	Options []StreamTaxonomyOptionView
}

// AdminStreamVanishedView gives back text that could not be saved.
type AdminStreamVanishedView struct {
	Texts []AdminStreamVanishedText
}

type AdminStreamVanishedText struct {
	LocaleKey   string
	Name        string
	Description string
}

// adminStreamPages builds views from one look at the Catalog, in one site language.
type adminStreamPages struct {
	overview      streams.Overview
	organizations organizationDirectory
	taxonomy      []TaxonomyCategoryNode
	locale        string
}

func (p adminStreamPages) list() AdminStreamsView {
	review := AdminStreamGroupView{HeadingKey: "admin_streams_group_review"}
	unnamed := AdminStreamGroupView{HeadingKey: "admin_streams_group_new"}
	drafts := AdminStreamGroupView{HeadingKey: "admin_streams_group_draft"}
	public := AdminStreamGroupView{HeadingKey: "admin_streams_group_published"}
	gone := AdminStreamGroupView{HeadingKey: "admin_streams_group_gone", HintKey: "admin_streams_group_gone_hint"}
	for _, r := range p.overview.Reviews {
		row := AdminStreamRowView{Href: adminStreamPath(r.Ref()), Summary: p.summary(r)}
		group := &public
		switch {
		case r.NeedsReview():
			group = &review
			row.Summary.Status = shownStatus(r)
			row.Note = p.changes(r)[0]
		case r.State == streams.New:
			group = &unnamed
		case r.State == streams.Gone:
			group = &gone
		case r.Record.Status == streams.Draft:
			group = &drafts
			row.Note = catalogMessage("admin_stream_ready")
			if !p.hasSubCategory(r.Record.SubCategory) {
				row.Note = catalogMessage("admin_stream_needs_sub_category")
			}
		}
		group.Rows = append(group.Rows, row)
	}

	view := AdminStreamsView{Missing: p.missing(p.overview.Missing)}
	for _, group := range []AdminStreamGroupView{review, unnamed, drafts, public, gone} {
		if len(group.Rows) > 0 {
			view.Groups = append(view.Groups, group)
		}
	}
	for _, s := range p.overview.Unplaced {
		view.Unplaced = append(view.Unplaced, AdminStageRowView{
			Href:         adminOrgStreamPath(s.Scope.Org, s.Scope.Stream),
			Title:        stageTitle(s),
			Organization: p.organizations.mark(s.Scope.Org).Name,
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

func (p adminStreamPages) summary(r streams.Review) AdminStreamSummaryView {
	var stages []streams.Stage
	for _, s := range r.Streams {
		for _, stage := range s.Stages {
			if !slices.ContainsFunc(stages, func(have streams.Stage) bool { return have.Scope == stage.Scope }) {
				stages = append(stages, stage)
			}
		}
	}
	view := AdminStreamSummaryView{Name: r.Record.Names.In(p.locale)}
	if len(stages) > 0 {
		view.Organizations = p.organizationNames(stages)
		view.Stages = catalogCount("stream_stages", len(stages))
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

func (p adminStreamPages) streamSummary(s streams.Stream) AdminStreamSummaryView {
	return p.summary(streams.Review{Streams: []streams.Stream{s}})
}

func finalTitle(s streams.Stream) string {
	var titles []string
	for _, stage := range s.Stages {
		if slices.Contains(s.Finals, stage.Scope) {
			titles = append(titles, stageTitle(stage))
		}
	}
	return strings.Join(titles, ", ")
}

const listedOrganizations = 3

func (p adminStreamPages) organizationNames(stages []streams.Stage) Message {
	var names []string
	for _, slug := range organizationsOf(stages) {
		names = append(names, p.organizations.mark(slug).Name)
	}
	if hidden := len(names) - listedOrganizations; hidden > 1 {
		return catalogMessage("admin_stream_organizations_more", "names", strings.Join(names[:listedOrganizations], ", "), "count", hidden)
	}
	return literalMessage(strings.Join(names, ", "))
}

func organizationsOf(stages []streams.Stage) []string {
	var slugs []string
	for _, s := range stages {
		if !slices.Contains(slugs, s.Scope.Org) {
			slugs = append(slugs, s.Scope.Org)
		}
	}
	return slugs
}

// catalogCount picks the _one or _other form of key.
func catalogCount(key string, count int, args ...any) Message {
	form := "_other"
	if count == 1 {
		form = "_one"
	}
	return catalogMessage(key+form, append(args, "count", count)...)
}

// changes says what happened to a record that needs a review, the gravest first.
func (p adminStreamPages) changes(r streams.Review) []Message {
	public := r.Record.Status == streams.Published
	var out []Message
	switch r.State {
	case streams.Gone:
		return []Message{catalogMessage("admin_stream_change_gone"), catalogMessage("admin_stream_change_gone_returns")}
	case streams.Split:
		out = append(out, catalogMany("admin_stream_split", len(r.Streams)))
		if public {
			out = append(out, catalogMessage("admin_stream_split_choose_public"))
		} else {
			out = append(out, catalogMessage("admin_stream_split_choose"))
		}
		out = append(out, catalogMany("admin_stream_split_others", len(r.Streams)))
	case streams.Merged:
		names := 1 + len(r.MergedWith)
		out = append(out, catalogMany("admin_stream_merge", names), catalogMessage("admin_stream_merge_choose"), catalogMany("admin_stream_merge_others", names))
	default:
		if r.Replaced {
			out = append(out, catalogMessage("admin_stream_change_replaced", "stage", finalTitle(r.Streams[0])))
		}
		if hidden := organizationsOf(r.Hidden); len(hidden) > 0 {
			var names []string
			for _, slug := range hidden {
				names = append(names, p.organizations.mark(slug).Name)
			}
			out = append(out, catalogCount("admin_stream_change_hidden", len(hidden), "organizations", strings.Join(names, ", ")))
			if issuesFinalPassports(r.Streams[0]) {
				out = append(out, catalogMessage("admin_stream_passports_name_sources"))
			}
		}
		if len(r.Lost) > 0 {
			var lost []streams.Stage
			for _, scope := range r.Lost {
				lost = append(lost, p.stage(scope))
			}
			out = append(out, catalogCount("admin_stream_change_lost", len(lost), "stages", p.stageNames(lost)))
		}
		if len(r.Added) > 0 {
			key := "admin_stream_change_added"
			if r.Replaced {
				key = "admin_stream_change_waiting"
			}
			out = append(out, catalogCount(key, len(r.Added), "stages", p.stageNames(r.Added)))
		}
		return out
	}
	if public {
		out = append(out, catalogMessage("admin_stream_until_you_choose"))
	}
	return out
}

// catalogMany picks the _two form of key, which reads better than a number.
func catalogMany(key string, count int) Message {
	if count == 2 {
		return catalogMessage(key + "_two")
	}
	return catalogMessage(key+"_many", "count", count)
}

func (p adminStreamPages) stageNames(stages []streams.Stage) string {
	var out []string
	for _, s := range stages {
		out = append(out, stageTitle(s)+" ("+p.organizations.mark(s.Scope.Org).Name+")")
	}
	return strings.Join(out, ", ")
}

// stage finds a stage that may have moved to another Stream or be gone.
func (p adminStreamPages) stage(scope org.Scope) streams.Stage {
	for _, r := range p.overview.Reviews {
		for _, s := range r.Streams {
			for _, stage := range s.Stages {
				if stage.Scope == scope {
					return stage
				}
			}
		}
	}
	for _, stage := range p.overview.Unplaced {
		if stage.Scope == scope {
			return stage
		}
	}
	return streams.Stage{Scope: scope}
}

func (p adminStreamPages) missing(links []org.BrokenPassportLink) []Message {
	keys := map[org.BrokenPassportReason]string{
		org.SourceMissing:           "admin_stream_missing_source",
		org.SourceIssuesNoPassports: "admin_stream_missing_no_passports",
		org.SourceIssuesOtherKind:   "admin_stream_missing_other_kind",
	}
	var out []Message
	for _, l := range links {
		source := p.stage(org.Scope{Org: l.Source.Org, Stream: l.Source.Stream})
		m := catalogMessage(keys[l.Reason],
			"stage", p.stageNames([]streams.Stage{p.stage(l.To)}),
			"source", p.stageNames([]streams.Stage{source}))
		if !slices.ContainsFunc(out, func(have Message) bool { return slices.Equal(have.Args, m.Args) && have.Key == m.Key }) {
			out = append(out, m)
		}
	}
	return out
}

func (p adminStreamPages) detail(r streams.Review, form adminStreamForm) AdminStreamView {
	view := AdminStreamView{
		Summary: p.summary(r),
		Changed: r.NeedsReview(),
		Maps:    p.maps(r),
		Form:    p.form(r, form),
	}
	view.Summary.Status = shownStatus(r)
	view.Breadcrumbs = buildAdminStreamBreadcrumbs(r.Ref(), view.Summary.Name)
	for _, s := range r.Streams {
		view.Missing = append(view.Missing, p.missing(s.Missing)...)
	}
	p.state(&view, r)
	return view
}

func (p adminStreamPages) state(view *AdminStreamView, r streams.Review) {
	published := r.Record.Status == streams.Published
	unpublish := AdminStreamActionView{
		DialogID: "unpublish-stream", Href: adminStreamPath(r.Ref()), Intent: "unpublish", Seen: r.Seen(),
		LabelKey: "admin_stream_unpublish",
		Title:    catalogMessage("admin_stream_unpublish_title"),
		Body:     []Message{catalogMessage("admin_stream_unpublish_body")},
	}
	switch {
	case r.State == streams.Gone && published:
		view.State = p.changes(r)
		unpublish.Body = []Message{catalogMessage("admin_stream_unpublish_gone_body")}
		view.Actions = []AdminStreamActionView{unpublish}
	case r.State == streams.Gone:
		view.State = []Message{catalogMessage("admin_stream_state_gone")}
	case r.State == streams.New:
		view.State = []Message{catalogMessage("admin_stream_state_new")}
		view.Link = &AdminStreamLinkView{Href: "#stream-text", Label: catalogMessage("admin_stream_go_to_name")}
	case view.Changed:
		view.State = p.changes(r)
		p.resolve(view, r)
	case published:
		view.State = []Message{catalogMessage("admin_stream_state_published")}
		view.Actions = []AdminStreamActionView{unpublish}
	case !p.hasSubCategory(r.Record.SubCategory):
		view.State = []Message{catalogMessage("admin_stream_state_draft_incomplete")}
		view.Link = &AdminStreamLinkView{Href: "#stream-text", Label: catalogMessage("admin_stream_sub_category_choose")}
	default:
		view.State = []Message{catalogMessage("admin_stream_state_draft")}
		publish := p.consentAction(r, r.Streams[0], "publish")
		publish.DialogID, publish.Primary = "publish-stream", true
		publish.LabelKey, publish.Title = "admin_stream_publish", catalogMessage("admin_stream_publish_title")
		view.Actions = []AdminStreamActionView{publish}
	}
}

func (p adminStreamPages) resolve(view *AdminStreamView, r streams.Review) {
	switch r.State {
	case streams.Split:
		for _, s := range r.Streams {
			choice := AdminStreamChoiceView{Summary: p.streamSummary(s), Action: p.consentAction(r, s, "split")}
			choice.Summary.Unnamed = false
			choice.Action.DialogID, choice.Action.StreamKey = "split-"+s.Key(), s.Key()
			choice.Action.LabelKey = "admin_stream_split_keep"
			choice.Action.Title = catalogMessage("admin_stream_split_keep_title")
			choice.Action.Body = []Message{catalogMessage("admin_stream_split_keep_body",
				"name", r.Record.Names.In(p.locale), "stage", choice.Summary.Name)}
			view.Choices = append(view.Choices, choice)
		}
	case streams.Merged:
		if r.SplitFirst {
			for _, other := range r.MergedWith {
				if o, err := p.overview.Find(other.ID); err == nil && o.State == streams.Split {
					view.State = []Message{view.State[0], catalogMessage("admin_stream_merge_split_first")}
					view.Link = &AdminStreamLinkView{
						Href:  adminStreamPath(other.ID),
						Label: catalogMessage("admin_stream_open", "name", other.Names.In(p.locale)),
					}
				}
			}
			return
		}
		for _, record := range append([]streams.Record{r.Record}, r.MergedWith...) {
			if kept, err := p.overview.Find(record.ID); err == nil {
				view.Choices = append(view.Choices, p.mergeChoice(kept))
			}
		}
	default:
		confirm := p.consentAction(r, r.Streams[0], "confirm")
		confirm.DialogID, confirm.Primary = "confirm-stream", true
		confirm.LabelKey = "admin_stream_accept"
		if len(confirm.Organizations) > 0 || r.Replaced {
			confirm.LabelKey, confirm.Title = "admin_stream_confirm", catalogMessage("admin_stream_confirm_title")
		}
		if r.Replaced {
			confirm.Body = []Message{catalogMessage("admin_stream_split_keep_body",
				"name", r.Record.Names.In(p.locale), "stage", finalTitle(r.Streams[0]))}
		}
		view.Actions = []AdminStreamActionView{confirm}
	}
}

func (p adminStreamPages) mergeChoice(kept streams.Review) AdminStreamChoiceView {
	name := kept.Record.Names.In(p.locale)
	var others []string
	hides := false
	for _, other := range kept.MergedWith {
		others = append(others, "“"+other.Names.In(p.locale)+"”")
		hides = hides || other.Status == streams.Published
	}
	choice := AdminStreamChoiceView{
		Summary: AdminStreamSummaryView{Name: name, Status: kept.Record.Status},
		Action:  p.consentAction(kept, kept.Streams[0], "merge"),
	}
	choice.Action.DialogID = "merge-" + kept.Record.ID
	choice.Action.LabelKey = "admin_stream_merge_keep"
	choice.Action.Title = catalogMessage("admin_stream_merge_keep_title", "name", name)
	choice.Action.Body = []Message{catalogCount("admin_stream_merge_keep_body", len(others), "names", strings.Join(others, ", "))}
	if hides && kept.Record.Status == streams.Draft {
		choice.Action.Body = append(choice.Action.Body, catalogMessage("admin_stream_merge_keep_draft", "name", name))
	}
	return choice
}

// consentAction asks whether the Organizations that would appear in public agreed.
func (p adminStreamPages) consentAction(r streams.Review, s streams.Stream, intent string) AdminStreamActionView {
	action := AdminStreamActionView{Href: adminStreamPath(r.Ref()), Intent: intent, Seen: r.Seen()}
	for _, slug := range organizationsToAsk(r, s, intent) {
		action.Organizations = append(action.Organizations, p.organizations.mark(slug))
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
		return organizationsOf(s.Stages)
	}
	if r.Record.Status != streams.Published {
		return nil
	}
	return slices.DeleteFunc(organizationsOf(s.Stages), func(slug string) bool {
		return slices.ContainsFunc(r.Record.Confirmed.Stages, func(scope org.Scope) bool { return scope.Org == slug })
	})
}

func (p adminStreamPages) maps(r streams.Review) []AdminStreamMapView {
	var out []AdminStreamMapView
	for _, s := range r.Streams {
		stages, links := s.Stages, s.Links
		if r.NeedsReview() && r.State == streams.Matched {
			for _, scope := range r.Lost {
				stages = append(slices.Clip(stages), p.stage(scope))
			}
			for _, l := range r.Record.Confirmed.Links {
				if slices.Contains(r.Lost, l.From) || slices.Contains(r.Lost, l.To) {
					links = append(slices.Clip(links), l)
				}
			}
		}
		view := AdminStreamMapView{Map: buildStreamMap(stages, links, p.organizations)}
		if len(r.Streams) > 1 {
			view.Heading = catalogMessage("admin_stream_map_of", "stage", p.streamSummary(s).Name)
		}
		for i := range view.Map.Rows {
			for j := range view.Map.Rows[i].Stages {
				stage := &view.Map.Rows[i].Stages[j]
				stage.Mark = markOf(r, stage.Scope)
				if stage.Mark != StreamMapGone {
					stage.Href = adminOrgStreamPath(stage.Scope.Org, stage.Scope.Stream)
				}
			}
		}
		out = append(out, view)
	}
	return out
}

func markOf(r streams.Review, scope org.Scope) StreamMapMark {
	is := func(s streams.Stage) bool { return s.Scope == scope }
	added, hidden := slices.ContainsFunc(r.Added, is), slices.ContainsFunc(r.Hidden, is)
	switch {
	case !r.NeedsReview():
		return ""
	case r.State == streams.Matched && hidden:
		return StreamMapHidden
	case r.State == streams.Matched && added && !r.Replaced:
		return StreamMapAdded
	case added || hidden:
		return StreamMapUnconfirmed
	case r.State == streams.Matched && slices.Contains(r.Lost, scope):
		return StreamMapGone
	}
	return ""
}

func (p adminStreamPages) form(r streams.Review, typed adminStreamForm) AdminStreamFormView {
	text := typed.over(r.Record.Text)
	published := r.Record.Status == streams.Published
	view := AdminStreamFormView{
		Href:                adminStreamPath(r.Ref()),
		Revision:            r.Record.Revision,
		Locale:              firstNonEmpty(typed.locale, p.locale),
		Primary:             r.State == streams.New || r.Record.Status == streams.Draft && !p.hasSubCategory(r.Record.SubCategory),
		SaveKey:             "admin_stream_save",
		SubCategoryRequired: published,
	}
	if typed.locale == "" && text.Names[localized.Primary] == "" {
		view.Locale = localized.Primary
	}
	view.Required = view.Locale == localized.Primary
	switch {
	case !view.Required:
		view.HintKey = "admin_text_hint_translation"
	case r.State == streams.New:
		view.HintKey = "admin_text_hint_english"
	}
	if r.State == streams.New || !published && r.State != streams.Gone {
		view.SaveKey = "admin_stream_save_draft"
	}
	view.Name, view.Description = text.Names[view.Locale], text.Descriptions[view.Locale]
	view.Locales = chromeLocales(view.Locale)
	view.Typed = append(unsavedText("name", view.Locale, typed.names, r.Record.Names),
		unsavedText("description", view.Locale, typed.descriptions, r.Record.Descriptions)...)

	chosen := text.SubCategory
	if typed.subCategory == nil && chosen == (streams.SubCategory{}) {
		if suggested := suggestedSubCategory(r); p.hasSubCategory(suggested) {
			chosen, view.SubCategoryHintKey = suggested, "admin_stream_sub_category_suggested"
		}
	}
	for _, category := range p.taxonomy {
		group := AdminSubCategoryGroupView{Name: category.Name}
		for _, sub := range category.SubCategories {
			group.Options = append(group.Options, StreamTaxonomyOptionView{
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

func (p adminStreamPages) hasSubCategory(chosen streams.SubCategory) bool {
	return slices.ContainsFunc(p.taxonomy, func(category TaxonomyCategoryNode) bool {
		return category.Slug == chosen.Category && slices.ContainsFunc(category.SubCategories, func(sub TaxonomySubCategoryNode) bool {
			return sub.Slug == chosen.Slug
		})
	})
}
