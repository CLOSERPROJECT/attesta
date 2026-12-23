package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestHandleOnboardingJoinAndRequestPages(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-forms"
	user := access.User{
		IdentityUserID: "user-3",
		Email:          "joiner@example.com",
		Status:         "active",
	}
	idp := accesstest.People(now, map[string]access.User{sessionID: user})
	idp.ListOrganizationsPageFunc = func(ctx context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
		return identity.OrgPage{}, nil
	}
	server := &Server{
		identity:   idp,
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	t.Run("join form", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)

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
		testMux(server).ServeHTTP(rec, req)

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

func TestHandleOnboardingJoinSearchPagination(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-join-pagination"
	user := access.User{
		IdentityUserID: "user-page",
		Email:          "pager@example.com",
		Status:         "active",
	}
	var sawOpts identity.OrgListOptions
	idp := accesstest.People(now, map[string]access.User{sessionID: user})
	idp.ListOrganizationsPageFunc = func(ctx context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
		sawOpts = opts
		orgs := make([]identity.Org, 0, joinPageSize)
		for i := 0; i < joinPageSize; i++ {
			n := opts.Offset + i + 1
			orgs = append(orgs, identity.Org{
				ID:   "team-" + strconv.Itoa(n),
				Slug: "org-" + strconv.Itoa(n),
				Name: "Org " + strconv.Itoa(n),
			})
		}
		return identity.OrgPage{Organizations: orgs, Total: 25}, nil
	}
	server := &Server{
		identity:   idp,
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join?q=org&page=2", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusOK, rec.Body.String())
	}
	if sawOpts.Search != "org" || sawOpts.Limit != joinPageSize || sawOpts.Offset != joinPageSize {
		t.Fatalf("list opts = %+v, want search=org limit=%d offset=%d", sawOpts, joinPageSize, joinPageSize)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`class="pagination"`,
		`aria-label="` + testCatalogInHTML(t, "onboarding_join_pagination_aria") + `"`,
		`href="/my/onboarding/join?q=org"`,
		`href="/my/onboarding/join?page=3&amp;q=org"`,
		`hx-target="#onboarding-join-results"`,
		`hx-select="#onboarding-join-results"`,
		`hx-push-url="true"`,
		"Org 13",
		`hx-get="/my/onboarding/join?org=org-13&amp;page=2&amp;q=org"`,
		`hx-target="#join-org-dialog-body"`,
		`class="empty-state"`,
	} {
		if want == `class="empty-state"` {
			if strings.Contains(body, want) {
				t.Fatalf("did not expect empty-state when results exist, got:\n%s", body)
			}
			continue
		}
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in paginated join page, got:\n%s", want, body)
		}
	}
	if strings.Contains(body, "platform-admin-pagination") {
		t.Fatalf("expected shared pagination component, not platform-admin-pagination, got:\n%s", body)
	}
	if strings.Contains(body, `>Select</a>`) {
		t.Fatalf("expected whole-row links, not Select buttons, got:\n%s", body)
	}
}

func TestHandleOnboardingJoinBrowseAllPagination(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-join-browse"
	user := access.User{
		IdentityUserID: "user-browse",
		Email:          "browser@example.com",
		Status:         "active",
	}
	var sawOpts identity.OrgListOptions
	idp := accesstest.People(now, map[string]access.User{sessionID: user})
	idp.ListOrganizationsPageFunc = func(ctx context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
		sawOpts = opts
		orgs := make([]identity.Org, 0, joinPageSize)
		for i := 0; i < joinPageSize; i++ {
			n := opts.Offset + i + 1
			orgs = append(orgs, identity.Org{
				ID:   "team-" + strconv.Itoa(n),
				Slug: "org-" + strconv.Itoa(n),
				Name: "Org " + strconv.Itoa(n),
			})
		}
		return identity.OrgPage{Organizations: orgs, Total: 25}, nil
	}
	server := &Server{
		identity:   idp,
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join?page=2", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusOK, rec.Body.String())
	}
	if sawOpts.Search != "" || sawOpts.Limit != joinPageSize || sawOpts.Offset != joinPageSize {
		t.Fatalf("list opts = %+v, want empty search limit=%d offset=%d", sawOpts, joinPageSize, joinPageSize)
	}
	body := rec.Body.String()
	for _, want := range []string{
		testCatalogInHTML(t, "onboarding_title"),
		`href="/my/onboarding"`,
		`class="pagination"`,
		`aria-label="` + testCatalogInHTML(t, "onboarding_join_pagination_aria") + `"`,
		`href="/my/onboarding/join"`,
		`href="/my/onboarding/join?page=3"`,
		`hx-target="#onboarding-join-results"`,
		`hx-select="#onboarding-join-results"`,
		`hx-push-url="true"`,
		"Org 13",
		`hx-get="/my/onboarding/join?org=org-13&amp;page=2"`,
		`hx-target="#join-org-dialog-body"`,
		`hx-trigger="input changed delay:200ms, search"`,
		`id="onboarding-join-results"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in browse-all join page, got:\n%s", want, body)
		}
	}
	if strings.Contains(body, "platform-admin-pagination") {
		t.Fatalf("expected shared pagination component, not platform-admin-pagination, got:\n%s", body)
	}
}

func TestHandleOnboardingJoinHTMXResultsPartial(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-join-htmx"
	user := access.User{
		IdentityUserID: "user-htmx",
		Email:          "htmx@example.com",
		Status:         "active",
	}
	idp := accesstest.People(now, map[string]access.User{sessionID: user})
	idp.ListOrganizationsPageFunc = func(ctx context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
		return identity.OrgPage{
			Organizations: []identity.Org{{
				ID:         "team-1",
				Slug:       "acme",
				Name:       "Acme Org",
				LogoFileID: "logo-1",
			}},
			Total: 1,
		}, nil
	}
	server := &Server{
		identity:   idp,
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join?q=acme", nil)
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-Target", "onboarding-join-results")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`id="onboarding-join-results"`,
		"Acme Org",
		`src="/organization/logo/acme"`,
		`class="list-row"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in HTMX partial, got:\n%s", want, body)
		}
	}
	if strings.Contains(body, testCatalogInHTML(t, "onboarding_join_title")) || strings.Contains(body, `id="join-org-search"`) {
		t.Fatalf("HTMX results partial must not include full page chrome, got:\n%s", body)
	}
}

func TestHandleOnboardingJoinSearchEmptyState(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-join-empty"
	user := access.User{
		IdentityUserID: "user-empty",
		Email:          "empty@example.com",
		Status:         "active",
	}
	idp := accesstest.People(now, map[string]access.User{sessionID: user})
	idp.ListOrganizationsPageFunc = func(ctx context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
		return identity.OrgPage{Organizations: nil, Total: 0}, nil
	}
	server := &Server{
		identity:   idp,
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join?q=zzz", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`class="empty-state"`,
		`class="empty-state-title">` + testCatalogInHTML(t, "onboarding_join_empty_search_title") + `<`,
		`class="empty-state-hint">` + testCatalogInHTML(t, "onboarding_join_empty_search_hint") + `<`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in empty join search, got:\n%s", want, body)
		}
	}
}

func TestHandleOnboardingJoinPaginationClamp(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-join-page"
	user := access.User{
		IdentityUserID: "user-join-page",
		Email:          "pager@example.com",
		Status:         "active",
	}
	idp := accesstest.People(now, map[string]access.User{sessionID: user})
	var offsets []int
	idp.ListOrganizationsPageFunc = func(_ context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
		offsets = append(offsets, opts.Offset)
		orgs := make([]identity.Org, 0)
		if opts.Offset < joinPageSize {
			orgs = append(orgs, identity.Org{Slug: "acme", Name: "Acme"})
		}
		return identity.OrgPage{Organizations: orgs, Total: joinPageSize + 3}, nil
	}
	server := &Server{
		identity:   idp,
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join?q=acme&page=99", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
	if len(offsets) < 2 {
		t.Fatalf("expected clamp refetch, offsets=%v", offsets)
	}
	if offsets[0] != 98*joinPageSize {
		t.Fatalf("first offset=%d", offsets[0])
	}
	if offsets[1] != joinPageSize {
		t.Fatalf("clamped offset=%d, want %d", offsets[1], joinPageSize)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "page=2") && !strings.Contains(body, ">2<") {
		// page numbers rendered; ensure we landed on last page content path
		if !strings.Contains(body, "Acme") && !strings.Contains(body, testCatalogInHTML(t, "onboarding_join_title")) {
			t.Fatalf("unexpected join page body:\n%s", body)
		}
	}
}

func TestHandleOnboardingJoinPageZeroClamps(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-page-zero"
	user := access.User{
		IdentityUserID: "user-page-zero",
		Email:          "zero@example.com",
		Status:         "active",
	}
	idp := accesstest.People(now, map[string]access.User{sessionID: user})
	var seenOffset int
	idp.ListOrganizationsPageFunc = func(_ context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
		seenOffset = opts.Offset
		return identity.OrgPage{Organizations: []identity.Org{{Slug: "acme", Name: "Acme"}}, Total: 1}, nil
	}
	server := &Server{
		identity:   idp,
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join?q=acme&page=0", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	if seenOffset != 0 {
		t.Fatalf("offset=%d, want 0 after clamp", seenOffset)
	}
}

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

func TestJoinPageCount(t *testing.T) {
	for organizations, want := range map[int]int{0: 1, 1: 1, joinPageSize: 1, joinPageSize + 1: 2, 25: 3} {
		if got := joinPageCount(organizations); got != want {
			t.Errorf("%d Organizations: %d pages, want %d", organizations, got, want)
		}
	}
}

func TestJoinHref(t *testing.T) {
	for _, tc := range []struct {
		orgSlug, search string
		number          int
		want            string
	}{
		{want: "/my/onboarding/join"},
		{search: "acme", number: 1, want: "/my/onboarding/join?q=acme"},
		{search: "acme", number: 2, want: "/my/onboarding/join?page=2&q=acme"},
		{number: 3, want: "/my/onboarding/join?page=3"},
		{orgSlug: "acme", search: "ac", number: 2, want: "/my/onboarding/join?org=acme&page=2&q=ac"},
	} {
		if got := joinHref(tc.orgSlug, tc.search, tc.number); got != tc.want {
			t.Errorf("joinHref(%q, %q, %d) = %q, want %q", tc.orgSlug, tc.search, tc.number, got, tc.want)
		}
	}
}

func TestHandleOnboardingJoinSearchAndOrgLoadErrors(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-search-err"
	user := access.User{
		IdentityUserID: "user-search-err",
		Email:          "search@example.com",
		Status:         "active",
	}

	t.Run("search error", func(t *testing.T) {
		idp := accesstest.People(now, map[string]access.User{sessionID: user})
		idp.ListOrganizationsPageFunc = func(_ context.Context, _ identity.OrgListOptions) (identity.OrgPage, error) {
			return identity.OrgPage{}, errors.New("search failed")
		}
		server := &Server{
			identity:   idp,
			store:      taxonomy.NewMemoryStore(),
			site:       testSite(t),
			authorizer: accesstest.Cerbos{},
			now:        func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join?q=acme", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status=%d", rec.Code)
		}
	})

	t.Run("selected org load error", func(t *testing.T) {
		idp := accesstest.People(now, map[string]access.User{sessionID: user})
		idp.GetOrganizationBySlugFunc = func(_ context.Context, _ string) (*identity.Org, error) {
			return nil, errors.New("org lookup failed")
		}
		server := &Server{
			identity:   idp,
			store:      taxonomy.NewMemoryStore(),
			site:       testSite(t),
			authorizer: accesstest.Cerbos{},
			now:        func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join?org=acme", nil)
		req.Header.Set("HX-Request", "true")
		req.Header.Set("HX-Target", "join-org-dialog-body")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status=%d", rec.Code)
		}
	})

	t.Run("page clamp refetch error", func(t *testing.T) {
		idp := accesstest.People(now, map[string]access.User{sessionID: user})
		calls := 0
		idp.ListOrganizationsPageFunc = func(_ context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
			calls++
			if calls == 1 {
				return identity.OrgPage{Total: joinPageSize + 1}, nil
			}
			return identity.OrgPage{}, errors.New("refetch failed")
		}
		server := &Server{
			identity:   idp,
			store:      taxonomy.NewMemoryStore(),
			site:       testSite(t),
			authorizer: accesstest.Cerbos{},
			now:        func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join?q=acme&page=99", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status=%d", rec.Code)
		}
	})

	t.Run("unauthenticated onboarding", func(t *testing.T) {
		server := &Server{
			identity:   accesstest.People(now, map[string]access.User{}),
			store:      taxonomy.NewMemoryStore(),
			site:       testSite(t),
			authorizer: accesstest.Cerbos{},
			now:        func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, "/my/onboarding", nil)
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther && rec.Code != http.StatusUnauthorized && rec.Code != http.StatusFound {
			t.Fatalf("status=%d", rec.Code)
		}
	})
}

func TestRedirectOnboardingIfPendingStoreError(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-pending-err"
	user := access.User{
		IdentityUserID: "user-pending-err",
		Email:          "err@example.com",
		Status:         "active",
	}
	hook := failingAffiliationStore{Store: affiliation.NewMemoryStore(), findJoinErr: errors.New("store down")}
	server := &Server{
		identity:    accesstest.People(now, map[string]access.User{sessionID: user}),
		store:       taxonomy.NewMemoryStore(),
		site:        testSite(t),
		authorizer:  accesstest.Cerbos{},
		now:         func() time.Time { return now },
		affiliation: affiliation.New(accesstest.People(now, map[string]access.User{sessionID: user}), hook, &mail.Recorder{}, func() time.Time { return now }, nil),
	}

	req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
}
