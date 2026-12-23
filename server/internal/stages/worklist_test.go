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
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

const (
	memberAdminSession = "my-org-admin"
	memberLineSession  = "my-org-line"
)

func newMemberArea(t *testing.T) *testArea {
	t.Helper()
	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	server := &testArea{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		site:       stageSite(t),
		now:        func() time.Time { return now },
	}
	seedStages(t, server)
	user := func(email string, roles ...string) access.User {
		return access.User{
			IdentityUserID: email, Email: email, OrgSlug: "feragame",
			RoleSlugs: roles, Status: "active",
		}
	}
	server.identity = accesstest.People(now, map[string]access.User{
		memberAdminSession: user("admin@feragame.test", "administration"),
		memberLineSession:  user("line@feragame.test", "line"),
	})
	return server
}

func getMemberPage(t *testing.T, server *testArea, session, target string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.Header.Set("HX-Request", "true")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: session})
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d body=%s", target, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

// myBand returns the markup of one home band, "" when the page omits it.
func bandMarkup(body, id string) string {
	_, rest, found := strings.Cut(body, `id="`+id+`"`)
	if !found {
		return ""
	}
	band, _, _ := strings.Cut(rest, "</section>")
	return band
}

func TestMyHomeListsOrgInstancesInYourTurnAndUpcoming(t *testing.T) {
	server := newMemberArea(t)
	truck := arriveTruck(t, server, memberAdminSession)
	href := `href="` + org.AppOrgInstancePath("pv-recovery", truck) + `"`

	body := getMemberPage(t, server, memberAdminSession, "/my")
	yourTurn := bandMarkup(body, "my-home-your-turn")
	for _, want := range []string{href, "Camion " + truck, "Scarica e registra lotti"} {
		if !strings.Contains(yourTurn, want) {
			t.Fatalf("Your turn must contain %q, got:\n%s", want, yourTurn)
		}
	}
	if upcoming := bandMarkup(body, "my-home-upcoming"); upcoming != "" {
		t.Fatalf("an actionable truck must not also be Upcoming, got:\n%s", upcoming)
	}
	if !strings.Contains(body, "attention-dot") {
		t.Fatal("a Task to do now must light the attention dot")
	}

	body = getMemberPage(t, server, memberLineSession, "/my")
	upcoming := bandMarkup(body, "my-home-upcoming")
	for _, want := range []string{href, "Camion " + truck, "Next for you: "} {
		if !strings.Contains(upcoming, want) {
			t.Fatalf("Upcoming must contain %q, got:\n%s", want, upcoming)
		}
	}
	if yourTurn := bandMarkup(body, "my-home-your-turn"); yourTurn != "" {
		t.Fatalf("nothing to do now must omit Your turn, got:\n%s", yourTurn)
	}
	if strings.Contains(body, "attention-dot") {
		t.Fatal("Upcoming alone must not light the attention dot")
	}
}

func TestMyHomeOrgBandsPaginate(t *testing.T) {
	server := newMemberArea(t)
	var last string
	for i := 0; i <= bandPageSize; i++ {
		last = arriveTruck(t, server, memberAdminSession)
	}
	for band, session := range map[string]string{"your-turn": memberAdminSession, "upcoming": memberLineSession} {
		first := getMemberPage(t, server, session, "/my/home/"+band)
		second := getMemberPage(t, server, session, "/my/home/"+band+"?page=2")
		if got := strings.Count(first, `class="list-row"`); got != bandPageSize {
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
	server := newMemberArea(t)
	arriveTruck(t, server, memberAdminSession)
	counted := &countingOpenDomainStore{DomainStore: server.orgDomains}
	server.orgDomains = counted
	stages, err := server.orgConfigs.ListStreams(t.Context(), "feragame")
	if err != nil {
		t.Fatal(err)
	}

	getMemberPage(t, server, memberAdminSession, "/my")
	// Per stage: one read for its card, one shared by both bands and the dot.
	if want := 2 * len(stages); counted.opens != want {
		t.Fatalf("GetOpen calls = %d, want %d", counted.opens, want)
	}
}

func TestAttentionDotStopsAtTheFirstStageWithSomethingToDo(t *testing.T) {
	server := newMemberArea(t)
	arriveTruck(t, server, memberAdminSession)
	stage, err := server.pages().load(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	cfg := stage.config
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

	has, err := server.pages().HasWork(t.Context(), identity.User{ID: "member-1", OrgSlug: "feragame", RoleSlugs: []string{"administration"}})
	if err != nil || !has {
		t.Fatalf("HasWork = %v, %v", has, err)
	}
	if counted.opens != 1 {
		t.Fatalf("GetOpen calls = %d, want 1", counted.opens)
	}
}

type brokenStageConfigs struct {
	org.ConfigStore
	stream string
}

func (s brokenStageConfigs) ActiveVersion(ctx context.Context, scope org.Scope) (string, error) {
	if scope.Stream == s.stream {
		return "", errors.New("config store down")
	}
	return s.ConfigStore.ActiveVersion(ctx, scope)
}

func TestMyHomeKeepsOtherStagesWhenOneFailsToLoad(t *testing.T) {
	server := newMemberArea(t)
	truck := arriveTruck(t, server, memberAdminSession)
	broken := org.Scope{Org: "feragame", Stream: "a-broken"}
	stage, err := server.pages().load(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	cfg := stage.config
	if err := server.orgConfigs.Put(t.Context(), broken, "1", cfg); err != nil {
		t.Fatal(err)
	}
	if err := server.orgConfigs.SetActiveVersion(t.Context(), broken, "1"); err != nil {
		t.Fatal(err)
	}
	server.orgConfigs = brokenStageConfigs{ConfigStore: server.orgConfigs, stream: broken.Stream}

	body := getMemberPage(t, server, memberAdminSession, "/my")
	if yourTurn := bandMarkup(body, "my-home-your-turn"); !strings.Contains(yourTurn, "Camion "+truck) {
		t.Fatalf("the healthy stage must still be listed, got:\n%s", yourTurn)
	}
}

type brokenStageDomains struct {
	org.DomainStore
	stream string
}

func (s brokenStageDomains) GetOpen(ctx context.Context, scope org.Scope) (org.Domain, error) {
	if scope.Stream == s.stream {
		return org.Domain{}, errors.New("domain store down")
	}
	return s.DomainStore.GetOpen(ctx, scope)
}

func TestMyHomeRendersWhenOneStageDomainFailsToLoad(t *testing.T) {
	server := newMemberArea(t)
	truck := arriveTruck(t, server, memberAdminSession)
	server.orgDomains = brokenStageDomains{DomainStore: server.orgDomains, stream: "pv-output"}

	body := getMemberPage(t, server, memberAdminSession, "/my")
	if yourTurn := bandMarkup(body, "my-home-your-turn"); !strings.Contains(yourTurn, "Camion "+truck) {
		t.Fatalf("the healthy stage must still be listed, got:\n%s", yourTurn)
	}
}

func TestMyHomeOrgRowsSkipPlatformAdminAndUnaffiliated(t *testing.T) {
	server := newMemberArea(t)
	arriveTruck(t, server, memberAdminSession)
	for name, user := range map[string]*access.User{
		"platform admin": {IsPlatformAdmin: true, OrgSlug: "feragame", RoleSlugs: []string{"administration"}},
		"unaffiliated":   {RoleSlugs: []string{"administration"}},
	} {
		yourTurn, err := server.pages().listYourTurn(t.Context(), user)
		if err != nil || len(yourTurn) != 0 {
			t.Fatalf("%s your turn = %v, %v", name, yourTurn, err)
		}
		upcoming, err := server.pages().listUpcoming(t.Context(), user)
		if err != nil || len(upcoming) != 0 {
			t.Fatalf("%s upcoming = %v, %v", name, upcoming, err)
		}
	}
}

func TestOrgStreamCardCountsClosedInstancesAndRoles(t *testing.T) {
	server := newMemberArea(t)
	scope := org.FeragameScope()
	stage, err := server.pages().load(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	cfg := stage.config
	card := func() stageCardView {
		t.Helper()
		view, err := server.pages().card(t.Context(), stage, stage.org, nil)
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

	arriveTruck(t, server, memberAdminSession)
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
	server := newMemberArea(t)
	counted := &countingConfigStore{ConfigStore: server.orgConfigs}
	server.orgConfigs = counted

	stages, err := server.pages().ownStages(t.Context(), &access.User{OrgSlug: "feragame"})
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
	server := newMemberArea(t)
	server.orgConfigs = listsAnUnpublishedStage{server.orgConfigs}
	logs := captureStageLog(t)
	count := func() int {
		stages, err := server.pages().ownStages(t.Context(), &access.User{OrgSlug: "feragame"})
		if err != nil {
			t.Fatal(err)
		}
		return len(stages)
	}
	all := count()
	if logs.Len() != 0 {
		t.Fatalf("a stage without a Config is not an error:\n%s", logs)
	}
	server.orgConfigs = brokenStageConfigs{ConfigStore: server.orgConfigs, stream: "pv-recovery"}
	if got := count(); got != all-1 {
		t.Fatalf("%d stages, want the other %d", got, all-1)
	}
	if !strings.Contains(logs.String(), "config store down") {
		t.Fatalf("the store error is not logged:\n%s", logs)
	}
}

func TestYourTurnReportsAStoreError(t *testing.T) {
	server := &testArea{}
	server.ensureOrgStores()
	server.orgConfigs = unlistableStageConfigs{server.orgConfigs}
	user := &access.User{IdentityUserID: "admin-1", OrgSlug: "acme"}
	if _, err := server.pages().listYourTurn(t.Context(), user); err == nil {
		t.Fatal("listYourTurn must report that the stages cannot be listed")
	}
	if _, err := server.pages().HasWork(t.Context(), user.Person()); err == nil {
		t.Fatal("HasWork must report that the stages cannot be listed")
	}
}

func TestOperatorHomeOmitsEmptyStreamBands(t *testing.T) {
	server := newMemberArea(t)
	body := getMemberPage(t, server, memberAdminSession, "/my")
	for _, gone := range []string{`id="my-home-your-turn"`, `id="my-home-upcoming"`, `attention-dot`} {
		if strings.Contains(body, gone) {
			t.Fatalf("a plant with no instances must not render %q, got:\n%s", gone, body)
		}
	}
}

func TestPlatformAdminHomeOmitsStreamBands(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	server := newMemberArea(t)
	truck := arriveTruck(t, server, memberAdminSession)
	body := getMemberPage(t, server, accesstest.PlatformAdminSession(), "/my")
	for _, gone := range []string{`id="my-home-your-turn"`, `id="my-home-upcoming"`, "Camion " + truck} {
		if strings.Contains(body, gone) {
			t.Fatalf("platform-admin /my must not render %q, got:\n%s", gone, body)
		}
	}
}

func TestHasWorkOnlyForTheRoleWhoseTurnItIs(t *testing.T) {
	server := &testArea{store: taxonomy.NewMemoryStore(), site: stageSite(t)}
	stage := org.Scope{Org: "acme", Stream: "weighing"}
	putStageFixture(t, server, stage, stageFixture{Title: "Weighing"})
	putStageItems(t, server, stage, "I-1")

	for name, tc := range map[string]struct {
		visitor identity.User
		want    bool
	}{
		"operator":               {identity.User{ID: "operator", OrgSlug: "acme", RoleSlugs: []string{"operator"}}, true},
		"operator without an ID": {identity.User{Email: "operator@acme.test", OrgSlug: "acme", RoleSlugs: []string{"operator"}}, false},
		"reviewer":               {identity.User{ID: "reviewer", OrgSlug: "acme", RoleSlugs: []string{"reviewer"}}, false},
		"the Platform Admin":     {identity.User{IsPlatformAdmin: true}, false},
	} {
		if has, err := server.pages().HasWork(t.Context(), tc.visitor); err != nil || has != tc.want {
			t.Errorf("%s: HasWork = %v, %v", name, has, err)
		}
	}
}
