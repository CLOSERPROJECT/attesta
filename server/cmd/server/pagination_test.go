package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
)

func TestPlatformAdminViewCarriesPaginationView(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	identity := &identitytest.Store{
		ListOrganizationsPageFunc: func(ctx context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
			if opts.Limit != platformAdminOrganizationsPerPage || opts.Offset != platformAdminOrganizationsPerPage || opts.Search != "ac" {
				t.Fatalf("opts = %#v", opts)
			}
			orgs := make([]identity.Org, 1)
			orgs[0] = identity.Org{ID: "t13", Slug: "org-13", Name: "Org 13"}
			return identity.OrgPage{Total: 25, Organizations: orgs}, nil
		},
		ListOrganizationMembershipsLiteFunc: func(ctx context.Context, org identity.Org) ([]identity.Membership, error) {
			return nil, nil
		},
	}
	server := &Server{site: pagetest.SiteOf(""), identity: identity, authorizer: accesstest.Cerbos{}}
	server.affiliation = testAffiliation(server, affiliation.NewMemoryStore())
	view := server.platformAdminView(
		nil,
		&access.User{Email: "admin@example.com", IsPlatformAdmin: true},
		"",
		PlatformAdminErrors{SearchQuery: "ac", Page: 2},
	)

	p := view.Pagination
	if p.AriaLabelKey != "platform_admin_pagination_aria" {
		t.Fatalf("Pagination.AriaLabelKey = %q", p.AriaLabelKey)
	}
	if p.Inline {
		t.Fatal("expected platform-admin pagination Inline=false")
	}
	if p.HxTarget != "#platform-admin-results" {
		t.Fatalf("unexpected HTMX targets: %#v", p)
	}
	if !p.PushURL {
		t.Fatal("expected PushURL=true for platform-admin orgs")
	}
	if !p.HasPreviousPage || !p.HasNextPage {
		t.Fatalf("page 2 of 3: HasPrevious=%v HasNext=%v", p.HasPreviousPage, p.HasNextPage)
	}
	if p.PreviousURL != platformAdminPath("ac", 1) || p.NextURL != platformAdminPath("ac", 3) {
		t.Fatalf("prev/next URLs = %q / %q", p.PreviousURL, p.NextURL)
	}
	if len(p.Links) != 3 {
		t.Fatalf("expected 3 page links, got %#v", p.Links)
	}
	for i, link := range p.Links {
		wantPage := i + 1
		if link.Page != wantPage || link.URL != platformAdminPath("ac", wantPage) {
			t.Fatalf("Links[%d] = %#v", i, link)
		}
		if link.IsCurrent != (wantPage == 2) {
			t.Fatalf("Links[%d].IsCurrent = %v", i, link.IsCurrent)
		}
	}
}

func TestBuildOnboardingJoinViewCarriesPaginationView(t *testing.T) {
	idp := &identitytest.Store{}
	idp.ListOrganizationsPageFunc = func(_ context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
		if opts.Search != "acme" {
			t.Fatalf("search = %q, want acme", opts.Search)
		}
		return identity.OrgPage{
			Organizations: []identity.Org{{Slug: "acme", Name: "Acme"}},
			Total:         onboardingJoinSearchLimit + 1,
		}, nil
	}
	server := &Server{identity: idp, site: testSite(t)}
	server.affiliation = testAffiliation(server, affiliation.NewMemoryStore())
	req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join?q=acme", nil)
	rec := httptest.NewRecorder()
	view, ok := server.buildOnboardingJoinView(rec, req, &access.User{IdentityUserID: "u"}, "", "acme", "", 1)
	if !ok {
		t.Fatal("expected buildOnboardingJoinView ok")
	}
	p := view.Pagination
	if p.AriaLabelKey != "onboarding_join_pagination_aria" {
		t.Fatalf("Pagination.AriaLabelKey = %q", p.AriaLabelKey)
	}
	if p.Inline {
		t.Fatal("expected onboarding join pagination Inline=false")
	}
	if p.HxTarget != "#onboarding-join-results" {
		t.Fatalf("unexpected HTMX targets: %#v", p)
	}
	if !p.PushURL {
		t.Fatal("expected PushURL=true for onboarding join")
	}
	if !p.HasNextPage || p.HasPreviousPage {
		t.Fatalf("page 1 of 2: HasPrevious=%v HasNext=%v", p.HasPreviousPage, p.HasNextPage)
	}
	if p.PreviousURL != "/my/onboarding/join?q=acme" {
		t.Fatalf("PreviousURL = %q", p.PreviousURL)
	}
	if p.NextURL != "/my/onboarding/join?page=2&q=acme" {
		t.Fatalf("NextURL = %q", p.NextURL)
	}
	if len(p.Links) != 2 || !p.Links[0].IsCurrent || p.Links[1].IsCurrent {
		t.Fatalf("unexpected Links: %#v", p.Links)
	}
	if p.Links[0].URL != "/my/onboarding/join?q=acme" || p.Links[1].URL != "/my/onboarding/join?page=2&q=acme" {
		t.Fatalf("unexpected link URLs: %#v", p.Links)
	}
}
