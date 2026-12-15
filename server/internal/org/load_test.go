package org

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLoaderEmptyDomainAndActiveConfig(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	if _, err := SeedFixtureConfigStore(configs); err != nil {
		t.Fatal(err)
	}

	loader := &DomainLoader{Domains: domains, Configs: configs}
	result, err := loader.Load(t.Context(), FeragameScope(), FixtureAllRolesOp())
	if err != nil {
		t.Fatal(err)
	}
	if result.Org != "feragame" {
		t.Fatalf("org = %q", result.Org)
	}
	if result.ActiveConfigVersion != DefaultFixtureVersion {
		t.Fatalf("active = %q", result.ActiveConfigVersion)
	}
	if len(result.Domain.Kind("lot")) != 0 || len(result.Domain.Submissions) != 0 || len(result.Domain.JobInstances) != 0 {
		t.Fatalf("domain not empty: %#v", result.Domain)
	}
	if result.Config.ID != "feragame-config" {
		t.Fatalf("config id = %q", result.Config.ID)
	}
	if _, ok := result.Config.Jobs.Get("intake"); !ok {
		t.Fatal("missing intake job")
	}
	if len(result.RoleBadges) != 3 {
		t.Fatalf("roleBadges = %#v, want 3 for FixtureAllRolesOp", result.RoleBadges)
	}
	want := []TimelineRoleBadgeDTO{
		{ID: "administration", Label: "Administration", Palette: "blue"},
		{ID: "logistic", Label: "Logistic", Palette: "cyan"},
		{ID: "line", Label: "Line", Palette: "orange"},
	}
	for i, got := range result.RoleBadges {
		if got != want[i] {
			t.Fatalf("roleBadges[%d] = %#v, want %#v", i, got, want[i])
		}
	}
}

func TestLoaderMissingActiveConfig(t *testing.T) {
	loader := &DomainLoader{
		Domains: NewMemoryDomainStore(),
		Configs: NewMemoryConfigStore(),
	}
	_, err := loader.Load(t.Context(), FeragameScope(), FixtureAllRolesOp())
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestHandleLoadVerifiedEmptyDomain(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	if _, err := SeedFixtureConfigStore(configs); err != nil {
		t.Fatal(err)
	}
	domain := EmptyDomain()
	domain.JobInstances = []JobInstance{{JobID: "intake", ID: "T-empty", Label: "T-empty"}}
	if err := domains.Put(t.Context(), FeragameScope(), domain); err != nil {
		t.Fatal(err)
	}
	h := &API{
		DomainLoader: &DomainLoader{Domains: domains, Configs: configs},
		Gate: func(w http.ResponseWriter, r *http.Request) (OperatorIdentity, bool) {
			return OperatorIdentity{UserID: "u1", Org: "feragame", Roles: []string{"administration"}}, true
		},
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/org/domain?stream=pv-recovery&instance=T-empty", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}

	var wire map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &wire); err != nil {
		t.Fatal(err)
	}
	if wire["activeConfigVersion"] != "1" || wire["org"] != "feragame" {
		t.Fatalf("got = %#v", wire)
	}
	if wire["configId"] != "feragame-config" {
		t.Fatalf("configId = %#v", wire["configId"])
	}
	if _, has := wire["domain"]; has {
		t.Fatalf("Load JSON must omit domain: %#v", wire["domain"])
	}
	if _, has := wire["config"]; has {
		t.Fatalf("Load JSON must omit config: %#v", wire["config"])
	}
	if _, ok := wire["worklist"].(map[string]any); !ok {
		t.Fatalf("Load JSON missing worklist: %#v", wire)
	}
	if wire["userId"] != "u1" {
		t.Fatalf("userId = %#v", wire["userId"])
	}
	if wire["displayName"] != "u1" {
		t.Fatalf("displayName = %#v (want userId fallback)", wire["displayName"])
	}
}

func TestHandleLoadRejectsWhenGateDenies(t *testing.T) {
	h := &API{
		DomainLoader: &DomainLoader{Domains: NewMemoryDomainStore(), Configs: NewMemoryConfigStore()},
		Gate: func(w http.ResponseWriter, r *http.Request) (OperatorIdentity, bool) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return OperatorIdentity{}, false
		},
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/org/domain", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestMemoryStoresRoundTrip(t *testing.T) {
	domains := NewMemoryDomainStore()
	domain := EmptyDomain()
	putKind(&domain, "lot", EntityMap{"L1": {"client": "NO"}})
	if err := domains.Put(t.Context(), FeragameScope(), domain); err != nil {
		t.Fatal(err)
	}
	got, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind("lot")["L1"]["client"] != "NO" {
		t.Fatalf("got = %#v", got)
	}

	configs := NewMemoryConfigStore()
	cfg := OrgConfig{ID: "x", Jobs: newOrderedObject()}
	if err := configs.Put(t.Context(), FeragameScope(), "2", cfg); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(t.Context(), FeragameScope(), "2"); err != nil {
		t.Fatal(err)
	}
	active, err := configs.ActiveVersion(t.Context(), FeragameScope())
	if err != nil || active != "2" {
		t.Fatalf("active=%q err=%v", active, err)
	}
}
