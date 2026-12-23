package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
)

func TestOnboardingHubOrgAdminInviteRoleLabels(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-invite-admin-labels"
	account := access.User{
		IdentityUserID: "user-invitee",
		Email:          "invitee@example.com",
		Status:         "active",
	}
	idp := accesstest.People(now, map[string]access.User{sessionID: account})
	idp.ListUserMembershipsFunc = func(ctx context.Context, userID string) ([]identity.Membership, error) {
		return []identity.Membership{
			{ID: "m-admin-only", TeamID: "t1", OrgSlug: "acme", OrgName: "Acme", UserID: userID, IsOrgAdmin: true, Confirmed: false, InvitedAt: now},
			{ID: "m-admin-roles", TeamID: "t1", OrgSlug: "acme", OrgName: "Acme", UserID: userID, RoleSlugs: []string{"viewer"}, IsOrgAdmin: true, Confirmed: false, InvitedAt: now},
		}, nil
	}
	idp.GetOrganizationBySlugFunc = func(ctx context.Context, slug string) (*identity.Org, error) {
		return &identity.Org{Slug: "acme", Name: "Acme", Roles: []identity.Role{{Slug: "viewer", Name: "Viewer"}}}, nil
	}
	server := &Server{
		identity:   idp,
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodGet, page.OnboardingPath, nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	orgAdmin := testCatalogInHTML(t, "onboarding_role_org_admin")
	if !strings.Contains(body, orgAdmin) || !strings.Contains(body, orgAdmin+", Viewer") {
		t.Fatalf("expected org-admin invite labels, got:\n%s", body)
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
