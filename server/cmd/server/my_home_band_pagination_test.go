package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
)

func TestMyHomeYourTurnBareGETRedirectsToMy(t *testing.T) {
	server, sessionID := newMyHomeBandPaginationServer(t, 1, 0)

	req := httptest.NewRequest(http.MethodGet, "/my/home/your-turn?page=1", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("status=%d, want %d; body=%q", rec.Code, http.StatusFound, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != page.HomePath {
		t.Fatalf("Location=%q, want %q", loc, page.HomePath)
	}
}

func TestMyHomeUpcomingBareGETRedirectsToMy(t *testing.T) {
	server, sessionID := newMyHomeBandPaginationServer(t, 0, 1)

	req := httptest.NewRequest(http.MethodGet, "/my/home/upcoming?page=1", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("status=%d, want %d; body=%q", rec.Code, http.StatusFound, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != page.HomePath {
		t.Fatalf("Location=%q, want %q", loc, page.HomePath)
	}
}

func TestMyHomeYourTurnHTMXFragmentPaginatesAndClamps(t *testing.T) {
	server, sessionID := newMyHomeBandPaginationServer(t, myHomeBandPageSize+2, 0)

	req := httptest.NewRequest(http.MethodGet, "/my/home/your-turn?page=99", nil)
	req.Header.Set("HX-Request", "true")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want %d; body=%q", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, "<html") || strings.Contains(body, `class="topbar"`) {
		t.Fatalf("HTMX fragment must not include layout, got:\n%s", body)
	}
	if !strings.Contains(body, `id="my-home-your-turn"`) {
		t.Fatalf("expected stable section id, got:\n%s", body)
	}
	if !strings.Contains(body, `class="pagination`) {
		t.Fatalf("expected shared .pagination, got:\n%s", body)
	}
	if !strings.Contains(body, `hx-target="#my-home-your-turn"`) {
		t.Fatalf("expected hx-target for section swap, got:\n%s", body)
	}
	if strings.Contains(body, `hx-push-url`) {
		t.Fatalf("PushURL must be false, got:\n%s", body)
	}
	// Clamped to last page: 7 items → page 2 has 2 rows.
	if got := strings.Count(body, `class="list-row"`); got != 2 {
		t.Fatalf("list-row count=%d, want 2 on clamped last page; body:\n%s", got, body)
	}
	if !strings.Contains(body, `/my/home/your-turn?page=2`) {
		t.Fatalf("expected page=2 links after clamp, got:\n%s", body)
	}
}

func TestMyHomeUpcomingHTMXFragmentPageSlice(t *testing.T) {
	server, sessionID := newMyHomeBandPaginationServer(t, 0, myHomeBandPageSize+1)

	req := httptest.NewRequest(http.MethodGet, "/my/home/upcoming?page=1", nil)
	req.Header.Set("HX-Request", "true")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `id="my-home-upcoming"`) {
		t.Fatalf("expected stable section id, got:\n%s", body)
	}
	if !strings.Contains(body, `class="pagination`) {
		t.Fatalf("expected shared .pagination, got:\n%s", body)
	}
	if !strings.Contains(body, `hx-target="#my-home-upcoming"`) {
		t.Fatalf("expected hx-target, got:\n%s", body)
	}
	if strings.Contains(body, `hx-push-url`) {
		t.Fatalf("PushURL must be false, got:\n%s", body)
	}
	if got := strings.Count(body, `class="list-row"`); got != myHomeBandPageSize {
		t.Fatalf("list-row count=%d, want %d; body:\n%s", got, myHomeBandPageSize, body)
	}
}

func TestOperatorHomeYourTurnAndUpcomingShowAtMostPageSize(t *testing.T) {
	server, sessionID := newMyHomeBandPaginationServer(t, myHomeBandPageSize+3, myHomeBandPageSize+2)

	req := httptest.NewRequest(http.MethodGet, "/my", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	yourTurnStart := strings.Index(body, `id="my-home-your-turn"`)
	upcomingStart := strings.Index(body, `id="my-home-upcoming"`)
	chooseStart := strings.Index(body, loadTestCatalogs(t)[defaultLocale].T("my_home_choose_stream_heading"))
	if yourTurnStart < 0 || yourTurnStart >= upcomingStart || upcomingStart >= chooseStart {
		t.Fatalf("expected your turn, upcoming, then the stages; got %d, %d, %d", yourTurnStart, upcomingStart, chooseStart)
	}
	yourTurnSection := body[yourTurnStart:upcomingStart]
	if got := strings.Count(yourTurnSection, `class="list-row"`); got != myHomeBandPageSize {
		t.Fatalf("Your turn list-row count=%d, want %d", got, myHomeBandPageSize)
	}
	upcomingSection := body[upcomingStart:chooseStart]
	if got := strings.Count(upcomingSection, `class="list-row"`); got != myHomeBandPageSize {
		t.Fatalf("Upcoming list-row count=%d, want %d", got, myHomeBandPageSize)
	}
	for _, want := range []string{
		`hx-target="#my-home-your-turn"`,
		`hx-target="#my-home-upcoming"`,
		`/my/home/your-turn?page=`,
		`/my/home/upcoming?page=`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q on /my page 1, got:\n%s", want, body)
		}
	}
	// Scope to band sections — the rest of /my may use hx-push-url elsewhere.
	for name, section := range map[string]string{
		"Your turn": yourTurnSection,
		"Upcoming":  upcomingSection,
	} {
		if strings.Contains(section, `hx-push-url="true"`) {
			t.Fatalf("%s band pager must not push URL, got hx-push-url=true in:\n%s", name, section)
		}
	}
	// Chrome Attention still reflects full unpaginated your-turn count.
	if !strings.Contains(body, `attention-dot`) {
		t.Fatalf("expected Attention dots from full your-turn count, got:\n%s", body)
	}
}

func TestNormalizeMyHomeBandPage(t *testing.T) {
	if got := normalizeMyHomeBandPage(0, 0); got != 1 {
		t.Fatalf("empty list page 0 → %d, want 1", got)
	}
	if got := normalizeMyHomeBandPage(99, myHomeBandPageSize+2); got != 2 {
		t.Fatalf("clamp high → %d, want 2", got)
	}
	if got := normalizeMyHomeBandPage(2, myHomeBandPageSize*2); got != 2 {
		t.Fatalf("in-range → %d, want 2", got)
	}
}

func newMyHomeBandPaginationServer(t *testing.T, yourTurnCount, upcomingCount int) (*Server, string) {
	t.Helper()
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-home-band-page"
	server := &Server{
		identity: accesstest.People(now, map[string]access.User{sessionID: {
			IdentityUserID: "member-1", Email: "member@acme.example", OrgSlug: "acme",
			RoleSlugs: []string{"operator"}, Status: "active",
		}}),
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}
	items := func(prefix string, count int) []string {
		ids := make([]string, count)
		for i := range ids {
			ids[i] = prefix + strconv.Itoa(i+1)
		}
		return ids
	}
	mine, theirs := org.Scope{Org: "acme", Stream: "mine"}, org.Scope{Org: "acme", Stream: "theirs"}
	putStage(t, server, mine, testStage{Title: "Mine", First: "operator", Second: "somebody-else"})
	putStage(t, server, theirs, testStage{Title: "Theirs", First: "somebody-else", Second: "operator"})
	putItems(t, server, mine, items("your-turn-", yourTurnCount)...)
	putItems(t, server, theirs, items("upcoming-", upcomingCount)...)
	return server, sessionID
}

func TestMyHomeJoinRequestsBareGETRedirectsToMy(t *testing.T) {
	server, sessionID := newMyHomeJoinRequestsPaginationServer(t, 1)

	req := httptest.NewRequest(http.MethodGet, "/my/home/join-requests?page=1", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("status=%d, want %d; body=%q", rec.Code, http.StatusFound, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != page.HomePath {
		t.Fatalf("Location=%q, want %q", loc, page.HomePath)
	}
}

func TestMyHomeJoinRequestsHTMXFragmentPaginates(t *testing.T) {
	server, sessionID := newMyHomeJoinRequestsPaginationServer(t, myHomeBandPageSize+1)

	req := httptest.NewRequest(http.MethodGet, "/my/home/join-requests?page=1", nil)
	req.Header.Set("HX-Request", "true")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `id="my-home-join-requests"`) {
		t.Fatalf("expected stable section id, got:\n%s", body)
	}
	if !strings.Contains(body, `class="pagination`) {
		t.Fatalf("expected shared .pagination, got:\n%s", body)
	}
	if !strings.Contains(body, `hx-target="#my-home-join-requests"`) {
		t.Fatalf("expected hx-target, got:\n%s", body)
	}
	if strings.Contains(body, `hx-push-url`) {
		t.Fatalf("PushURL must be false, got:\n%s", body)
	}
	if got := strings.Count(body, `class="list-row"`); got != myHomeBandPageSize {
		t.Fatalf("list-row count=%d, want %d; body:\n%s", got, myHomeBandPageSize, body)
	}
}

func TestOperatorHomeJoinRequestsShowAtMostPageSize(t *testing.T) {
	server, sessionID := newMyHomeJoinRequestsPaginationServer(t, myHomeBandPageSize+2)

	req := httptest.NewRequest(http.MethodGet, "/my", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	start := strings.Index(body, `id="my-home-join-requests"`)
	if start < 0 {
		t.Fatalf("expected join-requests band on /my, got:\n%s", body)
	}
	section := body[start:]
	if end := strings.Index(section, `class="my-home-rule"`); end > 0 {
		section = section[:end]
	}
	if got := strings.Count(section, `class="list-row"`); got != myHomeBandPageSize {
		t.Fatalf("Join requests list-row count=%d, want %d", got, myHomeBandPageSize)
	}
	if !strings.Contains(body, `/my/home/join-requests?page=`) {
		t.Fatalf("expected join-requests pager links, got:\n%s", body)
	}
}

func TestMyHomeOrgCreationBareGETRedirectsToMy(t *testing.T) {
	server := newMyHomeOrgCreationPaginationServer(t, 1)
	sessionID := accesstest.PlatformAdminSession()

	req := httptest.NewRequest(http.MethodGet, "/my/home/org-creation?page=1", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("status=%d, want %d; body=%q", rec.Code, http.StatusFound, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != page.HomePath {
		t.Fatalf("Location=%q, want %q", loc, page.HomePath)
	}
}

func TestMyHomeOrgCreationHTMXFragmentPaginates(t *testing.T) {
	server := newMyHomeOrgCreationPaginationServer(t, myHomeBandPageSize+1)
	sessionID := accesstest.PlatformAdminSession()

	req := httptest.NewRequest(http.MethodGet, "/my/home/org-creation?page=1", nil)
	req.Header.Set("HX-Request", "true")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `id="my-home-org-creation"`) {
		t.Fatalf("expected stable section id, got:\n%s", body)
	}
	if !strings.Contains(body, `class="pagination`) {
		t.Fatalf("expected shared .pagination, got:\n%s", body)
	}
	if !strings.Contains(body, `hx-target="#my-home-org-creation"`) {
		t.Fatalf("expected hx-target, got:\n%s", body)
	}
	if strings.Contains(body, `hx-push-url`) {
		t.Fatalf("PushURL must be false, got:\n%s", body)
	}
	if got := strings.Count(body, `class="list-row"`); got != myHomeBandPageSize {
		t.Fatalf("list-row count=%d, want %d; body:\n%s", got, myHomeBandPageSize, body)
	}
}

func newMyHomeJoinRequestsPaginationServer(t *testing.T, joinCount int) (*Server, string) {
	t.Helper()
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-home-join-page"
	store := taxonomy.NewMemoryStore()
	requests := affiliation.NewMemoryStore()
	for i := 0; i < joinCount; i++ {
		if _, err := requests.InsertJoinRequest(context.Background(), affiliation.JoinRequest{
			RequesterUserID: "joiner-" + strconv.Itoa(i+1),
			RequesterEmail:  "joiner" + strconv.Itoa(i+1) + "@example.com",
			OrgSlug:         "acme",
			RoleSlugs:       []string{"viewer"},
			CreatedAt:       now.Add(-time.Duration(i) * time.Minute),
			UpdatedAt:       now,
		}); err != nil {
			t.Fatalf("InsertJoinRequest: %v", err)
		}
	}

	user := access.User{
		IdentityUserID: "admin-1",
		Email:          "admin@acme.example",
		OrgSlug:        "acme",
		RoleSlugs:      []string{"org_admin"},
		Status:         "active",
	}
	idp := accesstest.People(now, map[string]access.User{sessionID: user})
	idp.GetOrganizationBySlugFunc = func(ctx context.Context, slug string) (*identity.Org, error) {
		return &identity.Org{
			ID: "team-1", Slug: "acme", Name: "Acme Org",
			Roles: []identity.Role{{Slug: "viewer", Name: "Viewer"}},
		}, nil
	}

	server := &Server{
		identity:   idp,
		store:      store,
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}
	server.affiliation = testAffiliation(server, requests)
	return server, sessionID
}

func newMyHomeOrgCreationPaginationServer(t *testing.T, orgCount int) *Server {
	t.Helper()
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	store := taxonomy.NewMemoryStore()
	requests := affiliation.NewMemoryStore()
	for i := 0; i < orgCount; i++ {
		n := strconv.Itoa(i + 1)
		if _, err := requests.InsertOrganizationCreationRequest(context.Background(), affiliation.OrganizationCreationRequest{
			RequesterUserID: "founder-" + n,
			RequesterEmail:  "founder" + n + "@example.com",
			ProposedName:    "Org " + n,
			ProposedSlug:    "org-" + n,
			CreatedAt:       now.Add(-time.Duration(i) * time.Minute),
			UpdatedAt:       now,
		}); err != nil {
			t.Fatalf("InsertOrganizationCreationRequest: %v", err)
		}
	}

	server := &Server{
		identity: &identitytest.Store{
			ListOrganizationsPageFunc: func(ctx context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
				return identity.OrgPage{}, nil
			},
		},
		store:      store,
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}
	server.affiliation = testAffiliation(server, requests)
	return server
}
