package public

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

var cardTitle = regexp.MustCompile(`<h3 class="published-stream-card-title"> <a href="([^"]*)">([^<]*)</a>`)

func cards(p visitedPage) string {
	var names []string
	for _, m := range cardTitle.FindAllStringSubmatch(p.raw, -1) {
		names = append(names, m[2])
	}
	return strings.Join(names, ", ")
}

var sidebarLink = regexp.MustCompile(`(?s)<a class="category-sidebar-subcategory([^"]*)".*?</a>`)

// sidebar tells the links as "name number", with * for the selected and - for a muted one.
func sidebar(p visitedPage) string {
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
	inEachLanguage(t, func(t *testing.T, locale string) {
		b := newPublicBench(t, "a", "b", "c", "d")
		b.locale = locale
		b.publish("a--s", atProcurement, localized.Text{"en": "Zinc", "it": "Alluminio"})
		b.publish("b--s", atProcurement, localized.Text{"en": "Glass", "it": "Vetro"})
		b.name("c--s", atProcurement, localized.Text{"en": "Secret draft", "it": "Bozza segreta"})
		b.publish("d--s", atFulfillment, localized.Text{"en": "Gone soon", "it": "Presto sparito"})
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
	b := newPublicBench(t, "a", "b", "c", "d", "e")
	b.publish("a--s", streams.SubCategory{Category: "supply-chain", Slug: "removed"}, inEnglish("Aaa without a category"))
	b.publish("b--s", atFulfillment, inEnglish("Écrans"))
	b.publish("c--s", atFulfillment, inEnglish("Zinc"))
	b.publish("d--s", atProcurement, inEnglish("tin"))
	b.publish("e--s", atProcurement, inEnglish("Silver"))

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
	b := newPublicBench(t, "a", "b")
	b.publish("a--s", atProcurement, inEnglish("Glass"))
	b.publish("b--s", atProcurement, inEnglish("Zinc"))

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
	inEachLanguage(t, func(t *testing.T, locale string) {
		b := newPublicBench(t, "a")
		b.locale = locale
		b.publish("a--s", atProcurement, inEnglish("Glass"))
		p := b.visit("/")
		for count, name := range map[int]string{1: "Procurement", 0: "Order Fulfillment"} {
			key := "public_streams_count_other"
			shown := ""
			if count == 1 {
				key, shown = "public_streams_count_one", `<span class="category-sidebar-count" aria-hidden="true">1</span> `
			}
			want := `<span>` + name + `</span> ` + shown + `<span class="u-visually-hidden">, ` + b.words[locale].T(key, "count", count) + `</span>`
			if !strings.Contains(p.raw, want) {
				t.Errorf("no %s", want)
			}
		}
	})
}

func TestPublicHomeEmptyStates(t *testing.T) {
	inEachLanguage(t, func(t *testing.T, locale string) {
		b := newPublicBench(t, "a")
		b.locale = locale
		query := "?category=supply-chain&subCategory=order-fulfillment"
		for _, target := range []string{"/", "/" + query} {
			p := b.visit(target)
			b.says(p, "public_streams_none")
			b.saysNot(p, "public_streams_see_all")
		}

		b.publish("a--s", atProcurement, inEnglish("Glass"))
		p := b.visit("/" + query)
		b.says(p, "public_streams_none_here")
		b.says(p, "public_streams_see_all")
		if cards(p) != "" {
			t.Errorf("cards = %q", cards(p))
		}
	})
}

func TestPublishedStreamCard(t *testing.T) {
	inEachLanguage(t, func(t *testing.T, locale string) {
		b := newPublicBench(t, "a", "b<a", "c")
		b.locale = locale
		b.putConfig(org.OrgConfig{Org: "c", Stream: &org.StreamConfig{Key: "s", Title: "C"}})
		b.publish("b--s", atProcurement, localized.Text{"en": "Glass", "it": "Vetro"})
		b.publish("c--s", atFulfillment, localized.Text{"en": "Paper", "it": "Carta"})

		p := b.visit("/")
		b.says(p, "stream_stages_other", "count", 2)
		b.says(p, "stream_organizations_other", "count", 2)
		b.says(p, "public_stream_organization_names", "names", "Org a, Org b")
		b.says(p, "stream_stages_one")
		if want := map[string]string{"en": "About Glass", "it": "Su Vetro"}[locale]; !strings.Contains(p.text, want) {
			t.Errorf("no description %q", want)
		}
		if n := strings.Count(p.text, b.words[locale].T("public_stream_passports")); n != 1 {
			t.Errorf("%d cards have the passport badge, want only the one whose product has Passports", n)
		}
		if !strings.Contains(p.raw, `<a href="/streams/glass">`) {
			t.Error("the card does not lead to the page of the stream")
		}
	})
}

func TestPublishedStreamCardFitsManyLogos(t *testing.T) {
	names := strings.Fields("a b c d e f g h")
	stream := streams.PublicStream{Slug: "s", Text: streams.Text{Names: inEnglish("Long")}}
	for _, name := range names {
		stream.Stages = append(stream.Stages, streams.Stage{Scope: org.Scope{Org: name, Stream: "s"}})
	}
	card := streamCard(stream, Organizations{}, "en")
	if len(card.Organizations) != 5 || card.MoreOrganizations != 3 || card.OrganizationNames != strings.Join(names, ", ") {
		t.Errorf("logos = %d, more = %d, names = %q", len(card.Organizations), card.MoreOrganizations, card.OrganizationNames)
	}
	stream.Stages = stream.Stages[:6]
	if card = streamCard(stream, Organizations{}, "en"); len(card.Organizations) != 6 || card.MoreOrganizations != 0 {
		t.Errorf("logos = %d, more = %d, want all six", len(card.Organizations), card.MoreOrganizations)
	}
}

func TestPublicPagesHideAnOrganizationUntilItIsConfirmed(t *testing.T) {
	b := newPublicBench(t, "b", "c<b")
	b.publish("c--s", atProcurement, inEnglish("Glass"))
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
	b := newPublicBench(t, "a", "b", "c<b")
	b.publish("a--s", atProcurement, inEnglish("Glass"))
	b.publish("c--s", atProcurement, inEnglish("Zinc"))
	idp := b.server.identity.(*identitytest.Store)
	list, calls := idp.ListOrganizationsFunc, 0
	idp.ListOrganizationsFunc = func(ctx context.Context) ([]identity.Org, error) {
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

func TestPublicPagesWhenAStoreIsDown(t *testing.T) {
	configs := newPublicBench(t)
	configs.server.streams = streams.NewCatalog(unlistablePublicConfigs{configs.server.orgConfigs}, streams.NewMemoryRecords())
	taxonomy := newPublicBench(t, "a")
	taxonomy.publish("a--s", atProcurement, inEnglish("Glass"))
	taxonomy.server.store = unlistableCategories{taxonomy.server.store}
	for _, b := range []*publicBench{configs, taxonomy} {
		for _, target := range []string{"/", "/streams/public", "/streams/glass"} {
			rec := b.do(http.MethodGet, target, "", nil)
			if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "secret") {
				t.Errorf("%s = %d %s", target, rec.Code, rec.Body)
			}
		}
	}
}

func TestPublicStreamsPartialMethodAndMarkup(t *testing.T) {
	b := newPublicBench(t)
	if rec := b.do(http.MethodPost, "/streams/public", "", nil); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST = %d", rec.Code)
	}
	raw := b.visit("/streams/public").raw
	if !strings.HasPrefix(raw, `<div class="public-home-streams-split" id="streams">`) || strings.Contains(raw, "public-home-hero") {
		t.Errorf("the partial is not just the swap target: %s", raw)
	}
}

func TestPublicHomeWhileTheIdentityStoreIsDown(t *testing.T) {
	idp := &identitytest.Store{ListOrganizationsFunc: func(context.Context) ([]identity.Org, error) { return nil, errors.New("down") }}
	server := &testArea{store: taxonomy.NewMemoryStore(), identity: idp, site: pagetest.Site(t)}
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
}

func TestHandlePublicHomeIsBlankAndPublic(t *testing.T) {
	server := &testArea{
		store:    taxonomy.NewMemoryStore(),
		identity: &identitytest.Store{},
		site:     pagetest.Site(t),
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "" {
		t.Fatalf("unexpected redirect to %q", loc)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `class="topbar`) {
		t.Fatalf("expected shared topbar on public home, got %q", body)
	}
	if !strings.Contains(body, `id="theme-toggle"`) {
		t.Fatalf("expected theme toggle on public home, got %q", body)
	}
	if !strings.Contains(body, `href="/login"`) {
		t.Fatalf("expected Login link on public home, got %q", body)
	}
	if !strings.Contains(body, `btn btn-ghost btn-lg nav-action`) {
		t.Fatalf("expected shared topbar Login control on public home, got %q", body)
	}
	if !strings.Contains(body, `d="M15 12H3"`) {
		t.Fatalf("expected login icon in topbar on public home, got %q", body)
	}
	loginLabel := publicVisitor(t, "en").T("chrome_login_nav")
	if !strings.Contains(body, loginLabel) {
		t.Fatalf("expected %q label on public home, got %q", loginLabel, body)
	}
	if strings.Contains(body, `class="public-home-header"`) {
		t.Fatalf("expected no marketing header on public home, got %q", body)
	}
	if strings.Contains(body, `class="public-home-signin`) {
		t.Fatalf("expected no landing Sign In chrome on public home, got %q", body)
	}
	if !strings.Contains(body, `class="site-footer"`) {
		t.Fatalf("expected shared site-footer on public home, got %q", body)
	}
	if !strings.Contains(body, `class="public-home"`) {
		t.Fatalf("expected public landing markup, got %q", body)
	}
	if !strings.Contains(body, publicVisitor(t, "en").T("public_marketing_hero_title")) {
		t.Fatalf("expected landing hero copy, got %q", body)
	}
	if strings.Contains(body, `account-trigger`) || strings.Contains(body, `Signed in as`) {
		t.Fatalf("expected no logged-in account chrome on public home, got %q", body)
	}
	if strings.Contains(body, `>Dashboard</a>`) {
		t.Fatalf("expected no Dashboard link when logged out, got %q", body)
	}
	if !strings.Contains(body, `class="site-footer-legal"`) {
		t.Fatalf("expected legal prose slot in site footer, got %q", body)
	}
	footerChrome := publicVisitor(t, "en")
	if !strings.Contains(body, footerChrome.T("site_footer_copyright")) {
		t.Fatalf("expected AGPL legal copy in site footer, got %q", body)
	}
	if !strings.Contains(body, "101161109") {
		t.Fatalf("expected CLOSER funding copy in site footer, got %q", body)
	}
	if !strings.Contains(body, "101228240") {
		t.Fatalf("expected Even Closer funding copy in site footer, got %q", body)
	}
	if strings.Contains(body, `class="site-footer-heading"`) {
		t.Fatalf("expected parked footer nav columns not rendered, got %q", body)
	}
	if strings.Contains(body, `>Platform</p>`) {
		t.Fatalf("expected Platform footer heading not rendered, got %q", body)
	}
	if err := publicVisitor(t, "en").ExecuteTemplate(io.Discard, "public_home_footer_nav", nil); err != nil {
		t.Fatalf("expected parked template define public_home_footer_nav: %v", err)
	}
}

func TestHandlePublicHomeLocalizesByCookie(t *testing.T) {
	store := taxonomy.NewMemoryStore()
	seedPublicCategories(t, store)
	server := &testArea{
		site:     pagetest.Site(t),
		identity: &identitytest.Store{},
		store:    store,
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "PARAGLIDE_LOCALE", Value: "en"})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`<html lang="en">`,
		`id="locale-menu"`,
		`icon-flag-en`,
		`/locale?lang=it`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in body:\n%s", want, body)
		}
	}
}

func TestPublicHomePath(t *testing.T) {
	cases := []struct {
		cat, sub, want string
	}{
		{"supply-chain", "procurement", "/?category=supply-chain&subCategory=procurement"},
		{"  supply-chain  ", "  procurement  ", "/?category=supply-chain&subCategory=procurement"},
		{"", "procurement", "/"},
		{"supply-chain", "", "/"},
		{"", "", "/"},
		{"  ", "  ", "/"},
	}
	for _, tc := range cases {
		if got := homePath(tc.cat, tc.sub); got != tc.want {
			t.Fatalf("homePath(%q, %q) = %q, want %q", tc.cat, tc.sub, got, tc.want)
		}
	}
}

func TestHandlePublicHomeShowsDashboardWhenLoggedIn(t *testing.T) {
	now := time.Date(2026, 7, 23, 12, 0, 0, 0, time.UTC)
	server := &testArea{
		store: taxonomy.NewMemoryStore(),
		site:  pagetest.Site(t),
		identity: &identitytest.Store{
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				if sessionSecret != "session-public-home" {
					return identity.Session{}, identity.ErrUnauthorized
				}
				return identitytest.Session(sessionSecret, "user-1", now.Add(24*time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{ID: "user-1", Email: "user@example.com", Status: "active"}, nil
			},
		},
		now: func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-public-home"})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `account-menu`) {
		t.Fatalf("expected account menu when logged in, got %q", body)
	}
	if !strings.Contains(body, `href="/my"`) || !strings.Contains(body, "Dashboard") {
		t.Fatalf("expected Dashboard when logged in, got %q", body)
	}
	if strings.Contains(body, `class="public-home-header"`) {
		t.Fatalf("expected no marketing header when logged in, got %q", body)
	}
	if strings.Contains(body, `class="public-home-signin`) {
		t.Fatalf("expected no landing Sign In chrome when logged in, got %q", body)
	}
	if !strings.Contains(body, `class="topbar`) {
		t.Fatalf("expected shared topbar when logged in, got %q", body)
	}
	if strings.Contains(body, `href="/login"`) {
		t.Fatalf("expected no topbar Login link when logged in, got %q", body)
	}
}
