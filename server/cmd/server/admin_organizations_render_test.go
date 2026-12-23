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
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

func TestRenderPlatformAdmin(t *testing.T) {
	now := time.Now().UTC()

	t.Run("render platform admin", func(t *testing.T) {
		server := &Server{
			authorizer: accesstest.Cerbos{},
			identity: &identitytest.Store{
				ListOrganizationsFunc: func(ctx context.Context) ([]identity.Org, error) {
					return []identity.Org{{ID: "team-1", Slug: "acme", Name: "Acme Org"}}, nil
				},
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}
		server.affiliation = testAffiliation(server, affiliation.NewMemoryStore())
		rec := httptest.NewRecorder()
		server.adminPages().renderPlatformAdmin(rec, httptest.NewRequest(http.MethodGet, "/admin/organizations", nil), &access.User{Email: "admin@example.com", IsPlatformAdmin: true}, "pa_confirmation_invite_sent", PlatformAdminErrors{})
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "PLATFORM_ADMIN organizations 1 pa_confirmation_invite_sent") {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("platform admin view summarizes org admin status", func(t *testing.T) {
		t.Setenv("ADMIN_EMAIL", "admin@example.com")
		t.Setenv("ADMIN_PASSWORD", "change-me")
		server := &Server{
			site:       pagetest.SiteOf(""),
			authorizer: accesstest.Cerbos{},
			identity: &identitytest.Store{
				ListOrganizationsFunc: func(ctx context.Context) ([]identity.Org, error) {
					return []identity.Org{
						{ID: "team-1", Slug: "accepted", Name: "Accepted Org"},
						{ID: "team-2", Slug: "pending", Name: "Pending Org"},
						{ID: "team-3", Slug: "missing", Name: "Missing Org"},
					}, nil
				},
				ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
					switch orgSlug {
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
			},
		}
		server.affiliation = testAffiliation(server, affiliation.NewMemoryStore())

		view := server.adminPages().platformAdminView(nil, &access.User{Email: "admin@example.com", IsPlatformAdmin: true}, "", PlatformAdminErrors{})
		if len(view.Organizations) != 3 {
			t.Fatalf("organizations = %#v", view.Organizations)
		}
		if view.Organizations[0].OrgAdminStatus != "pa_status_org_admin_accepted" {
			t.Fatalf("accepted status = %q", view.Organizations[0].OrgAdminStatus)
		}
		if len(view.Organizations[0].OrgAdminEmails) != 1 || view.Organizations[0].OrgAdminEmails[0] != "owner@example.com" {
			t.Fatalf("accepted admins = %#v", view.Organizations[0].OrgAdminEmails)
		}
		if view.Organizations[2].OrgAdminStatus != "pa_status_org_admin_pending" {
			t.Fatalf("pending status = %q", view.Organizations[2].OrgAdminStatus)
		}
		if view.Organizations[1].OrgAdminStatus != "pa_status_org_admin_missing" {
			t.Fatalf("missing status = %q", view.Organizations[1].OrgAdminStatus)
		}
	})

	t.Run("render platform admin results and search helpers", func(t *testing.T) {
		server := &Server{
			authorizer: accesstest.Cerbos{},
			identity: &identitytest.Store{
				ListOrganizationsFunc: func(ctx context.Context) ([]identity.Org, error) {
					return []identity.Org{
						{ID: "team-1", Slug: "acme", Name: "Acme Org"},
						{ID: "team-2", Slug: "zeta", Name: "Zeta Org"},
					}, nil
				},
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}
		server.affiliation = testAffiliation(server, affiliation.NewMemoryStore())
		req := httptest.NewRequest(http.MethodGet, "/admin/organizations", nil)
		rec := httptest.NewRecorder()
		server.adminPages().renderPlatformAdminResults(rec, req, &access.User{Email: "admin@example.com", IsPlatformAdmin: true}, "pa_confirmation_organization_updated", PlatformAdminErrors{SearchQuery: "acme", Page: 2})
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "PLATFORM_ADMIN_RESULTS ORGS 1 pa_confirmation_organization_updated") {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
		if got := platformAdminPath("acme", 2); got != "/admin/organizations?page=2&q=acme" && got != "/admin/organizations?q=acme&page=2" {
			t.Fatalf("platformAdminPath = %q", got)
		}
	})
}

func TestRenderPlatformAdminAdditionalBranches(t *testing.T) {
	now := time.Now().UTC()
	server := &Server{
		authorizer: accesstest.Cerbos{},
		site:       pagetest.SiteOf(`{{define "platform_admin.html"}}{{range .Organizations}}{{.Name}}:{{.Slug}}|{{end}}{{.Error}}{{end}}`),
		identity: &identitytest.Store{
			ListOrganizationsFunc: func(ctx context.Context) ([]identity.Org, error) {
				return []identity.Org{
					{ID: "team-2", Slug: "beta", Name: "Acme"},
					{ID: "team-1", Slug: "alpha", Name: "Acme"},
				}, nil
			},
		},
		now: func() time.Time { return now },
	}
	server.affiliation = testAffiliation(server, affiliation.NewMemoryStore())
	rec := httptest.NewRecorder()

	server.adminPages().renderPlatformAdmin(rec, httptest.NewRequest(http.MethodGet, "/admin/organizations", nil), &access.User{Email: "admin@example.com", IsPlatformAdmin: true}, "", PlatformAdminErrors{Invite: " invite failed "})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if rec.Body.String() != "Acme:alpha|Acme:beta|invite failed" {
		t.Fatalf("body = %q", rec.Body.String())
	}

	broken := &Server{
		authorizer: accesstest.Cerbos{}, identity: &identitytest.Store{}, site: pagetest.SiteOf(`{{define "platform_admin.html"}}{{template "missing" .}}{{end}}`), now: func() time.Time { return now }}
	errRec := httptest.NewRecorder()
	broken.affiliation = testAffiliation(broken, affiliation.NewMemoryStore())
	broken.adminPages().renderPlatformAdmin(errRec, httptest.NewRequest(http.MethodGet, "/admin/organizations", nil), &access.User{Email: "admin@example.com", IsPlatformAdmin: true}, "", PlatformAdminErrors{})
	if errRec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", errRec.Code, http.StatusInternalServerError)
	}
}
