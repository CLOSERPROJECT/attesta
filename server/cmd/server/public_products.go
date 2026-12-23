package main

import (
	"context"
	"errors"
	"log"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

const productsPerPage = 12

type productsView struct {
	// Unavailable means that the Passports could not be read.
	Unavailable bool
	Items       []productView
	// NewestHref is set only on an older page.
	NewestHref string
	OlderHref  string
}

type productView struct {
	// Name is empty when the Passport has none.
	Name         string
	Lot          string
	Serial       string
	Organization string
	Href         string
	IssuedAt     string
	IssuedAtISO  string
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

// products keeps the page up when Passports cannot be read, as the page of a
// Passport does for its chain.
func (s publicPages) products(ctx context.Context, p streams.PublicStream, organizations Organizations, before string) *productsView {
	sources := productSources(p)
	if len(sources) == 0 {
		return nil
	}
	query := org.PassportQuery{Sources: sources, Cursor: before, Limit: productsPerPage}
	passports, err := s.passports.List(ctx, query)
	if pastTheEnd := err == nil && len(passports.Items) == 0; before != "" && (pastTheEnd || errors.Is(err, org.ErrPassportCursor)) {
		query.Cursor = ""
		passports, err = s.passports.List(ctx, query)
	}
	if err != nil {
		log.Printf("products of stream %s: %v", p.Slug, err)
		return &productsView{Unavailable: true}
	}
	here := streamPath(p.Slug)
	view := &productsView{}
	if query.Cursor != "" {
		view.NewestHref = here + "#products"
	}
	if passports.Next != "" {
		view.OlderHref = here + "?" + url.Values{"before": {passports.Next}}.Encode() + "#products"
	}
	for _, passport := range passports.Items {
		view.Items = append(view.Items, buildProduct(passport, organizations))
	}
	return view
}

func buildProduct(passport org.DPPRecord, organizations Organizations) productView {
	view := productView{
		Name:         strings.TrimSpace(passport.ProductName),
		Lot:          passport.Lot,
		Serial:       passport.Serial,
		Organization: organizations.Mark(passport.Org).Name,
		Href:         untp.URL(passport.GTIN, passport.Lot, passport.Serial),
	}
	if issued, err := time.Parse(time.RFC3339, passport.IssuedAt); err == nil {
		view.IssuedAt, view.IssuedAtISO = page.Timestamp(issued), untp.FormatRFC3339UTC(issued)
	}
	return view
}
