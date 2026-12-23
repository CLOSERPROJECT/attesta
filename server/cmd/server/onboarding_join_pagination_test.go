package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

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
