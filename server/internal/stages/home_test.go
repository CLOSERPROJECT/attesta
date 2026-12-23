package stages

import (
	"bytes"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestHandleHomeRequiresAuthAtMy(t *testing.T) {
	server := &testArea{
		store: taxonomy.NewMemoryStore(),
		site:  pagetest.SiteOf(`{{define "none"}}{{end}}`),
	}
	req := httptest.NewRequest(http.MethodGet, "/my", nil)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want redirect", rec.Code)
	}
	if got := rec.Header().Get("Location"); !strings.HasPrefix(got, "/login?next=") {
		t.Fatalf("location = %q", got)
	}
}

// newHomeCatalogServer has two stages of acme and one of another Organization. The
// operator can start alpha; beta starts with somebody else.
func newHomeCatalogServer(t *testing.T) (server *testArea, sessionID string) {
	t.Helper()
	now := time.Now().UTC()
	sessionID = "session-my-home-catalog"
	server = &testArea{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		identity: accesstest.People(now, map[string]access.User{sessionID: {
			Email: "member@example.com", OrgSlug: "acme",
			RoleSlugs: []string{"operator"}, Status: "active",
		}}),
		site: stageSite(t),
		now:  func() time.Time { return now },
	}
	seedStageCategories(t, server.store)
	putStageFixture(t, server, org.Scope{Org: "acme", Stream: "alpha"}, stageFixture{
		Title: "Startable stage", Description: "What alpha is for", Category: "supply-chain", SubCategory: "procurement",
	})
	putStageFixture(t, server, org.Scope{Org: "acme", Stream: "beta"}, stageFixture{Title: "Later stage", First: "somebody-else", Second: "operator"})
	putStageFixture(t, server, org.Scope{Org: "other", Stream: "gamma"}, stageFixture{Title: "Stage of another Organization"})
	return server, sessionID
}

func TestHandleHomeCatalogWiring(t *testing.T) {
	server, sessionID := newHomeCatalogServer(t)

	req := httptest.NewRequest(http.MethodGet, "/my", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)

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
		stageText(t, "stream_taxonomy_all_categories"),
		stageText(t, "stream_taxonomy_all_subcategories"),
		stageText(t, "stream_taxonomy_uncategorized"),
		`aria-label="` + html.EscapeString(stageVisitor(t, "en").T("my_home_streams_aria")) + `"`,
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
		server.ServeHTTP(rec, req)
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
		req.Header.Set("HX-Target", homeCatalogID)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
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
		req.Header.Set("HX-Target", homeCatalogResultsID)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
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
		paServer := &testArea{
			authorizer: accesstest.Cerbos{},
			store:      server.store,
			identity:   &identitytest.Store{},
			site:       stageSite(t),
			orgConfigs: server.orgConfigs,
			now:        server.now,
		}
		paReq := httptest.NewRequest(http.MethodGet, "/my", nil)
		paReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		paRec := httptest.NewRecorder()
		paServer.ServeHTTP(paRec, paReq)
		if paRec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", paRec.Code, http.StatusOK)
		}
		paBody := paRec.Body.String()
		chrome := stageVisitor(t, "en")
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
		seedStageCategories(t, emptyStore)
		emptyServer := &testArea{
			authorizer: accesstest.Cerbos{},
			store:      emptyStore,
			identity:   server.identity,
			site:       stageSite(t),
			now:        server.now,
		}
		emptyReq := httptest.NewRequest(http.MethodGet, "/my", nil)
		emptyReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		emptyRec := httptest.NewRecorder()
		emptyServer.ServeHTTP(emptyRec, emptyReq)
		if emptyRec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", emptyRec.Code, http.StatusOK)
		}
		emptyBody := emptyRec.Body.String()
		emptyChrome := stageVisitor(t, "en")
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

func TestOwnStages(t *testing.T) {
	server, _ := newHomeCatalogServer(t)
	for name, user := range map[string]*access.User{
		"nobody":         nil,
		"platform admin": {IsPlatformAdmin: true, OrgSlug: "acme", RoleSlugs: []string{"operator"}},
		"unaffiliated":   {RoleSlugs: []string{"operator"}, Status: "active"},
	} {
		if items, err := server.pages().ownStages(t.Context(), user); err != nil || len(items) != 0 {
			t.Fatalf("%s discovers %+v, %v; want nothing", name, items, err)
		}
	}

	reviewer := &access.User{OrgSlug: "acme", RoleSlugs: []string{"somebody-else"}, Status: "active"}
	items, err := server.pages().ownStages(t.Context(), reviewer)
	if err != nil || len(items) != 2 {
		t.Fatalf("discovery = %+v, %v; want the two stages of acme", items, err)
	}
	// alpha sorts first by key, but a stage the viewer can start goes before the rest.
	if first := items[0]; !first.Card.Startable || first.Card.Card.Href != "/my/streams/beta/" || first.Card.StartAction != "/my/streams/beta/instance/start" {
		t.Fatalf("first = %+v, want startable beta", first)
	}
	if second := items[1]; second.Card.Startable || second.Card.StartAction != "" || second.Card.Card.Href != "/my/streams/alpha/" {
		t.Fatalf("second = %+v, want alpha without Start", second)
	}
}

func TestOwnStagesReportsAStoreError(t *testing.T) {
	server, _ := newHomeCatalogServer(t)
	server.orgConfigs = unlistableStageConfigs{server.orgConfigs}
	user := &access.User{OrgSlug: "acme", Status: "active"}
	if items, err := server.pages().ownStages(t.Context(), user); err == nil {
		t.Fatalf("discovery = %+v, nil; want the store error", items)
	}
}

func TestStageStartableBy(t *testing.T) {
	server, _ := newHomeCatalogServer(t)
	stage, err := server.pages().load(t.Context(), org.Scope{Org: "acme", Stream: "alpha"})
	if err != nil {
		t.Fatal(err)
	}
	operator := access.User{OrgSlug: "acme", RoleSlugs: []string{"operator"}, Status: "active"}
	if !stage.startableBy(&operator) {
		t.Fatal("the role of the first Task must be able to start")
	}
	if (Stage{org: "acme"}).startableBy(&operator) {
		t.Fatal("a Config without a stream must not be startable")
	}
	for name, user := range map[string]*access.User{
		"platform admin": {IsPlatformAdmin: true, OrgSlug: "acme", RoleSlugs: []string{"operator"}},
		"unaffiliated":   {RoleSlugs: []string{"operator"}, Status: "active"},
		"later role":     {OrgSlug: "acme", RoleSlugs: []string{"reviewer"}, Status: "active"},
	} {
		if stage.startableBy(user) {
			t.Fatalf("%s must not be able to start", name)
		}
	}
}

func TestPagesAnswerServerErrorWhenTheirTemplateFails(t *testing.T) {
	server, sessionID := newHomeCatalogServer(t)
	server.site = pagetest.SiteOf(`{{define "other"}}x{{end}}`)
	for _, target := range []string{"/my", "/my/streams/alpha/"} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("GET %s status = %d, want %d", target, rec.Code, http.StatusInternalServerError)
		}
	}
}

func TestHomePickerBodyRendersDiscoveryStreams(t *testing.T) {
	tmpl := stageVisitor(t, "en")
	var out bytes.Buffer
	view := homeView{
		Base: page.Base{Body: "home_picker_body"},
		DiscoveryCatalog: &CatalogView{
			ID: homeCatalogID,
			Results: catalogResultsView{Streams: []managedStageCardView{
				{
					Startable:   true,
					StartAction: "/my/streams/wf-start/instance/start",
					Card:        stageCardView{Name: "Startable Stream", Href: "/my/streams/wf-start/"},
				},
				{
					Card: stageCardView{Name: "Watch Stream", Href: "/my/streams/wf-watch/"},
				},
			}},
		},
	}
	if err := tmpl.ExecuteTemplate(&out, "home_picker_body", view); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`class="my-home-discovery stream-taxonomy-catalog"`,
		`aria-label="` + html.EscapeString(stageVisitor(t, "en").T("my_home_streams_aria")) + `"`,
		`class="public-home-stream-grid"`,
		"Startable Stream",
		"Watch Stream",
		"stage-card-start",
		`action="/my/streams/wf-start/instance/start"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in %s", want, body)
		}
	}
	if strings.Contains(body, `action="/my/streams/wf-watch/instance/start"`) {
		t.Fatalf("non-startable card must not expose Start, got: %s", body)
	}
	for _, gone := range []string{
		`class="my-home-catalog"`,
		`id="my-home-category-sidebar"`,
		`nav-drawer-trigger`,
		`class="category-sidebar"`,
		`my_home_stream_group`,
		"<h2>Streams</h2>",
		"Streams your organization participates in",
	} {
		if strings.Contains(body, gone) {
			t.Fatalf("discovery must not render %q, got: %s", gone, body)
		}
	}
}

func TestHomePickerBodyTemplateRendersEmptyState(t *testing.T) {
	tmpl := stageVisitor(t, "en")

	var out bytes.Buffer
	view := homeView{
		Base: page.Base{Body: "home_picker_body"},
	}
	if err := tmpl.ExecuteTemplate(&out, "home_picker_body", view); err != nil {
		t.Fatalf("render home_picker_body template: %v", err)
	}
	body := out.String()

	chrome := stageVisitor(t, "en")
	for _, want := range []string{
		`my-home"`,
		chrome.T("my_home_choose_stream_heading"),
		`class="empty-state"`,
		`class="empty-state-title">` + html.EscapeString(chrome.T("my_home_empty_title")) + `<`,
		chrome.T("my_home_empty_affiliated_hint"),
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in empty home picker, got: %s", want, body)
		}
	}
	if strings.Contains(body, `class="my-home-catalog"`) {
		t.Fatalf("empty home picker must not render catalog, got: %s", body)
	}
	for _, gone := range []string{
		`nav-drawer-trigger`,
		`category-sidebar`,
		`href="/my/onboarding/join"`,
	} {
		if strings.Contains(body, gone) {
			t.Fatalf("empty home picker must not render %q, got: %s", gone, body)
		}
	}
}

func TestHomePickerBodyResolvesErrorCatalogKey(t *testing.T) {
	tmpl := stageVisitor(t, "en")
	const key = "pa_error_invite_failed"
	want := stageText(t, key)

	var out bytes.Buffer
	view := homeView{
		Base:  page.Base{Body: "home_picker_body"},
		Error: key,
	}
	if err := tmpl.ExecuteTemplate(&out, "home_picker_body", view); err != nil {
		t.Fatalf("render home_picker_body template: %v", err)
	}
	body := out.String()

	if !strings.Contains(body, `class="error"`) || !strings.Contains(body, want) {
		t.Fatalf("expected error banner with catalog text for %q, got:\n%s", key, body)
	}
	if strings.Contains(body, key) {
		t.Fatalf("error banner must resolve catalog key via t, found raw key in:\n%s", body)
	}
}

func TestHandleHomeRedirectsUnaffiliatedToOnboarding(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-home-unaffiliated"
	user := access.User{
		IdentityUserID: "user-home",
		Email:          "home@example.com",
		Status:         "active",
	}
	server := &testArea{
		identity:   accesstest.People(now, map[string]access.User{sessionID: user}),
		store:      taxonomy.NewMemoryStore(),
		site:       stageSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, "/my", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusSeeOther, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != "/my/onboarding" {
		t.Fatalf("location = %q, want /my/onboarding", loc)
	}

	noticed := httptest.NewRequest(http.MethodGet, "/my?notice=home_notice_email_verified", nil)
	noticed.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	noticedRec := httptest.NewRecorder()
	server.ServeHTTP(noticedRec, noticed)
	if noticedRec.Code != http.StatusSeeOther {
		t.Fatalf("noticed status = %d, want %d", noticedRec.Code, http.StatusSeeOther)
	}
	wantNoticed := page.WithNotice(page.OnboardingPath, "home_notice_email_verified")
	if loc := noticedRec.Header().Get("Location"); loc != wantNoticed {
		t.Fatalf("noticed location = %q, want %s", loc, wantNoticed)
	}
}
