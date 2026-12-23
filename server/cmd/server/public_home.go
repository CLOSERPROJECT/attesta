package main

import (
	"cmp"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

// homeStreamsView is the part of the home that a choice in the sidebar replaces:
// the categories with the published Streams of one of them, or of all.
type homeStreamsView struct {
	Sidebar sidebarView
	// SubCategory is nil while every Stream is listed.
	SubCategory *homeSubCategoryView
	Cards       []streamCardView
	// NothingPublished tells an empty sub-category from an empty platform.
	NothingPublished bool
	AllHref          string
}

type homeSubCategoryView struct {
	Category    string
	Name        string
	Description string
}

type streamCardView struct {
	Href string
	// SubCategory is empty where the page already says it.
	SubCategory   string
	Name          string
	Description   string
	Facts         streamFactsView
	Organizations []page.OrganizationMark
	// MoreOrganizations is how many logos do not fit; OrganizationNames has every name.
	MoreOrganizations int
	OrganizationNames string
}

// streamFactsView is what the card and the page of a Stream both say about it.
type streamFactsView struct {
	Stages          page.Message
	Organizations   page.Message
	IssuesPassports bool
}

func (s publicPages) Home(w http.ResponseWriter, r *http.Request) {
	view := struct {
		page.Base
		Streams homeStreamsView
	}{Base: s.base(r, "public_home_body")}
	var err error
	if view.Streams, err = s.homeStreams(r); err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load streams", err, "failed to load the public home")
		return
	}
	if err := s.site.Render(w, r, "public_home.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s publicPages) StreamList(w http.ResponseWriter, r *http.Request) {
	view, err := s.homeStreams(r)
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load streams", err, "failed to load the public streams")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.site.Render(w, r, "public_home_streams", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s publicPages) base(r *http.Request, body string) page.Base {
	visitor, err := s.guards.Visitor(r)
	if err != nil {
		return s.site.Base(r, body)
	}
	return s.site.BaseFor(r, visitor.User.Person(), body)
}

func (s publicPages) homeStreams(r *http.Request) (homeStreamsView, error) {
	published, err := s.streams.Published(r.Context())
	if err != nil {
		return homeStreamsView{}, err
	}
	locale := page.Language(r)
	tree, err := s.categories.Tree(r.Context(), locale)
	if err != nil {
		return homeStreamsView{}, err
	}
	// An address that names no sub-category, or one that is gone, lists every Stream.
	selected := streams.SubCategory{
		Category: strings.TrimSpace(r.URL.Query().Get("category")),
		Slug:     strings.TrimSpace(r.URL.Query().Get("subCategory")),
	}
	if !taxonomy.HasPath(tree, selected.Category, selected.Slug) {
		selected = streams.SubCategory{}
	}
	sortForReader(published, tree, locale)
	return buildHomeStreams(published, tree, loadOrganizations(r.Context(), s.people), locale, selected), nil
}

// sortForReader follows the sidebar, then the alphabet of locale. Streams whose
// sub-category no longer exists come last.
func sortForReader(published []streams.PublicStream, tree []taxonomy.CategoryNode, locale string) {
	position := map[streams.SubCategory]int{}
	for _, category := range tree {
		for _, sub := range category.SubCategories {
			position[streams.SubCategory{Category: category.Slug, Slug: sub.Slug}] = len(position)
		}
	}
	at := func(p streams.PublicStream) int {
		if i, ok := position[p.SubCategory]; ok {
			return i
		}
		return len(position)
	}
	alphabet := collate.New(language.Make(locale))
	slices.SortFunc(published, func(a, b streams.PublicStream) int {
		return cmp.Or(
			cmp.Compare(at(a), at(b)),
			alphabet.CompareString(a.Names.In(locale), b.Names.In(locale)),
			strings.Compare(a.Slug, b.Slug),
		)
	})
}

func buildHomeStreams(published []streams.PublicStream, tree []taxonomy.CategoryNode, organizations Organizations, locale string, selected streams.SubCategory) homeStreamsView {
	all := streams.SubCategory{}
	view := homeStreamsView{
		Sidebar:          homeSidebar(published, tree, selected),
		NothingPublished: len(published) == 0,
		AllHref:          homeStreamsHref(all),
	}
	names := map[streams.SubCategory]string{}
	for _, category := range tree {
		for _, sub := range category.SubCategories {
			at := streams.SubCategory{Category: category.Slug, Slug: sub.Slug}
			names[at] = sub.Name
			if at == selected {
				view.SubCategory = &homeSubCategoryView{Category: category.Name, Name: sub.Name, Description: sub.Description}
			}
		}
	}
	for _, p := range published {
		if selected != all && p.SubCategory != selected {
			continue
		}
		card := streamCard(p, organizations, locale)
		if selected == all {
			card.SubCategory = names[p.SubCategory]
		}
		view.Cards = append(view.Cards, card)
	}
	return view
}

func homeSidebar(published []streams.PublicStream, tree []taxonomy.CategoryNode, selected streams.SubCategory) sidebarView {
	count := map[streams.SubCategory]int{}
	for _, p := range published {
		count[p.SubCategory]++
	}
	leaf := func(at streams.SubCategory, name page.Message, iconURL string, n int) sidebarLeafView {
		home := homePath(at.Category, at.Slug)
		return sidebarLeafView{
			ID:         "streams-in-" + at.Category + "--" + at.Slug,
			Slug:       at.Slug,
			Name:       name,
			IconURL:    iconURL,
			Active:     at == selected,
			Href:       homeStreamsHref(at),
			PartialURL: "/streams/public" + strings.TrimPrefix(home, "/"),
			PushURL:    home,
			Count:      streamCount(n),
		}
	}
	all := leaf(streams.SubCategory{}, page.Say("public_streams_all"), "", len(published))
	view := sidebarView{
		TitleKey:      "my_home_categories_title",
		CloseTargetID: "public-home-categories",
		All:           &all,
	}
	for _, category := range tree {
		node := sidebarCategoryView{
			Slug:     category.Slug,
			Name:     page.Literal(category.Name),
			IconURL:  category.IconURL,
			Expanded: category.Slug == selected.Category,
		}
		total := 0
		for _, sub := range category.SubCategories {
			at := streams.SubCategory{Category: category.Slug, Slug: sub.Slug}
			total += count[at]
			node.SubCategories = append(node.SubCategories, leaf(at, page.Literal(sub.Name), sub.IconURL, count[at]))
		}
		node.Count = streamCount(total)
		view.Categories = append(view.Categories, node)
	}
	return view
}

func streamCount(n int) *sidebarCountView {
	return &sidebarCountView{Number: n, Spoken: page.Count("public_streams_count", n)}
}

// cardLogos fits one line of the narrowest card.
const cardLogos = 6

func streamCard(p streams.PublicStream, organizations Organizations, locale string) streamCardView {
	marks := organizationMarks(p, organizations)
	var names []string
	for _, mark := range marks {
		names = append(names, mark.Name)
	}
	card := streamCardView{
		Href:              streamPath(p.Slug),
		Name:              p.Names.In(locale),
		Description:       p.Descriptions.In(locale),
		Facts:             streamFacts(p),
		Organizations:     marks,
		OrganizationNames: strings.Join(names, ", "),
	}
	if len(marks) > cardLogos {
		shown := cardLogos - 1
		card.Organizations, card.MoreOrganizations = marks[:shown], len(marks)-shown
	}
	return card
}

func organizationMarks(p streams.PublicStream, organizations Organizations) []page.OrganizationMark {
	var marks []page.OrganizationMark
	for _, slug := range streams.OrganizationsOf(p.Stages) {
		marks = append(marks, organizations.Mark(slug))
	}
	return marks
}

func streamFacts(p streams.PublicStream) streamFactsView {
	return streamFactsView{
		Stages:          page.Count("stream_stages", len(p.Stages)),
		Organizations:   page.Count("stream_organizations", len(streams.OrganizationsOf(p.Stages))),
		IssuesPassports: len(productSources(p)) > 0,
	}
}

func homeStreamsHref(at streams.SubCategory) string {
	return homePath(at.Category, at.Slug) + "#streams"
}

// homePath is "/" unless it gets both slugs.
func homePath(categorySlug, subCategorySlug string) string {
	cat := strings.TrimSpace(categorySlug)
	sub := strings.TrimSpace(subCategorySlug)
	if cat == "" || sub == "" {
		return "/"
	}
	return "/?" + url.Values{
		"category":    {cat},
		"subCategory": {sub},
	}.Encode()
}

// sidebarLeafView is one link of category_sidebar. With PartialURL, HTMX swaps
// the streams of the home in place; without JavaScript the link still works.
type sidebarLeafView struct {
	// ID brings the keyboard focus back to the link after a swap.
	ID         string
	Slug       string
	Name       page.Message
	IconURL    string
	Active     bool
	Href       string
	PartialURL string
	PushURL    string
	Count      *sidebarCountView
}

// sidebarCountView shows no number for zero, which only a screen reader hears.
type sidebarCountView struct {
	Number int
	Spoken page.Message
}

type sidebarCategoryView struct {
	Slug          string
	Name          page.Message
	IconURL       string
	Expanded      bool
	Count         *sidebarCountView
	SubCategories []sidebarLeafView
}

type sidebarView struct {
	TitleKey      string
	CloseTargetID string // popover id for mobile drawer close; empty = no close control
	All           *sidebarLeafView
	Categories    []sidebarCategoryView
}
