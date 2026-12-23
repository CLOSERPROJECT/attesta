package main

import (
	"context"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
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
	view := server.adminPages().platformAdminView(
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
