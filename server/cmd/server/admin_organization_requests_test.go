package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestHandleAdminOrgsPendingOrganizationCreationRequests(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	store := taxonomy.NewMemoryStore()
	requests := affiliation.NewMemoryStore()
	saved, err := requests.InsertOrganizationCreationRequest(context.Background(), affiliation.OrganizationCreationRequest{
		RequesterUserID: "user-1",
		RequesterEmail:  "newbie@example.com",
		ProposedName:    "Fresh Org",
		ProposedSlug:    "fresh-org",
		CreatedAt:       now,
		UpdatedAt:       now,
	})
	if err != nil {
		t.Fatalf("InsertOrganizationCreationRequest: %v", err)
	}

	server := &adminTestArea{
		authorizer: accesstest.Cerbos{},
		store:      store,
		identity: &identitytest.Store{
			ListOrganizationsPageFunc: func(ctx context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
				return identity.OrgPage{}, nil
			},
		},
		site: consoleSite(t),
		now:  func() time.Time { return now },
	}
	server.affiliation = consoleAffiliation(server, requests)

	req := httptest.NewRequest(http.MethodGet, "/admin/organizations", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		consoleText(t, "my_home_org_requests_heading"),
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
	store := taxonomy.NewMemoryStore()
	requests := affiliation.NewMemoryStore()

	approveReq, err := requests.InsertOrganizationCreationRequest(context.Background(), affiliation.OrganizationCreationRequest{
		RequesterUserID: "user-approve",
		RequesterEmail:  "approve@example.com",
		ProposedName:    "Approve Org",
		ProposedSlug:    "approve-org",
	})
	if err != nil {
		t.Fatalf("insert approve request: %v", err)
	}
	rejectReq, err := requests.InsertOrganizationCreationRequest(context.Background(), affiliation.OrganizationCreationRequest{
		RequesterUserID: "user-reject",
		RequesterEmail:  "reject@example.com",
		ProposedName:    "Reject Org",
		ProposedSlug:    "reject-org",
	})
	if err != nil {
		t.Fatalf("insert reject request: %v", err)
	}

	var createdName string
	var stampedUserID string
	server := &adminTestArea{
		authorizer: accesstest.Cerbos{},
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
		site: consoleSite(t),
		now:  func() time.Time { return now },
	}
	server.affiliation = consoleAffiliation(server, requests)

	approveHTTP := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader("intent=approve_org_creation&request_id="+approveReq.ID.Hex()))
	approveHTTP.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	approveHTTP.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	approveRec := httptest.NewRecorder()
	server.ServeHTTP(approveRec, approveHTTP)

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
	if err != nil || loadedApprove == nil || loadedApprove.Status != "approved" {
		t.Fatalf("approve persisted=%+v err=%v", loadedApprove, err)
	}

	rejectHTTP := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader("intent=reject_org_creation&request_id="+rejectReq.ID.Hex()+"&reason=duplicate+brand"))
	rejectHTTP.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rejectHTTP.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rejectRec := httptest.NewRecorder()
	server.ServeHTTP(rejectRec, rejectHTTP)

	if rejectRec.Code != http.StatusSeeOther {
		t.Fatalf("reject status = %d, want %d body=%q", rejectRec.Code, http.StatusSeeOther, rejectRec.Body.String())
	}
	if loc := rejectRec.Header().Get("Location"); !strings.Contains(loc, "confirmation=pa_confirmation_org_creation_rejected") {
		t.Fatalf("reject location = %q", loc)
	}
	loadedReject, err := requests.LoadOrganizationCreationRequestByID(context.Background(), rejectReq.ID)
	if err != nil || loadedReject == nil || loadedReject.Status != "rejected" || loadedReject.RejectReason != "duplicate brand" {
		t.Fatalf("reject persisted=%+v err=%v", loadedReject, err)
	}
}

func TestHandleAdminOrgsApproveOrganizationCreationReturnsToTheDashboard(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	requests := affiliation.NewMemoryStore()
	request, err := requests.InsertOrganizationCreationRequest(t.Context(), affiliation.OrganizationCreationRequest{
		RequesterUserID: "founder", RequesterEmail: "founder@example.com", ProposedName: "New", ProposedSlug: "new",
	})
	if err != nil {
		t.Fatal(err)
	}
	server := &adminTestArea{
		authorizer: accesstest.Cerbos{},
		identity: &identitytest.Store{
			GetOrganizationBySlugFunc: func(context.Context, string) (*identity.Org, error) {
				return nil, identity.ErrNotFound
			},
			GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
				return identity.User{ID: userID, Status: "active"}, nil
			},
			CreateOrganizationAsAdminFunc: func(_ context.Context, name string) (identity.Org, error) {
				return identity.Org{ID: "team-new", Slug: "new", Name: name}, nil
			},
			AddOrganizationUserByIDAsAdminFunc: func(context.Context, string, string, []string, bool) (identity.Membership, error) {
				return identity.Membership{}, nil
			},
			SetUserRolesFunc: func(_ context.Context, target identity.User, _ []string, _ bool) (identity.User, error) {
				return target, nil
			},
		},
		site: pagetest.SiteOf(consoleTemplates()),
		now:  time.Now,
	}
	server.affiliation = consoleAffiliation(server, requests)

	form := url.Values{"intent": {"approve_org_creation"}, "request_id": {request.ID.Hex()}, "next": {page.HomePath}}
	req := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != page.HomePath {
		t.Fatalf("status = %d, location = %q", rec.Code, rec.Header().Get("Location"))
	}
}
