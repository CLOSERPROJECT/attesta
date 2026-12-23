package main

import (
	"regexp"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
)

var publicProductName = regexp.MustCompile(`<a class="public-stream-product-name" href="([^"]*)"> ([^<]*) </a>`)

func TestPublicPageWaitsForTheAdminAboutAReplacedProduct(t *testing.T) {
	for _, locale := range page.Languages {
		t.Run(locale, func(t *testing.T) {
			p := newPublication(t)
			seedBilingualTaxonomy(t, p.server.store)
			procurement := streams.SubCategory{Category: "supply-chain", Slug: "procurement"}
			p.stage("a", "s", "A", streams.SubCategory{})
			p.stage("b", "s", "B", streams.SubCategory{}, "a")
			p.stage("b", "other", "Other", streams.SubCategory{}, "a")
			p.publish("b--s", procurement, localized.Text{"en": "Glass"})
			if err := p.server.orgDPPs.Create(t.Context(), org.DPPRecord{
				Org: "a", Stream: "s", SubjectID: "subject-a-1",
				GTIN: "09506000134352", Lot: "a-lot-1", Serial: "a-serial-1",
				ProductName: "Product a1.", IssuedAt: "2026-07-01T01:00:00Z",
			}); err != nil {
				t.Fatal(err)
			}
			if err := p.server.orgConfigs.DeleteStream(t.Context(), org.Scope{Org: "b", Stream: "s"}); err != nil {
				t.Fatal(err)
			}

			public := p.get("/streams/glass", locale, "")
			var products []string
			for _, m := range publicProductName.FindAllStringSubmatch(public.raw, -1) {
				products = append(products, m[2])
			}
			if len(products) != 0 || strings.Contains(public.text, "Other") {
				t.Errorf("products = %q before confirming: %s", products, public.text)
			}
			if passports := loadTestCatalogs(t)[locale].T("public_stream_passports"); strings.Contains(public.text, passports) {
				t.Errorf("page says %q", passports)
			}
		})
	}
}

func TestPublicStreamMapTitlesSitOneLevelBelowTheirSection(t *testing.T) {
	p := newPublication(t)
	seedBilingualTaxonomy(t, p.server.store)
	procurement := streams.SubCategory{Category: "supply-chain", Slug: "procurement"}
	p.stage("a", "s", "A", streams.SubCategory{})
	p.publish("a--s", procurement, localized.Text{"en": "Glass"})
	if body := p.get("/streams/glass", "en", "").raw; !strings.Contains(body, `<h3 class="stream-map-stage-title">`) {
		t.Errorf("/streams/glass has no h3 title: %s", body)
	}
}
