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

	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestHandleLeaveOrganizationSuccessRedirectsOnboarding(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-leave-ok"
	account := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "member-1",
		Email:          "member@example.com",
		OrgSlug:        "acme",
		RoleSlugs:      []string{"viewer"},
		Status:         "active",
		CreatedAt:      now,
	}
	sessions := map[string]AccountUser{sessionID: account}
	var deletedMembershipID string
	idp := testIdentityForSessions(now, sessions)
	idp.GetCurrentUserFunc = func(_ context.Context, sessionSecret string) (identity.User, error) {
		user, ok := sessions[strings.TrimSpace(sessionSecret)]
		if !ok {
			return identity.User{}, identity.ErrUnauthorized
		}
		out := identityUserFromAccountUser(user)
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

	server := &Server{
		identity:    idp,
		store:       taxonomy.NewMemoryStore(),
		site:        testSite(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, leaveOrganizationPath(), nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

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
	account := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "admin-1",
		Email:          "owner@example.com",
		OrgSlug:        "acme",
		RoleSlugs:      []string{"org-admin"},
		Status:         "active",
		CreatedAt:      now,
	}
	sessions := map[string]AccountUser{sessionID: account}
	var deleteCalled bool
	idp := testIdentityForSessions(now, sessions)
	idp.GetCurrentUserFunc = func(_ context.Context, sessionSecret string) (identity.User, error) {
		user, ok := sessions[strings.TrimSpace(sessionSecret)]
		if !ok {
			return identity.User{}, identity.ErrUnauthorized
		}
		out := identityUserFromAccountUser(user)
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

	server := &Server{
		identity:    idp,
		store:       taxonomy.NewMemoryStore(),
		site:        testSite(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, leaveOrganizationPath(), nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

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
	account := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "solo-1",
		Email:          "solo@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	sessions := map[string]AccountUser{sessionID: account}
	identity := testIdentityForSessions(now, sessions)

	server := &Server{
		identity:    identity,
		store:       taxonomy.NewMemoryStore(),
		site:        testSite(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	getReq := httptest.NewRequest(http.MethodGet, leaveOrganizationPath(), nil)
	getReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	getRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("get status=%d", getRec.Code)
	}

	postReq := httptest.NewRequest(http.MethodPost, leaveOrganizationPath(), nil)
	postReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	postRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusSeeOther || postRec.Header().Get("Location") != page.OnboardingPath {
		t.Fatalf("unaffiliated leave status=%d loc=%q", postRec.Code, postRec.Header().Get("Location"))
	}
}

func TestHandleLeaveOrganizationGenericError(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-leave-err"
	account := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "member-err",
		Email:          "member-err@example.com",
		OrgSlug:        "acme",
		RoleSlugs:      []string{"viewer"},
		Status:         "active",
		CreatedAt:      now,
	}
	sessions := map[string]AccountUser{sessionID: account}
	idp := testIdentityForSessions(now, sessions)
	idp.GetCurrentUserFunc = func(_ context.Context, sessionSecret string) (identity.User, error) {
		user, ok := sessions[strings.TrimSpace(sessionSecret)]
		if !ok {
			return identity.User{}, identity.ErrUnauthorized
		}
		out := identityUserFromAccountUser(user)
		out.MembershipID = "mem-1"
		return out, nil
	}
	idp.DeleteOrganizationMembershipFunc = func(_ context.Context, _, _, _ string) error {
		return errors.New("appwrite down")
	}

	server := &Server{
		identity:    idp,
		store:       taxonomy.NewMemoryStore(),
		site:        testSite(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, leaveOrganizationPath(), nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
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
