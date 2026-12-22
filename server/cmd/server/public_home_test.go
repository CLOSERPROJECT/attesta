package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
)

var (
	procurement = streams.SubCategory{Category: "supply-chain", Slug: "procurement"}
	fulfillment = streams.SubCategory{Category: "supply-chain", Slug: "order-fulfillment"}
)

// visit is what somebody without an account gets.
func (b *adminStreamsBench) visit(target string) page {
	b.Helper()
	rec := b.do(http.MethodGet, target, "", nil)
	if rec.Code != http.StatusOK {
		b.Fatalf("GET %s = %d: %s", target, rec.Code, rec.Body)
	}
	return readPage(rec)
}

// name saves a draft for the Stream with key.
func (b *adminStreamsBench) name(key string, at streams.SubCategory, names localized.Text) streams.Record {
	b.Helper()
	b.server.ensureOrgStores()
	record, err := b.server.streams.SaveText(b.Context(), key, 0, streams.Text{
		Names: names, Descriptions: localized.Text{"en": "About " + names["en"], "it": "Su " + names["it"]}, SubCategory: at,
	})
	if err != nil {
		b.Fatal(err)
	}
	return record
}

func (b *adminStreamsBench) publish(key string, at streams.SubCategory, names localized.Text) streams.Record {
	b.Helper()
	record := b.name(key, at, names)
	overview, err := b.server.streams.Overview(b.Context())
	if err != nil {
		b.Fatal(err)
	}
	review, err := overview.Find(record.ID)
	if err != nil {
		b.Fatal(err)
	}
	if record, err = b.server.streams.Publish(b.Context(), record.ID, review.Seen()); err != nil {
		b.Fatal(err)
	}
	return record
}

func english(name string) localized.Text { return localized.Text{"en": name} }

var cardTitle = regexp.MustCompile(`<h3 class="published-stream-card-title"> <a href="([^"]*)">([^<]*)</a>`)

func cards(p page) string {
	var names []string
	for _, m := range cardTitle.FindAllStringSubmatch(p.raw, -1) {
		names = append(names, m[2])
	}
	return strings.Join(names, ", ")
}

var sidebarLink = regexp.MustCompile(`(?s)<a class="category-sidebar-subcategory([^"]*)".*?</a>`)

// sidebar tells the links as "name number", with * for the selected and - for a muted one.
func sidebar(p page) string {
	var out []string
	for _, m := range sidebarLink.FindAllStringSubmatch(p.raw, -1) {
		visible := regexp.MustCompile(`<span class="u-visually-hidden">.*?</span>`).ReplaceAllString(m[0], "")
		line := strings.Join(strings.Fields(regexp.MustCompile(`<[^>]*>`).ReplaceAllString(visible, " ")), " ")
		if strings.Contains(m[1], "is-active") {
			line = "*" + line
		}
		if strings.Contains(m[1], "is-empty") {
			line = "-" + line
		}
		out = append(out, line)
	}
	return strings.Join(out, " | ")
}

func TestPublicHomeListsPublishedStreamsOnly(t *testing.T) {
	inBothLocales(t, func(t *testing.T, locale string) {
		b := newAdminStreamsBench(t, "a", "b", "c", "d")
		b.locale = locale
		b.publish("a--s", procurement, localized.Text{"en": "Zinc", "it": "Alluminio"})
		b.publish("b--s", procurement, localized.Text{"en": "Glass", "it": "Vetro"})
		b.name("c--s", procurement, localized.Text{"en": "Secret draft", "it": "Bozza segreta"})
		b.publish("d--s", fulfillment, localized.Text{"en": "Gone soon", "it": "Presto sparito"})
		b.remove("d")

		want := map[string]string{"en": "Glass, Zinc", "it": "Alluminio, Vetro"}[locale]
		for _, target := range []string{"/", "/streams/public"} {
			p := b.visit(target)
			if got := cards(p); got != want {
				t.Errorf("%s: cards = %q, want %q", target, got, want)
			}
			for _, secret := range []string{"Secret draft", "Bozza segreta", "Org c", "Gone soon", "Presto sparito", "Org d"} {
				if strings.Contains(p.raw, secret) {
					t.Errorf("%s shows %q", target, secret)
				}
			}
			b.says(p, "public_streams_all")
		}
	})
}

func TestPublicHomeOrdersByCategoryThenName(t *testing.T) {
	b := newAdminStreamsBench(t, "a", "b", "c", "d", "e")
	b.publish("a--s", streams.SubCategory{Category: "supply-chain", Slug: "removed"}, english("Aaa without a category"))
	b.publish("b--s", fulfillment, english("Écrans"))
	b.publish("c--s", fulfillment, english("Zinc"))
	b.publish("d--s", procurement, english("tin"))
	b.publish("e--s", procurement, english("Silver"))

	p := b.visit("/")
	if got, want := cards(p), "Silver, tin, Écrans, Zinc, Aaa without a category"; got != want {
		t.Errorf("cards = %q, want %q", got, want)
	}
	if got, want := sidebar(p), "*All streams 5 | Procurement 2 | Order Fulfillment 2"; got != want {
		t.Errorf("sidebar = %q, want %q", got, want)
	}
	if want := "Supply Chain 4 , 4 streams"; !strings.Contains(p.text, want) {
		t.Errorf("a closed category does not tell %q", want)
	}
}

func TestPublicHomeSelection(t *testing.T) {
	b := newAdminStreamsBench(t, "a", "b")
	b.publish("a--s", procurement, english("Glass"))
	b.publish("b--s", procurement, english("Zinc"))

	query := "?category=supply-chain&subCategory=procurement"
	for _, target := range []string{"/" + query, "/streams/public" + query} {
		p := b.visit(target)
		if got, want := sidebar(p), "All streams 2 | *Procurement 2 | -Order Fulfillment"; got != want {
			t.Errorf("%s: sidebar = %q, want %q", target, got, want)
		}
		if got := cards(p); got != "Glass, Zinc" {
			t.Errorf("%s: cards = %q", target, got)
		}
		if !strings.Contains(p.text, "PO management") {
			t.Errorf("%s does not describe the sub-category", target)
		}
		for _, link := range []string{
			`href="/` + query + `#streams"`, `hx-get="/streams/public` + query + `"`, `hx-push-url="/` + query + `"`,
			`href="/#streams"`, `hx-get="/streams/public"`, `hx-push-url="/"`,
		} {
			if !strings.Contains(p.raw, link) {
				t.Errorf("%s has no %s", target, link)
			}
		}
	}
	if p := b.visit("/" + query); !strings.Contains(p.raw, "/locale?lang=it&next="+url.QueryEscape("/"+query)) {
		t.Error("the language switch forgets the selection")
	}
	for _, target := range []string{"/?category=supply-chain&subCategory=removed", "/streams/public?category=supply-chain", "/?subCategory=procurement"} {
		if got, want := sidebar(b.visit(target)), "*All streams 2 | Procurement 2 | -Order Fulfillment"; got != want {
			t.Errorf("%s: sidebar = %q, want %q", target, got, want)
		}
	}
}

func TestPublicHomeSaysCountsToScreenReaders(t *testing.T) {
	inBothLocales(t, func(t *testing.T, locale string) {
		b := newAdminStreamsBench(t, "a")
		b.locale = locale
		b.publish("a--s", procurement, english("Glass"))
		p := b.visit("/")
		for count, name := range map[int]string{1: "Procurement", 0: "Order Fulfillment"} {
			key := "public_streams_count_other"
			shown := ""
			if count == 1 {
				key, shown = "public_streams_count_one", `<span class="category-sidebar-count" aria-hidden="true">1</span> `
			}
			want := `<span>` + name + `</span> ` + shown + `<span class="u-visually-hidden">, ` + b.cats[locale].T(key, "count", count) + `</span>`
			if !strings.Contains(p.raw, want) {
				t.Errorf("no %s", want)
			}
		}
	})
}

func TestPublicHomeEmptyStates(t *testing.T) {
	inBothLocales(t, func(t *testing.T, locale string) {
		b := newAdminStreamsBench(t, "a")
		b.locale = locale
		query := "?category=supply-chain&subCategory=order-fulfillment"
		for _, target := range []string{"/", "/" + query} {
			p := b.visit(target)
			b.says(p, "public_streams_none")
			b.saysNot(p, "public_streams_see_all")
			b.saysNot(p, "my_home_create_stream")
			if strings.Contains(p.raw, "formata-builder") {
				t.Errorf("%s leads to the Builder", target)
			}
		}

		b.publish("a--s", procurement, english("Glass"))
		p := b.visit("/" + query)
		b.says(p, "public_streams_none_here")
		b.says(p, "public_streams_see_all")
		if cards(p) != "" {
			t.Errorf("cards = %q", cards(p))
		}
	})
}

func TestPublishedStreamCard(t *testing.T) {
	inBothLocales(t, func(t *testing.T, locale string) {
		b := newAdminStreamsBench(t, "a", "b<a", "c")
		b.locale = locale
		b.putConfig(org.OrgConfig{Org: "c", Stream: &org.StreamConfig{Key: "s", Title: "C"}})
		b.publish("b--s", procurement, localized.Text{"en": "Glass", "it": "Vetro"})
		b.publish("c--s", fulfillment, localized.Text{"en": "Paper", "it": "Carta"})

		p := b.visit("/")
		b.says(p, "stream_stages_other", "count", 2)
		b.says(p, "stream_organizations_other", "count", 2)
		b.says(p, "public_stream_organization_names", "names", "Org a, Org b")
		b.says(p, "stream_stages_one")
		if want := map[string]string{"en": "About Glass", "it": "Su Vetro"}[locale]; !strings.Contains(p.text, want) {
			t.Errorf("no description %q", want)
		}
		if n := strings.Count(p.text, b.cats[locale].T("public_stream_passports")); n != 1 {
			t.Errorf("%d cards have the passport badge, want only the one whose product has Passports", n)
		}
		if !strings.Contains(p.raw, `<a href="/streams/glass">`) {
			t.Error("the card does not lead to the page of the stream")
		}
	})
}

func TestPublishedStreamCardFitsManyLogos(t *testing.T) {
	names := strings.Fields("a b c d e f g h")
	stream := streams.PublicStream{Slug: "s", Text: streams.Text{Names: english("Long")}}
	for _, name := range names {
		stream.Stages = append(stream.Stages, streams.Stage{Scope: org.Scope{Org: name, Stream: "s"}})
	}
	card := publishedStreamCard(stream, organizationDirectory{}, "en")
	if len(card.Organizations) != 5 || card.MoreOrganizations != 3 || card.OrganizationNames != strings.Join(names, ", ") {
		t.Errorf("logos = %d, more = %d, names = %q", len(card.Organizations), card.MoreOrganizations, card.OrganizationNames)
	}
	stream.Stages = stream.Stages[:6]
	if card = publishedStreamCard(stream, organizationDirectory{}, "en"); len(card.Organizations) != 6 || card.MoreOrganizations != 0 {
		t.Errorf("logos = %d, more = %d, want all six", len(card.Organizations), card.MoreOrganizations)
	}
}

func TestPublicPagesHideAnOrganizationUntilItIsConfirmed(t *testing.T) {
	b := newAdminStreamsBench(t, "b", "c<b")
	b.publish("c--s", procurement, english("Glass"))
	b.put("a", "b<a", "d<c")

	for _, target := range []string{"/", "/streams/public", "/streams/glass"} {
		p := b.visit(target)
		b.says(p, "stream_stages_other", "count", 2)
		b.says(p, "stream_organizations_other", "count", 2)
		for _, hidden := range []string{"Org a", "Org d", "A (", "/admin", "data-mark"} {
			if strings.Contains(p.raw, hidden) {
				t.Errorf("%s shows %q", target, hidden)
			}
		}
	}
}

func TestPublicHomeAsksTheIdentityStoreOnce(t *testing.T) {
	b := newAdminStreamsBench(t, "a", "b", "c<b")
	b.publish("a--s", procurement, english("Glass"))
	b.publish("c--s", procurement, english("Zinc"))
	identity := b.server.identity.(*fakeIdentityStore)
	list, calls := identity.listOrganizationsFunc, 0
	identity.listOrganizationsFunc = func(ctx context.Context) ([]IdentityOrg, error) {
		calls++
		return list(ctx)
	}
	for _, target := range []string{"/", "/streams/public", "/streams/zinc"} {
		calls = 0
		if b.visit(target); calls != 1 {
			t.Errorf("%s asked %d times", target, calls)
		}
	}
}

func TestPublicPagesNeverShowFormataStreams(t *testing.T) {
	b := newAdminStreamsBench(t)
	dir := t.TempDir()
	writePublicHomeWorkflowConfig(t, dir+"/old.yaml", "Old formata stream", "string", "Old")
	key := mustPackCatalogKey(t, b.store, dir, "Old formata stream")
	if p := b.visit("/"); strings.Contains(p.raw, "Old formata stream") {
		t.Error("the home shows a Formata stream")
	}
	if rec := b.do(http.MethodGet, "/streams/"+key, "", nil); rec.Code != http.StatusNotFound {
		t.Errorf("the page of a Formata stream = %d", rec.Code)
	}
}

func TestPublicPagesWhenAStoreIsDown(t *testing.T) {
	configs := newAdminStreamsBench(t)
	configs.server.streams = streams.NewCatalog(brokenConfigStore{configs.server.orgConfigs}, streams.NewMemoryRecords())
	taxonomy := newAdminStreamsBench(t, "a")
	taxonomy.publish("a--s", procurement, english("Glass"))
	taxonomy.server.store = &failingListCategoriesStore{MemoryStore: taxonomy.store, err: errors.New("mongo://secret down")}
	for _, b := range []*adminStreamsBench{configs, taxonomy} {
		for _, target := range []string{"/", "/streams/public", "/streams/glass"} {
			rec := b.do(http.MethodGet, target, "", nil)
			if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "secret") {
				t.Errorf("%s = %d %s", target, rec.Code, rec.Body)
			}
		}
	}
}

func TestPublicStreamsPartialMethodAndMarkup(t *testing.T) {
	b := newAdminStreamsBench(t)
	if rec := b.do(http.MethodPost, "/streams/public", "", nil); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST = %d", rec.Code)
	}
	raw := b.visit("/streams/public").raw
	if !strings.HasPrefix(raw, `<div class="public-home-streams-split" id="streams">`) || strings.Contains(raw, "public-home-hero") {
		t.Errorf("the partial is not just the swap target: %s", raw)
	}
}

func TestPublicHomeWithoutAStoreForLogos(t *testing.T) {
	server := &Server{store: NewMemoryStore(), tmpl: parseTestTemplates(t)}
	rec := httptest.NewRecorder()
	server.handlePublicHome(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
}
