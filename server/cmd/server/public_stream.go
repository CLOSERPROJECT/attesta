package main

import (
	"errors"
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

type streamView struct {
	page.Base
	Breadcrumbs   []page.Breadcrumb
	Name          string
	Description   string
	Facts         streamFactsView
	Map           StreamMap
	Organizations []page.OrganizationMark
	// Products is nil when the last stages issue no Passports.
	Products *productsView
}

// Stream answers the same for a draft as for an address that never existed, so that
// nobody can find out about it.
func (s publicPages) Stream(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("key")
	stream, err := s.streams.PublishedBySlug(r.Context(), slug)
	if errors.Is(err, streams.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load stream", err, "failed to load public stream %q", slug)
		return
	}
	tree, err := s.categories.Tree(r.Context(), page.Language(r))
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load stream", err, "failed to load categories")
		return
	}
	locale := page.Language(r)
	organizations := loadOrganizations(r.Context(), s.people)
	view := streamView{
		Base:          s.base(r, "public_stream_body"),
		Breadcrumbs:   streamBreadcrumbs(stream, tree, locale),
		Name:          stream.Names.In(locale),
		Description:   stream.Descriptions.In(locale),
		Facts:         streamFacts(stream),
		Map:           organizations.Map(stream.Stages, stream.Links),
		Organizations: organizationMarks(stream, organizations),
		Products:      s.products(r.Context(), stream, organizations, r.URL.Query().Get("before")),
	}
	view.Title = view.Name
	if err := s.site.Render(w, r, "public_stream.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func streamBreadcrumbs(p streams.PublicStream, tree []taxonomy.CategoryNode, locale string) []page.Breadcrumb {
	trail := []page.Breadcrumb{{Label: page.Say("public_streams_all"), Href: homeStreamsHref(streams.SubCategory{})}}
	for _, category := range tree {
		for _, sub := range category.SubCategories {
			if at := (streams.SubCategory{Category: category.Slug, Slug: sub.Slug}); at == p.SubCategory {
				trail = append(trail, page.Breadcrumb{Label: page.Literal(sub.Name), Href: homeStreamsHref(at)})
			}
		}
	}
	trail = append(trail, page.Breadcrumb{Label: page.Literal(p.Names.In(locale)), Href: streamPath(p.Slug), Current: true})
	return trail
}

func streamPath(key string) string {
	return "/streams/" + strings.TrimSpace(key)
}
