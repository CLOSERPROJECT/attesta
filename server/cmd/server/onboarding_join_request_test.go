package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestHandleOnboardingJoinSubmitAndPending(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-join-submit"
	user := access.User{
		IdentityUserID: "user-1",
		Email:          "newbie@example.com",
		Status:         "active",
	}
	store := taxonomy.NewMemoryStore()
	idp := accesstest.People(now, map[string]access.User{sessionID: user})
	idp.GetOrganizationBySlugFunc = func(ctx context.Context, slug string) (*identity.Org, error) {
		if strings.TrimSpace(slug) != "acme" {
			return nil, identity.ErrNotFound
		}
		return &identity.Org{
			ID:   "team-1",
			Slug: "acme",
			Name: "Acme Org",
			Roles: []identity.Role{
				{Slug: "viewer", Name: "Viewer"},
				{Slug: "editor", Name: "Editor"},
			},
		}, nil
	}
	idp.ListOrganizationsPageFunc = func(ctx context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
		return identity.OrgPage{
			Organizations: []identity.Org{{
				ID:   "team-1",
				Slug: "acme",
				Name: "Acme Org",
				Roles: []identity.Role{
					{Slug: "viewer", Name: "Viewer"},
					{Slug: "editor", Name: "Editor"},
				},
			}},
			Total: 1,
		}, nil
	}
	idp.ListOrganizationUsersFunc = func(ctx context.Context, orgSlug string) ([]identity.User, error) {
		return []identity.User{{
			ID:         "admin-1",
			Email:      "admin@acme.example",
			OrgSlug:    "acme",
			IsOrgAdmin: true,
		}}, nil
	}
	server := &Server{
		identity:   idp,
		store:      store,
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	postReq := httptest.NewRequest(http.MethodPost, "/my/onboarding/join", strings.NewReader("org_slug=acme&roles=viewer&roles=editor"))
	postReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	postReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	postRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(postRec, postReq)

	if postRec.Code != http.StatusSeeOther {
		t.Fatalf("submit status = %d, want %d body=%q", postRec.Code, http.StatusSeeOther, postRec.Body.String())
	}
	if loc := postRec.Header().Get("Location"); loc != "/my/onboarding" {
		t.Fatalf("submit location = %q, want /my/onboarding", loc)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/my/onboarding", nil)
	getReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	getRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(getRec, getReq)

	if getRec.Code != http.StatusOK {
		t.Fatalf("pending status = %d, want %d body=%q", getRec.Code, http.StatusOK, getRec.Body.String())
	}
	body := getRec.Body.String()
	for _, want := range []string{
		testCatalogInHTML(t, "onboarding_pending_join_heading"),
		"Acme Org",
		"Viewer, Editor",
		`id="undo-request-dialog"`,
		testCatalogInHTML(t, "onboarding_undo_request"),
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in pending hub, got:\n%s", want, body)
		}
	}
	if strings.Contains(body, `name="org_slug"`) || strings.Contains(body, `href="/my/onboarding/join"`) {
		t.Fatalf("expected no join form/CTA while pending, got:\n%s", body)
	}

	childReq := httptest.NewRequest(http.MethodGet, "/my/onboarding/join", nil)
	childReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	childRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(childRec, childReq)
	if childRec.Code != http.StatusSeeOther || childRec.Header().Get("Location") != "/my/onboarding" {
		t.Fatalf("pending join child = %d %q, want 303 /my/onboarding", childRec.Code, childRec.Header().Get("Location"))
	}
}

func TestHandleOnboardingJoinAffiliatedBlocked(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-join-affiliated"
	user := access.User{
		IdentityUserID: "user-2",
		Email:          "member@example.com",
		OrgSlug:        "acme",
		Status:         "active",
	}
	store := taxonomy.NewMemoryStore()
	server := &Server{
		identity:   accesstest.People(now, map[string]access.User{sessionID: user}),
		store:      store,
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, "/my/onboarding/join", strings.NewReader("org_slug=other&roles=viewer"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if rec.Header().Get("Location") != "/my" {
		t.Fatalf("location = %q, want /my", rec.Header().Get("Location"))
	}
	waiting, err := server.affiliation.Waiting(context.Background(), identity.User{ID: "user-2"})
	if err != nil {
		t.Fatalf("Waiting: %v", err)
	}
	if waiting.Any() {
		t.Fatalf("expected no pending request for affiliated user, got %+v", waiting)
	}
}

func TestHandleOnboardingJoinPOSTValidationErrors(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-join-post"
	user := access.User{
		IdentityUserID: "user-join-post",
		Email:          "joiner@example.com",
		Status:         "active",
	}
	idp := accesstest.People(now, map[string]access.User{sessionID: user})
	idp.GetOrganizationBySlugFunc = func(_ context.Context, slug string) (*identity.Org, error) {
		if strings.TrimSpace(slug) != "acme" {
			return nil, identity.ErrNotFound
		}
		return &identity.Org{
			ID:   "team-acme",
			Slug: "acme",
			Name: "Acme Org",
			Roles: []identity.Role{
				{Slug: "viewer", Name: "Viewer"},
				{Slug: "editor", Name: "Editor"},
			},
		}, nil
	}
	idp.ListOrganizationsPageFunc = func(_ context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
		return identity.OrgPage{
			Organizations: []identity.Org{{Slug: "acme", Name: "Acme Org"}},
			Total:         1,
		}, nil
	}
	server := &Server{
		identity:   idp,
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	t.Run("invalid roles render form error", func(t *testing.T) {
		form := url.Values{
			"org_slug": {"acme"},
			"roles":    {"not-a-role"},
			"q":        {"acme"},
			"page":     {"1"},
		}
		req := httptest.NewRequest(http.MethodPost, "/my/onboarding/join", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if !strings.Contains(body, testCatalogInHTML(t, "onboarding_error_invalid_roles")) {
			t.Fatalf("expected invalid roles message, got:\n%s", body)
		}
	})

	t.Run("org not found render form error", func(t *testing.T) {
		form := url.Values{
			"org_slug": {"missing"},
			"roles":    {"viewer"},
		}
		req := httptest.NewRequest(http.MethodPost, "/my/onboarding/join", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), testCatalogInHTML(t, "onboarding_error_org_not_found")) {
			t.Fatalf("expected not found message, got:\n%s", rec.Body.String())
		}
	})

	t.Run("join method not allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, "/my/onboarding/join", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status=%d", rec.Code)
		}
	})
}

func TestWhoWaitsForAnAnswerCannotAskAgain(t *testing.T) {
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	store := taxonomy.NewMemoryStore()
	requests := affiliation.NewMemoryStore()
	if _, err := requests.InsertJoinRequest(t.Context(), affiliation.JoinRequest{
		RequesterUserID: "waiting", OrgSlug: "acme", CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	server := &Server{
		authorizer: accesstest.Cerbos{}, store: store, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now },
		identity: accesstest.People(now, map[string]access.User{"waiting": {IdentityUserID: "waiting", Email: "waiting@example.test"}}),
	}
	server.affiliation = testAffiliation(server, requests)
	for _, address := range []string{"/my/onboarding/join", "/my/onboarding/request-organization"} {
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut} {
			req := httptest.NewRequest(method, address, nil)
			req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "waiting"})
			rec := httptest.NewRecorder()
			testMux(server).ServeHTTP(rec, req)
			if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/my/onboarding" {
				t.Errorf("%s %s: %d %q", method, address, rec.Code, rec.Header().Get("Location"))
			}
		}
	}
}
