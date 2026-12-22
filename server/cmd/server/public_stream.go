package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
)

const publicProductsPerPage = 12

// PublicStreamPageView is the view model for templates/pages/public_stream.html.
type PublicStreamPageView struct {
	PageBase
	Breadcrumbs   BreadcrumbsView
	Name          string
	Description   string
	Facts         PublishedStreamFactsView
	Map           StreamMapView
	Organizations []OrganizationMarkView
	// Products is nil when the last stages issue no Passports.
	Products *PublicProductsView
}

type PublicProductsView struct {
	// Unavailable means that the Passports could not be read.
	Unavailable bool
	Items       []PublicProductView
	// NewestHref is set only on an older page.
	NewestHref string
	OlderHref  string
}

// PublicProductView is a finished product, by its Passport.
type PublicProductView struct {
	// Name is empty when the Passport has none.
	Name         string
	Lot          string
	Serial       string
	Organization string
	Href         string
	IssuedAt     string
	IssuedAtISO  string
}

// handlePublicStream answers the same for a draft as for an address that never
// existed, so that nobody can find out about it.
func (s *Server) handlePublicStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.ensureOrgStores()
	slug := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/streams/"), "/")
	stream, err := s.streams.PublishedBySlug(r.Context(), slug)
	if errors.Is(err, streams.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		logAndHTTPError(w, r, http.StatusInternalServerError, "failed to load stream", err, "failed to load public stream %q", slug)
		return
	}
	taxonomy, err := loadTaxonomyTree(r.Context(), s.store, localeFromRequest(r))
	if err != nil {
		logAndHTTPError(w, r, http.StatusInternalServerError, "failed to load stream", err, "failed to load categories")
		return
	}
	locale := localeFromRequest(r)
	organizations := s.organizationDirectory(r.Context())
	view := PublicStreamPageView{
		PageBase:      s.publicPageBase(r, "public_stream_body"),
		Breadcrumbs:   publicStreamBreadcrumbs(stream, taxonomy, locale),
		Name:          stream.Names.In(locale),
		Description:   stream.Descriptions.In(locale),
		Facts:         publishedStreamFacts(stream),
		Map:           buildStreamMap(stream.Stages, stream.Links, organizations),
		Organizations: organizationMarks(stream, organizations),
		Products:      s.publicProducts(r.Context(), stream, organizations, r.URL.Query().Get("before")),
	}
	view.Title = view.Name
	if err := s.render(w, r, "public_stream.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func publicStreamBreadcrumbs(p streams.PublicStream, taxonomy []TaxonomyCategoryNode, locale string) BreadcrumbsView {
	trail := []BreadcrumbItem{{Label: catalogMessage("public_streams_all"), Href: publicHomeStreamsHref(streams.SubCategory{})}}
	for _, category := range taxonomy {
		for _, sub := range category.SubCategories {
			if at := (streams.SubCategory{Category: category.Slug, Slug: sub.Slug}); at == p.SubCategory {
				trail = append(trail, BreadcrumbItem{Label: literalMessage(sub.Name), Href: publicHomeStreamsHref(at)})
			}
		}
	}
	trail = append(trail, BreadcrumbItem{Label: literalMessage(p.Names.In(locale)), Href: publicStreamPath(p.Slug), Current: true})
	return BreadcrumbsView{Items: trail}
}

// productSources is where the Passports of finished products come from.
func productSources(p streams.PublicStream) []org.PassportSource {
	var sources []org.PassportSource
	for _, s := range p.Stages {
		if s.IssuesPassports && slices.Contains(p.Products, s.Scope) {
			sources = append(sources, org.PassportSource{Org: s.Scope.Org, Stream: s.Scope.Stream})
		}
	}
	return sources
}

// publicProducts keeps the page up when Passports cannot be read, as the page of a
// Passport does for its chain.
func (s *Server) publicProducts(ctx context.Context, p streams.PublicStream, organizations organizationDirectory, before string) *PublicProductsView {
	sources := productSources(p)
	if len(sources) == 0 {
		return nil
	}
	query := org.PassportQuery{Sources: sources, Cursor: before, Limit: publicProductsPerPage}
	passports, err := s.orgDPPs.List(ctx, query)
	if pastTheEnd := err == nil && len(passports.Items) == 0; before != "" && (pastTheEnd || errors.Is(err, org.ErrPassportCursor)) {
		query.Cursor = ""
		passports, err = s.orgDPPs.List(ctx, query)
	}
	if err != nil {
		log.Printf("products of stream %s: %v", p.Slug, err)
		return &PublicProductsView{Unavailable: true}
	}
	here := publicStreamPath(p.Slug)
	view := &PublicProductsView{}
	if query.Cursor != "" {
		view.NewestHref = here + "#products"
	}
	if passports.Next != "" {
		view.OlderHref = here + "?" + url.Values{"before": {passports.Next}}.Encode() + "#products"
	}
	for _, passport := range passports.Items {
		view.Items = append(view.Items, publicProduct(passport, organizations))
	}
	return view
}

func publicProduct(passport org.DPPRecord, organizations organizationDirectory) PublicProductView {
	view := PublicProductView{
		Name:         strings.TrimSpace(passport.ProductName),
		Lot:          passport.Lot,
		Serial:       passport.Serial,
		Organization: organizations.mark(passport.Org).Name,
		Href:         digitalLinkURL(passport.GTIN, passport.Lot, passport.Serial),
	}
	if issued, err := time.Parse(time.RFC3339, passport.IssuedAt); err == nil {
		view.IssuedAt, view.IssuedAtISO = humanReadableTraceabilityTime(issued), rfc3339UTC(issued)
	}
	return view
}
