package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
)

func TestHandleOnboardingUnaffiliatedRendersHub(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-hub"
	user := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-1",
		Email:          "newbie@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	server := &Server{
		identity:    testIdentityForSessions(now, map[string]AccountUser{sessionID: user}),
		store:       NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, "/my/onboarding", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	server.newMux().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		testCatalogInHTML(t, "onboarding_title"),
		`href="/my/onboarding/join"`,
		`href="/my/onboarding/request-organization"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in onboarding hub, got:\n%s", want, body)
		}
	}
	for _, gone := range []string{
		testCatalogInHTML(t, "onboarding_pending_join_heading"),
		testCatalogInHTML(t, "onboarding_pending_org_heading"),
		`name="intent"`,
		"Back to streams",
	} {
		if strings.Contains(body, gone) {
			t.Fatalf("hub without pending must not contain %q, got:\n%s", gone, body)
		}
	}
}

func TestHandleOnboardingShowsEmailVerifiedNotice(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-verified-notice"
	user := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-1",
		Email:          "newbie@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	byLocale, cats := parseTestLocaleTemplates(t)
	server := &Server{
		identity:     testIdentityForSessions(now, map[string]AccountUser{sessionID: user}),
		store:        NewMemoryStore(),
		tmplByLocale: byLocale,
		catalogs:     cats,
		authorizer:   fakeAuthorizer{},
		enforceAuth:  true,
		now:          func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, onboardingPath()+"?notice=home_notice_email_verified", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	req.AddCookie(&http.Cookie{Name: localeCookie, Value: "en"})
	rec := httptest.NewRecorder()
	server.newMux().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	verifiedMsg := loadTestCatalogs(t)["en"].T("home_notice_email_verified")
	titleEN := cats["en"].T("onboarding_title")
	for _, want := range []string{
		verifiedMsg,
		"confirmation-with-icon",
		titleEN,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in onboarding hub, got:\n%s", want, body)
		}
	}
	idxNotice := strings.Index(body, verifiedMsg)
	idxHeading := strings.Index(body, "<h1>"+titleEN+"</h1>")
	if idxNotice < 0 || idxHeading < 0 || idxNotice > idxHeading {
		t.Fatalf("verified notice must appear above onboarding title, notice=%d heading=%d", idxNotice, idxHeading)
	}
}

func TestHandleOnboardingAffiliatedRedirectsHome(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-affiliated"
	user := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-2",
		Email:          "member@example.com",
		OrgSlug:        "acme",
		Status:         "active",
		CreatedAt:      now,
	}
	server := &Server{
		identity:    testIdentityForSessions(now, map[string]AccountUser{sessionID: user}),
		store:       NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, "/my/onboarding", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	server.newMux().ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if rec.Header().Get("Location") != "/my" {
		t.Fatalf("location = %q, want /my", rec.Header().Get("Location"))
	}
}

func TestHandleOnboardingHubPendingAndWithdraw(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-pending"
	user := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-pending",
		Email:          "pending@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	store := NewMemoryStore()
	idp := testIdentityForSessions(now, map[string]AccountUser{sessionID: user})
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
			},
		}, nil
	}
	server := &Server{
		identity:    idp,
		store:       store,
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	if _, err := store.InsertJoinRequest(context.Background(), JoinRequest{
		RequesterUserID: "user-pending",
		RequesterEmail:  "pending@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"viewer"},
		Status:          AffiliationStatusPending,
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatalf("InsertJoinRequest: %v", err)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/my/onboarding", nil)
	getReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	getRec := httptest.NewRecorder()
	server.newMux().ServeHTTP(getRec, getReq)

	if getRec.Code != http.StatusOK {
		t.Fatalf("pending hub status = %d, want %d body=%q", getRec.Code, http.StatusOK, getRec.Body.String())
	}
	body := getRec.Body.String()
	for _, want := range []string{
		testCatalogInHTML(t, "onboarding_pending_join_heading"),
		"Acme Org",
		"Viewer",
		`id="undo-request-dialog"`,
		`onclick="document.getElementById('undo-request-dialog').showModal()"`,
		`name="intent" value="withdraw"`,
		testCatalogInHTML(t, "onboarding_undo_request"),
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in pending hub, got:\n%s", want, body)
		}
	}
	for _, gone := range []string{
		`href="/my/onboarding/join"`,
		`href="/my/onboarding/request-organization"`,
		"Back to streams",
	} {
		if strings.Contains(body, gone) {
			t.Fatalf("pending hub must not contain %q, got:\n%s", gone, body)
		}
	}

	childReq := httptest.NewRequest(http.MethodGet, "/my/onboarding/join", nil)
	childReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	childRec := httptest.NewRecorder()
	server.newMux().ServeHTTP(childRec, childReq)
	if childRec.Code != http.StatusSeeOther {
		t.Fatalf("child status = %d, want %d", childRec.Code, http.StatusSeeOther)
	}
	if loc := childRec.Header().Get("Location"); loc != "/my/onboarding" {
		t.Fatalf("child location = %q, want /my/onboarding", loc)
	}

	withdrawReq := httptest.NewRequest(http.MethodPost, "/my/onboarding", strings.NewReader("intent=withdraw"))
	withdrawReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	withdrawReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	withdrawRec := httptest.NewRecorder()
	server.newMux().ServeHTTP(withdrawRec, withdrawReq)

	if withdrawRec.Code != http.StatusSeeOther {
		t.Fatalf("withdraw status = %d, want %d body=%q", withdrawRec.Code, http.StatusSeeOther, withdrawRec.Body.String())
	}
	if loc := withdrawRec.Header().Get("Location"); loc != "/my/onboarding" {
		t.Fatalf("withdraw location = %q, want /my/onboarding", loc)
	}
	pending, err := server.affiliationService().PendingJoinRequestForUser(context.Background(), "user-pending")
	if err != nil {
		t.Fatalf("PendingJoinRequestForUser: %v", err)
	}
	if pending != nil {
		t.Fatalf("expected join request withdrawn, got %+v", pending)
	}

	afterReq := httptest.NewRequest(http.MethodGet, "/my/onboarding", nil)
	afterReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	afterRec := httptest.NewRecorder()
	server.newMux().ServeHTTP(afterRec, afterReq)
	if afterRec.Code != http.StatusOK {
		t.Fatalf("after withdraw status = %d body=%q", afterRec.Code, afterRec.Body.String())
	}
	afterBody := afterRec.Body.String()
	if !strings.Contains(afterBody, `href="/my/onboarding/join"`) {
		t.Fatalf("expected join CTA after withdraw, got:\n%s", afterBody)
	}
	if strings.Contains(afterBody, testCatalogInHTML(t, "onboarding_pending_join_heading")) {
		t.Fatalf("expected no pending panel after withdraw, got:\n%s", afterBody)
	}
}

func TestHandleHomeRedirectsUnaffiliatedToOnboarding(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-home-unaffiliated"
	user := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-home",
		Email:          "home@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	server := &Server{
		identity:    testIdentityForSessions(now, map[string]AccountUser{sessionID: user}),
		store:       NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, "/my", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	server.newMux().ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusSeeOther, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != "/my/onboarding" {
		t.Fatalf("location = %q, want /my/onboarding", loc)
	}

	noticed := httptest.NewRequest(http.MethodGet, "/my?notice=home_notice_email_verified", nil)
	noticed.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	noticedRec := httptest.NewRecorder()
	server.newMux().ServeHTTP(noticedRec, noticed)
	if noticedRec.Code != http.StatusSeeOther {
		t.Fatalf("noticed status = %d, want %d", noticedRec.Code, http.StatusSeeOther)
	}
	wantNoticed := pathWithNotice(onboardingPath(), "home_notice_email_verified")
	if loc := noticedRec.Header().Get("Location"); loc != wantNoticed {
		t.Fatalf("noticed location = %q, want %s", loc, wantNoticed)
	}
}

func TestHandleOnboardingJoinAndRequestPages(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-forms"
	user := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-3",
		Email:          "joiner@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	idp := testIdentityForSessions(now, map[string]AccountUser{sessionID: user})
	idp.ListOrganizationsPageFunc = func(ctx context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
		return identity.OrgPage{}, nil
	}
	server := &Server{
		identity:    idp,
		store:       NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	t.Run("join form", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		server.newMux().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusOK, rec.Body.String())
		}
		body := rec.Body.String()
		for _, want := range []string{
			testCatalogInHTML(t, "onboarding_join_title"),
			`class="back-link"`,
			testCatalogInHTML(t, "onboarding_title"),
			`href="/my/onboarding"`,
			`name="q"`,
			`hx-trigger="input changed delay:200ms, search"`,
			testCatalogInHTML(t, "onboarding_join_empty_title"),
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("expected %q, got:\n%s", want, body)
			}
		}
	})

	t.Run("request organization form", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/my/onboarding/request-organization", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		server.newMux().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusOK, rec.Body.String())
		}
		body := rec.Body.String()
		for _, want := range []string{
			testCatalogInHTML(t, "onboarding_request_org_title"),
			testCatalogInHTML(t, "onboarding_request_org_subtitle"),
			`name="name"`,
			testCatalogInHTML(t, "onboarding_request_org_submit"),
			`class="back-link"`,
			testCatalogInHTML(t, "onboarding_title"),
			`href="/my/onboarding"`,
		} {
			if !strings.Contains(body, want) {
				t.Fatalf("expected %q, got:\n%s", want, body)
			}
		}
	})
}

func TestHandleOnboardingHubPendingInviteAcceptAndReject(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-invite"
	user := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-invitee",
		Email:          "invitee@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	idp := testIdentityForSessions(now, map[string]AccountUser{sessionID: user})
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
		identity:    idp,
		store:       NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	getReq := httptest.NewRequest(http.MethodGet, "/my/onboarding", nil)
	getReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	getRec := httptest.NewRecorder()
	server.newMux().ServeHTTP(getRec, getReq)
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
	server.newMux().ServeHTTP(acceptRec, acceptReq)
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
	server.newMux().ServeHTTP(rejectRec, rejectReq)
	if rejectRec.Code != http.StatusSeeOther || rejectRec.Header().Get("Location") != "/my/onboarding" {
		t.Fatalf("reject status=%d loc=%q", rejectRec.Code, rejectRec.Header().Get("Location"))
	}
	if deletedMembershipID != "membership-invite-1" {
		t.Fatalf("reject deleted=%q", deletedMembershipID)
	}
}

func TestAffiliationPendingInviteAcceptReject(t *testing.T) {
	ctx := context.Background()
	idp := &identitytest.Store{}
	aff := NewAffiliation(idp, NewMemoryStore(), nil, nil, nil)

	idp.ListUserMembershipsFunc = func(ctx context.Context, userID string) ([]identity.Membership, error) {
		return []identity.Membership{{
			ID: "m1", TeamID: "team-acme", OrgSlug: "acme", OrgName: "Acme",
			UserID: userID, RoleSlugs: []string{"viewer"}, IsOrgAdmin: true, Confirmed: false,
		}}, nil
	}
	var deleted string
	idp.DeleteOrganizationMembershipAsAdminFunc = func(ctx context.Context, orgSlug, membershipID string) error {
		deleted = orgSlug + ":" + membershipID
		return nil
	}
	idp.AddOrganizationUserByIDAsAdminFunc = func(ctx context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
		if !isOrgAdmin || len(roleSlugs) != 1 || roleSlugs[0] != "viewer" {
			t.Fatalf("grant roles=%v admin=%v", roleSlugs, isOrgAdmin)
		}
		return identity.Membership{ID: "m2", Confirmed: true}, nil
	}
	idp.SetUserRolesFunc = func(ctx context.Context, target identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
		userID := target.ID
		return identity.User{ID: userID, RoleSlugs: roleSlugs, IsOrgAdmin: isOrgAdmin}, nil
	}
	idp.GetUserByIDFunc = func(ctx context.Context, userID string) (identity.User, error) {
		return identity.User{ID: userID, Email: "a@example.com"}, nil
	}

	user := identity.User{ID: "user-1", Email: "a@example.com"}
	invites, err := aff.ListPendingInvitesForUser(ctx, user.ID)
	if err != nil || len(invites) != 1 || !invites[0].IsOrgAdmin {
		t.Fatalf("invites=%#v err=%v", invites, err)
	}
	if err := aff.AcceptPendingInvite(ctx, user, "m1"); err != nil {
		t.Fatalf("AcceptPendingInvite: %v", err)
	}
	if deleted != "acme:m1" {
		t.Fatalf("deleted=%q", deleted)
	}
	if err := aff.RejectPendingInvite(ctx, user, "missing"); !errors.Is(err, ErrAffiliationNotFound) {
		t.Fatalf("RejectPendingInvite missing = %v", err)
	}
}

func TestWhoWaitsForAnAnswerCannotAskAgain(t *testing.T) {
	now := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	if _, err := store.InsertJoinRequest(t.Context(), JoinRequest{
		RequesterUserID: "waiting", OrgSlug: "acme", Status: AffiliationStatusPending, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	server := &Server{
		authorizer: fakeAuthorizer{}, store: store, tmpl: testTemplates(), enforceAuth: true, now: func() time.Time { return now },
		identity: testIdentityForSessions(now, map[string]AccountUser{"waiting": {IdentityUserID: "waiting", Email: "waiting@example.test"}}),
	}
	for _, address := range []string{"/my/onboarding/join", "/my/onboarding/request-organization"} {
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut} {
			req := httptest.NewRequest(method, address, nil)
			req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "waiting"})
			rec := httptest.NewRecorder()
			server.newMux().ServeHTTP(rec, req)
			if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/my/onboarding" {
				t.Errorf("%s %s: %d %q", method, address, rec.Code, rec.Header().Get("Location"))
			}
		}
	}
}
