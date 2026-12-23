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
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
)

func TestJoinPageLinksItsPages(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	idp := accesstest.People(now, map[string]access.User{"session": {IdentityUserID: "u", Email: "u@example.com", Status: "active"}})
	idp.ListOrganizationsPageFunc = func(_ context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
		if opts.Search != "acme" {
			t.Fatalf("search = %q, want acme", opts.Search)
		}
		return identity.OrgPage{
			Organizations: []identity.Org{{Slug: "acme", Name: "Acme"}},
			Total:         joinPageSize + 1,
		}, nil
	}
	server := &Server{identity: idp, site: testSite(t), authorizer: accesstest.Cerbos{}, now: func() time.Time { return now }}
	req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join?q=acme", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%q", rec.Code, rec.Body.String())
	}

	_, nav, found := strings.Cut(rec.Body.String(), `<nav class="pagination"`)
	nav, _, closed := strings.Cut(nav, "</nav>")
	if !found || !closed {
		t.Fatalf("expected full-width pagination, got:\n%s", rec.Body.String())
	}
	if want := `aria-label="` + testCatalogInHTML(t, "onboarding_join_pagination_aria") + `"`; !strings.Contains(nav, want) {
		t.Errorf("expected %s in:\n%s", want, nav)
	}
	links := strings.Split(nav, "<a ")[1:]
	if len(links) != 4 {
		t.Fatalf("%d links, want previous, 1, 2 and next:\n%s", len(links), nav)
	}
	const first, second = `/my/onboarding/join?q=acme"`, `/my/onboarding/join?page=2&amp;q=acme"`
	for i, want := range []struct{ class, address string }{
		{"pagination-btn is-disabled", first},
		{`"btn btn-primary"`, first},
		{`"btn btn-secondary"`, second},
		{`pagination-btn"`, second},
	} {
		for _, part := range []string{
			want.class, `href="` + want.address, `hx-get="` + want.address,
			`hx-target="#onboarding-join-results"`, `hx-push-url="true"`,
		} {
			if !strings.Contains(links[i], part) {
				t.Errorf("link %d: expected %s in:\n%s", i, part, links[i])
			}
		}
	}
}
