package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
)

const (
	myOrgAdminSession = "my-org-admin"
	myOrgLineSession  = "my-org-line"
)

func newMyOrgServer(t *testing.T) *Server {
	t.Helper()
	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	server := &Server{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		now:        func() time.Time { return now },

		orgAuthorizer: org.AllowAllAuthorizer{},
	}
	seedOrgDemo(t, server)
	user := func(email string, roles ...string) access.User {
		return access.User{
			IdentityUserID: email, Email: email, OrgSlug: "feragame",
			RoleSlugs: roles, Status: "active",
		}
	}
	server.identity = accesstest.People(now, map[string]access.User{
		myOrgAdminSession: user("admin@feragame.test", "administration"),
		myOrgLineSession:  user("line@feragame.test", "line"),
	})
	return server
}

func getMy(t *testing.T, server *Server, session, target string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.Header.Set("HX-Request", "true")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: session})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d body=%s", target, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

// myBand returns the markup of one home band, "" when the page omits it.
func myBand(body, id string) string {
	_, rest, found := strings.Cut(body, `id="`+id+`"`)
	if !found {
		return ""
	}
	band, _, _ := strings.Cut(rest, "</section>")
	return band
}

func TestMyHomeListsOrgInstancesInYourTurnAndUpcoming(t *testing.T) {
	server := newMyOrgServer(t)
	truck := arriveIntakeTruck(t, server, myOrgAdminSession)
	href := `href="` + org.AppOrgInstancePath("pv-recovery", truck) + `"`

	body := getMy(t, server, myOrgAdminSession, "/my")
	yourTurn := myBand(body, "my-home-your-turn")
	for _, want := range []string{href, "Camion " + truck, "Scarica e registra lotti"} {
		if !strings.Contains(yourTurn, want) {
			t.Fatalf("Your turn must contain %q, got:\n%s", want, yourTurn)
		}
	}
	if upcoming := myBand(body, "my-home-upcoming"); upcoming != "" {
		t.Fatalf("an actionable truck must not also be Upcoming, got:\n%s", upcoming)
	}
	if !strings.Contains(body, "attention-dot") {
		t.Fatal("a Task to do now must light the attention dot")
	}

	body = getMy(t, server, myOrgLineSession, "/my")
	upcoming := myBand(body, "my-home-upcoming")
	for _, want := range []string{href, "Camion " + truck, "Next for you: "} {
		if !strings.Contains(upcoming, want) {
			t.Fatalf("Upcoming must contain %q, got:\n%s", want, upcoming)
		}
	}
	if yourTurn := myBand(body, "my-home-your-turn"); yourTurn != "" {
		t.Fatalf("nothing to do now must omit Your turn, got:\n%s", yourTurn)
	}
	if strings.Contains(body, "attention-dot") {
		t.Fatal("Upcoming alone must not light the attention dot")
	}
}

func TestMyHomeOrgBandsPaginate(t *testing.T) {
	server := newMyOrgServer(t)
	var last string
	for i := 0; i <= myHomeBandPageSize; i++ {
		last = arriveIntakeTruck(t, server, myOrgAdminSession)
	}
	for band, session := range map[string]string{"your-turn": myOrgAdminSession, "upcoming": myOrgLineSession} {
		first := getMy(t, server, session, "/my/home/"+band)
		second := getMy(t, server, session, "/my/home/"+band+"?page=2")
		if got := strings.Count(first, `class="list-row"`); got != myHomeBandPageSize {
			t.Fatalf("%s page 1 rows = %d", band, got)
		}
		// Oldest first, so the newest truck is alone on page 2.
		if got := strings.Count(second, `class="list-row"`); got != 1 || !strings.Contains(second, "Camion "+last) {
			t.Fatalf("%s page 2 must hold only %s, got %d rows:\n%s", band, last, got, second)
		}
	}
}

type countingOpenDomainStore struct {
	org.DomainStore
	opens int
}

func (s *countingOpenDomainStore) GetOpen(ctx context.Context, scope org.Scope) (org.Domain, error) {
	s.opens++
	return s.DomainStore.GetOpen(ctx, scope)
}

func TestMyHomeProjectsActNowOncePerStage(t *testing.T) {
	server := newMyOrgServer(t)
	arriveIntakeTruck(t, server, myOrgAdminSession)
	counted := &countingOpenDomainStore{DomainStore: server.orgDomains}
	server.orgDomains = counted
	stages, err := server.orgConfigs.ListStreams(t.Context(), "feragame")
	if err != nil {
		t.Fatal(err)
	}

	getMy(t, server, myOrgAdminSession, "/my")
	// Per stage: one read for its card, one shared by both bands and the dot.
	if want := 2 * len(stages); counted.opens != want {
		t.Fatalf("GetOpen calls = %d, want %d", counted.opens, want)
	}
}

func TestAttentionDotStopsAtTheFirstStageWithSomethingToDo(t *testing.T) {
	server := newMyOrgServer(t)
	arriveIntakeTruck(t, server, myOrgAdminSession)
	stage, err := server.stagePages().load(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	cfg := stage.Config
	domain, err := server.orgDomains.GetOpen(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	// Sorts before every seeded stage.
	first := org.Scope{Org: "feragame", Stream: "a-first"}
	if err := errors.Join(
		server.orgConfigs.Put(t.Context(), first, "1", cfg),
		server.orgConfigs.SetActiveVersion(t.Context(), first, "1"),
		server.orgDomains.Put(t.Context(), first, domain),
	); err != nil {
		t.Fatal(err)
	}
	counted := &countingOpenDomainStore{DomainStore: server.orgDomains}
	server.orgDomains = counted

	has, err := server.stagePages().HasWork(t.Context(), identity.User{ID: "member-1", OrgSlug: "feragame", RoleSlugs: []string{"administration"}})
	if err != nil || !has {
		t.Fatalf("HasWork = %v, %v", has, err)
	}
	if counted.opens != 1 {
		t.Fatalf("GetOpen calls = %d, want 1", counted.opens)
	}
}

type failingStreamConfigStore struct {
	org.ConfigStore
	stream string
}

func (s failingStreamConfigStore) ActiveVersion(ctx context.Context, scope org.Scope) (string, error) {
	if scope.Stream == s.stream {
		return "", errors.New("config store down")
	}
	return s.ConfigStore.ActiveVersion(ctx, scope)
}

func TestMyHomeKeepsOtherStagesWhenOneFailsToLoad(t *testing.T) {
	server := newMyOrgServer(t)
	truck := arriveIntakeTruck(t, server, myOrgAdminSession)
	broken := org.Scope{Org: "feragame", Stream: "a-broken"}
	stage, err := server.stagePages().load(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	cfg := stage.Config
	if err := server.orgConfigs.Put(t.Context(), broken, "1", cfg); err != nil {
		t.Fatal(err)
	}
	if err := server.orgConfigs.SetActiveVersion(t.Context(), broken, "1"); err != nil {
		t.Fatal(err)
	}
	server.orgConfigs = failingStreamConfigStore{ConfigStore: server.orgConfigs, stream: broken.Stream}

	body := getMy(t, server, myOrgAdminSession, "/my")
	if yourTurn := myBand(body, "my-home-your-turn"); !strings.Contains(yourTurn, "Camion "+truck) {
		t.Fatalf("the healthy stage must still be listed, got:\n%s", yourTurn)
	}
}

type failingStreamDomainStore struct {
	org.DomainStore
	stream string
}

func (s failingStreamDomainStore) GetOpen(ctx context.Context, scope org.Scope) (org.Domain, error) {
	if scope.Stream == s.stream {
		return org.Domain{}, errors.New("domain store down")
	}
	return s.DomainStore.GetOpen(ctx, scope)
}

func TestMyHomeRendersWhenOneStageDomainFailsToLoad(t *testing.T) {
	server := newMyOrgServer(t)
	truck := arriveIntakeTruck(t, server, myOrgAdminSession)
	server.orgDomains = failingStreamDomainStore{DomainStore: server.orgDomains, stream: "pv-output"}

	body := getMy(t, server, myOrgAdminSession, "/my")
	if yourTurn := myBand(body, "my-home-your-turn"); !strings.Contains(yourTurn, "Camion "+truck) {
		t.Fatalf("the healthy stage must still be listed, got:\n%s", yourTurn)
	}
}

func TestMyHomeOrgRowsSkipPlatformAdminAndUnaffiliated(t *testing.T) {
	server := newMyOrgServer(t)
	arriveIntakeTruck(t, server, myOrgAdminSession)
	for name, user := range map[string]*access.User{
		"platform admin": {IsPlatformAdmin: true, OrgSlug: "feragame", RoleSlugs: []string{"administration"}},
		"unaffiliated":   {RoleSlugs: []string{"administration"}},
	} {
		yourTurn, err := server.stagePages().ListYourTurn(t.Context(), user)
		if err != nil || len(yourTurn) != 0 {
			t.Fatalf("%s your turn = %v, %v", name, yourTurn, err)
		}
		upcoming, err := server.stagePages().listUpcoming(t.Context(), user)
		if err != nil || len(upcoming) != 0 {
			t.Fatalf("%s upcoming = %v, %v", name, upcoming, err)
		}
	}
}

func TestOrgStreamCardCountsClosedInstancesAndRoles(t *testing.T) {
	server := newMyOrgServer(t)
	scope := org.FeragameScope()
	stage, err := server.stagePages().load(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	cfg := stage.Config
	card := func() StageCardView {
		t.Helper()
		view, err := server.stagePages().card(t.Context(), stage, stage.Org, nil)
		if err != nil {
			t.Fatal(err)
		}
		return view
	}
	if got := card(); got.RoleCount != 3 || got.InstanceCount != 0 || got.AllCompleted {
		t.Fatalf("empty plant card = %+v", got)
	}

	domain := org.EmptyDomain()
	domain.JobInstances = []org.JobInstance{{
		JobID: cfg.Stream.Instance.Job, ID: "T1",
		Closing: org.Closing{Instance: "T1", At: time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC)},
	}}
	if err := server.orgDomains.Put(t.Context(), scope, domain); err != nil {
		t.Fatal(err)
	}
	if got := card(); got.InstanceCount != 1 || got.ActiveCount != 0 || !got.AllCompleted {
		t.Fatalf("closed-only card = %+v", got)
	}

	if card().AnyEndedEarly {
		t.Fatal("work closed without an outcome did not end early")
	}
	domain.JobInstances[0].Outcome = org.Outcome{Key: "rejected"}
	if err := server.orgDomains.Put(t.Context(), scope, domain); err != nil {
		t.Fatal(err)
	}
	if got := card(); !got.AnyEndedEarly {
		t.Fatalf("ended card = %+v", got)
	}

	arriveIntakeTruck(t, server, myOrgAdminSession)
	if got := card(); got.InstanceCount != 2 || got.ActiveCount != 1 || got.AllCompleted {
		t.Fatalf("one open, one closed card = %+v", got)
	}
}

type countingConfigStore struct {
	org.ConfigStore
	gets int
}

func (s *countingConfigStore) Get(ctx context.Context, scope org.Scope, version string) (org.OrgConfig, error) {
	s.gets++
	return s.ConfigStore.Get(ctx, scope, version)
}

func TestOwnStagesLoadEachConfigOnce(t *testing.T) {
	server := newMyOrgServer(t)
	counted := &countingConfigStore{ConfigStore: server.orgConfigs}
	server.orgConfigs = counted

	stages, err := server.stagePages().ownStages(t.Context(), &access.User{OrgSlug: "feragame"})
	if err != nil || len(stages) == 0 {
		t.Fatalf("stages = %+v, %v", stages, err)
	}
	if counted.gets != len(stages) {
		t.Fatalf("Config loads = %d, want one for each of %d stages", counted.gets, len(stages))
	}
}

type listsAnUnpublishedStage struct{ org.ConfigStore }

func (s listsAnUnpublishedStage) ListStreams(ctx context.Context, slug string) ([]string, error) {
	keys, err := s.ConfigStore.ListStreams(ctx, slug)
	return append(keys, "never-published"), err
}

func TestOwnStagesLogAConfigThatCannotBeLoaded(t *testing.T) {
	server := newMyOrgServer(t)
	server.orgConfigs = listsAnUnpublishedStage{server.orgConfigs}
	logs := captureLog(t)
	count := func() int {
		stages, err := server.stagePages().ownStages(t.Context(), &access.User{OrgSlug: "feragame"})
		if err != nil {
			t.Fatal(err)
		}
		return len(stages)
	}
	all := count()
	if logs.Len() != 0 {
		t.Fatalf("a stage without a Config is not an error:\n%s", logs)
	}
	server.orgConfigs = failingStreamConfigStore{ConfigStore: server.orgConfigs, stream: "pv-recovery"}
	if got := count(); got != all-1 {
		t.Fatalf("%d stages, want the other %d", got, all-1)
	}
	if !strings.Contains(logs.String(), "config store down") {
		t.Fatalf("the store error is not logged:\n%s", logs)
	}
}
