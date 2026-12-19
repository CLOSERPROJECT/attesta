package org

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// seedConfigAndMatrix puts Active Config then stages the parallel-truck matrix
// (same path as SeedDemo Matrix / CLI --days 0).
func seedConfigAndMatrix(t *testing.T, domains DomainStore, configs ConfigStore, passports DPPStore) {
	t.Helper()
	if _, err := SeedDemo(t.Context(), domains, configs, SeedOptions{
		Target: SeedTargetFeragameDomain,
		Matrix: true,
		DPPs:   passports,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSeedDemoSetsActiveConfigWithoutWipe(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	seeded := domainFromKinds(map[string]EntityMap{"lot": {"L1": {"client": "NO"}}})
	seeded.Submissions = []Submission{
		{JobID: "intake", TaskID: "register", JobInstanceID: "L1", UserID: "ada"},
	}
	if err := domains.Put(t.Context(), FeragameScope(), seeded); err != nil {
		t.Fatal(err)
	}

	cfg, err := SeedDemo(t.Context(), domains, configs, SeedOptions{WipeDomain: false})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Org != "feragame" || cfg.Version != DefaultFixtureVersion {
		t.Fatalf("cfg = %#v", cfg)
	}
	version, err := configs.ActiveVersion(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if version != DefaultFixtureVersion {
		t.Fatalf("active = %q", version)
	}

	got, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Kind("lot")) != 1 || len(got.Submissions) != 1 {
		t.Fatalf("domain wiped without WipeDomain: %#v", got)
	}
}

func TestSeedDemoPrunesRetiredStreams(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	orphanScope := Scope{Org: "feragame", Stream: "recycling"}
	fixture := FeragameScope()

	orphanCfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	if err := configs.Put(t.Context(), orphanScope, "1", orphanCfg); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(t.Context(), orphanScope, "1"); err != nil {
		t.Fatal(err)
	}
	orphanDomain := domainFromKinds(map[string]EntityMap{"lot": {"OLD": {"client": "X"}}})
	orphanDomain.Submissions = []Submission{{JobID: "intake", TaskID: "register"}}
	if err := domains.Put(t.Context(), orphanScope, orphanDomain); err != nil {
		t.Fatal(err)
	}
	keep := domainFromKinds(map[string]EntityMap{"lot": {"KEEP": {"client": "Y"}}})
	keep.Submissions = []Submission{{JobID: "intake", TaskID: "register", JobInstanceID: "KEEP"}}
	if err := domains.Put(t.Context(), fixture, keep); err != nil {
		t.Fatal(err)
	}

	if _, err := SeedDemo(t.Context(), domains, configs, SeedOptions{WipeDomain: false}); err != nil {
		t.Fatal(err)
	}

	streams, err := configs.ListStreams(t.Context(), "feragame")
	if err != nil {
		t.Fatal(err)
	}
	if len(streams) != 1 || streams[0] != fixture.Stream {
		t.Fatalf("active streams = %v, want [%q]", streams, fixture.Stream)
	}
	if _, err := configs.ActiveVersion(t.Context(), orphanScope); !errors.Is(err, ErrNotFound) {
		t.Fatalf("orphan active = %v, want ErrNotFound", err)
	}
	if _, err := configs.Get(t.Context(), orphanScope, "1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("orphan config = %v, want ErrNotFound", err)
	}
	if _, err := domains.GetOpen(t.Context(), orphanScope); !errors.Is(err, ErrNotFound) {
		t.Fatalf("orphan domain = %v, want ErrNotFound", err)
	}
	got, err := domains.GetOpen(t.Context(), fixture)
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind("lot")["KEEP"] == nil {
		t.Fatalf("fixture Domain must be kept without WipeDomain: %#v", got)
	}
}

func TestSeedDemoKeepDomainPrunesRetiredStreams(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	orphanScope := Scope{Org: "feragame", Stream: "recycling"}
	fixture := FeragameScope()

	orphanCfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	if err := configs.Put(t.Context(), orphanScope, "1", orphanCfg); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(t.Context(), orphanScope, "1"); err != nil {
		t.Fatal(err)
	}
	if err := domains.Put(t.Context(), orphanScope, domainFromKinds(map[string]EntityMap{"lot": {"OLD": {}}})); err != nil {
		t.Fatal(err)
	}
	keep := domainFromKinds(map[string]EntityMap{"lot": {"L1": {"client": "NO"}}})
	keep.Submissions = []Submission{{JobID: "intake", TaskID: "register", JobInstanceID: "L1"}}
	if err := domains.Put(t.Context(), fixture, keep); err != nil {
		t.Fatal(err)
	}

	if _, err := SeedDemo(t.Context(), domains, configs, SeedOptions{
		Target:     SeedTargetFeragameConfig,
		KeepDomain: true,
	}); err != nil {
		t.Fatal(err)
	}

	streams, err := configs.ListStreams(t.Context(), "feragame")
	if err != nil {
		t.Fatal(err)
	}
	if len(streams) != 1 || streams[0] != fixture.Stream {
		t.Fatalf("active streams = %v, want [%q]", streams, fixture.Stream)
	}
	if _, err := domains.GetOpen(t.Context(), orphanScope); !errors.Is(err, ErrNotFound) {
		t.Fatalf("orphan domain survived keep-domain: %v", err)
	}
	got, err := domains.GetOpen(t.Context(), fixture)
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind("lot")["L1"] == nil || len(got.Submissions) != 1 {
		t.Fatalf("fixture Domain must be kept: %#v", got)
	}
}

func TestSeedDemoWipesDomainAndSeedsStagedFixture(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	seeded := domainFromKinds(map[string]EntityMap{"lot": {"L1": {"client": "NO"}}})
	seeded.Submissions = []Submission{{JobID: "intake", TaskID: "register"}}
	if err := domains.Put(t.Context(), FeragameScope(), seeded); err != nil {
		t.Fatal(err)
	}

	cfg, err := SeedDemo(t.Context(), domains, configs, SeedOptions{WipeDomain: true})
	if err != nil {
		t.Fatal(err)
	}

	got, err := domains.GetOpen(t.Context(), mustScope(t, cfg))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.Kind("lot")["L1"]; ok {
		t.Fatal("pre-wipe L1 must not survive staged rebuild")
	}
	assertStagedPlanDomain(t, got)

	loader := &DomainLoader{Domains: domains, Configs: configs}
	loaded, err := loader.Load(t.Context(), mustScope(t, cfg), FixtureAllRolesOp())
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ActiveConfigVersion != DefaultFixtureVersion {
		t.Fatalf("active = %q", loaded.ActiveConfigVersion)
	}
	if _, ok := loaded.Config.Jobs.Get("intake"); !ok {
		t.Fatalf("fixture jobs missing: %v", loaded.Config.Jobs.Keys)
	}
}

func TestSeedDemoWipeClearsPassports(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	passports := NewMemoryDPPStore()
	if err := passports.Create(t.Context(), DPPRecord{
		Org: "feragame", Stream: "pv-recovery", SubjectID: "OLD-LOT", GTIN: "1", Lot: "a", Serial: "s",
		Snapshot: map[string]any{}, IssuedAt: "t", DigitalLink: "/1/a/s",
	}); err != nil {
		t.Fatal(err)
	}
	if err := passports.Create(t.Context(), DPPRecord{
		Org: "other", Stream: "pv-recovery", SubjectID: "X", GTIN: "2", Lot: "b", Serial: "t",
		Snapshot: map[string]any{}, IssuedAt: "t", DigitalLink: "/2/b/t",
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := SeedDemo(t.Context(), domains, configs, SeedOptions{
		WipeDomain: true,
		DPPs:       passports,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := passports.Get(t.Context(), FeragameScope(), "OLD-LOT"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("pre-wipe passport must be cleared: %v", err)
	}
	for _, id := range lockedLotIDs(t, domains) {
		if _, err := passports.Get(t.Context(), FeragameScope(), id); err != nil {
			t.Fatalf("locked lot %s passport after wipe+stage = %v", id, err)
		}
	}
	if _, err := passports.Get(t.Context(), Scope{Org: "other", Stream: "pv-recovery"}, "X"); err != nil {
		t.Fatalf("other org passport must survive: %v", err)
	}
	got, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	assertStagedPlanDomain(t, got)
}

func TestSeedDemoFillsMissingDomainWithoutWipe(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()

	cfg, err := SeedDemo(t.Context(), domains, configs, SeedOptions{WipeDomain: false})
	if err != nil {
		t.Fatal(err)
	}
	got, err := domains.GetOpen(t.Context(), mustScope(t, cfg))
	if err != nil {
		t.Fatal(err)
	}
	assertStagedPlanDomain(t, got)
}

func TestSeedDemoFillsEmptyDomainWithoutWipe(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	if err := domains.Put(t.Context(), FeragameScope(), EmptyDomain()); err != nil {
		t.Fatal(err)
	}

	cfg, err := SeedDemo(t.Context(), domains, configs, SeedOptions{WipeDomain: false})
	if err != nil {
		t.Fatal(err)
	}
	got, err := domains.GetOpen(t.Context(), mustScope(t, cfg))
	if err != nil {
		t.Fatal(err)
	}
	assertStagedPlanDomain(t, got)
}

func TestSeedDemoKeepsAStreamWhoseInstancesAreAllClosed(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	scope := FeragameScope()
	if err := domains.Put(t.Context(), scope, closingFixture()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := domains.Update(t.Context(), scope, func(d Domain) (Domain, error) {
		for i := range d.JobInstances {
			d.JobInstances[i].Closing = Closing{Instance: d.JobInstances[i].ID, At: closeT1}
		}
		return d, nil
	}); err != nil {
		t.Fatal(err)
	}
	open, err := domains.GetOpen(t.Context(), scope)
	if err != nil || len(open.JobInstances) != 0 || len(open.Submissions) != 0 {
		t.Fatalf("open read = %#v err=%v, want nothing open", open, err)
	}

	if _, err := SeedDemo(t.Context(), domains, configs, SeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if revision, err := domains.Revision(t.Context(), scope); err != nil || revision != 2 {
		t.Fatalf("revision = %d err=%v, want the closed stream left alone at 2", revision, err)
	}
	if owned, err := domains.GetInstance(t.Context(), scope, "T1"); err != nil || len(owned.JobInstances) == 0 {
		t.Fatalf("closed instance after seed = %#v err=%v", owned, err)
	}
}

func TestSeedDemoSkipEmptyDomainStaging(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	if err := domains.Put(t.Context(), FeragameScope(), EmptyDomain()); err != nil {
		t.Fatal(err)
	}

	cfg, err := SeedDemo(t.Context(), domains, configs, SeedOptions{SkipEmptyDomainStaging: true})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Org != "feragame" {
		t.Fatalf("cfg = %#v", cfg)
	}
	got, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.JobInstances) != 0 || len(got.Submissions) != 0 {
		t.Fatalf("empty Domain staged despite SkipEmptyDomainStaging: %#v", got)
	}
	version, err := configs.ActiveVersion(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if version != DefaultFixtureVersion {
		t.Fatalf("active = %q", version)
	}
}

func TestSeedDemoFeragameConfigWipesToEmptyWithoutStaging(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	passports := NewMemoryDPPStore()
	seeded := domainFromKinds(map[string]EntityMap{"lot": {"L1": {"client": "NO"}}})
	seeded.Submissions = []Submission{{JobID: "intake", TaskID: "register", JobInstanceID: "L1"}}
	if err := domains.Put(t.Context(), FeragameScope(), seeded); err != nil {
		t.Fatal(err)
	}
	if err := passports.Create(t.Context(), DPPRecord{
		Org: "feragame", Stream: "pv-recovery", SubjectID: SeedLoadCOID, GTIN: "1", Lot: "a", Serial: "s",
		Snapshot: map[string]any{}, IssuedAt: "t", DigitalLink: "/1/a/s",
	}); err != nil {
		t.Fatal(err)
	}

	cfg, err := SeedDemo(t.Context(), domains, configs, SeedOptions{
		Target: SeedTargetFeragameConfig,
		DPPs:   passports,
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Org != "feragame" || cfg.Version != DefaultFixtureVersion {
		t.Fatalf("cfg = %#v", cfg)
	}
	version, err := configs.ActiveVersion(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if version != DefaultFixtureVersion {
		t.Fatalf("active = %q", version)
	}
	got, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.JobInstances) != 0 || len(got.Submissions) != 0 || len(got.Kind("lot")) != 0 {
		t.Fatalf("feragame-config Domain not empty: %#v", got)
	}
	if len(got.Kind("truck")) != 0 {
		t.Fatal("feragame-config must not stage Domain")
	}
	if _, err := passports.Get(t.Context(), FeragameScope(), SeedLoadCOID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("passport after feragame-config = %v, want ErrNotFound", err)
	}
}

func TestSeedDemoFeragameConfigRequiresDomainStore(t *testing.T) {
	_, err := SeedDemo(t.Context(), nil, NewMemoryConfigStore(), SeedOptions{Target: SeedTargetFeragameConfig})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "domain store required") {
		t.Fatalf("err = %v, want domain store required", err)
	}
}

func TestSeedDemoFeragameConfigKeepDomainLeavesDomain(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	passports := NewMemoryDPPStore()
	seeded := domainFromKinds(map[string]EntityMap{"lot": {"L1": {"client": "NO"}}})
	seeded.Submissions = []Submission{{JobID: "intake", TaskID: "register", JobInstanceID: "L1"}}
	if err := domains.Put(t.Context(), FeragameScope(), seeded); err != nil {
		t.Fatal(err)
	}
	if err := passports.Create(t.Context(), DPPRecord{
		Org: "feragame", Stream: "pv-recovery", SubjectID: SeedLoadCOID, GTIN: "1", Lot: "a", Serial: "s",
		Snapshot: map[string]any{}, IssuedAt: "t", DigitalLink: "/1/a/s",
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := SeedDemo(t.Context(), domains, configs, SeedOptions{
		Target:     SeedTargetFeragameConfig,
		DPPs:       passports,
		KeepDomain: true,
	}); err != nil {
		t.Fatal(err)
	}
	got, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind("lot")["L1"] == nil || len(got.Submissions) != 1 {
		t.Fatalf("Domain must be kept: %#v", got)
	}
	if _, err := passports.Get(t.Context(), FeragameScope(), SeedLoadCOID); err != nil {
		t.Fatalf("passport must be kept: %v", err)
	}
}

func TestSeedDemoKeepDomainRejectedForDomainTarget(t *testing.T) {
	_, err := SeedDemo(t.Context(), NewMemoryDomainStore(), NewMemoryConfigStore(), SeedOptions{
		Target:     SeedTargetFeragameDomain,
		KeepDomain: true,
	})
	if err == nil || !strings.Contains(err.Error(), "KeepDomain") {
		t.Fatalf("err = %v, want KeepDomain rejection", err)
	}
}

func TestSeedDemoFeragameDomainWipesAndStages(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	passports := NewMemoryDPPStore()
	marker := domainFromKinds(map[string]EntityMap{"lot": {"L1": {"client": "NO"}}})
	marker.Submissions = []Submission{{JobID: "intake", TaskID: "register"}}
	if err := domains.Put(t.Context(), FeragameScope(), marker); err != nil {
		t.Fatal(err)
	}

	cfg, err := SeedDemo(t.Context(), domains, configs, SeedOptions{
		Target: SeedTargetFeragameDomain,
		DPPs:   passports,
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Org != "feragame" || cfg.Version != DefaultFixtureVersion {
		t.Fatalf("cfg = %#v", cfg)
	}
	got, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.Kind("lot")["L1"]; ok {
		t.Fatal("pre-wipe L1 must not survive feragame-domain rebuild")
	}
	assertStagedPlanDomain(t, got)
}

func TestSeedDemoFeragameFullWipesAndStages(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	passports := NewMemoryDPPStore()
	marker := domainFromKinds(map[string]EntityMap{"lot": {"L1": {"client": "NO"}}})
	marker.Submissions = []Submission{{JobID: "intake", TaskID: "register"}}
	if err := domains.Put(t.Context(), FeragameScope(), marker); err != nil {
		t.Fatal(err)
	}
	if err := passports.Create(t.Context(), DPPRecord{
		Org: "feragame", Stream: "pv-recovery", SubjectID: "OLD-LOT", GTIN: "1", Lot: "a", Serial: "s",
		Snapshot: map[string]any{}, IssuedAt: "t", DigitalLink: "/1/a/s",
	}); err != nil {
		t.Fatal(err)
	}

	cfg, err := SeedDemo(t.Context(), domains, configs, SeedOptions{
		Target: SeedTargetFeragameFull,
		DPPs:   passports,
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Org != "feragame" || cfg.Version != DefaultFixtureVersion {
		t.Fatalf("cfg = %#v", cfg)
	}
	got, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got.Kind("lot")["L1"]; ok {
		t.Fatal("pre-wipe L1 must not survive feragame-full rebuild")
	}
	assertStagedPlanDomain(t, got)
	if _, err := passports.Get(t.Context(), FeragameScope(), "OLD-LOT"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("pre-wipe passport must be cleared: %v", err)
	}
	for _, id := range lockedLotIDs(t, domains) {
		if _, err := passports.Get(t.Context(), FeragameScope(), id); err != nil {
			t.Fatalf("locked lot %s passport after feragame-full = %v", id, err)
		}
	}
}

func TestSeedDemoStagedDomainSplitRoleWorklists(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	seedConfigAndMatrix(t, domains, configs, nil)
	loader := &DomainLoader{Domains: domains, Configs: configs}

	admin, err := loader.Load(t.Context(), FeragameScope(), OperatorIdentity{
		UserID: "administration", Org: "feragame", Roles: []string{"administration"},
	})
	if err != nil {
		t.Fatal(err)
	}
	logistic, err := loader.Load(t.Context(), FeragameScope(), OperatorIdentity{
		UserID: "logistic", Org: "feragame", Roles: []string{"logistic"},
	})
	if err != nil {
		t.Fatal(err)
	}
	line, err := loader.Load(t.Context(), FeragameScope(), OperatorIdentity{
		UserID: "line", Org: "feragame", Roles: []string{"line"},
	})
	if err != nil {
		t.Fatal(err)
	}

	adminRefs := CollectActionableTaskRefs(admin.Config, admin.Worklist)
	logRefs := CollectActionableTaskRefs(logistic.Config, logistic.Worklist)
	lineRefs := CollectActionableTaskRefs(line.Config, line.Worklist)

	if !hasActionableRef(adminRefs, "intake", "weightCheck", SeedTruckBID) {
		t.Fatalf("administration todo missing weightCheck@%s: %#v", SeedTruckBID, adminRefs)
	}
	if hasActionableRef(adminRefs, "intake", "weightCheck", SeedTruckID) {
		t.Fatalf("truck A weightCheck must be done, not todo: %#v", adminRefs)
	}
	if hasActionableRef(adminRefs, "lot_processing", "weigh", SeedLoadDAID) {
		t.Fatalf("administration must not see weigh: %#v", adminRefs)
	}
	if hasActionableRef(adminRefs, "lot_processing", "lock", SeedLoadCOID) {
		t.Fatalf("finished lot lock must not stay todo: %#v", adminRefs)
	}
	if hasActionableRef(logRefs, "intake", "weightCheck", SeedTruckBID) {
		t.Fatalf("logistic must not see weightCheck: %#v", logRefs)
	}
	if !hasActionableRef(logRefs, "lot_processing", "weigh", SeedLoadDAID) {
		t.Fatalf("logistic must see weigh on open lot %s: %#v", SeedLoadDAID, logRefs)
	}
	if hasActionableRef(lineRefs, "lot_processing", "weigh", SeedLoadDAID) {
		t.Fatalf("line must not see weigh: %#v", lineRefs)
	}
	if hasActionableRef(logRefs, "lot_processing", "weigh", SeedLoadCOID) {
		t.Fatalf("logistic must not see weigh on finished lot: %#v", logRefs)
	}
	if _, ok := worklistJobByID(admin.Worklist, "passport"); ok {
		t.Fatal("passport Job must not appear on Worklist")
	}

	adminIntake, _ := worklistJobByID(admin.Worklist, "intake")
	logIntake, _ := worklistJobByID(logistic.Worklist, "intake")
	lineLot, _ := worklistJobByID(line.Worklist, "lot_processing")
	logLot, _ := worklistJobByID(logistic.Worklist, "lot_processing")
	adminLot, _ := worklistJobByID(admin.Worklist, "lot_processing")
	if !adminIntake.CanStart {
		t.Fatal("administration canStart intake want true (parallel trucks)")
	}
	if logIntake.CanStart {
		t.Fatal("logistic canStart intake want false")
	}
	// Unfiltered Play: seedField Jobs cannot bind provisional seed ⇒ canStart false.
	if logLot.CanStart {
		t.Fatal("logistic canStart lot_processing want false on unfiltered Play while DA is open")
	}
	if lineLot.CanStart {
		t.Fatal("line canStart lot_processing want false")
	}
	if adminLot.CanStart {
		t.Fatal("administration canStart lot_processing want false")
	}
}

func TestSeedDemoWipeRequiresDomainStore(t *testing.T) {
	_, err := SeedDemo(t.Context(), nil, NewMemoryConfigStore(), SeedOptions{WipeDomain: true})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestSeedDemoRequiresConfigStore(t *testing.T) {
	_, err := SeedDemo(t.Context(), NewMemoryDomainStore(), nil, SeedOptions{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestFixtureConfigRolesMatchesFeragameConfig(t *testing.T) {
	roles, err := FixtureConfigRoles()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"administration", "logistic", "line"}
	if len(roles) != len(want) {
		t.Fatalf("roles = %#v, want %#v", roles, want)
	}
	for i := range want {
		if roles[i] != want[i] {
			t.Fatalf("roles = %#v, want %#v", roles, want)
		}
	}
}

func TestSeedDemoReplaceIsNotHarnessRunsAPI(t *testing.T) {
	// Guard: org reset is SeedDemo (Domain wipe + fixture), not /api/runs PUT.
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	if _, err := SeedDemo(t.Context(), domains, configs, SeedOptions{WipeDomain: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := domains.GetOpen(t.Context(), FeragameScope()); err != nil && !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func lockedLotIDs(t *testing.T, domains DomainStore) []string {
	t.Helper()
	all, _, err := domains.ListEntitiesByKind(t.Context(), FeragameScope(), "lot")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for id, facts := range all {
		if facts["locked"] == true {
			ids = append(ids, id)
		}
	}
	return ids
}

// assertStagedPlanDomain checks SeedDemo's default/planned Domain shape (not the matrix).
func assertStagedPlanDomain(t *testing.T, got Domain) {
	t.Helper()
	if len(got.Kind("truck")) == 0 {
		t.Fatalf("planned Domain missing trucks: %#v", got.Kind("truck"))
	}
	if len(got.Kind("lot")) == 0 {
		t.Fatalf("planned Domain missing lots: %#v", got.Kind("lot"))
	}
	if len(got.Submissions) == 0 || len(got.JobInstances) == 0 {
		t.Fatalf("planned Domain empty: submissions=%d instances=%d", len(got.Submissions), len(got.JobInstances))
	}
	if len(got.Kind("workingDay")) != 0 {
		t.Fatalf("planned Domain must not stage workingDay: %#v", got.Kind("workingDay"))
	}
	for _, sub := range got.Submissions {
		switch sub.TaskID {
		case "open", "openTurno", "closeTurno":
			t.Fatalf("planned seed must not Commit day/turno Task %s/%s", sub.JobID, sub.TaskID)
		}
		if sub.JobID == "workingDay" || sub.JobID == "line" {
			t.Fatalf("planned seed must not Commit obsolete Job %s", sub.JobID)
		}
	}
	openLots := 0
	for _, facts := range got.Kind("lot") {
		if facts["status"] == "open" {
			openLots++
		}
	}
	if openLots != 1 {
		t.Fatalf("open lots = %d, want exactly 1 (plan controller)", openLots)
	}
}

func assertParallelTruckMatrix(t *testing.T, got Domain) {
	t.Helper()
	loads := got.Kind("lot")
	if loads[SeedLoadCOID] == nil || loads[SeedLoadDAID] == nil || loads[SeedTruckBLotID] == nil {
		t.Fatalf("matrix loads = %#v, want %s, %s, and %s", loads, SeedLoadCOID, SeedLoadDAID, SeedTruckBLotID)
	}
	trucks := got.Kind("truck")
	if len(trucks) != 2 {
		t.Fatalf("matrix trucks = %#v, want 2", trucks)
	}
	if _, ok := trucks[SeedTruckID]; !ok {
		t.Fatalf("matrix truck A missing %s: %#v", SeedTruckID, trucks)
	}
	if _, ok := trucks[SeedTruckBID]; !ok {
		t.Fatalf("matrix truck B missing %s: %#v", SeedTruckBID, trucks)
	}
	if len(got.Kind("pallet")) != 6 {
		t.Fatalf("matrix pallets = %#v, want 6", got.Kind("pallet"))
	}
	if len(got.JobInstances) != 4 {
		t.Fatalf("jobInstances = %d, want 4 (2 intake + 2 lot_processing)", len(got.JobInstances))
	}
	// Opening via first weigh (no startLot) → fewer submissions than the old Apri-lotto matrix.
	if len(got.Submissions) < 13 {
		t.Fatalf("submissions = %d, want >= 13", len(got.Submissions))
	}

	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	op := FixtureAllRolesOp()
	wl := projectWorklistUnfiltered(cfg, got, op)
	intake, ok := worklistJobByID(wl, "intake")
	if !ok {
		t.Fatal("missing intake worklist")
	}
	truckA, ok := worklistInstance(intake, SeedTruckID)
	if !ok || truckA.Tasks["truckArrive"] != TaskStatusDone {
		t.Fatalf("truck A intake = %#v, want truckArrive done", truckA)
	}
	if truckA.Tasks["weightCheck"] != TaskStatusDone {
		t.Fatalf("truck A weightCheck = %q, want done", truckA.Tasks["weightCheck"])
	}
	if !truckA.Finished {
		t.Fatalf("truck A intake = %#v, want Finished after weightCheck seals register", truckA)
	}
	truckB, ok := worklistInstance(intake, SeedTruckBID)
	if !ok || truckB.Tasks["weightCheck"] != TaskStatusTodo {
		t.Fatalf("truck B intake = %#v, want weightCheck todo", truckB)
	}

	lotProc, ok := worklistJobByID(wl, "lot_processing")
	if !ok {
		t.Fatal("missing lot_processing worklist")
	}
	finished, ok := worklistInstance(lotProc, SeedLoadCOID)
	if !ok || finished.Tasks["lock"] != TaskStatusDone || !finished.Finished {
		t.Fatalf("closed lot %s = %#v, want lock done + Finished", SeedLoadCOID, finished)
	}
	openLot, ok := worklistInstance(lotProc, SeedLoadDAID)
	if !ok || openLot.Tasks["weigh"] != TaskStatusTodo || openLot.Finished {
		t.Fatalf("open lot %s = %#v, want weigh todo", SeedLoadDAID, openLot)
	}
	if _, ok := worklistInstance(lotProc, SeedTruckBLotID); ok {
		t.Fatalf("truck B lot %s must not have lot_processing yet", SeedTruckBLotID)
	}

	tlFocus, err := TimelineInstance(SeedTruckID)
	if err != nil {
		t.Fatal(err)
	}
	tl := ProjectStreamTimeline(cfg, got, op, tlFocus)
	var each *StreamTimelineStep
	for i := range tl.Steps {
		if tl.Steps[i].JobID == "lot_processing" {
			each = &tl.Steps[i]
			break
		}
	}
	if each == nil || len(each.Rows) != 2 {
		t.Fatalf("truck A Lavorazione rows = %#v, want 2 (finished + open)", tl.Steps)
	}

	// Truck B first weigh stays open while DA is open on truck A (per-truck line-busy).
	tlBFocus, err := TimelineInstance(SeedTruckBID)
	if err != nil {
		t.Fatal(err)
	}
	tlB := ProjectStreamTimeline(cfg, got, op, tlBFocus)
	var startState TaskStatus
	var startBlocked string
	for _, step := range tlB.Steps {
		if step.JobID != "lot_processing" {
			continue
		}
		for _, row := range step.Rows {
			if row.ID != SeedTruckBLotID {
				continue
			}
			if len(row.Tasks) == 0 || row.Tasks[0].ID != "weigh" {
				t.Fatalf("truck B lot timeline tasks = %#v", row.Tasks)
			}
			startState = row.Tasks[0].State
			startBlocked = row.Tasks[0].BlockedReason
		}
	}
	if startState == TaskStatusUpcoming {
		t.Fatalf("truck B weigh start state = %q, want not upcoming", startState)
	}
	if startBlocked != "" {
		t.Fatalf("truck B weigh start blockedReason = %q, want empty", startBlocked)
	}
}

func TestStageParallelTruckMatrixTopology(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	seedConfigAndMatrix(t, domains, configs, NewMemoryDPPStore())
	got, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	assertParallelTruckMatrix(t, got)
}

func TestSeedDemoDefaultPlanSpansDefaultSeedDays(t *testing.T) {
	plan, err := defaultSeedPlan(seedDemoClockDay)
	if err != nil {
		t.Fatal(err)
	}
	if DefaultSeedDays != 3 {
		t.Fatalf("DefaultSeedDays = %d, want 3", DefaultSeedDays)
	}
	loc, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatal(err)
	}
	from, to := plan.From.In(loc).Format("2006-01-02"), plan.To.In(loc).Format("2006-01-02")
	if from != "2026-10-31" || to != "2026-11-02" {
		t.Fatalf("plan window = %s..%s, want 2026-10-31..2026-11-02", from, to)
	}
	if plan.RNG != DefaultSeedRNG {
		t.Fatalf("RNG = %d, want %d", plan.RNG, DefaultSeedRNG)
	}
}
