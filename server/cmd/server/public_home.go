package main

import (
	"cmp"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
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
