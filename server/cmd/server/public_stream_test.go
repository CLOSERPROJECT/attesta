package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
)

// issue stores n Passports of a stage, one hour apart; product 1 is the oldest.
func (b *adminStreamsBench) issue(name string, n int) {
	b.Helper()
	b.server.ensureOrgStores()
	for i := 1; i <= n; i++ {
		err := b.server.orgDPPs.Create(b.Context(), org.DPPRecord{
			Org: name, Stream: "s", SubjectID: fmt.Sprintf("subject-%s-%d", name, i),
			GTIN: "09506000134352", Lot: fmt.Sprintf("%s-lot-%d", name, i), Serial: fmt.Sprintf("%s-serial-%d", name, i),
			ProductName: fmt.Sprintf("Product %s%d.", name, i),
			IssuedAt:    time.Date(2026, 7, 1, i, 0, 0, 0, time.UTC).Format(time.RFC3339),
			Snapshot:    map[string]any{"signedBy": "worker@example.com"},
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}

var productName = regexp.MustCompile(`<a class="public-stream-product-name" href="([^"]*)"> ([^<]*) </a>`)

func products(p shownPage) string {
	var names []string
	for _, m := range productName.FindAllStringSubmatch(p.raw, -1) {
		names = append(names, m[2])
	}
	return strings.Join(names, " ")
}

func TestPublicStreamPage(t *testing.T) {
	inBothLocales(t, func(t *testing.T, locale string) {
		b := newAdminStreamsBench(t, "a", "b<a")
		b.locale = locale
		b.publish("b--s", procurement, localized.Text{"en": "Glass", "it": "Vetro"})
		b.issue("a", 1)
		b.issue("b", 2)

		p := b.visit("/streams/glass")
		name := map[string]string{"en": "Glass", "it": "Vetro"}[locale]
		for _, want := range []string{
			"<title>" + name + " · Attesta</title>",
			"<h1>" + name + "</h1>",
			`href="/#streams"`,
			`href="/?category=supply-chain&subCategory=procurement#streams"`,
			`<ol class="stream-map">`,
			`href="/01/09506000134352/10/b-lot-2/21/b-serial-2"`,
			`<time class="js-local-datetime" datetime="2026-07-01T02:00:00Z">`,
		} {
			if !strings.Contains(p.raw, want) {
				t.Errorf("no %s", want)
			}
		}
		if got := products(p); got != "Product b2. Product b1." {
			t.Errorf("products = %q, want those of the last stage, newest first", got)
		}
		b.says(p, "public_stream_product_issuer")
		for _, private := range []string{"worker@example.com", "subject-", "/admin", "data-mark", "a-lot-1"} {
			if strings.Contains(p.raw, private) {
				t.Errorf("the page shows %q", private)
			}
		}
	})
}

func TestPublicStreamPageOfASignedInMember(t *testing.T) {
	b := newAdminStreamsBench(t, "a")
	b.publish("a--s", procurement, english("Glass"))
	rec := b.do(http.MethodGet, "/streams/glass", "member-session", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "account-menu") {
		t.Errorf("status = %d, want the page with the account menu", rec.Code)
	}
}

// A draft must not be told from an address that never existed.
func TestPublicStreamNotFoundIsAlwaysTheSame(t *testing.T) {
	b := newAdminStreamsBench(t, "a", "b", "c")
	b.name("a--s", procurement, english("Draft"))
	b.publish("b--s", procurement, english("Gone"))
	b.publish("c--s", procurement, english("Glass"))
	b.remove("b")

	unknown := b.do(http.MethodGet, "/streams/never-existed", "", nil)
	if unknown.Code != http.StatusNotFound {
		t.Fatalf("unknown = %d", unknown.Code)
	}
	for _, target := range []string{"/streams/draft", "/streams/gone", "/streams/", "/streams/a--s", "/streams/glass/instance/1"} {
		rec := b.do(http.MethodGet, target, "", nil)
		if rec.Code != unknown.Code || rec.Body.String() != unknown.Body.String() || fmt.Sprint(rec.Header()) != fmt.Sprint(unknown.Header()) {
			t.Errorf("%s = %d %q", target, rec.Code, rec.Body)
		}
	}
	b.visit("/streams/glass/")
	if rec := b.do(http.MethodPost, "/streams/glass", "", nil); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST = %d", rec.Code)
	}
}

func TestPublicStreamPageWithoutItsCategory(t *testing.T) {
	b := newAdminStreamsBench(t, "a")
	b.publish("a--s", streams.SubCategory{Category: "supply-chain", Slug: "removed"}, english("Glass"))
	p := b.visit("/streams/glass")
	if !strings.Contains(p.raw, `href="/#streams"`) || strings.Contains(p.raw, "removed") {
		t.Error("the way back must lead to all streams only")
	}
}

func TestPublicStreamProductsStates(t *testing.T) {
	inBothLocales(t, func(t *testing.T, locale string) {
		b := newAdminStreamsBench(t, "a", "b")
		b.locale = locale
		b.putConfig(org.OrgConfig{Org: "b", Stream: &org.StreamConfig{Key: "s", Title: "B"}})
		b.publish("a--s", procurement, english("Glass"))
		b.publish("b--s", procurement, english("Paper"))

		b.says(b.visit("/streams/glass"), "public_stream_products_none")
		b.says(b.visit("/streams/glass?before=nonsense"), "public_stream_products_none")
		p := b.visit("/streams/paper")
		b.saysNot(p, "public_stream_products")
		b.saysNot(p, "public_stream_passports")
	})
}

func TestPublicStreamProductWithoutANameOrADate(t *testing.T) {
	b := newAdminStreamsBench(t, "a")
	b.publish("a--s", procurement, english("Glass"))
	if err := b.server.orgDPPs.Create(t.Context(), org.DPPRecord{Org: "a", Stream: "s", SubjectID: "1", GTIN: "09506000134352", Lot: "l", Serial: "s"}); err != nil {
		t.Fatal(err)
	}
	p := b.visit("/streams/glass")
	b.says(p, "public_stream_product_unnamed")
	b.saysNot(p, "public_stream_product_issued")
}

var olderLink = regexp.MustCompile(`href="(/streams/glass\?before=[^"#]*)#products"`)

func TestPublicStreamProductsArePaged(t *testing.T) {
	b := newAdminStreamsBench(t, "a")
	b.publish("a--s", procurement, english("Glass"))
	b.issue("a", 24)
	name := func(from, to int) string {
		var out []string
		for i := from; i >= to; i-- {
			out = append(out, fmt.Sprintf("Product a%d.", i))
		}
		return strings.Join(out, " ")
	}

	first := b.visit("/streams/glass")
	if got := products(first); got != name(24, 13) {
		t.Errorf("first page = %s", got)
	}
	b.saysNot(first, "public_stream_products_newest")
	older := olderLink.FindStringSubmatch(first.raw)
	if older == nil {
		t.Fatal("no link to older products")
	}
	second := b.visit(older[1])
	if got := products(second); got != name(12, 1) {
		t.Errorf("second page = %s", got)
	}
	b.says(second, "public_stream_products_newest")
	if olderLink.MatchString(second.raw) {
		t.Error("the last page leads further")
	}
	for _, damaged := range []string{"%21%21", "bm90IGEgY3Vyc29y"} {
		p := b.visit("/streams/glass?before=" + damaged)
		if got := products(p); got != name(24, 13) {
			t.Errorf("before=%s shows %s, want the newest", damaged, got)
		}
		b.saysNot(p, "public_stream_products_newest")
	}
}

type brokenDPPStore struct{ org.DPPStore }

func (brokenDPPStore) List(context.Context, org.PassportQuery) (org.PassportPage, error) {
	return org.PassportPage{}, errors.New("mongo://secret down")
}

func TestPublicStreamPageStaysUpWithoutPassports(t *testing.T) {
	inBothLocales(t, func(t *testing.T, locale string) {
		b := newAdminStreamsBench(t, "a")
		b.locale = locale
		b.publish("a--s", procurement, english("Glass"))
		b.server.orgDPPs = brokenDPPStore{b.server.orgDPPs}
		b.mux = testMux(b.server)
		p := b.visit("/streams/glass")
		b.says(p, "public_stream_products_unavailable")
		b.saysNot(p, "public_stream_products_none")
		if strings.Contains(p.raw, "secret") {
			t.Error("the page shows the error")
		}
	})
}
