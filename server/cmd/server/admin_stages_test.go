package main

import (
	"context"
	"errors"
	"html/template"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
)

func newStagesAdminServer(t *testing.T, store taxonomy.Store) *Server {
	t.Helper()
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	server := &Server{
		authorizer: accesstest.Cerbos{},
		store:      store,
		identity: &identitytest.Store{
			ListOrganizationsFunc: func(context.Context) ([]identity.Org, error) {
				return []identity.Org{{Slug: "acme", Name: "Acme"}}, nil
			},
		},
		site: testSite(t),
		now:  func() time.Time { return now },
	}
	putStage(t, server, org.Scope{Org: "acme", Stream: "categorized"}, testStage{
		Title: "Categorized stage", Category: "supply-chain", SubCategory: "procurement",
	})
	return server
}

func TestHandleAdminStagesRequiresPlatformAdmin(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	user := access.User{
		Email:     "member@example.com",
		RoleSlugs: []string{"org-admin"},
		OrgSlug:   "acme",
	}
	server := &Server{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		identity: accesstest.People(now, map[string]access.User{
			"member-session": user,
		}),
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/stages", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "member-session"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func TestHandleAdminStagesRendersCatalog(t *testing.T) {
	store := taxonomy.NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := newStagesAdminServer(t, store)

	req := httptest.NewRequest(http.MethodGet, "/admin/stages", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`id="admin-console"`,
		`href="/admin/stages"`,
		`aria-current="page"`,
		template.HTMLEscapeString(testCatalogT(t, "platform_admin_stages_lead")),
		`id="platform-admin-stages"`,
		`id="platform-admin-stage-catalog"`,
		`id="platform-admin-stage-filter"`,
		`id="platform-admin-stage-results"`,
		`name="category"`,
		`name="subCategory"`,
		`hx-push-url="false"`,
		testCatalogT(t, "stream_taxonomy_all_categories"),
		testCatalogT(t, "stream_taxonomy_all_subcategories"),
		testCatalogT(t, "stream_taxonomy_uncategorized"),
		"Supply Chain",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in streams catalog, got: %s", want, body)
		}
	}
	if strings.Contains(body, testCatalogT(t, "my_home_org_requests_heading")) {
		t.Fatalf("streams panel must not render organizations pending block, got: %s", body)
	}
	for _, gone := range []string{
		`id="my-home-category-sidebar"`,
		`class="category-sidebar"`,
		`class="my-home-catalog"`,
		`href="#cat-`,
		`nav-drawer-trigger`,
	} {
		if strings.Contains(body, gone) {
			t.Fatalf("platform catalog must not render %q, got: %s", gone, body)
		}
	}
}

func TestHandleAdminStagesHTMXReturnsAdminConsole(t *testing.T) {
	store := taxonomy.NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := newStagesAdminServer(t, store)

	req := httptest.NewRequest(http.MethodGet, "/admin/stages", nil)
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-Target", "admin-console")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `id="admin-console"`) {
		t.Fatalf("expected admin-console fragment, got: %s", body)
	}
	if strings.Contains(body, `class="topbar"`) || strings.Contains(body, "<html") {
		t.Fatalf("HTMX soft-nav must not include layout, got: %s", body)
	}
	for _, want := range []string{
		`hx-get="/admin/organizations"`,
		`hx-get="/admin/stages"`,
		`hx-get="/admin/categories"`,
		`hx-target="#admin-console"`,
		template.HTMLEscapeString(testCatalogT(t, "platform_admin_stages_lead")),
		`id="platform-admin-stages"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in streams console, got: %s", want, body)
		}
	}
}

func TestHandleAdminStagesHTMXTaxonomyPartials(t *testing.T) {
	store := taxonomy.NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := newStagesAdminServer(t, store)
	putStage(t, server, org.Scope{Org: "acme", Stream: "uncategorized"}, testStage{Title: "Uncategorized stage"})

	request := func(target, rawQuery string) string {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/admin/stages?"+rawQuery, nil)
		req.Header.Set("HX-Request", "true")
		req.Header.Set("HX-Target", target)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("target %q status = %d; body = %s", target, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}

	categoryBody := request(platformStagesCatalogTargetID, "category=supply-chain")
	for _, want := range []string{
		`id="platform-admin-stage-catalog"`,
		`id="platform-admin-stage-filter"`,
		`id="platform-admin-stage-results"`,
		`value="supply-chain"`,
		"Procurement",
		"Order Fulfillment",
		"Categorized stage",
	} {
		if !strings.Contains(categoryBody, want) {
			t.Fatalf("category partial missing %q in %s", want, categoryBody)
		}
	}
	if strings.Contains(categoryBody, "<html") || strings.Contains(categoryBody, `id="admin-console"`) {
		t.Fatalf("category partial must only return filter and results, got: %s", categoryBody)
	}
	if strings.Contains(categoryBody, "Uncategorized stage") {
		t.Fatalf("category partial must exclude uncategorized stream, got: %s", categoryBody)
	}

	resultsBody := request(platformStagesResultsTargetID, "category=uncategorized")
	if !strings.Contains(resultsBody, `id="platform-admin-stage-results"`) || !strings.Contains(resultsBody, "Uncategorized stage") {
		t.Fatalf("uncategorized results partial missing stream results: %s", resultsBody)
	}
	for _, gone := range []string{
		`id="platform-admin-stage-catalog"`,
		`id="platform-admin-stage-filter"`,
		"Categorized stage",
		"<html",
	} {
		if strings.Contains(resultsBody, gone) {
			t.Fatalf("results partial must not contain %q, got: %s", gone, resultsBody)
		}
	}
}

func TestHandleAdminStagesMethodNotAllowed(t *testing.T) {
	store := taxonomy.NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := newStagesAdminServer(t, store)

	req := httptest.NewRequest(http.MethodPost, "/admin/stages", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

type unlistableStagesStore struct{ org.ConfigStore }

func (unlistableStagesStore) ListStreams(context.Context, string) ([]string, error) {
	return nil, errors.New("config store down")
}

func TestHandleAdminStagesCatalogLoadError(t *testing.T) {
	for name, breakIt := range map[string]func(*Server){
		"organizations": func(s *Server) {
			s.identity = &identitytest.Store{ListOrganizationsFunc: func(context.Context) ([]identity.Org, error) {
				return nil, errors.New("identity down")
			}}
		},
		"stages": func(s *Server) { s.orgConfigs = unlistableStagesStore{s.orgConfigs} },
		"config": func(s *Server) {
			s.orgConfigs = failingStreamConfigStore{ConfigStore: s.orgConfigs, stream: "categorized"}
		},
		"domain": func(s *Server) {
			s.orgDomains = failingStreamDomainStore{DomainStore: s.orgDomains, stream: "categorized"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			store := taxonomy.NewMemoryStore()
			seedPlatformAdminTaxonomy(t, store)
			server := newStagesAdminServer(t, store)
			breakIt(server)

			req := httptest.NewRequest(http.MethodGet, "/admin/stages", nil)
			req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
			rec := httptest.NewRecorder()
			testMux(server).ServeHTTP(rec, req)

			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusInternalServerError, rec.Body.String())
			}
		})
	}
}

func TestHandleAdminStagesLinksStagesToTheirAdminPage(t *testing.T) {
	store := taxonomy.NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := newStagesAdminServer(t, store)
	seedOrgDemo(t, server)
	server.identity = &identitytest.Store{
		ListOrganizationsFunc: func(context.Context) ([]identity.Org, error) {
			return []identity.Org{{Slug: "feragame", Name: "Feragame"}}, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/stages", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	wantHref := `href="/admin/streams/org/feragame/pv-recovery/"`
	if !strings.Contains(body, "Recupero materiali da pannelli fotovoltaici") {
		t.Fatalf("expected Org stream title in catalog, got: %s", body)
	}
	if !strings.Contains(body, wantHref) {
		t.Fatalf("expected Org card href %q, got: %s", wantHref, body)
	}
	if !strings.Contains(body, "Feragame") {
		t.Fatalf("expected owning org visible on Org card, got: %s", body)
	}
	if strings.Contains(body, `href="/my/streams/`) {
		t.Fatalf("Org cards must not use /my/streams/… hrefs, got: %s", body)
	}
	if strings.Contains(body, "stage-card-start") {
		t.Fatalf("Platform Admin only reads: no card may offer Start, got: %s", body)
	}
}

func TestAdminStageCardCountsInstancesFromTheDomain(t *testing.T) {
	server := newStagesAdminServer(t, taxonomy.NewMemoryStore())
	server.ensureOrgStores()
	if _, err := org.SeedDemo(t.Context(), server.orgDomains, server.orgConfigs, org.SeedOptions{
		Target:  org.SeedTargetFeragameDomain,
		Staging: org.MatrixSeedStaging(),
		DPPs:    server.orgDPPs, Files: server.orgFiles,
	}); err != nil {
		t.Fatal(err)
	}
	server.identity = &identitytest.Store{
		ListOrganizationsFunc: func(context.Context) ([]identity.Org, error) {
			return []identity.Org{{Slug: "feragame", Name: "Feragame"}}, nil
		},
	}

	stages, err := server.stagePages().adminStages(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(stages, func(stage streamTaxonomyCandidate) bool {
		return stage.Card.Card.Href == adminOrgStreamPath("feragame", "pv-recovery")
	})
	if i < 0 {
		t.Fatalf("no card links to the admin page in %#v", stages)
	}
	managed := stages[i].Card
	// The matrix fixture stages two active trucks.
	if managed.Card.InstanceCount != 2 || managed.Card.ActiveCount != 2 {
		t.Fatalf("card counts = %+v, want 2 instances, 2 active", managed.Card)
	}
	if managed.Startable {
		t.Fatalf("admin card = %+v, want a read-only card", managed)
	}
}

func TestHandleAdminStagesTemplateErrors(t *testing.T) {
	broken := pagetest.SiteOf(`{{define "other"}}x{{end}}`)

	t.Run("full page", func(t *testing.T) {
		store := taxonomy.NewMemoryStore()
		seedPlatformAdminTaxonomy(t, store)
		server := newStagesAdminServer(t, store)
		server.site = broken

		req := httptest.NewRequest(http.MethodGet, "/admin/stages", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
		}
	})

	t.Run("htmx console", func(t *testing.T) {
		store := taxonomy.NewMemoryStore()
		seedPlatformAdminTaxonomy(t, store)
		server := newStagesAdminServer(t, store)
		server.site = broken

		req := httptest.NewRequest(http.MethodGet, "/admin/stages", nil)
		req.Header.Set("HX-Request", "true")
		req.Header.Set("HX-Target", "admin-console")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
		}
	})
}

func TestOrderByTaxonomyPutsUnknownStagesLastWithoutACategory(t *testing.T) {
	categories := []taxonomy.CategoryNode{{
		Slug: "supply-chain",
		SubCategories: []taxonomy.SubCategoryNode{
			{Slug: "procurement"},
			{Slug: "order-fulfillment"},
			{Slug: "no-stage-here"},
		},
	}}
	stage := func(name, category, sub string) streamTaxonomyCandidate {
		return streamTaxonomyCandidate{
			Card:            ManagedStageCardView{Card: StageCardView{Name: name}},
			CategorySlug:    category,
			SubCategorySlug: sub,
		}
	}

	got := orderByTaxonomy(categories, []streamTaxonomyCandidate{
		stage("A", "supply-chain", "order-fulfillment"),
		stage("B", "supply-chain", "procurement"),
		stage("C", "", ""),
		stage("D", "supply-chain", "not-in-the-taxonomy"),
	})

	var names []string
	for _, candidate := range got {
		names = append(names, candidate.Card.Card.Name)
	}
	if !slices.Equal(names, []string{"B", "A", "C", "D"}) {
		t.Fatalf("order = %v", names)
	}
	for _, unknown := range got[2:] {
		if unknown.CategorySlug != "" || unknown.SubCategorySlug != "" {
			t.Fatalf("stage outside the taxonomy keeps a category: %+v", unknown)
		}
	}
}
