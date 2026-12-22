package main

import (
	"context"
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestHandlePublicHomeIsBlankAndPublic(t *testing.T) {
	server := &Server{
		store: taxonomy.NewMemoryStore(),
		site:  testSite(t),
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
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
	loginLabel := loadTestCatalogs(t)[page.DefaultLocale].T("chrome_login_nav")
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
	if !strings.Contains(body, testCatalogT(t, "public_marketing_hero_title")) {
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
	footerChrome := loadTestCatalogs(t)[page.DefaultLocale]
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
	if err := parseTestTemplates(t).ExecuteTemplate(io.Discard, "public_home_footer_nav", nil); err != nil {
		t.Fatalf("expected parked template define public_home_footer_nav: %v", err)
	}
}

func TestHandlePublicHomeShowsDashboardWhenLoggedIn(t *testing.T) {
	now := time.Date(2026, 7, 23, 12, 0, 0, 0, time.UTC)
	server := &Server{
		store: taxonomy.NewMemoryStore(),
		site:  testSite(t),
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
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-public-home"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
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

func TestHandleHomeRequiresAuthAtMy(t *testing.T) {
	server := &Server{
		store:       taxonomy.NewMemoryStore(),
		site:        siteOf(testTemplates()),
		enforceAuth: true,
	}
	req := httptest.NewRequest(http.MethodGet, "/my", nil)
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want redirect", rec.Code)
	}
	if got := rec.Header().Get("Location"); !strings.HasPrefix(got, "/login?next=") {
		t.Fatalf("location = %q", got)
	}
}

// newHomeCatalogServer has two stages of acme and one of another Organization. The
// operator can start alpha; beta starts with somebody else.
func newHomeCatalogServer(t *testing.T) (server *Server, sessionID string) {
	t.Helper()
	now := time.Now().UTC()
	sessionID = "session-my-home-catalog"
	server = &Server{
		authorizer: fakeAuthorizer{},
		store:      taxonomy.NewMemoryStore(),
		identity: testIdentityForSessions(now, map[string]AccountUser{sessionID: {
			ID: primitive.NewObjectID(), Email: "member@example.com", OrgSlug: "acme",
			RoleSlugs: []string{"operator"}, Status: "active", CreatedAt: now,
		}}),
		site:        testSite(t),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	seedPlatformAdminTaxonomy(t, server.store)
	putStage(t, server, org.Scope{Org: "acme", Stream: "alpha"}, testStage{
		Title: "Startable stage", Description: "What alpha is for", Category: "supply-chain", SubCategory: "procurement",
	})
	putStage(t, server, org.Scope{Org: "acme", Stream: "beta"}, testStage{Title: "Later stage", First: "somebody-else", Second: "operator"})
	putStage(t, server, org.Scope{Org: "other", Stream: "gamma"}, testStage{Title: "Stage of another Organization"})
	return server, sessionID
}

func TestHandleHomeCatalogWiring(t *testing.T) {
	server, sessionID := newHomeCatalogServer(t)

	req := httptest.NewRequest(http.MethodGet, "/my", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`class="my-home-discovery stream-taxonomy-catalog"`,
		`id="home-stream-discovery"`,
		`id="home-stream-discovery-filter"`,
		`id="home-stream-discovery-results"`,
		`name="category"`,
		`name="subCategory"`,
		`hx-push-url="false"`,
		testCatalogT(t, "stream_taxonomy_all_categories"),
		testCatalogT(t, "stream_taxonomy_all_subcategories"),
		testCatalogT(t, "stream_taxonomy_uncategorized"),
		`aria-label="` + html.EscapeString(loadTestCatalogs(t)[page.DefaultLocale].T("my_home_streams_aria")) + `"`,
		`class="public-home-stream-grid"`,
		"Startable stage",
		"What alpha is for",
		`href="/my/streams/alpha/"`,
		"stage-card-start",
		`action="/my/streams/alpha/instance/start"`,
		"Later stage",
		`href="/my/streams/beta/"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in affiliated discovery, got: %s", want, body)
		}
	}

	for _, gone := range []string{
		"Stage of another Organization",
		`/my/streams/gamma/`,
		`action="/my/streams/beta/instance/start"`,
		`href="#cat-`,
		`id="my-home-category-sidebar"`,
		`class="category-sidebar"`,
		`class="my-home-catalog"`,
		`nav-drawer-trigger`,
	} {
		if strings.Contains(body, gone) {
			t.Fatalf("did not expect %q in affiliated discovery, got: %s", gone, body)
		}
	}

	t.Run("full page ignores taxonomy query", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/my?category=uncategorized", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		body := rec.Body.String()
		for _, want := range []string{"Startable stage", "Later stage"} {
			if !strings.Contains(body, want) {
				t.Fatalf("full page query must not filter %q from %s", want, body)
			}
		}
	})

	t.Run("htmx category refreshes filter and results", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/my?category=supply-chain", nil)
		req.Header.Set("HX-Request", "true")
		req.Header.Set("HX-Target", homeDiscoveryCatalogTargetID)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
		}
		body := rec.Body.String()
		for _, want := range []string{
			`id="home-stream-discovery"`,
			`id="home-stream-discovery-filter"`,
			`id="home-stream-discovery-results"`,
			"Startable stage",
			"Procurement",
			"Order Fulfillment",
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("category partial missing %q in %s", want, body)
			}
		}
		for _, gone := range []string{"Later stage", "<html", `class="topbar`} {
			if strings.Contains(body, gone) {
				t.Fatalf("category partial must not contain %q, got: %s", gone, body)
			}
		}
	})

	t.Run("htmx subcategory refreshes results only", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/my?category=supply-chain&subCategory=procurement", nil)
		req.Header.Set("HX-Request", "true")
		req.Header.Set("HX-Target", homeDiscoveryResultsTargetID)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
		}
		body := rec.Body.String()
		if !strings.Contains(body, `id="home-stream-discovery-results"`) || !strings.Contains(body, "Startable stage") {
			t.Fatalf("subcategory results missing expected stream: %s", body)
		}
		for _, gone := range []string{
			`id="home-stream-discovery"`,
			`id="home-stream-discovery-filter"`,
			"Later stage",
			"<html",
		} {
			if strings.Contains(body, gone) {
				t.Fatalf("results partial must not contain %q, got: %s", gone, body)
			}
		}
	})
	t.Run("platform admin home uses quick actions without catalog", func(t *testing.T) {
		t.Setenv("ADMIN_EMAIL", "admin@example.com")
		t.Setenv("ADMIN_PASSWORD", "change-me")
		paServer := &Server{
			authorizer:  fakeAuthorizer{},
			store:       server.store,
			identity:    &identitytest.Store{},
			site:        testSite(t),
			enforceAuth: true,
			orgConfigs:  server.orgConfigs,
			now:         server.now,
		}
		paReq := httptest.NewRequest(http.MethodGet, "/my", nil)
		paReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
		paRec := httptest.NewRecorder()
		testMux(paServer).ServeHTTP(paRec, paReq)
		if paRec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", paRec.Code, http.StatusOK)
		}
		paBody := paRec.Body.String()
		chrome := loadTestCatalogs(t)[page.DefaultLocale]
		for _, want := range []string{
			`aria-label="` + html.EscapeString(chrome.T("my_home_quick_actions_aria")) + `"`,
			`class="my-home-quick-actions-list"`,
			`href="/admin/stages"`,
			chrome.T("my_home_manage_stages"),
			`href="/admin/organizations"`,
			chrome.T("my_home_manage_orgs"),
			`href="/admin/categories"`,
			chrome.T("my_home_manage_categories"),
			`btn-lg btn-secondary`,
		} {
			if !strings.Contains(paBody, want) {
				t.Fatalf("expected %q in PA home quick actions, got: %s", want, paBody)
			}
		}
		for _, gone := range []string{
			`id="my-home-category-sidebar"`,
			`class="my-home-catalog"`,
			`class="my-home-discovery"`,
			chrome.T("my_home_choose_stream_heading"),
			"Startable stage",
			"stage-card-start",
		} {
			if strings.Contains(paBody, gone) {
				t.Fatalf("PA home must not present stream catalog, got %q in: %s", gone, paBody)
			}
		}
	})

	t.Run("empty discovery does not mount taxonomy filter", func(t *testing.T) {
		emptyStore := taxonomy.NewMemoryStore()
		seedPlatformAdminTaxonomy(t, emptyStore)
		emptyServer := &Server{
			authorizer:  fakeAuthorizer{},
			store:       emptyStore,
			identity:    server.identity,
			site:        testSite(t),
			enforceAuth: true,
			now:         server.now,
		}
		emptyReq := httptest.NewRequest(http.MethodGet, "/my", nil)
		emptyReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		emptyRec := httptest.NewRecorder()
		testMux(emptyServer).ServeHTTP(emptyRec, emptyReq)
		if emptyRec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", emptyRec.Code, http.StatusOK)
		}
		emptyBody := emptyRec.Body.String()
		emptyChrome := loadTestCatalogs(t)[page.DefaultLocale]
		for _, want := range []string{
			`class="empty-state-title">` + html.EscapeString(emptyChrome.T("my_home_empty_title")) + `<`,
			emptyChrome.T("my_home_empty_affiliated_hint"),
		} {
			if !strings.Contains(emptyBody, want) {
				t.Fatalf("expected %q in empty discovery home, got: %s", want, emptyBody)
			}
		}
		for _, gone := range []string{
			`id="home-stream-discovery"`,
			`id="home-stream-discovery-filter"`,
			"match these filters",
			`name="category"`,
		} {
			if strings.Contains(emptyBody, gone) {
				t.Fatalf("empty discovery must not mount filter (%q), got: %s", gone, emptyBody)
			}
		}
	})
}

func TestListDiscoveryStreams(t *testing.T) {
	server, _ := newHomeCatalogServer(t)
	for name, user := range map[string]*AccountUser{
		"nobody":         nil,
		"platform admin": {IsPlatformAdmin: true, OrgSlug: "acme", RoleSlugs: []string{"operator"}},
		"unaffiliated":   {RoleSlugs: []string{"operator"}, Status: "active"},
	} {
		if items, err := server.listDiscoveryStreams(t.Context(), user); err != nil || len(items) != 0 {
			t.Fatalf("%s discovers %+v, %v; want nothing", name, items, err)
		}
	}

	reviewer := &AccountUser{OrgSlug: "acme", RoleSlugs: []string{"somebody-else"}, Status: "active"}
	items, err := server.listDiscoveryStreams(t.Context(), reviewer)
	if err != nil || len(items) != 2 {
		t.Fatalf("discovery = %+v, %v; want the two stages of acme", items, err)
	}
	// alpha sorts first by key, but a stage the viewer can start goes before the rest.
	if first := items[0]; !first.Startable || first.Href != "/my/streams/beta/" || first.StartAction != "/my/streams/beta/instance/start" {
		t.Fatalf("first = %+v, want startable beta", first)
	}
	if second := items[1]; second.Startable || second.StartAction != "" || second.Href != "/my/streams/alpha/" {
		t.Fatalf("second = %+v, want alpha without Start", second)
	}
}

func TestListDiscoveryStreamsReportsAStoreError(t *testing.T) {
	server, _ := newHomeCatalogServer(t)
	server.orgConfigs = unlistableStagesStore{server.orgConfigs}
	user := &AccountUser{OrgSlug: "acme", Status: "active"}
	if items, err := server.listDiscoveryStreams(t.Context(), user); err == nil {
		t.Fatalf("discovery = %+v, nil; want the store error", items)
	}
}

func TestOrgStreamIsStartable(t *testing.T) {
	server, _ := newHomeCatalogServer(t)
	cfg, err := server.loadOrgActiveConfig(t.Context(), org.Scope{Org: "acme", Stream: "alpha"})
	if err != nil {
		t.Fatal(err)
	}
	operator := AccountUser{OrgSlug: "acme", RoleSlugs: []string{"operator"}, Status: "active"}
	if !orgStreamIsStartable(&operator, cfg) {
		t.Fatal("the role of the first Task must be able to start")
	}
	if orgStreamIsStartable(&operator, org.OrgConfig{}) {
		t.Fatal("a Config without a stream must not be startable")
	}
	for name, user := range map[string]*AccountUser{
		"nobody":         nil,
		"platform admin": {IsPlatformAdmin: true, OrgSlug: "acme", RoleSlugs: []string{"operator"}},
		"unaffiliated":   {RoleSlugs: []string{"operator"}, Status: "active"},
		"later role":     {OrgSlug: "acme", RoleSlugs: []string{"reviewer"}, Status: "active"},
	} {
		if orgStreamIsStartable(user, cfg) {
			t.Fatalf("%s must not be able to start", name)
		}
	}
}

func TestPagesAnswerServerErrorWhenTheirTemplateFails(t *testing.T) {
	server, sessionID := newHomeCatalogServer(t)
	server.site = siteOf(`{{define "other"}}x{{end}}`)
	for _, target := range []string{"/my", "/my/streams/alpha/"} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("GET %s status = %d, want %d", target, rec.Code, http.StatusInternalServerError)
		}
	}
}
