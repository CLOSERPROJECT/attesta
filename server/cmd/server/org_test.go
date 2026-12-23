package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

// seedOrgDemo puts Feragame Active Config for handler tests. Product boot
// does not seed: only mise run seed and tests call SeedDemo.
// SkipEmptyDomainStaging keeps EmptyDomain (Active Config without staged Domain).
func seedOrgDemo(t *testing.T, server *testServer) {
	t.Helper()
	server.ensureOrgStores()
	if err := server.orgDomains.Put(t.Context(), org.FeragameScope(), org.EmptyDomain()); err != nil {
		t.Fatal(err)
	}
	if _, err := org.SeedDemo(t.Context(), server.orgDomains, server.orgConfigs, org.SeedOptions{
		SkipEmptyDomainStaging: true,
	}); err != nil {
		t.Fatal(err)
	}
}

func livingCommit(t *testing.T, server *testServer, sessionID, query, body string) org.CommitResult {
	t.Helper()
	path := "/api/org/commit"
	if query != "" {
		path += "?" + query
	}
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("commit status = %d body=%s", rec.Code, rec.Body.String())
	}
	var result org.CommitResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func arriveIntakeTruck(t *testing.T, server *testServer, sessionID string) string {
	t.Helper()
	arrived := livingCommit(t, server, sessionID, "stream=pv-recovery",
		`{"taskPath":"intake/truckArrive","jobInstanceId":"","mint":{"kind":"startingNew"},"value":{"truckWeight":1000}}`)
	if arrived.JobInstanceID == "" {
		t.Fatal("truck jobInstanceId empty")
	}
	return arrived.JobInstanceID
}

func TestEnsureLivingStoresUsesMemoryWithoutMongo(t *testing.T) {
	server := &testServer{store: taxonomy.NewMemoryStore()}
	server.ensureOrgStores()
	if _, ok := server.orgDomains.(*org.MemoryDomainStore); !ok {
		t.Fatalf("domains = %T, want *org.MemoryDomainStore", server.orgDomains)
	}
	if _, ok := server.orgConfigs.(*org.MemoryConfigStore); !ok {
		t.Fatalf("configs = %T, want *org.MemoryConfigStore", server.orgConfigs)
	}
	if _, ok := server.orgLinks.(*org.MemoryLinkStore); !ok {
		t.Fatalf("links = %T, want *org.MemoryLinkStore", server.orgLinks)
	}
	if _, ok := server.orgDPPs.(*org.MemoryDPPStore); !ok {
		t.Fatalf("passports = %T, want *org.MemoryDPPStore", server.orgDPPs)
	}
}

func TestEnsureLivingStoresDoesNotSeed(t *testing.T) {
	domains := org.NewMemoryDomainStore()
	seeded := org.EmptyDomain()
	seeded.Entities["lot"] = org.EntityMap{"L1": {"client": "NO"}}
	if err := domains.Put(t.Context(), org.FeragameScope(), seeded); err != nil {
		t.Fatal(err)
	}
	server := &testServer{orgDomains: domains}
	server.ensureOrgStores()
	got, err := domains.GetOpen(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Kind("lot")) != 1 {
		t.Fatalf("domain mutated by ensureOrgStores: %#v", got)
	}
	_, err = server.orgConfigs.ActiveVersion(t.Context(), org.FeragameScope())
	if !errors.Is(err, org.ErrNotFound) {
		t.Fatalf("expected no Active Config (SeedDemo is mise run seed only), got %v", err)
	}
}

func TestLivingDomainLoadUnauthenticated(t *testing.T) {
	server := &testServer{
		identity: accesstest.People(time.Now().UTC(), map[string]access.User{}),
		store:    taxonomy.NewMemoryStore(),
		now:      time.Now,
	}
	req := httptest.NewRequest(http.MethodGet, "/api/org/domain", nil)
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestLivingDomainLoadUnverified(t *testing.T) {
	now := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
	sessionID := "living-load-unverified"
	server := &testServer{
		identity: accesstest.PeopleAsGiven(now, map[string]access.User{
			sessionID: {
				IdentityUserID: "user-2",
				Email:          "waiting@example.com",
				OrgSlug:        "feragame",
				Status:         "active",
				EmailVerified:  false,
			},
		}),
		store: taxonomy.NewMemoryStore(),
		now:   func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodGet, "/api/org/domain", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d body=%s", rec.Code, http.StatusForbidden, rec.Body.String())
	}
}

func TestLivingDomainMuxRegistration(t *testing.T) {
	now := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
	sessionID := "living-mux"
	server := &testServer{
		identity: accesstest.People(now, map[string]access.User{
			sessionID: {
				IdentityUserID: "user-1",
				Email:          "op@example.com",
				OrgSlug:        "feragame",
				RoleSlugs:      []string{"administration"},
				Status:         "active",
				EmailVerified:  true,
			},
		}),
		store: taxonomy.NewMemoryStore(),
		now:   func() time.Time { return now },
		site:  pagetest.SiteOf(testTemplates()),
	}
	seedOrgDemo(t, server)
	server.orgAuthorizer = org.AllowAllAuthorizer{}
	truckID := arriveIntakeTruck(t, server, sessionID)
	mux := testMux(server)
	req := httptest.NewRequest(http.MethodGet, "/api/org/domain?stream=pv-recovery&instance="+truckID, nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestLivingCommitUnauthenticated(t *testing.T) {
	server := &testServer{
		identity:      accesstest.People(time.Now().UTC(), map[string]access.User{}),
		store:         taxonomy.NewMemoryStore(),
		now:           time.Now,
		orgAuthorizer: org.AllowAllAuthorizer{},
	}
	req := httptest.NewRequest(http.MethodPost, "/api/org/commit", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestLivingProductAuthorizerDefaultsToCerbos(t *testing.T) {
	server := &testServer{now: time.Now}
	auth := server.parts().tasks
	if _, ok := auth.(*org.CerbosAuthorizer); !ok {
		t.Fatalf("product Authorizer type = %T, want *org.CerbosAuthorizer", auth)
	}
	stub := org.DenyAllAuthorizer{}
	server.orgAuthorizer = stub
	if got := server.parts().tasks; got != stub {
		t.Fatalf("override Authorizer = %#v", got)
	}
}

func TestLivingProductHttpPortFromEnvOrSoftFail(t *testing.T) {
	t.Setenv("ORG_HTTP_URL", "")
	t.Setenv("ORG_HTTP_TOKEN", "")
	t.Setenv("PUBLIC_BASE_URL", "https://plant.example")
	server := &testServer{}
	port := server.parts().effects
	if _, ok := port.(org.UnconfiguredHttpPort); !ok {
		t.Fatalf("product HttpPort type = %T, want org.UnconfiguredHttpPort", port)
	}
	if arts := server.orgAPI().Artifacts; arts != nil {
		t.Fatalf("artifacts without URL = %#v", arts)
	}

	t.Setenv("ORG_HTTP_URL", "http://org-http:8090")
	t.Setenv("ORG_HTTP_TOKEN", "tok")
	port = server.parts().effects
	sidecar, ok := port.(*org.SidecarHttpPort)
	if !ok || sidecar.BaseURL != "http://org-http:8090" || sidecar.Token != "tok" {
		t.Fatalf("env HttpPort = %#v", port)
	}
	if arts := server.orgAPI().Artifacts; arts == nil || arts.BaseURL != "http://org-http:8090" {
		t.Fatalf("artifacts = %#v", arts)
	}

	stub := &org.FakeHttpPort{}
	server.orgHttpPort = stub
	if got := server.parts().effects; got != stub {
		t.Fatalf("override HttpPort = %#v", got)
	}
	handler := server.orgAPI()
	if handler.TaskCommitter.HttpPort != stub {
		t.Fatalf("handler HttpPort = %T, want override", handler.TaskCommitter.HttpPort)
	}
	if handler.TaskCommitter.PublicOrigin != "https://plant.example" {
		t.Fatalf("TaskCommitter.PublicOrigin = %q", handler.TaskCommitter.PublicOrigin)
	}
	if got := org.OrgAppBaseURL(handler.TaskCommitter.PublicOrigin, "pv-recovery"); got != "https://plant.example/app/pv-recovery" {
		t.Fatalf("OrgAppBaseURL(pv-recovery) = %q", got)
	}
	if handler.Artifacts == nil {
		t.Fatal("handler Artifacts should still come from env when HttpPort is overridden")
	}
}

func TestLivingCommitMuxRegistration(t *testing.T) {
	now := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
	sessionID := "living-commit-mux"
	server := &testServer{
		identity: accesstest.People(now, map[string]access.User{
			sessionID: {
				IdentityUserID: "user-1",
				Email:          "op@example.com",
				OrgSlug:        "feragame",
				RoleSlugs:      []string{"administration"},
				Status:         "active",
				EmailVerified:  true,
			},
		}),
		store:         taxonomy.NewMemoryStore(),
		now:           func() time.Time { return now },
		site:          pagetest.SiteOf(testTemplates()),
		orgAuthorizer: org.AllowAllAuthorizer{},
	}
	seedOrgDemo(t, server)
	mux := testMux(server)
	body := `{"taskPath":"intake/truckArrive","jobInstanceId":"","mint":{"kind":"startingNew"},"value":{"truckWeight":1000}}`
	req := httptest.NewRequest(http.MethodPost, "/api/org/commit?stream=pv-recovery", strings.NewReader(body))
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestLivingQRResolveMuxRegistration(t *testing.T) {
	now := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
	sessionID := "living-qr-resolve-mux"
	server := &testServer{
		identity: accesstest.People(now, map[string]access.User{
			sessionID: {
				IdentityUserID: "user-1",
				Email:          "op@example.com",
				OrgSlug:        "feragame",
				RoleSlugs:      []string{"administration"},
				Status:         "active",
				EmailVerified:  true,
			},
		}),
		store:         taxonomy.NewMemoryStore(),
		now:           func() time.Time { return now },
		site:          pagetest.SiteOf(testTemplates()),
		orgAuthorizer: org.AllowAllAuthorizer{},
	}
	seedOrgDemo(t, server)
	mux := testMux(server)
	req := httptest.NewRequest(http.MethodPost, "/api/org/qr-resolve?stream=pv-recovery",
		strings.NewReader(`{"raw":"missing-pallet"}`))
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	// 422 from org.API proves /api/org/ prefix mount; Go default mux would be 404.
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestLivingTaskFormNumberingMuxRegistration(t *testing.T) {
	now := time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
	sessionID := "living-task-form-numbering-mux"
	server := &testServer{
		identity: accesstest.People(now, map[string]access.User{
			sessionID: {
				IdentityUserID: "user-1",
				Email:          "op@example.com",
				OrgSlug:        "feragame",
				RoleSlugs:      []string{"administration"},
				Status:         "active",
				EmailVerified:  true,
			},
		}),
		store:         taxonomy.NewMemoryStore(),
		now:           func() time.Time { return now },
		site:          pagetest.SiteOf(testTemplates()),
		orgAuthorizer: org.AllowAllAuthorizer{},
	}
	seedOrgDemo(t, server)
	mux := testMux(server)
	req := httptest.NewRequest(http.MethodPost,
		"/api/org/task-form/numbering?stream=pv-recovery&jobId=intake&taskId=register",
		strings.NewReader(`{"draft":{"client":"CO"}}`))
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	// 400 "instance required" from org.API proves /api/org/ prefix mount; Go default mux would be 404.
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "instance required") {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

// Cheap leaf under the prefix: unauthenticated must hit org.API (401), not default mux 404.
func TestOrgAPIPrefixMountNotDefaultMux404(t *testing.T) {
	server := &testServer{
		identity: accesstest.People(time.Now().UTC(), map[string]access.User{}),
		store:    taxonomy.NewMemoryStore(),
		now:      time.Now,
		site:     pagetest.SiteOf(testTemplates()),
	}
	mux := testMux(server)
	req := httptest.NewRequest(http.MethodGet, "/api/org/domain", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func feragameVersion(t *testing.T) string {
	t.Helper()
	cfg, err := org.LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Version
}
