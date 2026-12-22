package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestOnboardingHubOrgAdminInviteRoleLabels(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-invite-admin-labels"
	account := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-invitee",
		Email:          "invitee@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	idp := testIdentityForSessions(now, map[string]AccountUser{sessionID: account})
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
		identity:    idp,
		store:       taxonomy.NewMemoryStore(),
		site:        testSite(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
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

func TestBuildOnboardingJoinDialogViewEdges(t *testing.T) {
	server := &Server{site: testSite(t)}
	req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join", nil)
	rec := httptest.NewRecorder()
	view, ok := server.buildOnboardingJoinDialogView(rec, req, &AccountUser{IdentityUserID: "u"}, "", "", "q", 0)
	if !ok || view.CurrentPage != 1 || view.ErrorKey != "onboarding_error_org_not_found" {
		t.Fatalf("empty selected = %#v ok=%v", view, ok)
	}
	view, ok = server.buildOnboardingJoinDialogView(rec, req, &AccountUser{IdentityUserID: "u"}, "keep me", "", "q", 2)
	if !ok || view.ErrorKey != "keep me" || view.CurrentPage != 2 {
		t.Fatalf("preserve form error = %#v ok=%v", view, ok)
	}
}
