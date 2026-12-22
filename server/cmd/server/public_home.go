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

// PublicHomeStreamsView is the part of the home that a choice in the sidebar replaces:
// the categories with the published Streams of one of them, or of all.
type PublicHomeStreamsView struct {
	Sidebar CategorySidebarView
	// SubCategory is nil while every Stream is listed.
	SubCategory *PublicHomeSubCategoryView
	Cards       []PublishedStreamCardView
	// NothingPublished tells an empty sub-category from an empty platform.
	NothingPublished bool
	AllHref          string
}

type PublicHomeSubCategoryView struct {
	Category    string
	Name        string
	Description string
}

// PublishedStreamCardView is the view model for templates/components/published_stream_card.html.
type PublishedStreamCardView struct {
	Href string
	// SubCategory is empty where the page already says it.
	SubCategory   string
	Name          string
	Description   string
	Facts         PublishedStreamFactsView
	Organizations []page.OrganizationMark
	// MoreOrganizations is how many logos do not fit; OrganizationNames has every name.
	MoreOrganizations int
	OrganizationNames string
}

// PublishedStreamFactsView is what the card and the page of a Stream both say about it.
type PublishedStreamFactsView struct {
	Stages          page.Message
	Organizations   page.Message
	IssuesPassports bool
}

func (s publicPages) Home(w http.ResponseWriter, r *http.Request) {
	view := struct {
		page.Base
		Streams PublicHomeStreamsView
	}{Base: s.publicPageBase(r, "public_home_body")}
	var err error
	if view.Streams, err = s.publicHomeStreams(r); err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load streams", err, "failed to load the public home")
		return
	}
	if err := s.site.Render(w, r, "public_home.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s publicPages) StreamList(w http.ResponseWriter, r *http.Request) {
	view, err := s.publicHomeStreams(r)
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load streams", err, "failed to load the public streams")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.site.Render(w, r, "public_home_streams", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) publicPageBase(r *http.Request, body string) page.Base {
	visitor, err := s.guards().Visitor(r)
	if err != nil {
		return s.site.Base(r, body)
	}
	return s.site.BaseFor(r, visitor.User.person(), body)
}

func (s *Server) publicHomeStreams(r *http.Request) (PublicHomeStreamsView, error) {
	s.ensureOrgStores()
	published, err := s.streams.Published(r.Context())
	if err != nil {
		return PublicHomeStreamsView{}, err
	}
	locale := page.Language(r)
	tree, err := s.categories().Tree(r.Context(), locale)
	if err != nil {
		return PublicHomeStreamsView{}, err
	}
	// An address that names no sub-category, or one that is gone, lists every Stream.
	selected := streams.SubCategory{
		Category: strings.TrimSpace(r.URL.Query().Get("category")),
		Slug:     strings.TrimSpace(r.URL.Query().Get("subCategory")),
	}
	if !taxonomyHasPath(tree, selected.Category, selected.Slug) {
		selected = streams.SubCategory{}
	}
	sortForReader(published, tree, locale)
	return buildPublicHomeStreams(published, tree, s.organizationDirectory(r.Context()), locale, selected), nil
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

func buildPublicHomeStreams(published []streams.PublicStream, tree []taxonomy.CategoryNode, organizations organizationDirectory, locale string, selected streams.SubCategory) PublicHomeStreamsView {
	all := streams.SubCategory{}
	view := PublicHomeStreamsView{
		Sidebar:          publicHomeSidebar(published, tree, selected),
		NothingPublished: len(published) == 0,
		AllHref:          publicHomeStreamsHref(all),
	}
	names := map[streams.SubCategory]string{}
	for _, category := range tree {
		for _, sub := range category.SubCategories {
			at := streams.SubCategory{Category: category.Slug, Slug: sub.Slug}
			names[at] = sub.Name
			if at == selected {
				view.SubCategory = &PublicHomeSubCategoryView{Category: category.Name, Name: sub.Name, Description: sub.Description}
			}
		}
	}
	for _, p := range published {
		if selected != all && p.SubCategory != selected {
			continue
		}
		card := publishedStreamCard(p, organizations, locale)
		if selected == all {
			card.SubCategory = names[p.SubCategory]
		}
		view.Cards = append(view.Cards, card)
	}
	return view
}

func publicHomeSidebar(published []streams.PublicStream, tree []taxonomy.CategoryNode, selected streams.SubCategory) CategorySidebarView {
	count := map[streams.SubCategory]int{}
	for _, p := range published {
		count[p.SubCategory]++
	}
	leaf := func(at streams.SubCategory, name page.Message, iconURL string, n int) CategorySidebarLeafView {
		home := publicHomePath(at.Category, at.Slug)
		return CategorySidebarLeafView{
			ID:         "streams-in-" + at.Category + "--" + at.Slug,
			Slug:       at.Slug,
			Name:       name,
			IconURL:    iconURL,
			Active:     at == selected,
			Href:       publicHomeStreamsHref(at),
			PartialURL: "/streams/public" + strings.TrimPrefix(home, "/"),
			PushURL:    home,
			Count:      streamCount(n),
		}
	}
	all := leaf(streams.SubCategory{}, page.Say("public_streams_all"), "", len(published))
	view := CategorySidebarView{
		TitleKey:      "my_home_categories_title",
		CloseTargetID: "public-home-categories",
		All:           &all,
	}
	for _, category := range tree {
		node := CategorySidebarCategoryView{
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

func streamCount(n int) *CategorySidebarCountView {
	return &CategorySidebarCountView{Number: n, Spoken: catalogCount("public_streams_count", n)}
}

// cardLogos fits one line of the narrowest card.
const cardLogos = 6

func publishedStreamCard(p streams.PublicStream, organizations organizationDirectory, locale string) PublishedStreamCardView {
	marks := organizationMarks(p, organizations)
	var names []string
	for _, mark := range marks {
		names = append(names, mark.Name)
	}
	card := PublishedStreamCardView{
		Href:              publicStreamPath(p.Slug),
		Name:              p.Names.In(locale),
		Description:       p.Descriptions.In(locale),
		Facts:             publishedStreamFacts(p),
		Organizations:     marks,
		OrganizationNames: strings.Join(names, ", "),
	}
	if len(marks) > cardLogos {
		shown := cardLogos - 1
		card.Organizations, card.MoreOrganizations = marks[:shown], len(marks)-shown
	}
	return card
}

func organizationMarks(p streams.PublicStream, organizations organizationDirectory) []page.OrganizationMark {
	var marks []page.OrganizationMark
	for _, slug := range organizationsOf(p.Stages) {
		marks = append(marks, organizations.mark(slug))
	}
	return marks
}

func publishedStreamFacts(p streams.PublicStream) PublishedStreamFactsView {
	return PublishedStreamFactsView{
		Stages:          catalogCount("stream_stages", len(p.Stages)),
		Organizations:   catalogCount("stream_organizations", len(organizationsOf(p.Stages))),
		IssuesPassports: len(productSources(p)) > 0,
	}
}

func publicHomeStreamsHref(at streams.SubCategory) string {
	return publicHomePath(at.Category, at.Slug) + "#streams"
}

func taxonomyHasPath(categories []taxonomy.CategoryNode, categorySlug, subCategorySlug string) bool {
	cat := strings.TrimSpace(categorySlug)
	sub := strings.TrimSpace(subCategorySlug)
	if cat == "" || sub == "" {
		return false
	}
	for _, category := range categories {
		if category.Slug != cat {
			continue
		}
		for _, leaf := range category.SubCategories {
			if leaf.Slug == sub {
				return true
			}
		}
		return false
	}
	return false
}

// publicHomePath is the landing URL for a taxonomy leaf filter.
// Both slugs required; otherwise returns "/".
func publicHomePath(categorySlug, subCategorySlug string) string {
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

// CategorySidebarLeafView is one link of category_sidebar. With PartialURL, HTMX swaps
// the streams of the home in place; without JavaScript the link still works.
type CategorySidebarLeafView struct {
	// ID brings the keyboard focus back to the link after a swap.
	ID         string
	Slug       string
	Name       page.Message
	IconURL    string
	Active     bool
	Href       string
	PartialURL string
	PushURL    string
	Count      *CategorySidebarCountView
}

// CategorySidebarCountView shows no number for zero, which only a screen reader hears.
type CategorySidebarCountView struct {
	Number int
	Spoken page.Message
}

// CategorySidebarCategoryView is one accordion category in category_sidebar.
type CategorySidebarCategoryView struct {
	Slug          string
	Name          page.Message
	IconURL       string
	Expanded      bool
	Count         *CategorySidebarCountView
	SubCategories []CategorySidebarLeafView
}

// CategorySidebarView is the root for templates/components/category_sidebar.html.
type CategorySidebarView struct {
	TitleKey      string
	CloseTargetID string // popover id for mobile drawer close; empty = no close control
	All           *CategorySidebarLeafView
	Categories    []CategorySidebarCategoryView
}
