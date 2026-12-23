package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestHandleOnboardingJoinSearchOmitsOrgAdminRole(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-join-search"
	user := access.User{
		IdentityUserID: "user-3",
		Email:          "searcher@example.com",
		Status:         "active",
	}
	idp := accesstest.People(now, map[string]access.User{sessionID: user})
	idp.ListOrganizationsPageFunc = func(ctx context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
		if strings.TrimSpace(opts.Search) == "" {
			t.Fatal("expected non-empty search for this test")
		}
		return identity.OrgPage{
			Organizations: []identity.Org{{ID: "team-1", Slug: "acme", Name: "Acme Org"}},
			Total:         1,
		}, nil
	}
	idp.GetOrganizationBySlugFunc = func(ctx context.Context, slug string) (*identity.Org, error) {
		return &identity.Org{
			ID:   "team-1",
			Slug: "acme",
			Name: "Acme Org",
			Roles: []identity.Role{
				{Slug: "viewer", Name: "Viewer"},
				{Slug: "org-admin", Name: "Org Admin"},
				{Slug: "org_admin", Name: "Org Admin"},
			},
		}, nil
	}
	server := &Server{
		identity:   idp,
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	listReq := httptest.NewRequest(http.MethodGet, "/my/onboarding/join?q=acme", nil)
	listReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	listRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d body=%q", listRec.Code, http.StatusOK, listRec.Body.String())
	}
	listBody := listRec.Body.String()
	for _, want := range []string{
		testCatalogInHTML(t, "onboarding_title"),
		`href="/my/onboarding"`,
		"Acme Org",
		`class="list-row"`,
		`hx-get="/my/onboarding/join?org=acme&amp;q=acme"`,
		`hx-target="#join-org-dialog-body"`,
		`id="join-org-dialog"`,
		`id="join-org-dialog-body"`,
	} {
		if !strings.Contains(listBody, want) {
			t.Fatalf("expected %q in join list page, got:\n%s", want, listBody)
		}
	}
	if strings.Contains(listBody, `<span class="muted">acme</span>`) {
		t.Fatalf("join results must not show org slug, got:\n%s", listBody)
	}

	dialogReq := httptest.NewRequest(http.MethodGet, "/my/onboarding/join?q=acme&org=acme", nil)
	dialogReq.Header.Set("HX-Request", "true")
	dialogReq.Header.Set("HX-Target", "join-org-dialog-body")
	dialogReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	dialogRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(dialogRec, dialogReq)
	if dialogRec.Code != http.StatusOK {
		t.Fatalf("dialog status = %d, want %d body=%q", dialogRec.Code, http.StatusOK, dialogRec.Body.String())
	}
	dialogBody := dialogRec.Body.String()
	for _, want := range []string{
		`data-join-dialog-card`,
		`data-role-picker`,
		`data-role-picker-option`,
		`data-role-picker-require-selection`,
		`data-role-picker-submit`,
		`data-value="viewer"`,
		`data-label="Viewer"`,
		testCatalogInHTML(t, "onboarding_join_submit"),
		"Acme Org",
	} {
		if !strings.Contains(dialogBody, want) {
			t.Fatalf("expected %q in join dialog partial, got:\n%s", want, dialogBody)
		}
	}
	if strings.Contains(dialogBody, "Viewer (viewer)") {
		t.Fatalf("join role picker must show pills, not name+slug, got:\n%s", dialogBody)
	}
	if strings.Contains(dialogBody, `data-value="org-admin"`) {
		t.Fatalf("join role picker must omit org-admin, got:\n%s", dialogBody)
	}
	if strings.Contains(dialogBody, `data-value="org_admin"`) {
		t.Fatalf("join role picker must omit org_admin, got:\n%s", dialogBody)
	}
	if strings.Contains(dialogBody, `type="checkbox" name="roles"`) {
		t.Fatalf("expected roles-picker dialog, not inline checkboxes, got:\n%s", dialogBody)
	}
	if strings.Contains(dialogBody, testCatalogInHTML(t, "onboarding_join_title")) {
		t.Fatalf("dialog partial must not include full page, got:\n%s", dialogBody)
	}
}

func TestOnboardingJoinDialogDisablesSubmitUntilRoles(t *testing.T) {
	tmpl := parseTestTemplates(t)
	view := joinView{
		SelectedOrgSlug:  "acme",
		SelectedOrgName:  "Acme Org",
		SelectedOrgRoles: []page.RoleOption{{Slug: "viewer", Name: "Viewer", Palette: "sky"}},
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "onboarding_join_dialog", view); err != nil {
		t.Fatalf("render onboarding_join_dialog: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`data-role-picker-require-selection`,
		`data-role-picker-submit`,
		`data-role-palette="sky"`,
		`disabled`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in join dialog, got: %s", want, body)
		}
	}
	if strings.Contains(body, "Viewer (viewer)") {
		t.Fatalf("join dialog must use role pills, got: %s", body)
	}
}

func TestHandleOnboardingJoinSelectedOrgNotFound(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-join-selected"
	user := access.User{
		IdentityUserID: "user-join-selected",
		Email:          "selected@example.com",
		Status:         "active",
	}
	idp := accesstest.People(now, map[string]access.User{sessionID: user})
	idp.GetOrganizationBySlugFunc = func(_ context.Context, _ string) (*identity.Org, error) {
		return nil, identity.ErrNotFound
	}
	server := &Server{
		identity:   idp,
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join?org=missing", nil)
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-Target", "join-org-dialog-body")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), testCatalogInHTML(t, "onboarding_error_org_not_found")) {
		t.Fatalf("expected org not found form error, got:\n%s", rec.Body.String())
	}
}

func TestJoinDialogWithoutAnOrganization(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	server := &Server{
		identity:   accesstest.People(now, map[string]access.User{"session": {IdentityUserID: "u", Email: "u@example.com", Status: "active"}}),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}
	for asked, shown := range map[string]string{"0": "1", "2": "2"} {
		req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join?q=q&page="+asked, nil)
		req.Header.Set("HX-Request", "true")
		req.Header.Set("HX-Target", "join-org-dialog-body")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("page %s: status = %d body=%q", asked, rec.Code, rec.Body.String())
		}
		for _, want := range []string{
			testCatalogInHTML(t, "onboarding_error_org_not_found"),
			`name="page" value="` + shown + `"`,
			`name="q" value="q"`,
		} {
			if !strings.Contains(rec.Body.String(), want) {
				t.Errorf("page %s: expected %q in:\n%s", asked, want, rec.Body.String())
			}
		}
	}
}

func TestJoinKeepsItsErrorWhenTheOrganizationIsGone(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	idp := accesstest.People(now, map[string]access.User{"session": {IdentityUserID: "u", Email: "u@example.com", Status: "active"}})
	asked := 0
	idp.GetOrganizationBySlugFunc = func(context.Context, string) (*identity.Org, error) {
		if asked++; asked == 1 {
			return &identity.Org{Slug: "acme", Name: "Acme"}, nil
		}
		return nil, identity.ErrNotFound
	}
	server := &Server{identity: idp, site: testSite(t), authorizer: accesstest.Cerbos{}, now: func() time.Time { return now }}
	req := httptest.NewRequest(http.MethodPost, "/my/onboarding/join", strings.NewReader("org_slug=acme&roles=viewer"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, testCatalogInHTML(t, "onboarding_error_invalid_roles")) {
		t.Fatalf("status = %d, expected the error about the roles in:\n%s", rec.Code, body)
	}
	if strings.Contains(body, testCatalogInHTML(t, "onboarding_error_org_not_found")) {
		t.Fatalf("the first error is gone:\n%s", body)
	}
}
