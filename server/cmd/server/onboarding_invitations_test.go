package main

import (
	"context"
	"errors"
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

func TestHandleOnboardingHubPendingInviteAcceptAndReject(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-invite"
	user := access.User{
		IdentityUserID: "user-invitee",
		Email:          "invitee@example.com",
		Status:         "active",
	}
	idp := accesstest.People(now, map[string]access.User{sessionID: user})
	idp.GetOrganizationBySlugFunc = func(ctx context.Context, slug string) (*identity.Org, error) {
		if strings.TrimSpace(slug) != "acme" {
			return nil, identity.ErrNotFound
		}
		return &identity.Org{
			ID:   "team-acme",
			Slug: "acme",
			Name: "Acme Org",
			Roles: []identity.Role{
				{Slug: "viewer", Name: "Viewer"},
			},
		}, nil
	}
	pendingMemberships := []identity.Membership{{
		ID:        "membership-invite-1",
		TeamID:    "team-acme",
		OrgSlug:   "acme",
		OrgName:   "Acme Org",
		UserID:    "user-invitee",
		Email:     "invitee@example.com",
		RoleSlugs: []string{"viewer"},
		Confirmed: false,
		InvitedAt: now,
	}}
	idp.ListUserMembershipsFunc = func(ctx context.Context, userID string) ([]identity.Membership, error) {
		if userID != "user-invitee" {
			return nil, nil
		}
		return append([]identity.Membership(nil), pendingMemberships...), nil
	}
	var deletedMembershipID string
	var grantedUserID string
	var stampedRoles []string
	idp.DeleteOrganizationMembershipAsAdminFunc = func(ctx context.Context, orgSlug, membershipID string) error {
		if orgSlug != "acme" {
			t.Fatalf("delete orgSlug=%q", orgSlug)
		}
		deletedMembershipID = membershipID
		pendingMemberships = nil
		return nil
	}
	idp.AddOrganizationUserByIDAsAdminFunc = func(ctx context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
		grantedUserID = userID
		return identity.Membership{ID: "membership-confirmed", OrgSlug: orgSlug, UserID: userID, RoleSlugs: roleSlugs, Confirmed: true, IsOrgAdmin: isOrgAdmin}, nil
	}
	idp.SetUserRolesFunc = func(ctx context.Context, target identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
		userID := target.ID
		stampedRoles = append([]string(nil), roleSlugs...)
		return identity.User{ID: userID, Email: "invitee@example.com", RoleSlugs: roleSlugs, IsOrgAdmin: isOrgAdmin, OrgSlug: "acme"}, nil
	}
	idp.GetUserByIDFunc = func(ctx context.Context, userID string) (identity.User, error) {
		return identity.User{ID: userID, Email: "invitee@example.com"}, nil
	}

	server := &Server{
		identity:   idp,
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	getReq := httptest.NewRequest(http.MethodGet, "/my/onboarding", nil)
	getReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	getRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", getRec.Code, getRec.Body.String())
	}
	body := getRec.Body.String()
	for _, want := range []string{
		testCatalogInHTML(t, "onboarding_invite_heading"),
		"Acme Org",
		"Viewer",
		`class="onboarding-pending onboarding-invite"`,
		`id="accept-invite-dialog-0"`,
		`id="reject-invite-dialog-0"`,
		`name="intent" value="accept_invite"`,
		`name="intent" value="reject_invite"`,
		`name="membership_id" value="membership-invite-1"`,
		`href="/my/onboarding/join"`,
		`href="/my/onboarding/request-organization"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in invite hub, got:\n%s", want, body)
		}
	}

	acceptReq := httptest.NewRequest(http.MethodPost, "/my/onboarding", strings.NewReader("intent=accept_invite&membership_id=membership-invite-1"))
	acceptReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	acceptReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	acceptRec := httptest.NewRecorder()
	pendingMemberships = []identity.Membership{{
		ID: "membership-invite-1", TeamID: "team-acme", OrgSlug: "acme", OrgName: "Acme Org",
		UserID: "user-invitee", RoleSlugs: []string{"viewer"}, Confirmed: false, InvitedAt: now,
	}}
	testMux(server).ServeHTTP(acceptRec, acceptReq)
	if acceptRec.Code != http.StatusSeeOther || acceptRec.Header().Get("Location") != "/my" {
		t.Fatalf("accept status=%d loc=%q", acceptRec.Code, acceptRec.Header().Get("Location"))
	}
	if deletedMembershipID != "membership-invite-1" || grantedUserID != "user-invitee" {
		t.Fatalf("deleted=%q granted=%q", deletedMembershipID, grantedUserID)
	}
	if len(stampedRoles) == 0 || stampedRoles[0] != "viewer" {
		t.Fatalf("roles=%#v", stampedRoles)
	}

	pendingMemberships = []identity.Membership{{
		ID: "membership-invite-1", TeamID: "team-acme", OrgSlug: "acme", OrgName: "Acme Org",
		UserID: "user-invitee", RoleSlugs: []string{"viewer"}, Confirmed: false, InvitedAt: now,
	}}
	deletedMembershipID = ""
	rejectReq := httptest.NewRequest(http.MethodPost, "/my/onboarding", strings.NewReader("intent=reject_invite&membership_id=membership-invite-1"))
	rejectReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rejectReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rejectRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rejectRec, rejectReq)
	if rejectRec.Code != http.StatusSeeOther || rejectRec.Header().Get("Location") != "/my/onboarding" {
		t.Fatalf("reject status=%d loc=%q", rejectRec.Code, rejectRec.Header().Get("Location"))
	}
	if deletedMembershipID != "membership-invite-1" {
		t.Fatalf("reject deleted=%q", deletedMembershipID)
	}
}

func TestOnboardingHubInviteErrorsAndPendingLoadFailure(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-invite-errors"
	account := access.User{
		IdentityUserID: "user-invitee",
		Email:          "invitee@example.com",
		Status:         "active",
	}
	idp := accesstest.People(now, map[string]access.User{sessionID: account})
	idp.ListUserMembershipsFunc = func(ctx context.Context, userID string) ([]identity.Membership, error) {
		return nil, errors.New("invite list failed")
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
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("pending invite load status=%d body=%q", rec.Code, rec.Body.String())
	}

	idp.ListUserMembershipsFunc = func(ctx context.Context, userID string) ([]identity.Membership, error) {
		return nil, nil
	}
	server.site = testSite(t)

	acceptReq := httptest.NewRequest(http.MethodPost, page.OnboardingPath, strings.NewReader("intent=accept_invite&membership_id=missing"))
	acceptReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	acceptReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	acceptRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(acceptRec, acceptReq)
	if acceptRec.Code != http.StatusOK || !strings.Contains(acceptRec.Body.String(), testCatalogInHTML(t, "onboarding_error_invite_not_found")) {
		t.Fatalf("accept error status=%d body=%q", acceptRec.Code, acceptRec.Body.String())
	}

	rejectReq := httptest.NewRequest(http.MethodPost, page.OnboardingPath, strings.NewReader("intent=reject_invite&membership_id=missing"))
	rejectReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rejectReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rejectRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rejectRec, rejectReq)
	if rejectRec.Code != http.StatusOK || !strings.Contains(rejectRec.Body.String(), testCatalogInHTML(t, "onboarding_error_invite_not_found")) {
		t.Fatalf("reject error status=%d body=%q", rejectRec.Code, rejectRec.Body.String())
	}
}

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

func TestRoleLabels(t *testing.T) {
	if got := roleLabels(nil, nil); got != "" {
		t.Fatalf("empty=%q", got)
	}
	got := roleLabels([]identity.Role{
		{Slug: "", Name: "ignored"},
		{Slug: "viewer", Name: ""},
		{Slug: "editor", Name: "Editor"},
	}, []string{"", "missing", "viewer", "editor"})
	if got != "missing, viewer, Editor" {
		t.Fatalf("labels=%q", got)
	}
}
