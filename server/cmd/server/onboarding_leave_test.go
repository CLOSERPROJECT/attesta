package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

func TestHandleLeaveOrganizationSuccessRedirectsOnboarding(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-leave-ok"
	account := access.User{
		IdentityUserID: "member-1",
		Email:          "member@example.com",
		OrgSlug:        "acme",
		RoleSlugs:      []string{"viewer"},
		Status:         "active",
	}
	sessions := map[string]access.User{sessionID: account}
	var deletedMembershipID string
	idp := accesstest.People(now, sessions)
	idp.GetCurrentUserFunc = func(_ context.Context, sessionSecret string) (identity.User, error) {
		user, ok := sessions[strings.TrimSpace(sessionSecret)]
		if !ok {
			return identity.User{}, identity.ErrUnauthorized
		}
		out := access.ForAffiliation(&user)
		out.MembershipID = "mem-member"
		return out, nil
	}
	idp.DeleteOrganizationMembershipFunc = func(_ context.Context, _, _, membershipID string) error {
		deletedMembershipID = membershipID
		u := sessions[sessionID]
		u.OrgSlug = ""
		u.RoleSlugs = nil
		sessions[sessionID] = u
		return nil
	}
	idp.GetUserByIDFunc = func(_ context.Context, userID string) (identity.User, error) {
		return identity.User{ID: userID, Email: "member@example.com", RoleSlugs: []string{"viewer"}}, nil
	}
	idp.SetUserRolesFunc = func(_ context.Context, target identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
		userID := target.ID
		return identity.User{ID: userID, RoleSlugs: roleSlugs, IsOrgAdmin: isOrgAdmin}, nil
	}

	server := &onboardingTestArea{
		identity:   idp,
		site:       pagetest.Site(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, "/my/leave-organization", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusSeeOther, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != page.OnboardingPath {
		t.Fatalf("location = %q, want %q", loc, page.OnboardingPath)
	}
	if deletedMembershipID != "mem-member" {
		t.Fatalf("deleted membership = %q", deletedMembershipID)
	}
}

func TestHandleLeaveOrganizationSoleAdminRedirectsHomeWithError(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-leave-sole"
	account := access.User{
		IdentityUserID: "admin-1",
		Email:          "owner@example.com",
		OrgSlug:        "acme",
		RoleSlugs:      []string{"org-admin"},
		Status:         "active",
	}
	sessions := map[string]access.User{sessionID: account}
	var deleteCalled bool
	idp := accesstest.People(now, sessions)
	idp.GetCurrentUserFunc = func(_ context.Context, sessionSecret string) (identity.User, error) {
		user, ok := sessions[strings.TrimSpace(sessionSecret)]
		if !ok {
			return identity.User{}, identity.ErrUnauthorized
		}
		out := access.ForAffiliation(&user)
		out.MembershipID = "mem-admin"
		return out, nil
	}
	idp.ListOrganizationUsersFunc = func(_ context.Context, _ string) ([]identity.User, error) {
		return []identity.User{{ID: "admin-1", OrgSlug: "acme", IsOrgAdmin: true}}, nil
	}
	idp.DeleteOrganizationMembershipFunc = func(_ context.Context, _, _, _ string) error {
		deleteCalled = true
		return nil
	}

	server := &onboardingTestArea{
		identity:   idp,
		site:       pagetest.Site(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, "/my/leave-organization", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusSeeOther, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	if !strings.HasPrefix(loc, page.HomePath+"?") {
		t.Fatalf("location = %q, want /my?error=…", loc)
	}
	parsed, err := url.Parse(loc)
	if err != nil {
		t.Fatalf("parse location: %v", err)
	}
	if got := parsed.Query().Get("home_error"); got != "home_leave_sole_admin" {
		t.Fatalf("home_error query = %q", got)
	}
	if deleteCalled {
		t.Fatal("sole admin leave must not delete membership")
	}
}

func TestHandleLeaveOrganizationMethodAndNotAffiliated(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-leave-edges"
	account := access.User{
		IdentityUserID: "solo-1",
		Email:          "solo@example.com",
		Status:         "active",
	}
	sessions := map[string]access.User{sessionID: account}
	identity := accesstest.People(now, sessions)

	server := &onboardingTestArea{
		identity:   identity,
		site:       pagetest.Site(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	getReq := httptest.NewRequest(http.MethodGet, "/my/leave-organization", nil)
	getReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	getRec := httptest.NewRecorder()
	server.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("get status=%d", getRec.Code)
	}

	postReq := httptest.NewRequest(http.MethodPost, "/my/leave-organization", nil)
	postReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	postRec := httptest.NewRecorder()
	server.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusSeeOther || postRec.Header().Get("Location") != page.OnboardingPath {
		t.Fatalf("unaffiliated leave status=%d loc=%q", postRec.Code, postRec.Header().Get("Location"))
	}
}

func TestHandleLeaveOrganizationGenericError(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-leave-err"
	account := access.User{
		IdentityUserID: "member-err",
		Email:          "member-err@example.com",
		OrgSlug:        "acme",
		RoleSlugs:      []string{"viewer"},
		Status:         "active",
	}
	sessions := map[string]access.User{sessionID: account}
	idp := accesstest.People(now, sessions)
	idp.GetCurrentUserFunc = func(_ context.Context, sessionSecret string) (identity.User, error) {
		user, ok := sessions[strings.TrimSpace(sessionSecret)]
		if !ok {
			return identity.User{}, identity.ErrUnauthorized
		}
		out := access.ForAffiliation(&user)
		out.MembershipID = "mem-1"
		return out, nil
	}
	idp.DeleteOrganizationMembershipFunc = func(_ context.Context, _, _, _ string) error {
		return errors.New("appwrite down")
	}

	server := &onboardingTestArea{
		identity:   idp,
		site:       pagetest.Site(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, "/my/leave-organization", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	parsed, err := url.Parse(loc)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := parsed.Query().Get("home_error"); got != "home_leave_failed" {
		t.Fatalf("home_error=%q loc=%q", got, loc)
	}
}

func TestHandleLeaveOrganizationUnauthenticated(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	server := &onboardingTestArea{
		identity:   accesstest.People(now, map[string]access.User{}),
		site:       pagetest.Site(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodPost, "/my/leave-organization", nil)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/login?next=") {
		t.Fatalf("unauth status=%d loc=%q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestLeaveOrganizationEmptySessionUsesCookie(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	server := &onboardingTestArea{
		identity:   identityWithoutSecrets(now, identity.User{ID: "user-1", Email: "new@example.com", EmailVerified: true}),
		site:       pagetest.Site(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodPost, "/my/leave-organization", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "cookie-secret"})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != page.OnboardingPath {
		t.Fatalf("status=%d loc=%q", rec.Code, rec.Header().Get("Location"))
	}
}

// identityWithoutSecrets signs user in with any cookie, and leaves the secret out of the session.
func identityWithoutSecrets(now time.Time, user identity.User) *identitytest.Store {
	return &identitytest.Store{
		RespectEmailVerified: true,
		GetSessionFunc: func(context.Context, string) (identity.Session, error) {
			return identitytest.Session("", user.ID, now.Add(time.Hour)), nil
		},
		GetCurrentUserFunc: func(context.Context, string) (identity.User, error) { return user, nil },
	}
}
