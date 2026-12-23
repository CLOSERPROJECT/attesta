package stages

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

const (
	orgAdminSession     = "session-org-admin"
	unaffiliatedSession = "session-unaffiliated"
)

// newFailingArea has one stage of acme and a member of each kind.
func newFailingArea(t *testing.T) *testArea {
	t.Helper()
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	now := time.Now().UTC()
	member := access.User{IdentityUserID: "m", Email: "m@acme.test", OrgSlug: "acme", RoleSlugs: []string{"operator"}, Status: "active"}
	orgAdmin := member
	orgAdmin.RoleSlugs = []string{"operator", "org-admin"}
	server := &testArea{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		identity: accesstest.People(now, map[string]access.User{
			memberLineSession:   member,
			orgAdminSession:     orgAdmin,
			unaffiliatedSession: {IdentityUserID: "u", Email: "u@example.com", Status: "active"},
		}),
		site: stageSite(t),
		now:  func() time.Time { return now },
	}
	seedStageCategories(t, server.store)
	putStageFixture(t, server, org.Scope{Org: "acme", Stream: "alpha"}, stageFixture{Title: "Alpha"})
	return server
}

func ask(server *testArea, session, target string, htmx bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if htmx {
		req.Header.Set("HX-Request", "true")
	}
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: session})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	return rec
}

type unlistableRequests struct{ affiliation.Store }

func (unlistableRequests) ListPendingJoinRequestsByOrg(context.Context, string) ([]affiliation.JoinRequest, error) {
	return nil, errors.New("requests down")
}

func (unlistableRequests) ListPendingOrganizationCreationRequests(context.Context) ([]affiliation.OrganizationCreationRequest, error) {
	return nil, errors.New("requests down")
}

func breakRequests(server *testArea) {
	server.affiliation = affiliation.New(server.identity, unlistableRequests{affiliation.NewMemoryStore()}, &mail.Recorder{}, server.now, nil)
}

// failsFromTheSecondList lets /my list the cards and fails when it lists the work.
type failsFromTheSecondList struct {
	org.ConfigStore
	lists int
}

func (s *failsFromTheSecondList) ListStreams(ctx context.Context, slug string) ([]string, error) {
	s.lists++
	if s.lists > 1 {
		return nil, errors.New("config store down")
	}
	return s.ConfigStore.ListStreams(ctx, slug)
}

func TestPagesAnswerServerErrorWhenAStoreIsDown(t *testing.T) {
	noStages := func(a *testArea) { a.orgConfigs = unlistableStageConfigs{a.orgConfigs} }
	for name, tt := range map[string]struct {
		session, target string
		breakIt         func(*testArea)
		log             string
	}{
		"/my, stages":        {memberLineSession, "/my", noStages, "list discovery streams"},
		"/my, categories":    {memberLineSession, "/my", func(a *testArea) { a.store = unlistableCategories{a.store} }, "load discovery taxonomy"},
		"/my, join requests": {orgAdminSession, "/my", breakRequests, "load join attention for home"},
		"/my, work": {memberLineSession, "/my", func(a *testArea) {
			a.orgConfigs = &failsFromTheSecondList{ConfigStore: a.orgConfigs}
		}, "load stream attention for home"},
		"your turn":     {memberLineSession, "/my/home/your-turn", noStages, "load stream attention for your-turn band"},
		"upcoming":      {memberLineSession, "/my/home/upcoming", noStages, "load upcoming streams for upcoming band"},
		"join requests": {orgAdminSession, "/my/home/join-requests", breakRequests, "load join attention for join-requests band"},
	} {
		t.Run(name, func(t *testing.T) {
			server := newFailingArea(t)
			tt.breakIt(server)
			logs := captureStageLog(t)
			rec := ask(server, tt.session, tt.target, tt.target != "/my")
			if rec.Code != http.StatusInternalServerError || !strings.Contains(logs.String(), tt.log) {
				t.Fatalf("status = %d, log = %q; want 500 and %q", rec.Code, logs, tt.log)
			}
		})
	}
}

func TestPagesStandWhenWhatIsBesideThemFails(t *testing.T) {
	for name, tt := range map[string]struct {
		session, target string
		breakIt         func(*testArea)
		log             string
	}{
		"the requests of the Platform Admin": {"", "/my", breakRequests, "failed to list pending organization creation requests"},
		"the dot": {memberLineSession, "/my/streams/alpha", func(a *testArea) {
			a.orgConfigs = unlistableStageConfigs{a.orgConfigs}
		}, "stream attention check failed"},
		"the work of a stage": {memberLineSession, "/my/streams/alpha", func(a *testArea) {
			a.orgDomains = brokenStageDomains{a.orgDomains, "alpha"}
		}, "failed to present Org stream page for stream alpha"},
		"a card": {memberLineSession, "/my", func(a *testArea) {
			putStageItems(t, a, org.Scope{Org: "acme", Stream: "alpha"})
			a.orgDomains = uncountableDomains{DomainStore: a.orgDomains}
		}, "discovery: card for stage acme/alpha"},
	} {
		t.Run(name, func(t *testing.T) {
			server := newFailingArea(t)
			tt.breakIt(server)
			session := tt.session
			if session == "" {
				session = accesstest.PlatformAdminSession()
			}
			logs := captureStageLog(t)
			rec := ask(server, session, tt.target, false)
			if rec.Code != http.StatusOK || !strings.Contains(logs.String(), tt.log) {
				t.Fatalf("status = %d, log = %q; want 200 and %q", rec.Code, logs, tt.log)
			}
		})
	}
}

func TestAStageNeverPublishedIsNoWork(t *testing.T) {
	server := newFailingArea(t)
	server.orgConfigs = listsAnUnpublishedStage{server.orgConfigs}
	logs := captureStageLog(t)
	if rec := ask(server, memberLineSession, "/my/home/your-turn", true); rec.Code != http.StatusOK || logs.Len() != 0 {
		t.Fatalf("status = %d, log = %q; want 200 and silence", rec.Code, logs)
	}
}

func TestHomeSendsAPersonWithoutAnOrganizationOnWithTheNotice(t *testing.T) {
	server := newFailingArea(t)
	rec := ask(server, unaffiliatedSession, "/my?notice=hello", false)
	to := rec.Header().Get("Location")
	if rec.Code != http.StatusSeeOther || strings.HasPrefix(to, page.HomePath+"?") || !strings.HasSuffix(to, "?notice=hello") {
		t.Fatalf("status = %d, Location = %q; want the landing page with the notice", rec.Code, to)
	}
}

func TestHomeConfirmsWithTheNoticeItKnows(t *testing.T) {
	const key = "my_home_discovery_empty_hint"
	server := newFailingArea(t)
	want := stageTextInHTML(t, key)
	if body := ask(server, memberLineSession, "/my", false).Body.String(); strings.Contains(body, want) {
		t.Fatalf("%q is on the page without a notice", want)
	}
	if body := ask(server, memberLineSession, "/my?notice="+key, false).Body.String(); !strings.Contains(body, want) {
		t.Fatalf("missing the notice %q in %s", want, body)
	}
}

func TestOnlyThePlatformAdminGetsTheOrganizationRequests(t *testing.T) {
	server := newFailingArea(t)
	if rec := ask(server, memberLineSession, "/my/home/org-creation", true); rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestBandsAndTheReadOnlyInstanceAnswerServerErrorWhenTheirTemplateFails(t *testing.T) {
	server := newFailingArea(t)
	putStageItems(t, server, org.Scope{Org: "acme", Stream: "alpha"}, "one")
	server.site = pagetest.SiteOf(`{{define "other"}}x{{end}}`)
	for session, target := range map[string]string{
		memberLineSession:                 "/my/home/your-turn",
		accesstest.PlatformAdminSession(): "/admin/streams/org/acme/alpha/one",
	} {
		if rec := ask(server, session, target, true); rec.Code != http.StatusInternalServerError {
			t.Fatalf("GET %s status = %d, want 500", target, rec.Code)
		}
	}
}
