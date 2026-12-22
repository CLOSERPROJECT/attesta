package org

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLoadFeragameConfigFixtureRenamesJobsAndTasks(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Timezone != "Europe/Rome" {
		t.Fatalf("timezone = %q", cfg.Timezone)
	}
	roles := rolesAllowedForTask(cfg, "intake", "truckArrive")
	if len(roles) != 1 || roles[0] != "administration" {
		t.Fatalf("truckArrive rolesAllowed = %#v, want [administration]", roles)
	}
	if len(cfg.RoleDefs) != 3 {
		t.Fatalf("RoleDefs = %#v, want 3 authored roles", cfg.RoleDefs)
	}
	wantDefs := []RoleDef{
		{Slug: "administration", Name: "Administration", Palette: "blue"},
		{Slug: "logistic", Name: "Logistic", Palette: "cyan"},
		{Slug: "line", Name: "Line", Palette: "orange"},
	}
	for i, want := range wantDefs {
		if cfg.RoleDefs[i] != want {
			t.Fatalf("RoleDefs[%d] = %#v, want %#v", i, cfg.RoleDefs[i], want)
		}
	}
	if got := strings.Join(cfg.Roles, ","); got != "administration,logistic,line" {
		t.Fatalf("Roles = %v, want authored order", cfg.Roles)
	}

	if cfg.ID != "feragame-config" {
		t.Fatalf("id = %q", cfg.ID)
	}
	if cfg.Org != "feragame" {
		t.Fatalf("org = %q", cfg.Org)
	}
	if cfg.Version == "" {
		t.Fatalf("version = %q", cfg.Version)
	}
	if cfg.Catalogs == nil {
		t.Fatal("catalogs missing")
	}
	for _, key := range []string{"tareKinds", "materials", "clients", "progress", "idoneita"} {
		if cfg.Catalogs[key] == nil {
			t.Fatalf("catalogs.%s missing", key)
		}
		rows, ok := cfg.Catalogs[key].([]any)
		if !ok || len(rows) == 0 {
			t.Fatalf("catalogs.%s must be a non-empty list, got %#v", key, cfg.Catalogs[key])
		}
		row, _ := rows[0].(map[string]any)
		if row["key"] == nil || row["label"] == nil {
			t.Fatalf("catalogs.%s[0] missing key/label: %#v", key, row)
		}
	}
	tareRows, _ := cfg.Catalogs["tareKinds"].([]any)
	tare0, _ := tareRows[0].(map[string]any)
	if tare0["weight"] == nil {
		t.Fatalf("catalogs.tareKinds[0] missing weight: %#v", tare0)
	}
	if cfg.Catalogs["turni"] != nil {
		t.Fatal("catalogs.turni must be dropped")
	}
	entities := cfg.Domain.Entities
	_, hasWorkingDay := entities["workingDay"]
	_, hasShift := entities["shift"]
	if hasWorkingDay || hasShift {
		t.Fatalf("domain.entities must omit workingDay/shift: %#v", entities)
	}
	_, hasTruck := entities["truck"]
	_, hasLot := entities["lot"]
	if !hasTruck || !hasLot {
		t.Fatalf("domain.entities missing truck/lot: %#v", entities)
	}
	fields := entities["truck"].Fields
	for _, s := range fields {
		switch s {
		case "workingDayId", "date", "turno":
			t.Fatalf("truck.fields must omit calendar stamps, got %#v", fields)
		}
	}
	lotFieldList := entities["lot"].Fields
	hasStatus := false
	for _, s := range lotFieldList {
		if s == "status" {
			hasStatus = true
		}
		if s == "parked" {
			t.Fatalf("lot.fields must not include parked: %#v", lotFieldList)
		}
	}
	if !hasStatus {
		t.Fatalf("lot.fields = %#v, want status", lotFieldList)
	}
	if cfg.Jobs.Len() != 2 {
		t.Fatalf("jobs len = %d, keys=%v", cfg.Jobs.Len(), cfg.Jobs.Keys)
	}
	if got := cfg.Jobs.Keys; len(got) != 2 || got[0] != "intake" || got[1] != "lot_processing" {
		t.Fatalf("job order = %v, want [intake lot_processing]", got)
	}
	if _, ok := cfg.Jobs.Get("workingDay"); ok {
		t.Fatal("workingDay Job must be dropped")
	}
	if _, ok := cfg.Jobs.Get("line"); ok {
		t.Fatal("line Job must be renamed to lot_processing")
	}
	if _, ok := cfg.Jobs.Get("passport"); ok {
		t.Fatal("passport Job must be folded into lot_processing")
	}
	if cfg.DPP == nil || cfg.DPP.Subject.Entity != "lot" {
		t.Fatalf("passport.subject = %#v", cfg.DPP)
	}
	if strings.TrimSpace(cfg.DPP.Snapshot.Expr) == "" {
		t.Fatal("passport.snapshot.expr missing")
	}
	snap := cfg.DPP.Snapshot.Expr
	for _, rejected := range []string{"workingDay", "shift", "Giornata", "Turno"} {
		if strings.Contains(snap, rejected) {
			t.Fatalf("passport.snapshot must omit %q", rejected)
		}
	}

	intakeAny, ok := cfg.Jobs.Get("intake")
	if !ok {
		t.Fatal("missing intake")
	}
	intake, ok := intakeAny.(Job)
	if !ok {
		t.Fatalf("intake type %T", intakeAny)
	}
	if !intake.Repeatable || intake.Title != "Ingresso camion" || intake.StartLabel != "Nuovo camion" || intake.Color != "#ea580c" {
		t.Fatalf("intake = %#v", intake)
	}
	truckArrive, okArrive := TaskByID(intake.Tasks, "truckArrive")
	if !okArrive {
		t.Fatal("truckArrive missing")
	}
	if _, has := truckArrive["readyWhen"]; has {
		t.Fatalf("truckArrive must omit serialising readyWhen, got %#v", truckArrive["readyWhen"])
	}
	wantIntakeTasks := []string{"truckArrive", "register", "weightCheck"}
	if got := OrderedTaskIDs(intake.Tasks); strings.Join(got, ",") != strings.Join(wantIntakeTasks, ",") {
		t.Fatalf("intake tasks = %v", got)
	}
	if _, ok := TaskByID(intake.Tasks, "lots"); ok {
		t.Fatal("intake must not author lots Task group")
	}
	register, ok := TaskByID(intake.Tasks, "register")
	if !ok || !taskSubmitMany(register) {
		t.Fatalf("register leaf many = %#v", register)
	}
	if taskCommitNavigation(map[string]any(register)) != commitNavStay {
		t.Fatalf("register onCommit.navigation = %#v, want stay", register["onCommit"])
	}
	weightCheck, ok := TaskByID(intake.Tasks, "weightCheck")
	if !ok {
		t.Fatalf("weightCheck = %#v", weightCheck)
	}
	if rw, _ := weightCheck["readyWhen"].(string); !strings.Contains(rw, "lot") {
		t.Fatalf("weightCheck.readyWhen = %#v, want ≥1 lot gate", weightCheck["readyWhen"])
	}
	if rw, _ := weightCheck["readyWhen"].(string); strings.Contains(rw, "submissions") {
		t.Fatalf("weightCheck.readyWhen = %#v, want truck entity Domain (no submissions)", weightCheck["readyWhen"])
	}
	assertEmptyOnceOnlySchema(t, weightCheck, "intake/weightCheck")
	assertRecapPrimaryID(t, register, "intake/register", "Lotto")
	if rw, _ := register["readyWhen"].(string); strings.Contains(rw, "submissions") || !strings.Contains(rw, "fullyUnloaded") {
		t.Fatalf("register.readyWhen = %#v, want truck fullyUnloaded Domain gate", register["readyWhen"])
	}
	if got := doneWhenFromTask(taskPayload(register)); got != `$lookup($domain.truck, $instance.id).fullyUnloaded = true` {
		t.Fatalf("register.doneWhen = %#v, want truck fullyUnloaded", got)
	}
	hasFullyUnloaded := false
	for _, f := range fields {
		if f == "fullyUnloaded" {
			hasFullyUnloaded = true
			break
		}
	}
	if !hasFullyUnloaded {
		t.Fatalf("truck.fields = %#v, want fullyUnloaded", fields)
	}
	wcOnSubmit, _ := weightCheck["onSubmit"].(map[string]any)
	wcTransform, _ := wcOnSubmit["transform"].([]any)
	if len(wcTransform) == 0 {
		t.Fatal("weightCheck onSubmit.transform must patch truck fullyUnloaded")
	}
	for _, id := range wantIntakeTasks {
		task, _ := TaskByID(intake.Tasks, id)
		roles, _ := task["roles"].([]any)
		if len(roles) != 1 || roles[0] != "administration" {
			t.Fatalf("intake/%s roles = %#v, want [administration]", id, task["roles"])
		}
	}

	lpAny, ok := cfg.Jobs.Get("lot_processing")
	if !ok {
		t.Fatal("missing lot_processing")
	}
	lp := lpAny.(Job)
	if lp.Title != "Lavorazione lotto" {
		t.Fatalf("lot_processing.Title = %q, want Lavorazione lotto", lp.Title)
	}
	if lp.StartLabel != "Pesa bancali" {
		t.Fatalf("lot_processing.StartLabel = %q, want Pesa bancali", lp.StartLabel)
	}
	if lp.Color != "#0284c7" {
		t.Fatalf("lot_processing.Color = %q, want #0284c7", lp.Color)
	}
	if lp.SeedField != "lotId" {
		t.Fatalf("lot_processing.SeedField = %q, want lotId", lp.SeedField)
	}
	if !strings.Contains(lp.InstanceID, "pallet") || !strings.Contains(lp.InstanceID, "lotId") {
		t.Fatalf("lot_processing.InstanceID = %q, want pallet→lot lookup", lp.InstanceID)
	}
	if lp.StartsWhen != nil {
		t.Fatalf("lot_processing must not have startsWhen, got %#v", lp.StartsWhen)
	}
	wantLPTasks := []string{"weigh", "markProgress", "containerReg", "closeLot", "lock"}
	if got := OrderedTaskIDs(lp.Tasks); strings.Join(got, ",") != strings.Join(wantLPTasks, ",") {
		t.Fatalf("lot_processing tasks = %v", got)
	}
	for _, id := range []string{"openTurno", "closeTurno"} {
		if _, has := TaskByID(lp.Tasks, id); has {
			t.Fatalf("lot_processing must drop %s", id)
		}
	}
	for _, id := range wantLPTasks {
		task, ok := TaskByID(lp.Tasks, id)
		if !ok {
			t.Fatalf("lot_processing.%s must be a leaf, got %#v", id, task)
		}
		if _, has := task["unlockFrom"]; has {
			t.Fatalf("lot_processing.%s must omit unlockFrom, got %#v", id, task["unlockFrom"])
		}
	}
	lock, ok := TaskByID(lp.Tasks, "lock")
	if !ok || !taskOnSubmitDPP(map[string]any(lock)) {
		t.Fatalf("lock onSubmit.passport = %#v", lock)
	}
	if title, _ := lock["title"].(string); title != "Verifica dati ed emetti DPP" {
		t.Fatalf("lock title = %#v, want Verifica dati ed emetti DPP", lock["title"])
	}
	lockRW, _ := lock["readyWhen"].(string)
	if strings.Contains(lockRW, "select") || strings.Contains(lockRW, "passport") {
		t.Fatalf("lock readyWhen must not gate on passport/select: %q", lockRW)
	}
	if !strings.Contains(lockRW, "fullyProcessed") || !strings.Contains(lockRW, "locked") {
		t.Fatalf("lock readyWhen = %q, want fullyProcessed + not locked", lockRW)
	}
	lockRoles, _ := lock["roles"].([]any)
	if len(lockRoles) != 1 || lockRoles[0] != "administration" {
		t.Fatalf("lot_processing/lock roles = %#v, want [administration]", lock["roles"])
	}
	if taskSubmitMany(lock) {
		t.Fatalf("lock submit = %#v, want once (default)", lock["submit"])
	}
	if _, has := lock["onCommit"]; has {
		t.Fatalf("lot_processing/lock must omit onCommit (default advance), got %#v", lock["onCommit"])
	}
	assertEmptyOnceOnlySchema(t, lock, "lot_processing/lock")
	weighDW, ok := TaskByID(lp.Tasks, "weigh")
	if !ok {
		t.Fatal("weigh missing")
	}
	markDW, _ := TaskByID(lp.Tasks, "markProgress")
	containerDW, _ := TaskByID(lp.Tasks, "containerReg")
	for _, id := range []string{"weigh", "markProgress", "containerReg"} {
		task, _ := TaskByID(lp.Tasks, id)
		if !taskSubmitMany(task) {
			t.Fatalf("lot_processing.%s submit = %#v, want many", id, task["submit"])
		}
	}
	weighSet, ok := doneWhenFromTask(taskPayload(weighDW)).(map[string]any)
	if !ok || weighSet["entity"] != "pallet" || weighSet["where"] != "lotId = $instance.id" || weighSet["each"] != "$exists(weight)" {
		t.Fatalf("weigh.doneWhen = %#v, want pallet set-form weight", doneWhenFromTask(taskPayload(weighDW)))
	}
	markSet, ok := doneWhenFromTask(taskPayload(markDW)).(map[string]any)
	if !ok || markSet["entity"] != "pallet" || markSet["where"] != "lotId = $instance.id" || markSet["each"] != `progress = "done"` {
		t.Fatalf("markProgress.doneWhen = %#v, want pallet set-form progress", doneWhenFromTask(taskPayload(markDW)))
	}
	if got := doneWhenFromTask(taskPayload(containerDW)); got != `$lookup($domain.lot, $instance.id).status = "fullyProcessed"` {
		t.Fatalf("containerReg.doneWhen = %#v, want lot fullyProcessed", got)
	}
	closeLotTask, _ := TaskByID(lp.Tasks, "closeLot")
	if taskSubmitMany(closeLotTask) {
		t.Fatalf("closeLot submit = %#v, want once (lot closes once)", closeLotTask["submit"])
	}
	weigh, _ := TaskByID(lp.Tasks, "weigh")
	weighRoles, _ := weigh["roles"].([]any)
	if len(weighRoles) != 1 || weighRoles[0] != "logistic" {
		t.Fatalf("lot_processing/weigh roles = %#v, want [logistic]", weigh["roles"])
	}
	assertRecapPrimaryID(t, weigh, "lot_processing/weigh", "Bancale")
	weighRW, _ := weigh["readyWhen"].(string)
	if !strings.Contains(weighRW, `status = "open"`) || !strings.Contains(weighRW, "fullyProcessed") {
		t.Fatalf("weigh.readyWhen = %q, want open-lot / startable exclusivity", weighRW)
	}
	if !strings.Contains(weighRW, "$instance.id") || !strings.Contains(weighRW, `$referencing("lot", "truckId", $lot.truckId)`) {
		t.Fatalf("weigh.readyWhen = %q, want seed-bound $instance.id + per-truck $lot.truckId", weighRW)
	}
	if strings.Contains(weighRW, "$exists($instance.id)") {
		t.Fatalf("weigh.readyWhen = %q, want single-path Domain law (no dual $exists($instance.id) branch)", weighRW)
	}
	weighBR, _ := weigh["blockedReason"].(string)
	if !strings.Contains(weighBR, "Linea occupata") {
		t.Fatalf("weigh.blockedReason = %q, want Linea occupata", weighBR)
	}
	weighXF, _ := weigh["onSubmit"].(map[string]any)
	weighXFList, _ := weighXF["transform"].([]any)
	openedLot := false
	for _, op := range weighXFList {
		m, _ := op.(map[string]any)
		if m["op"] == "patch" && m["entity"] == "lot" {
			openedLot = true
		}
	}
	if !openedLot {
		t.Fatalf("weigh transform must patch lot status open, got %#v", weighXFList)
	}
	markProgress, _ := TaskByID(lp.Tasks, "markProgress")
	markRoles, _ := markProgress["roles"].([]any)
	if len(markRoles) != 1 || markRoles[0] != "line" {
		t.Fatalf("lot_processing/markProgress roles = %#v, want [line]", markProgress["roles"])
	}
	assertRecapPrimaryID(t, markProgress, "lot_processing/markProgress", "Bancale")
	readyWhen, _ := markProgress["readyWhen"].(string)
	if !strings.Contains(readyWhen, "$exists(weight)") {
		t.Fatalf("markProgress.readyWhen must weigh-gate: %q", readyWhen)
	}
	if !strings.Contains(readyWhen, `status = "open"`) {
		t.Fatalf("markProgress.readyWhen = %q, want open-lot gate", readyWhen)
	}
	containerReg, _ := TaskByID(lp.Tasks, "containerReg")
	containerRoles, _ := containerReg["roles"].([]any)
	if len(containerRoles) != 1 || containerRoles[0] != "logistic" {
		t.Fatalf("lot_processing/containerReg roles = %#v, want [logistic]", containerReg["roles"])
	}
	assertRecapPrimaryID(t, containerReg, "lot_processing/containerReg", "Contenitore")
	if reads, _ := containerReg["reads"].(map[string]any); reads != nil {
		if _, has := reads["lots"]; has {
			t.Fatal("containerReg.reads.lots must be removed")
		}
	}
	if enums, _ := containerReg["enumReads"].(map[string]any); enums != nil {
		if _, has := enums["sourceLotId"]; has {
			t.Fatal("enumReads.sourceLotId must be removed")
		}
	}
	schema, _ := containerReg["schema"].(map[string]any)
	props, _ := schema["properties"].(map[string]any)
	if _, has := props["polvereDiVetro"]; has {
		t.Fatal("containerReg schema must not use material arrays")
	}
	if _, has := props["material"]; !has {
		t.Fatal("containerReg schema must expose flat material")
	}
	derived, _ := containerReg["derived"].(map[string]any)
	if _, has := derived["continuesContainerId"]; !has {
		t.Fatal("containerReg.derived.continuesContainerId missing")
	}
	chrome, _ := containerReg["chrome"].(map[string]any)
	prior, _ := chrome["priorWeight"].(map[string]any)
	if prior == nil || prior["hideIfNull"] != true {
		t.Fatalf("containerReg.chrome.priorWeight hideIfNull = %#v", prior)
	}
	transform, _ := containerReg["onSubmit"].(map[string]any)
	rawOps, _ := transform["transform"].([]any)
	var sawInstanceBind bool
	for _, raw := range rawOps {
		op, _ := raw.(map[string]any)
		set, _ := op["set"].(map[string]any)
		if status, ok := set["status"].(string); ok && strings.Contains(status, "fullyProcessed") {
			t.Fatal("containerReg must not write fullyProcessed")
		}
		if op["op"] == "bind" {
			expr, _ := op["expr"].(string)
			if strings.Contains(expr, `"sourceLotId": $instance.id`) {
				sawInstanceBind = true
			}
		}
	}
	if !sawInstanceBind {
		t.Fatal("containerReg bind must set sourceLotId from $instance.id")
	}
	closeLot, _ := TaskByID(lp.Tasks, "closeLot")
	closeRoles, _ := closeLot["roles"].([]any)
	if len(closeRoles) != 1 || closeRoles[0] != "logistic" {
		t.Fatalf("lot_processing/closeLot roles = %#v, want [logistic]", closeLot["roles"])
	}
	assertEmptyOnceOnlySchema(t, closeLot, "lot_processing/closeLot")
	closeRW, _ := closeLot["readyWhen"].(string)
	if !strings.Contains(closeRW, "$exists(weight)") || !strings.Contains(closeRW, `progress = "done"`) {
		t.Fatalf("closeLot.readyWhen = %q, want weighed+done gate", closeRW)
	}
	if _, has := TaskByID(lp.Tasks, "loadedExtracted"); has {
		t.Fatal("loadedExtracted must not be on the live lot_processing Task list")
	}
	if _, has := TaskByID(lp.Tasks, "palletWeight"); has {
		t.Fatal("palletWeight group must not remain on lot_processing")
	}
	if _, has := TaskByID(lp.Tasks, "lineLoad"); has {
		t.Fatal("lineLoad group must not remain on lot_processing")
	}

	if cfg.Stream == nil || cfg.Stream.Key != "pv-recovery" || cfg.Stream.Instance.Job != "intake" {
		t.Fatalf("stream = %#v, want pv-recovery/intake", cfg.Stream)
	}
	if cfg.Stream.CategorySlug != "recycling-and-recovery" || cfg.Stream.SubCategorySlug != "photovoltaic-panels" {
		t.Fatalf("stream category = %#v", cfg.Stream)
	}
	if len(cfg.Stream.Steps) != 2 || cfg.Stream.Steps[1].Each == nil || *cfg.Stream.Steps[1].Each != (StreamEach{Kind: "lot"}) || cfg.Stream.Instance.Entity != "truck" {
		t.Fatalf("stream.steps = %#v", cfg.Stream.Steps)
	}

	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	// stream.steps is authored; Job tree must speak jobs/tasks (not substeps).
	for _, rejected := range []string{`"substeps"`, `"stepId"`, `"substepId"`, `/api/runs`, `RunStore`, `LoadRunPort`} {
		if strings.Contains(body, rejected) {
			t.Fatalf("serialized config still contains rejected token %q", rejected)
		}
	}
	if !strings.Contains(body, `"jobs"`) || !strings.Contains(body, `"tasks"`) {
		t.Fatalf("serialized config missing jobs/tasks: %s", body[:min(200, len(body))])
	}
}

// Empty once-only schema: chrome / passport / transform only — no Submission facts.
func assertEmptyOnceOnlySchema(t *testing.T, task map[string]any, path string) {
	t.Helper()
	schema, _ := task["schema"].(map[string]any)
	props, _ := schema["properties"].(map[string]any)
	if schema == nil || schema["type"] != "object" || props == nil || len(props) != 0 {
		t.Fatalf("%s schema = %#v, want {type: object, properties: {}}", path, schema)
	}
}

// Entity-mode recap primary column: field id titled with the plant noun.
func assertRecapPrimaryID(t *testing.T, task map[string]any, path, wantTitle string) {
	t.Helper()
	recap, _ := task["recap"].(map[string]any)
	cols, _ := recap["columns"].([]any)
	if len(cols) == 0 {
		t.Fatalf("%s recap.columns empty", path)
	}
	col0, _ := cols[0].(map[string]any)
	if col0["field"] != "id" || col0["title"] != wantTitle {
		t.Fatalf("%s recap primary = %#v, want field id title %q", path, col0, wantTitle)
	}
	if _, has := col0["labelsFrom"]; has {
		t.Fatalf("%s recap id column must omit labelsFrom: %#v", path, col0)
	}
}

func TestLoadSecondStreamConfigFixture(t *testing.T) {
	cfg, err := LoadSecondStreamConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Stream == nil || cfg.Stream.Key != "other" {
		t.Fatalf("stream = %#v, want key other", cfg.Stream)
	}
	if cfg.Org != "second-org" {
		t.Fatalf("org = %q", cfg.Org)
	}
	if cfg.Timezone != "Europe/Rome" {
		t.Fatalf("timezone = %q", cfg.Timezone)
	}
	if _, ok := cfg.Jobs.Get("work"); !ok {
		t.Fatal("missing work job")
	}
}

// Fail closed: path / readyWhen / Worklist engines must stay generic — no plant Task id branches.
func TestEngineSourcesOmitPlantTaskIDBranches(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	dir := filepath.Dir(thisFile)
	for _, name := range []string{"path_availability.go", "ready_when.go", "worklist.go", "tasks.go"} {
		body, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		src := string(body)
		for _, token := range []string{`"markProgress"`, `"feragame"`, `"startLot"`, `"lot_processing"`, `"truckArrive"`} {
			if strings.Contains(src, token) {
				t.Fatalf("%s must not hard-code plant token %s", name, token)
			}
		}
	}
}

func TestSeedFixtureConfigStoreSetsActiveVersion(t *testing.T) {
	store := NewMemoryConfigStore()
	cfg, err := SeedFixtureConfigStore(store)
	if err != nil {
		t.Fatal(err)
	}
	version, err := store.ActiveVersion(t.Context(), mustScope(t, cfg))
	if err != nil {
		t.Fatal(err)
	}
	if version != fixtureVersion(t) {
		t.Fatalf("active = %q", version)
	}
	got, err := store.Get(t.Context(), mustScope(t, cfg), version)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "feragame-config" {
		t.Fatalf("got id = %q", got.ID)
	}
}

func TestParseOrgConfigYAMLRejectsUnknownKeys(t *testing.T) {
	const job = "steps:\n  j:\n    repeatable: true\n    instanceId: $.id\n    label: $.id\n    substeps:\n      - id: t1\n"
	cases := map[string]struct{ yaml, want string }{
		"root": {"id: x\nbogus: 1\n" + job, `unknown key "bogus" at config root (line 2)`},
		"job":  {"id: x\nsteps:\n  j:\n    repeatable: true\n    instanceId: $.id\n    label: $.id\n    colour: red\n    substeps:\n      - id: t1\n", `unknown key "colour" at jobs.j (line 7)`},
	}
	for name, tc := range cases {
		_, err := ParseOrgConfigYAML([]byte(tc.yaml))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: err = %v, want %q", name, err, tc.want)
		}
	}
}

func TestDPPIdentityYAMLKeysParse(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	id := cfg.DPP.Identity
	if id.ProductName != `"Carico Feragame"` {
		t.Fatalf("productName = %#v", id.ProductName)
	}
	if id.GTIN == nil || id.Lot == nil || id.Serial == nil {
		t.Fatalf("identity = %#v", id)
	}
}

func TestLintTaskKeys(t *testing.T) {
	for name, cfg := range map[string]func() (OrgConfig, error){
		"feragame":      LoadFeragameConfigFixture,
		"second-stream": LoadSecondStreamConfigFixture,
		"parked":        func() (OrgConfig, error) { return configWithParkedLoadedExtracted(t), nil },
	} {
		c, err := cfg()
		if err != nil {
			t.Fatal(err)
		}
		if err := LintTaskKeys(c); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}

	bad, err := LoadSecondStreamConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	jobVal, _ := bad.Jobs.Get(bad.Jobs.Keys[0])
	job, _ := AsJob(jobVal)
	job.Tasks[0]["onSubmitt"] = map[string]any{}
	bad.Jobs.Set(bad.Jobs.Keys[0], job)
	if err := LintTaskKeys(bad); err == nil || !strings.Contains(err.Error(), `unknown key "onSubmitt"`) {
		t.Fatalf("err = %v", err)
	}
}

func fixtureVersion(t *testing.T) string {
	t.Helper()
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Version
}

func TestFixtureVersionFollowsContent(t *testing.T) {
	parse := func(raw []byte) OrgConfig {
		t.Helper()
		cfg, err := ParseOrgConfigYAML(raw)
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	authored := parse(feragameConfigYAML)
	edited := parse(bytes.Replace(feragameConfigYAML, []byte("Pesa camion in ingresso"), []byte("Pesa il camion"), 1))
	if again := parse(feragameConfigYAML); again.Version != authored.Version {
		t.Fatalf("same file, versions %q and %q", authored.Version, again.Version)
	}
	if edited.Version == authored.Version {
		t.Fatalf("edited file kept version %q", authored.Version)
	}

	store := NewMemoryConfigStore()
	scope := FeragameScope()
	for _, cfg := range []OrgConfig{authored, authored, edited, authored} {
		mustPutActiveVersion(t, store, scope, cfg.Version, cfg)
	}
	if _, err := store.Get(t.Context(), scope, edited.Version); err != nil {
		t.Fatalf("an older version must stay stored: %v", err)
	}
}
