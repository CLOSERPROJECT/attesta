package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
)

func TestPlatformAdminViewDoesNotCallHydratedMembershipList(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	var hydratedCalls atomic.Int64
	var liteCalls atomic.Int64

	orgs := []identity.Org{
		{ID: "team-1", Slug: "accepted", Name: "Accepted Org"},
		{ID: "team-2", Slug: "pending", Name: "Pending Org"},
		{ID: "team-3", Slug: "missing", Name: "Missing Org"},
	}

	idp := &identitytest.Store{
		ListOrganizationsFunc: func(ctx context.Context) ([]identity.Org, error) {
			return orgs, nil
		},
		ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
			hydratedCalls.Add(1)
			t.Fatalf("platform admin view must not call ListOrganizationMemberships (%s)", orgSlug)
			return nil, nil
		},
		ListOrganizationMembershipsLiteFunc: func(ctx context.Context, org identity.Org) ([]identity.Membership, error) {
			liteCalls.Add(1)
			switch org.Slug {
			case "accepted":
				return []identity.Membership{
					{Email: "admin@example.com", Confirmed: true, IsOrgAdmin: true},
					{Email: "owner@example.com", Confirmed: true, IsOrgAdmin: true},
				}, nil
			case "pending":
				return []identity.Membership{
					{Email: "pending-owner@example.com", Confirmed: false, IsOrgAdmin: true},
				}, nil
			default:
				return nil, nil
			}
		},
	}

	server := &adminTestArea{site: pagetest.SiteOf(""), identity: idp, authorizer: accesstest.Cerbos{}}
	view := server.pages().organizationsView(nil, &access.User{Email: "admin@example.com", IsPlatformAdmin: true}, "", organizationsState{})

	if hydratedCalls.Load() != 0 {
		t.Fatalf("hydratedCalls = %d", hydratedCalls.Load())
	}
	if liteCalls.Load() != 3 {
		t.Fatalf("liteCalls = %d, want 3", liteCalls.Load())
	}
	if len(view.Organizations) != 3 {
		t.Fatalf("organizations = %#v", view.Organizations)
	}
	if view.Organizations[0].OrgAdminStatus != "pa_status_org_admin_accepted" {
		t.Fatalf("accepted status = %q", view.Organizations[0].OrgAdminStatus)
	}
	if view.Organizations[2].OrgAdminStatus != "pa_status_org_admin_pending" {
		t.Fatalf("pending status = %q", view.Organizations[2].OrgAdminStatus)
	}
	if view.Organizations[1].OrgAdminStatus != "pa_status_org_admin_missing" {
		t.Fatalf("missing status = %q", view.Organizations[1].OrgAdminStatus)
	}
}

func TestPlatformAdminOrganizationRowsPreservesOrderUnderParallelFetch(t *testing.T) {
	var calls atomic.Int64
	idp := &identitytest.Store{
		ListOrganizationMembershipsLiteFunc: func(ctx context.Context, org identity.Org) ([]identity.Membership, error) {
			n := calls.Add(1)
			// Stagger org "a" so unordered append would scramble results.
			if org.Slug == "a" {
				time.Sleep(30 * time.Millisecond)
			}
			_ = n
			return []identity.Membership{{Email: org.Slug + "-owner@example.com", IsOrgAdmin: true, Confirmed: true}}, nil
		},
	}
	orgs := []identity.Org{{Slug: "a", Name: "A"}, {Slug: "b", Name: "B"}, {Slug: "c", Name: "C"}}
	rows := organizationRows(context.Background(), orgs, idp)
	if len(rows) != 3 || rows[0].Slug != "a" || rows[1].Slug != "b" || rows[2].Slug != "c" {
		t.Fatalf("rows = %#v", rows)
	}
	if rows[0].OrgAdminEmails[0] != "a-owner@example.com" || rows[2].OrgAdminEmails[0] != "c-owner@example.com" {
		t.Fatalf("emails = %#v", rows)
	}
}

func TestOrgAdminEmailsDropNonAdmins(t *testing.T) {
	in := []identity.Membership{
		{Email: "owner@example.com", IsOrgAdmin: true, Confirmed: true},
		{Email: "member@example.com", IsOrgAdmin: false, Confirmed: true},
		{Email: "pending@example.com", IsOrgAdmin: true, Confirmed: false},
	}
	accepted, pending := orgAdminEmails(in)
	if !slices.Equal(accepted, []string{"owner@example.com"}) || !slices.Equal(pending, []string{"pending@example.com"}) {
		t.Fatalf("accepted = %v, pending = %v", accepted, pending)
	}
}

func TestPlatformAdminViewAppwriteCallCeiling(t *testing.T) {
	const orgCount = 12
	const membersPerOrg = 8
	var totalRequests atomic.Int64
	var userRequests atomic.Int64

	appwriteAPI := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		totalRequests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		path := r.URL.Path
		switch {
		case path == "/v1/teams":
			teamsPayload := make([]map[string]any, 0, orgCount)
			for i := 0; i < orgCount; i++ {
				id := fmt.Sprintf("org-%d", i)
				teamsPayload = append(teamsPayload, map[string]any{
					"$id": id, "name": fmt.Sprintf("Org %d", i),
					"prefs": map[string]any{"schemaVersion": 1, "slug": id},
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"total": orgCount, "teams": teamsPayload})
		case strings.HasSuffix(path, "/memberships") && strings.HasPrefix(path, "/v1/teams/"):
			teamID := strings.TrimSuffix(strings.TrimPrefix(path, "/v1/teams/"), "/memberships")
			teamID = strings.TrimSuffix(teamID, "/")
			memberships := make([]map[string]any, 0, membersPerOrg)
			for m := 0; m < membersPerOrg; m++ {
				memberships = append(memberships, map[string]any{
					"$id":       fmt.Sprintf("%s-m-%d", teamID, m),
					"userId":    fmt.Sprintf("%s-u-%d", teamID, m),
					"userEmail": fmt.Sprintf("u%d@%s.example", m, teamID),
					"teamId":    teamID, "teamName": teamID, "confirm": true,
					"roles": []string{"member"},
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"total": membersPerOrg, "memberships": memberships})
		case strings.HasPrefix(path, "/v1/teams/"):
			t.Fatalf("unexpected team GET (lite path should use paged team ID): %s", path)
		case strings.HasPrefix(path, "/v1/users/"):
			userRequests.Add(1)
			t.Fatalf("unexpected user hydration: %s", path)
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, path)
		}
	}))
	defer appwriteAPI.Close()

	idp := identity.New(identity.Config{Endpoint: appwriteAPI.URL + "/v1", ProjectID: "project-1", APIKey: "api-key-1"}, appwriteAPI.Client())
	server := &adminTestArea{site: pagetest.SiteOf(""), identity: idp, authorizer: accesstest.Cerbos{}}
	_ = server.pages().organizationsView(nil, &access.User{Email: "admin@example.com", IsPlatformAdmin: true}, "", organizationsState{})

	// 1 list page + 12 list memberships by team ID = 13 (no slug GETs, no user calls)
	if userRequests.Load() != 0 {
		t.Fatalf("userRequests = %d", userRequests.Load())
	}
	if total := totalRequests.Load(); total > 13 {
		t.Fatalf("totalRequests = %d, want ≤ 13", total)
	}
}

func TestPlatformAdminViewUsesOrganizationPageTotal(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	idp := &identitytest.Store{
		ListOrganizationsPageFunc: func(ctx context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
			if opts.Limit != 12 || opts.Offset != 12 || opts.Search != "ac" {
				t.Fatalf("opts = %#v", opts)
			}
			return identity.OrgPage{
				Total: 25,
				Organizations: []identity.Org{
					{ID: "t13", Slug: "org-13", Name: "Org 13"},
				},
			}, nil
		},
		ListOrganizationMembershipsLiteFunc: func(ctx context.Context, org identity.Org) ([]identity.Membership, error) {
			return nil, nil
		},
	}
	server := &adminTestArea{site: pagetest.SiteOf(""), identity: idp, authorizer: accesstest.Cerbos{}}
	view := server.pages().organizationsView(nil, &access.User{Email: "admin@example.com", IsPlatformAdmin: true}, "", organizationsState{SearchQuery: "ac", Page: 2})
	if view.TotalPages != 3 || view.CurrentPage != 2 || len(view.Organizations) != 1 {
		t.Fatalf("view paging = pages=%d page=%d rows=%d", view.TotalPages, view.CurrentPage, len(view.Organizations))
	}
}

func TestPlatformAdminViewPassesPagedTeamIDToLiteMemberships(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	var seenTeamID string
	idp := &identitytest.Store{
		ListOrganizationsPageFunc: func(ctx context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
			return identity.OrgPage{
				Total: 1,
				Organizations: []identity.Org{
					{ID: "hashed-team-id", Slug: "renamed-org-slug", Name: "Renamed Org", LogoFileID: "logo-1"},
				},
			}, nil
		},
		GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
			t.Fatalf("must not resolve by slug when paged team ID is known (%s)", slug)
			return nil, identity.ErrNotFound
		},
		ListOrganizationMembershipsLiteFunc: func(ctx context.Context, org identity.Org) ([]identity.Membership, error) {
			seenTeamID = org.ID
			if org.ID != "hashed-team-id" || org.Slug != "renamed-org-slug" {
				t.Fatalf("org = %#v", org)
			}
			return []identity.Membership{
				{Email: "owner@example.com", Confirmed: true, IsOrgAdmin: true},
			}, nil
		},
	}
	server := &adminTestArea{site: pagetest.SiteOf(""), identity: idp, authorizer: accesstest.Cerbos{}}
	view := server.pages().organizationsView(nil, &access.User{Email: "admin@example.com", IsPlatformAdmin: true}, "", organizationsState{})
	if seenTeamID != "hashed-team-id" {
		t.Fatalf("seenTeamID = %q", seenTeamID)
	}
	if len(view.Organizations) != 1 || view.Organizations[0].Slug != "renamed-org-slug" {
		t.Fatalf("rows = %#v", view.Organizations)
	}
	if view.Organizations[0].OrgAdminStatus != "pa_status_org_admin_accepted" {
		t.Fatalf("status = %q", view.Organizations[0].OrgAdminStatus)
	}
	if view.Organizations[0].LogoAttachmentID != "logo-1" {
		t.Fatalf("logo = %q", view.Organizations[0].LogoAttachmentID)
	}
}

func TestPlatformAdminConfirmation(t *testing.T) {
	server := &adminTestArea{site: consoleSite(t)}
	it := consoleVisitor(t)
	for _, tc := range []struct {
		name, query, want string
	}{
		{"known code", "confirmation=pa_confirmation_organization_created", it.T("pa_confirmation_organization_created")},
		{"known code with known detail", "confirmation=pa_confirmation_organization_created_named&flash_detail=pa_confirmation_invite_sent",
			it.T("pa_confirmation_organization_created_named", "detail", it.T("pa_confirmation_invite_sent"))},
		{"free text code", "confirmation=Your+account+is+suspended", ""},
		{"free text detail is dropped", "confirmation=pa_confirmation_organization_created_named&flash_detail=call+555",
			it.T("pa_confirmation_organization_created_named")},
		{"missing", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/?"+tc.query, nil)
			// The template translates what is still a key.
			if got := it.T(server.pages().confirmation(req, server.site.FlashCode(req, "confirmation"))); got != tc.want {
				t.Fatalf("confirmation = %q, want %q", got, tc.want)
			}
		})
	}
}
