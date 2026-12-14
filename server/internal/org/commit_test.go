package org

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testTaskCommitter(t *testing.T, auth Authorizer) (*TaskCommitter, *MemoryDomainStore, *DomainLoader) {
	t.Helper()
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	if _, err := SeedFixtureConfigStore(configs); err != nil {
		t.Fatal(err)
	}
	if auth == nil {
		auth = AllowAllAuthorizer{}
	}
	c := &TaskCommitter{
		Domains:        domains,
		Configs:        configs,
		Authorizer:     auth,
		SubmitBindings: ExprBindings{"qrEndpoint": "https://example.test/app"},
		Now:            func() time.Time { return time.Date(2026, 10, 29, 15, 0, 0, 0, time.UTC) },
	}
	return c, domains, &DomainLoader{Domains: domains, Configs: configs}
}

func TestCommitTruckArrivePersistsAndLoadReflects(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	op := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"administration"}}

	result, err := c.Commit(t.Context(), FeragameScope(), op, CommitRequest{
		TaskPath: "intake/truckArrive",
		Value:    truckArriveValue(),
		Mint:     startingNewMint(),
	})
	if err != nil {
		t.Fatal(err)
	}
	truckID := result.JobInstanceID
	wantID := "261029-1"
	if truckID != wantID {
		t.Fatalf("jobInstanceId = %q, want %q", truckID, wantID)
	}
	if result.Domain.Kind("truck")[truckID]["truckWeight"] != 1000.0 {
		t.Fatalf("truck = %#v", result.Domain.Kind("truck"))
	}
	if len(result.Domain.Submissions) != 1 {
		t.Fatalf("submissions = %#v", result.Domain.Submissions)
	}
	sub := result.Domain.Submissions[len(result.Domain.Submissions)-1]
	if sub.JobID != "intake" || sub.TaskID != "truckArrive" || sub.JobInstanceID != truckID {
		t.Fatalf("submission path keys = %#v", sub)
	}

	loaded, err := loader.Load(t.Context(), FeragameScope(), FixtureAllRolesOp())
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Domain.Kind("truck")[truckID]["lastScaleReading"] != 1000.0 {
		t.Fatalf("loaded domain = %#v", loaded.Domain)
	}
	var sawTruck bool
	for _, inst := range loaded.Domain.JobInstances {
		if inst.JobID == "intake" && inst.ID == truckID {
			sawTruck = true
		}
	}
	if !sawTruck || len(loaded.Domain.JobInstances) != 1 {
		t.Fatalf("jobInstances = %#v", loaded.Domain.JobInstances)
	}
}

func TestCommitStampsMintedEntitiesWithCommitTime(t *testing.T) {
	c, domains, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	op := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"administration"}}

	result, err := c.Commit(t.Context(), FeragameScope(), op, CommitRequest{
		TaskPath: "intake/truckArrive",
		Value:    truckArriveValue(),
		Mint:     startingNewMint(),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := c.Now()
	if got := result.Domain.EntityMeta["truck"][result.JobInstanceID].CreatedAt; !got.Equal(want) {
		t.Fatalf("truck CreatedAt = %v, want Commit time %v", got, want)
	}
	stored, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if got := stored.EntityMeta["truck"][result.JobInstanceID].CreatedAt; !got.Equal(want) {
		t.Fatalf("stored truck CreatedAt = %v, want %v", got, want)
	}
}

func TestCommitReportsDomainRevision(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	op := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"administration"}}
	req := CommitRequest{TaskPath: "intake/truckArrive", Value: truckArriveValue(), Mint: startingNewMint()}

	first, err := c.Commit(t.Context(), FeragameScope(), op, req)
	if err != nil {
		t.Fatal(err)
	}
	if first.Revision != 1 {
		t.Fatalf("first Commit revision = %d, want 1", first.Revision)
	}
	second, err := c.Commit(t.Context(), FeragameScope(), op, req)
	if err != nil {
		t.Fatal(err)
	}
	if second.Revision != 2 {
		t.Fatalf("second Commit revision = %d, want 2", second.Revision)
	}
}

func TestHandleCommitTimelineAndLoadExposeDomainRevision(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	op := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"administration"}}
	h := &API{
		DomainLoader:  loader,
		TaskCommitter: c,
		Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
			return op, true
		},
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/org/commit?stream=pv-recovery", strings.NewReader(
		`{"taskPath":"intake/truckArrive","jobInstanceId":"","mint":{"kind":"startingNew"},"value":{"truckWeight":1000}}`,
	)))
	if rec.Code != http.StatusOK {
		t.Fatalf("commit status = %d body=%s", rec.Code, rec.Body.String())
	}
	var commitWire struct {
		JobInstanceID string `json:"jobInstanceId"`
		Revision      int64  `json:"revision"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &commitWire); err != nil {
		t.Fatal(err)
	}
	if commitWire.Revision != 1 {
		t.Fatalf("commit revision = %d, want 1", commitWire.Revision)
	}
	truckID := commitWire.JobInstanceID
	if truckID == "" {
		t.Fatal("commit jobInstanceId missing")
	}

	for _, path := range []string{
		"/api/org/timeline?stream=pv-recovery&instance=" + truckID,
		"/api/org/domain?stream=pv-recovery&instance=" + truckID,
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d body=%s", path, rec.Code, rec.Body.String())
		}
		var wire struct {
			Revision int64 `json:"revision"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &wire); err != nil {
			t.Fatal(err)
		}
		if wire.Revision != 1 {
			t.Fatalf("%s revision = %d, want 1", path, wire.Revision)
		}
	}
}

func TestCommitLotRegisterMintsLoadAndPallets(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID := commitTruckArrive(t, c)
	result := commitLotRegister(t, c, truckID, registerLotValue())
	loadID := firstLoadID(result.Domain)
	if loadID == "" || result.Domain.Kind("lot")[loadID]["client"] != "CO" {
		t.Fatalf("load = %#v", result.Domain.Kind("lot"))
	}
	if result.Domain.Kind("lot")[loadID]["numeroFir"] != "FIR-1" {
		t.Fatalf("numeroFir missing: %#v", result.Domain.Kind("lot")[loadID])
	}
	if result.Domain.Kind("lot")[loadID]["netWeight"] != 300.0 {
		t.Fatalf("netWeight = %#v", result.Domain.Kind("lot")[loadID]["netWeight"])
	}
	if len(result.Domain.Kind("pallet")) != 2 {
		t.Fatalf("pallets = %#v", result.Domain.Kind("pallet"))
	}
	if result.Domain.Kind("truck")[truckID]["lastScaleReading"] != 700.0 {
		t.Fatalf("truck last reading = %#v", result.Domain.Kind("truck")[truckID])
	}
	last := result.Domain.Submissions[len(result.Domain.Submissions)-1]
	if last.TaskID != "register" {
		t.Fatalf("submission = %#v", last)
	}
}

func TestCommitRejectsWhenAuthorizerDenies(t *testing.T) {
	c, domains, _ := testTaskCommitter(t, DenyAllAuthorizer{})
	_, err := c.Commit(t.Context(), FeragameScope(), OperatorIdentity{UserID: "gio", Org: "feragame"}, CommitRequest{
		TaskPath: "intake/truckArrive",
		Value:    truckArriveValue(),
		Mint:     startingNewMint(),
	})
	var ce *CommitError
	if err == nil || !asCommitError(err, &ce) || ce.Kind != "unauthorized" {
		t.Fatalf("err = %v", err)
	}
	_, getErr := domains.GetOpen(t.Context(), FeragameScope())
	if getErr == nil {
		t.Fatal("domain should remain unset when Authorizer denies")
	}
}

func TestCommitRejectsUnsupportedPath(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	_, err := c.Commit(t.Context(), FeragameScope(), OperatorIdentity{UserID: "ada", Org: "feragame"}, CommitRequest{
		TaskPath:      "intake/notATask",
		JobInstanceID: "261029-1",
		Value:         map[string]any{},
	})
	var ce *CommitError
	if err == nil || !asCommitError(err, &ce) || ce.Kind != "unknown-target" {
		t.Fatalf("err = %v", err)
	}
}

func TestCommitWeightCheckAfterRegister(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID, _, _ := commitIntakeThroughLotsClosed(t, c)
	op := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"administration"}}
	result, err := c.Commit(t.Context(), FeragameScope(), op, CommitRequest{
		TaskPath: "intake/weightCheck", JobInstanceID: truckID,
		Value: map[string]any{},
	})
	if err != nil {
		t.Fatal(err)
	}
	last := result.Domain.Submissions[len(result.Domain.Submissions)-1]
	if last.TaskID != "weightCheck" {
		t.Fatalf("submissions = %#v", result.Domain.Submissions)
	}
	if _, has := result.Domain.Kind("truck")[truckID]["checkedTruckWeight"]; has {
		t.Fatalf("confirm-only weightCheck must not patch checkedTruckWeight: %#v", result.Domain.Kind("truck")[truckID])
	}
}

func TestCommitRegisterReadyWhenAfterArrive(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID := commitTruckArrive(t, c)
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	domain, err := c.Domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if !sequenceOkForCommit(cfg, domain, "intake", "register", truckID) {
		t.Fatal("register sequenceOk after arrive (Done/startsWhen only)")
	}
	if !sequenceOkForCommit(cfg, domain, "intake", "weightCheck", truckID) {
		t.Fatal("weightCheck sequenceOk after arrive (Unlock removed; readyWhen separate)")
	}
	wl := projectWorklistUnfiltered(cfg, domain, OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"administration"}})
	inst, ok := worklistInstance(worklistMustJob(t, wl, "intake"), truckID)
	if !ok {
		t.Fatal("missing intake instance")
	}
	if inst.Tasks["register"] != TaskStatusTodo {
		t.Fatalf("register = %q, want todo after arrive readyWhen", inst.Tasks["register"])
	}
	if inst.Tasks["weightCheck"] != TaskStatusUpcoming {
		t.Fatalf("weightCheck = %q, want upcoming until ≥1 lot (readyWhen)", inst.Tasks["weightCheck"])
	}
}

func TestHandleCommitHappyPath(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	h := &API{
		DomainLoader:  loader,
		TaskCommitter: c,
		Gate: func(w http.ResponseWriter, r *http.Request) (OperatorIdentity, bool) {
			return OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"administration"}}, true
		},
	}

	body := `{"taskPath":"intake/truckArrive","jobInstanceId":"","mint":{"kind":"startingNew"},"value":{"truckWeight":1000}}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/org/commit?stream=pv-recovery", strings.NewReader(body))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var wire map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &wire); err != nil {
		t.Fatal(err)
	}
	if wire["jobInstanceId"] != "261029-1" {
		t.Fatalf("jobInstanceId = %#v", wire["jobInstanceId"])
	}
	sid, _ := wire["submissionId"].(string)
	if sid == "" {
		t.Fatalf("submissionId missing: %#v", wire)
	}
	if _, has := wire["domain"]; has {
		t.Fatalf("Commit JSON must omit domain: %#v", wire["domain"])
	}
	wl, _ := wire["worklist"].(map[string]any)
	if wl == nil {
		t.Fatalf("Commit JSON missing worklist: %#v", wire)
	}

	domain, err := c.Domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if len(domain.Submissions) == 0 || domain.Submissions[0].Timestamp != sid {
		t.Fatalf("submissionId = %q domain.Submissions = %#v", sid, domain.Submissions)
	}
	truck := domain.Kind("truck")["261029-1"]
	if truck["truckWeight"] != 1000.0 {
		t.Fatalf("stored domain = %#v", domain)
	}
	if _, has := truck["workingDayId"]; has {
		t.Fatalf("truck must not stamp workingDayId: %#v", truck)
	}

	loadRec := httptest.NewRecorder()
	loadReq := httptest.NewRequest(http.MethodGet, "/api/org/domain?stream=pv-recovery&instance=261029-1", nil)
	h.ServeHTTP(loadRec, loadReq)
	if loadRec.Code != http.StatusOK {
		t.Fatalf("load status = %d", loadRec.Code)
	}
	var loadWire map[string]any
	if err := json.Unmarshal(loadRec.Body.Bytes(), &loadWire); err != nil {
		t.Fatal(err)
	}
	if _, has := loadWire["domain"]; has {
		t.Fatalf("Load JSON must omit domain after Commit")
	}
	if _, ok := loadWire["worklist"].(map[string]any); !ok {
		t.Fatalf("Load JSON missing worklist: %#v", loadWire)
	}
}

func TestHandleCommitRejectsWhenGateDenies(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	h := &API{
		TaskCommitter: c,
		Gate: func(w http.ResponseWriter, r *http.Request) (OperatorIdentity, bool) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return OperatorIdentity{}, false
		},
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/org/commit", strings.NewReader(`{}`))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", rec.Code)
	}
}

func asCommitError(err error, dest **CommitError) bool {
	if err == nil {
		return false
	}
	ce, ok := err.(*CommitError)
	if !ok {
		return false
	}
	*dest = ce
	return true
}

func setPlantClock(c *TaskCommitter, day time.Time) {
	c.Now = func() time.Time { return day }
}

func TestCommitNumbersTrucksPerPlantDay(t *testing.T) {
	c, domains, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	if got := commitTruckArrive(t, c); got != "261029-1" {
		t.Fatalf("first truck = %q", got)
	}
	if got := commitTruckArrive(t, c); got != "261029-2" {
		t.Fatalf("second truck = %q", got)
	}
	setPlantClock(c, time.Date(2026, 10, 30, 8, 0, 0, 0, time.UTC))
	if got := commitTruckArrive(t, c); got != "261030-1" {
		t.Fatalf("next day's first truck = %q, want the counter restarted", got)
	}
	stored, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int64{"2026-10-29": 2, "2026-10-30": 1}
	for bucket, n := range want {
		if stored.Counters["truck"][bucket] != n {
			t.Fatalf("truck counters = %#v, want %#v", stored.Counters["truck"], want)
		}
	}
}

func TestCommitNumbersLotsPerClientAndDay(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID, co1, da1 := plantIntakeTwoLots(t, c)
	if co1 != "CO-261029-1" || da1 != "DA-261029-1" {
		t.Fatalf("lots = %s, %s, want the first of each client on the day", co1, da1)
	}
	stored, err := c.Domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{co1, da1} {
		if stored.Kind("lot")[id]["clientProgressive"] != float64(1) {
			t.Fatalf("%s clientProgressive = %#v, want 1", id, stored.Kind("lot")[id]["clientProgressive"])
		}
	}

	second := registerLotValue()
	second["numeroFir"] = "FIR-3"
	second["truckWeightAfter"] = 300.0
	registered := plantCommitRegister(t, c, truckID, second)
	if _, ok := registered.Domain.Kind("lot")["CO-261029-2"]; !ok {
		t.Fatalf("lots = %#v, want CO-261029-2", registered.Domain.Kind("lot"))
	}

	setPlantClock(c, time.Date(2026, 10, 30, 8, 0, 0, 0, time.UTC))
	nextTruck := plantCommitArrive(t, c)
	nextDay := plantCommitRegister(t, c, nextTruck, registerLotValue())
	if _, ok := nextDay.Domain.Kind("lot")["CO-261030-1"]; !ok {
		t.Fatalf("lots = %#v, want CO-261030-1 on the next day", nextDay.Domain.Kind("lot"))
	}
}

func TestCommitNumbersContainersAcrossLots(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	lot1 := plantSeedOpenLotReadyForContainer(t, c)
	first := commitContainerReg(t, c, lot1, containerRegValue("polvereDiVetro", 40.0))
	if _, ok := first.Domain.Kind("container")["C-1"]; !ok {
		t.Fatalf("containers = %#v, want C-1", first.Domain.Kind("container"))
	}

	// A second truck's lot has its own open slot, but the container counter is plant-wide.
	truck2 := plantCommitArrive(t, c)
	reg := plantCommitRegister(t, c, truck2, registerLotValue())
	var lot2 string
	for id := range reg.Domain.Kind("lot") {
		if id != lot1 {
			lot2 = id
		}
	}
	_ = plantCommitStartLot(t, c, lot2)
	_ = plantCommitWeigh(t, c, lot2, lot2+".1", 11)
	_ = plantCommitWeigh(t, c, lot2, lot2+".2", 22)
	second := commitContainerReg(t, c, lot2, containerRegValue("plastica", 20.0))
	if _, ok := second.Domain.Kind("container")["C-2"]; !ok || len(second.Domain.Kind("container")) != 2 {
		t.Fatalf("containers = %#v, want C-1 and C-2", second.Domain.Kind("container"))
	}
}

func TestCommitFailureAfterNumberedMintConsumesNoNumber(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	intake := cfg.Jobs.Values["intake"].(Job)
	arrive, _ := TaskByID(intake.Tasks, "truckArrive")
	onSubmit := arrive["onSubmit"].(map[string]any)
	onSubmit["transform"] = append(onSubmit["transform"].([]any), map[string]any{
		"op": "patch", "entity": "truck", "id": `"missing"`, "set": map[string]any{"x": `"y"`},
	})

	c, domains, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	if err := c.Configs.Put(t.Context(), FeragameScope(), DefaultFixtureVersion, cfg); err != nil {
		t.Fatal(err)
	}
	_, err = c.Commit(t.Context(), FeragameScope(), adminOp(), CommitRequest{
		TaskPath: "intake/truckArrive", Value: truckArriveValue(), Mint: startingNewMint(),
	})
	if err == nil || !strings.Contains(err.Error(), "missing-id") {
		t.Fatalf("err = %v, want the patch of a missing id to fail the Commit", err)
	}
	stored, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil && !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if len(stored.Counters) != 0 || len(stored.Kind("truck")) != 0 {
		t.Fatalf("stored = counters %#v trucks %#v, want nothing written", stored.Counters, stored.Kind("truck"))
	}
}
