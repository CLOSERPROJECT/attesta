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

	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
)

func TestHandleOnboardingRequestOrganizationSubmitAndPending(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-org-creation-submit"
	user := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-1",
		Email:          "newbie@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	store := NewMemoryStore()
	server := &Server{
		identity:    testIdentityForSessions(now, map[string]AccountUser{sessionID: user}),
		store:       store,
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	postReq := httptest.NewRequest(http.MethodPost, "/my/onboarding/request-organization", strings.NewReader("name=Fresh+Org"))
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
		testCatalogInHTML(t, "onboarding_pending_org_heading"),
		"Fresh Org",
		`id="undo-request-dialog"`,
		testCatalogInHTML(t, "onboarding_undo_request"),
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in pending hub, got:\n%s", want, body)
		}
	}
	if strings.Contains(body, `name="name"`) || strings.Contains(body, `href="/my/onboarding/request-organization"`) {
		t.Fatalf("expected no request form/CTA while pending, got:\n%s", body)
	}

	childReq := httptest.NewRequest(http.MethodGet, "/my/onboarding/request-organization", nil)
	childReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	childRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(childRec, childReq)
	if childRec.Code != http.StatusSeeOther || childRec.Header().Get("Location") != "/my/onboarding" {
		t.Fatalf("pending request child = %d %q, want 303 /my/onboarding", childRec.Code, childRec.Header().Get("Location"))
	}
}

func TestHandleOnboardingRequestOrganizationAffiliatedBlocked(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-org-creation-affiliated"
	user := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-2",
		Email:          "member@example.com",
		OrgSlug:        "acme",
		Status:         "active",
		CreatedAt:      now,
	}
	store := NewMemoryStore()
	server := &Server{
		identity:    testIdentityForSessions(now, map[string]AccountUser{sessionID: user}),
		store:       store,
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, "/my/onboarding/request-organization", strings.NewReader("name=Fresh+Org"))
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
	pending, err := server.affiliation.PendingOrganizationCreationRequestForUser(context.Background(), "user-2")
	if err != nil {
		t.Fatalf("PendingOrganizationCreationRequestForUser: %v", err)
	}
	if pending != nil {
		t.Fatalf("expected no pending request for affiliated user, got %+v", pending)
	}
}

func TestHandleAdminOrgsPendingOrganizationCreationRequests(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	requests := affiliation.NewMemoryStore()
	saved, err := requests.InsertOrganizationCreationRequest(context.Background(), affiliation.OrganizationCreationRequest{
		RequesterUserID: "user-1",
		RequesterEmail:  "newbie@example.com",
		ProposedName:    "Fresh Org",
		ProposedSlug:    "fresh-org",
		Status:          affiliation.StatusPending,
		CreatedAt:       now,
		UpdatedAt:       now,
	})
	if err != nil {
		t.Fatalf("InsertOrganizationCreationRequest: %v", err)
	}

	server := &Server{
		authorizer: fakeAuthorizer{},
		store:      store,
		identity: &identitytest.Store{
			ListOrganizationsPageFunc: func(ctx context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
				return identity.OrgPage{}, nil
			},
		},
		tmpl:        parseTestTemplates(t),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	server.affiliation = testAffiliation(server, requests)

	req := httptest.NewRequest(http.MethodGet, "/admin/organizations", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		testCatalogT(t, "my_home_org_requests_heading"),
		"Fresh Org",
		"fresh-org",
		"newbie@example.com",
		saved.ID.Hex(),
		`name="intent" value="approve_org_creation"`,
		`name="intent" value="reject_org_creation"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in admin orgs page, got:\n%s", want, body)
		}
	}
}

func TestHandleAdminOrgsApproveAndRejectOrganizationCreation(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	requests := affiliation.NewMemoryStore()

	approveReq, err := requests.InsertOrganizationCreationRequest(context.Background(), affiliation.OrganizationCreationRequest{
		RequesterUserID: "user-approve",
		RequesterEmail:  "approve@example.com",
		ProposedName:    "Approve Org",
		ProposedSlug:    "approve-org",
		Status:          affiliation.StatusPending,
	})
	if err != nil {
		t.Fatalf("insert approve request: %v", err)
	}
	rejectReq, err := requests.InsertOrganizationCreationRequest(context.Background(), affiliation.OrganizationCreationRequest{
		RequesterUserID: "user-reject",
		RequesterEmail:  "reject@example.com",
		ProposedName:    "Reject Org",
		ProposedSlug:    "reject-org",
		Status:          affiliation.StatusPending,
	})
	if err != nil {
		t.Fatalf("insert reject request: %v", err)
	}

	var createdName string
	var stampedUserID string
	server := &Server{
		authorizer: fakeAuthorizer{},
		store:      store,
		identity: &identitytest.Store{
			ListOrganizationsPageFunc: func(ctx context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
				return identity.OrgPage{}, nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				return nil, identity.ErrNotFound
			},
			GetUserByIDFunc: func(ctx context.Context, userID string) (identity.User, error) {
				switch userID {
				case "user-approve":
					return identity.User{ID: "user-approve", Email: "approve@example.com", Status: "active"}, nil
				case "user-reject":
					return identity.User{ID: "user-reject", Email: "reject@example.com", Status: "active"}, nil
				default:
					return identity.User{ID: userID, Status: "active"}, nil
				}
			},
			CreateOrganizationAsAdminFunc: func(ctx context.Context, name string) (identity.Org, error) {
				createdName = name
				return identity.Org{ID: "team-approve", Slug: "approve-org", Name: name}, nil
			},
			AddOrganizationUserByIDAsAdminFunc: func(ctx context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
				return identity.Membership{ID: "membership-" + userID, UserID: userID, IsOrgAdmin: isOrgAdmin}, nil
			},
			SetUserRolesFunc: func(ctx context.Context, target identity.User, roleSlugs []string, _ bool) (identity.User, error) {
				userID := target.ID
				stampedUserID = userID
				return identity.User{ID: userID, RoleSlugs: roleSlugs, IsOrgAdmin: true}, nil
			},
		},
		tmpl:        parseTestTemplates(t),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	server.affiliation = testAffiliation(server, requests)

	approveHTTP := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader("intent=approve_org_creation&request_id="+approveReq.ID.Hex()))
	approveHTTP.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	approveHTTP.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	approveRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(approveRec, approveHTTP)

	if approveRec.Code != http.StatusSeeOther {
		t.Fatalf("approve status = %d, want %d body=%q", approveRec.Code, http.StatusSeeOther, approveRec.Body.String())
	}
	if loc := approveRec.Header().Get("Location"); !strings.Contains(loc, "confirmation=pa_confirmation_org_creation_approved") {
		t.Fatalf("approve location = %q", loc)
	}
	if createdName != "Approve Org" || stampedUserID != "user-approve" {
		t.Fatalf("approve wiring createdName=%q stampedUserID=%q", createdName, stampedUserID)
	}
	loadedApprove, err := requests.LoadOrganizationCreationRequestByID(context.Background(), approveReq.ID)
	if err != nil || loadedApprove == nil || loadedApprove.Status != affiliation.StatusApproved {
		t.Fatalf("approve persisted=%+v err=%v", loadedApprove, err)
	}

	rejectHTTP := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader("intent=reject_org_creation&request_id="+rejectReq.ID.Hex()+"&reason=duplicate+brand"))
	rejectHTTP.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rejectHTTP.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rejectRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rejectRec, rejectHTTP)

	if rejectRec.Code != http.StatusSeeOther {
		t.Fatalf("reject status = %d, want %d body=%q", rejectRec.Code, http.StatusSeeOther, rejectRec.Body.String())
	}
	if loc := rejectRec.Header().Get("Location"); !strings.Contains(loc, "confirmation=pa_confirmation_org_creation_rejected") {
		t.Fatalf("reject location = %q", loc)
	}
	loadedReject, err := requests.LoadOrganizationCreationRequestByID(context.Background(), rejectReq.ID)
	if err != nil || loadedReject == nil || loadedReject.Status != affiliation.StatusRejected || loadedReject.RejectReason != "duplicate brand" {
		t.Fatalf("reject persisted=%+v err=%v", loadedReject, err)
	}
}
