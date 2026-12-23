package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestHandleOrgAdminMembersPendingJoinRequests(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	store := taxonomy.NewMemoryStore()
	requests := affiliation.NewMemoryStore()
	saved, err := requests.InsertJoinRequest(context.Background(), affiliation.JoinRequest{
		RequesterUserID: "user-1",
		RequesterEmail:  "newbie@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"viewer"},
		CreatedAt:       now,
		UpdatedAt:       now,
	})
	if err != nil {
		t.Fatalf("InsertJoinRequest: %v", err)
	}

	server := &Server{
		authorizer: accesstest.Cerbos{},
		store:      store,
		identity: &identitytest.Store{
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				return identitytest.Session(sessionSecret, "admin-1", now.Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{
					ID:         "admin-1",
					Email:      "admin@acme.example",
					OrgSlug:    "acme",
					IsOrgAdmin: true,
					Status:     "active",
				}, nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				return &identity.Org{
					ID:    "team-1",
					Slug:  "acme",
					Name:  "Acme Org",
					Roles: []identity.Role{{Slug: "viewer", Name: "Viewer"}},
				}, nil
			},
			ListOrganizationUsersFunc: func(ctx context.Context, orgSlug string) ([]identity.User, error) {
				return []identity.User{{
					ID:         "admin-1",
					Email:      "admin@acme.example",
					OrgSlug:    "acme",
					IsOrgAdmin: true,
					Status:     "active",
				}}, nil
			},
			ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
				return nil, nil
			},
		},
		site: testSite(t),
		now:  func() time.Time { return now },
	}
	server.affiliation = testAffiliation(server, requests)

	req := httptest.NewRequest(http.MethodGet, "/my/organization/members", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		testCatalogT(t, "org_admin_pending_join_heading"),
		"newbie@example.com",
		"Viewer",
		`class="pill pill-sm role-pill"`,
		`class="role-pill-row"`,
		saved.ID.Hex(),
		`name="intent" value="approve_join"`,
		`name="intent" value="reject_join"`,
		"<h2>" + testCatalogT(t, "org_admin_members_heading") + "</h2>",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in members page, got:\n%s", want, body)
		}
	}
}

func TestHandleOrgAdminUsersApproveAndRejectJoin(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	store := taxonomy.NewMemoryStore()
	requests := affiliation.NewMemoryStore()

	approveReq, err := requests.InsertJoinRequest(context.Background(), affiliation.JoinRequest{
		RequesterUserID: "user-approve",
		RequesterEmail:  "approve@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"viewer"},
	})
	if err != nil {
		t.Fatalf("insert approve request: %v", err)
	}
	rejectReq, err := requests.InsertJoinRequest(context.Background(), affiliation.JoinRequest{
		RequesterUserID: "user-reject",
		RequesterEmail:  "reject@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"editor"},
	})
	if err != nil {
		t.Fatalf("insert reject request: %v", err)
	}

	var addedUserID string
	var stampedUserID string
	var stampedRoles []string
	stampedAdmin := false
	server := &Server{
		authorizer: accesstest.Cerbos{},
		store:      store,
		identity: &identitytest.Store{
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				return identitytest.Session(sessionSecret, "admin-1", now.Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{
					ID:         "admin-1",
					Email:      "admin@acme.example",
					OrgSlug:    "acme",
					IsOrgAdmin: true,
					Status:     "active",
				}, nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				return &identity.Org{
					ID:   "team-1",
					Slug: "acme",
					Name: "Acme Org",
					Roles: []identity.Role{
						{Slug: "viewer", Name: "Viewer"},
						{Slug: "editor", Name: "Editor"},
					},
				}, nil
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
			AddOrganizationUserByIDAsAdminFunc: func(ctx context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
				addedUserID = userID
				if isOrgAdmin {
					t.Fatalf("approve must not grant org-admin membership")
				}
				return identity.Membership{ID: "membership-" + userID, UserID: userID, RoleSlugs: append([]string(nil), roleSlugs...)}, nil
			},
			SetUserRolesFunc: func(ctx context.Context, target identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
				userID := target.ID
				stampedUserID = userID
				stampedRoles, stampedAdmin = append([]string(nil), roleSlugs...), isOrgAdmin
				return identity.User{ID: userID, RoleSlugs: roleSlugs, IsOrgAdmin: isOrgAdmin}, nil
			},
			ListOrganizationUsersFunc: func(ctx context.Context, orgSlug string) ([]identity.User, error) {
				return nil, nil
			},
			ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
				return nil, nil
			},
		},
		site: testSite(t),
		now:  func() time.Time { return now },
	}
	server.affiliation = testAffiliation(server, requests)

	approveHTTP := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=approve_join&request_id="+approveReq.ID.Hex()))
	approveHTTP.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	approveHTTP.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	approveRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(approveRec, approveHTTP)

	if approveRec.Code != http.StatusSeeOther {
		t.Fatalf("approve status = %d, want %d body=%q", approveRec.Code, http.StatusSeeOther, approveRec.Body.String())
	}
	if loc := approveRec.Header().Get("Location"); loc != "/my/organization/members" {
		t.Fatalf("approve location = %q", loc)
	}
	if addedUserID != "user-approve" || stampedUserID != "user-approve" {
		t.Fatalf("approve wiring addedUserID=%q stampedUserID=%q", addedUserID, stampedUserID)
	}
	if !containsRole(stampedRoles, "viewer") || stampedAdmin {
		t.Fatalf("approve roles = %#v admin = %v", stampedRoles, stampedAdmin)
	}
	loadedApprove, err := requests.LoadJoinRequestByID(context.Background(), approveReq.ID)
	if err != nil || loadedApprove == nil || loadedApprove.Status != "approved" {
		t.Fatalf("approve persisted=%+v err=%v", loadedApprove, err)
	}

	rejectHTTP := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("intent=reject_join&request_id="+rejectReq.ID.Hex()+"&reason=not+a+fit"))
	rejectHTTP.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rejectHTTP.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	rejectRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rejectRec, rejectHTTP)

	if rejectRec.Code != http.StatusSeeOther {
		t.Fatalf("reject status = %d, want %d body=%q", rejectRec.Code, http.StatusSeeOther, rejectRec.Body.String())
	}
	if loc := rejectRec.Header().Get("Location"); loc != "/my/organization/members" {
		t.Fatalf("reject location = %q", loc)
	}
	loadedReject, err := requests.LoadJoinRequestByID(context.Background(), rejectReq.ID)
	if err != nil || loadedReject == nil || loadedReject.Status != "rejected" || loadedReject.RejectReason != "not a fit" {
		t.Fatalf("reject persisted=%+v err=%v", loadedReject, err)
	}
}

// Identity finds an Organization in any case of the letters, the requests are stored under its own slug.
func TestMembersPageListsJoinRequestsOfTheLoadedOrganization(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	requests := affiliation.NewMemoryStore()
	if _, err := requests.InsertJoinRequest(t.Context(), affiliation.JoinRequest{
		RequesterUserID: "user-1", RequesterEmail: "newbie@example.com", OrgSlug: "acme", RoleSlugs: []string{"viewer"}, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatalf("InsertJoinRequest: %v", err)
	}
	people := accesstest.People(now, map[string]access.User{
		"admin-session": {IdentityUserID: "admin-1", Email: "admin@acme.example", OrgSlug: "ACME", RoleSlugs: []string{"org-admin"}, Status: "active"},
	})
	people.GetOrganizationBySlugFunc = func(context.Context, string) (*identity.Org, error) {
		return &identity.Org{ID: "team-1", Slug: "acme", Name: "Acme", Roles: []identity.Role{{Slug: "viewer", Name: "Viewer"}}}, nil
	}
	server := &Server{authorizer: accesstest.Cerbos{}, store: taxonomy.NewMemoryStore(), identity: people, site: testSite(t), now: func() time.Time { return now }}
	server.affiliation = testAffiliation(server, requests)

	req := httptest.NewRequest(http.MethodGet, "/my/organization/members", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "admin-session"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "newbie@example.com") {
		t.Fatalf("status = %d, want the pending request of acme on the page", rec.Code)
	}
}
