package org

import (
	"context"
	"testing"
	"time"
)

func actNowDualRoleCfg() OrgConfig {
	cfg := streamWorklistCfg()
	intake := cfg.Jobs.Values["intake"].(Job)
	intake.Tasks = []TaskConfig{
		{"id": "arrive", "roles": []any{"ops"}, "submit": "once"},
		{"id": "audit", "roles": []any{"audit"}, "submit": "once"},
		{"id": "check", "roles": []any{"ops"}, "submit": "once"},
	}
	cfg.Jobs.Values["intake"] = intake
	lp := cfg.Jobs.Values["lot_processing"].(Job)
	lp.Tasks = []TaskConfig{
		{
			"id": "start", "roles": []any{"ops"},
			"readyWhen": `$count($domain.lot.*[truckId = $stream.id and $not(status = "open")]) >= 1`,
		},
		{"id": "weigh", "roles": []any{"ops"}, "submit": "many", "doneWhen": "false"},
		{"id": "close", "roles": []any{"ops"}, "submit": "once"},
	}
	cfg.Jobs.Values["lot_processing"] = lp
	return cfg
}

func TestProjectActNowEmptyDomain(t *testing.T) {
	cfg := actNowDualRoleCfg()
	op := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	got := ProjectActNow(cfg, EmptyDomain(), op)
	if len(got.Cards) != 0 {
		t.Fatalf("cards = %#v, want none", got.Cards)
	}
}

func TestProjectActNowNoStream(t *testing.T) {
	cfg := actNowDualRoleCfg()
	cfg.Stream = nil
	op := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	domain := EmptyDomain()
	domain.JobInstances = []JobInstance{{JobID: "intake", ID: "T1", Label: "T1"}}
	got := ProjectActNow(cfg, domain, op)
	if len(got.Cards) != 0 {
		t.Fatalf("cards = %#v, want none", got.Cards)
	}
}

func TestProjectActNowOperatorRoleBoardAndForYouOldestOrder(t *testing.T) {
	cfg := actNowDualRoleCfg()
	ops := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	audit := OperatorIdentity{UserID: "a", Org: "synth", Roles: []string{"audit"}}
	other := OperatorIdentity{UserID: "x", Org: "synth", Roles: []string{"other"}}

	domain := EmptyDomain()
	domain.Entities = map[string]EntityMap{
		"lot": {
			"L1": {"truckId": "T1", "status": "registered"},
		},
	}
	domain.EntityMeta = map[string]map[string]EntityMeta{
		"truck": {
			"T1": {CreatedAt: time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)},
			"T2": {CreatedAt: time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC)},
			// T3 missing CreatedAt → after stamped peers in the same for-you bucket.
		},
	}
	domain.JobInstances = []JobInstance{
		{JobID: "intake", ID: "T1", Label: "Truck 1"},
		{JobID: "intake", ID: "T2", Label: "Truck 2"},
		{JobID: "intake", ID: "T3", Label: "Truck 3"},
	}
	domain.Submissions = []Submission{
		{
			JobID: "intake", TaskID: "arrive", JobInstanceID: "T1",
			Timestamp: "2026-11-19T12:00:00Z", UserID: "u", Facts: map[string]any{},
		},
		{
			JobID: "intake", TaskID: "arrive", JobInstanceID: "T2",
			Timestamp: "2026-11-19T10:00:00Z", UserID: "u", Facts: map[string]any{},
		},
		// T3 ops work finished → empty Items; still emits, sorts after for-you cards.
		{
			JobID: "intake", TaskID: "arrive", JobInstanceID: "T3",
			Timestamp: "2026-11-19T09:00:00Z", UserID: "u", Facts: map[string]any{},
		},
		{
			JobID: "intake", TaskID: "check", JobInstanceID: "T3",
			Timestamp: "2026-11-19T09:30:00Z", UserID: "u", Facts: map[string]any{},
		},
	}

	opsBoard := ProjectActNow(cfg, domain, ops)
	if len(opsBoard.Cards) != 3 {
		t.Fatalf("ops cards = %#v, want 3", opsBoard.Cards)
	}
	if opsBoard.Cards[0].InstanceID != "T2" {
		t.Fatalf("first = %#v, want T2 (actionable, oldest CreatedAt)", opsBoard.Cards[0])
	}
	if opsBoard.Cards[1].InstanceID != "T1" {
		t.Fatalf("second = %#v, want T1 (actionable, newer CreatedAt)", opsBoard.Cards[1])
	}
	if opsBoard.Cards[2].InstanceID != "T3" || len(opsBoard.Cards[2].Items) != 0 {
		t.Fatalf("third = %#v, want T3 empty Items after for-you", opsBoard.Cards[2])
	}
	for _, card := range opsBoard.Cards {
		if card.Label != "truck" {
			t.Fatalf("Label = %q, want anchor kind One fallback", card.Label)
		}
	}
	t1 := opsBoard.Cards[1]
	if t1.MemberCount != 1 || t1.MemberNoun != "lot" {
		t.Fatalf("T1 members = %d %q, want 1 lot", t1.MemberCount, t1.MemberNoun)
	}
	t2 := opsBoard.Cards[0]
	if t2.MemberCount != 0 || t2.MemberNoun != "lot" {
		t.Fatalf("T2 members = %d %q, want 0 lot (Other)", t2.MemberCount, t2.MemberNoun)
	}
	if hasActNowItem(t1.Items, "intake", "arrive", "T1") {
		t.Fatalf("arrive done must not appear: %#v", t1.Items)
	}
	if !hasActNowItem(t1.Items, "intake", "check", "T1") {
		t.Fatalf("ops todo missing check@T1: %#v", t1.Items)
	}
	if hasActNowItem(t1.Items, "intake", "audit", "T1") {
		t.Fatalf("ops must not see audit role leaf: %#v", t1.Items)
	}
	start := findActNowItem(t1.Items, "lot_processing", "start", "")
	if start == nil {
		t.Fatalf("ops missing provisional start on T1: %#v", t1.Items)
	}
	if start.Kind != "start" || start.JobInstanceID != "" || !start.Actionable {
		t.Fatalf("start item = %#v", start)
	}
	check := findActNowItem(t1.Items, "intake", "check", "T1")
	if check == nil || check.Kind != "todo" || !check.Actionable {
		t.Fatalf("check item = %#v", check)
	}
	if hasActNowItem(t1.Items, "intake", "arrive", "") {
		t.Fatalf("anchor start must not appear on instance card: %#v", t1.Items)
	}

	auditBoard := ProjectActNow(cfg, domain, audit)
	if len(auditBoard.Cards) != 3 {
		t.Fatalf("audit cards = %#v, want 3 (always emit; audit leaf ready on each)", auditBoard.Cards)
	}
	if got := []string{auditBoard.Cards[0].InstanceID, auditBoard.Cards[1].InstanceID, auditBoard.Cards[2].InstanceID}; got[0] != "T2" || got[1] != "T1" || got[2] != "T3" {
		t.Fatalf("audit order = %v, want [T2 T1 T3] by CreatedAt (all for-you)", got)
	}
	for _, card := range auditBoard.Cards {
		if !hasActNowItem(card.Items, "intake", "audit", card.InstanceID) {
			t.Fatalf("audit missing audit@%s: %#v", card.InstanceID, card.Items)
		}
		if hasActNowItem(card.Items, "intake", "check", card.InstanceID) {
			t.Fatalf("audit must not see ops check: %#v", card.Items)
		}
		if hasActNowItem(card.Items, "lot_processing", "start", "") {
			t.Fatalf("audit must not see ops start: %#v", card.Items)
		}
	}

	otherBoard := ProjectActNow(cfg, domain, other)
	if len(otherBoard.Cards) != 3 {
		t.Fatalf("other-role cards = %#v, want 3 (always emit, empty Items)", otherBoard.Cards)
	}
	if got := []string{otherBoard.Cards[0].InstanceID, otherBoard.Cards[1].InstanceID, otherBoard.Cards[2].InstanceID}; got[0] != "T2" || got[1] != "T1" || got[2] != "T3" {
		t.Fatalf("other-role order = %v, want [T2 T1 T3] by CreatedAt", got)
	}
	for _, card := range otherBoard.Cards {
		if len(card.Items) != 0 {
			t.Fatalf("other-role Items = %#v, want empty", card.Items)
		}
	}
}

func TestProjectActNowObserverReadOnlyReady(t *testing.T) {
	cfg := actNowDualRoleCfg()
	observer := OperatorIdentity{UserID: "admin", Org: "synth", RoleBlind: true}
	ops := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	emptyRoles := OperatorIdentity{UserID: "noroles", Org: "synth", Roles: nil}

	domain := EmptyDomain()
	domain.Entities = map[string]EntityMap{
		"lot": {"L1": {"truckId": "T1", "status": "registered"}},
	}
	domain.JobInstances = []JobInstance{
		{JobID: "intake", ID: "T1", Label: "Truck 1"},
	}
	domain.Submissions = []Submission{
		{
			JobID: "intake", TaskID: "arrive", JobInstanceID: "T1",
			Timestamp: "2026-11-19T12:00:00Z", UserID: "u", Facts: map[string]any{},
		},
	}

	opsBoard := ProjectActNow(cfg, domain, ops)
	obsBoard := ProjectActNow(cfg, domain, observer)
	if len(obsBoard.Cards) != 1 {
		t.Fatalf("observer cards = %#v, want 1", obsBoard.Cards)
	}
	items := obsBoard.Cards[0].Items
	if len(items) == 0 {
		t.Fatal("observer items empty")
	}
	for _, it := range items {
		if it.Actionable {
			t.Fatalf("observer item must not be actionable: %#v", it)
		}
	}
	// audit is active for ops (wrong role) but still ready → observer lists it.
	if findActNowItem(opsBoard.Cards[0].Items, "intake", "audit", "T1") != nil {
		t.Fatal("ops must not collect audit as actionable")
	}
	audit := findActNowItem(items, "intake", "audit", "T1")
	if audit == nil || audit.Kind != "todo" {
		t.Fatalf("observer missing ready audit: %#v", items)
	}
	check := findActNowItem(items, "intake", "check", "T1")
	if check == nil {
		t.Fatalf("observer missing ready check: %#v", items)
	}
	start := findActNowItem(items, "lot_processing", "start", "")
	if start == nil || start.Kind != "start" || start.Actionable {
		t.Fatalf("observer start = %#v", start)
	}
	if findActNowItem(items, "intake", "arrive", "") != nil {
		t.Fatalf("observer must keep anchor canStart false: %#v", items)
	}
	// Empty Roles without RoleBlind still always-emits open anchors (empty Items).
	emptyBoard := ProjectActNow(cfg, domain, emptyRoles)
	if len(emptyBoard.Cards) != 1 || emptyBoard.Cards[0].InstanceID != "T1" {
		t.Fatalf("empty-roles (non-blind) cards = %#v, want 1 for T1", emptyBoard.Cards)
	}
	if len(emptyBoard.Cards[0].Items) != 0 {
		t.Fatalf("empty-roles Items = %#v, want empty", emptyBoard.Cards[0].Items)
	}
}

func TestProjectActNowFeragameRoleBoards(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	seedConfigAndMatrix(t, domains, configs, nil)
	version, err := configs.ActiveVersion(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := configs.Get(t.Context(), FeragameScope(), version)
	if err != nil {
		t.Fatal(err)
	}
	open, err := domains.GetOpen(context.Background(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}

	admin := ProjectActNow(cfg, open, OperatorIdentity{
		UserID: "administration", Org: "feragame", Roles: []string{"administration"},
	})
	logistic := ProjectActNow(cfg, open, OperatorIdentity{
		UserID: "logistic", Org: "feragame", Roles: []string{"logistic"},
	})
	line := ProjectActNow(cfg, open, OperatorIdentity{
		UserID: "line", Org: "feragame", Roles: []string{"line"},
	})
	observer := ProjectActNow(cfg, open, OperatorIdentity{
		UserID: "platform", Org: "feragame", RoleBlind: true,
	})

	for _, card := range admin.Cards {
		if card.Label != "Camion" {
			t.Fatalf("feragame Label = %q, want Camion", card.Label)
		}
		wantNoun := "lotti"
		if card.MemberCount == 1 {
			wantNoun = "lotto"
		}
		if card.MemberNoun != wantNoun {
			t.Fatalf("feragame members = %d %q, want %q", card.MemberCount, card.MemberNoun, wantNoun)
		}
	}
	if !actNowHas(admin, "intake", "weightCheck", SeedTruckBID) {
		t.Fatalf("administration missing weightCheck@%s: %#v", SeedTruckBID, admin)
	}
	if actNowHas(admin, "intake", "weightCheck", SeedTruckID) {
		t.Fatalf("truck A weightCheck must be done: %#v", admin)
	}
	if actNowHas(admin, "lot_processing", "weigh", SeedLoadDAID) {
		t.Fatalf("administration must not see weigh: %#v", admin)
	}
	if actNowHas(logistic, "intake", "weightCheck", SeedTruckBID) {
		t.Fatalf("logistic must not see weightCheck: %#v", logistic)
	}
	if !actNowHas(logistic, "lot_processing", "weigh", SeedLoadDAID) {
		t.Fatalf("logistic missing weigh@%s: %#v", SeedLoadDAID, logistic)
	}
	if actNowHas(line, "lot_processing", "weigh", SeedLoadDAID) {
		t.Fatalf("line must not see weigh: %#v", line)
	}
	if len(observer.Cards) == 0 {
		t.Fatal("observer board empty")
	}
	for _, card := range observer.Cards {
		for _, it := range card.Items {
			if it.Actionable {
				t.Fatalf("observer actionable: %#v", it)
			}
		}
	}
	if !actNowHas(observer, "lot_processing", "weigh", SeedLoadDAID) {
		t.Fatalf("observer missing ready weigh: %#v", observer)
	}
	if !actNowHas(observer, "intake", "weightCheck", SeedTruckBID) {
		t.Fatalf("observer missing ready weightCheck: %#v", observer)
	}
}

func TestProjectActNowOmitsClosedFromOpenDomain(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	seedConfigAndMatrix(t, domains, configs, nil)
	closedTruck := finishFeragameTruck(t, domains, configs)

	version, err := configs.ActiveVersion(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := configs.Get(t.Context(), FeragameScope(), version)
	if err != nil {
		t.Fatal(err)
	}
	open, err := domains.GetOpen(context.Background(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	for _, inst := range open.JobInstances {
		if inst.ID == closedTruck {
			t.Fatalf("GetOpen still has closed truck %s", closedTruck)
		}
	}

	board := ProjectActNow(cfg, open, OperatorIdentity{
		UserID: "administration", Org: "feragame", Roles: []string{"administration"},
	})
	for _, card := range board.Cards {
		if card.InstanceID == closedTruck {
			t.Fatalf("closed instance in Act now: %#v", board.Cards)
		}
	}
	if !actNowHas(board, "intake", "weightCheck", SeedTruckBID) {
		t.Fatalf("open seed work missing after close: %#v", board)
	}
}

func hasActNowItem(items []ActNowItem, jobID, taskID, jobInstanceID string) bool {
	return findActNowItem(items, jobID, taskID, jobInstanceID) != nil
}

func findActNowItem(items []ActNowItem, jobID, taskID, jobInstanceID string) *ActNowItem {
	for i := range items {
		if items[i].JobID == jobID && items[i].TaskID == taskID && items[i].JobInstanceID == jobInstanceID {
			return &items[i]
		}
	}
	return nil
}

func actNowHas(board ActNow, jobID, taskID, jobInstanceID string) bool {
	for _, card := range board.Cards {
		if hasActNowItem(card.Items, jobID, taskID, jobInstanceID) {
			return true
		}
	}
	return false
}

// spyDomainStore counts which half of the stream page a presenter reads: the Open
// Domain (Act now) or entity lists over closed records (History).
type spyDomainStore struct {
	DomainStore
	opens, lists int
}

func (s *spyDomainStore) GetOpen(ctx context.Context, scope Scope) (Domain, error) {
	s.opens++
	return s.DomainStore.GetOpen(ctx, scope)
}

func (s *spyDomainStore) ListEntitiesByCreatedAt(ctx context.Context, scope Scope, kind string, from, to time.Time) (EntityMap, map[string]EntityMeta, error) {
	s.lists++
	return s.DomainStore.ListEntitiesByCreatedAt(ctx, scope, kind, from, to)
}

func (s *spyDomainStore) ListEntitiesNewest(ctx context.Context, scope Scope, kind string, after EntityCursor, limit int) (EntityMap, map[string]EntityMeta, error) {
	s.lists++
	return s.DomainStore.ListEntitiesNewest(ctx, scope, kind, after, limit)
}

func (s *spyDomainStore) ListEntitiesByKind(ctx context.Context, scope Scope, kind string) (EntityMap, map[string]EntityMeta, error) {
	s.lists++
	return s.DomainStore.ListEntitiesByKind(ctx, scope, kind)
}

func (s *spyDomainStore) ListEntitiesByRef(ctx context.Context, scope Scope, kind, field string, ids []string) (EntityMap, map[string]EntityMeta, error) {
	s.lists++
	return s.DomainStore.ListEntitiesByRef(ctx, scope, kind, field, ids)
}

func feragameSpy(t *testing.T) (*spyDomainStore, OrgConfig) {
	t.Helper()
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	seedConfigAndMatrix(t, domains, configs, nil)
	version, err := configs.ActiveVersion(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := configs.Get(t.Context(), FeragameScope(), version)
	if err != nil {
		t.Fatal(err)
	}
	return &spyDomainStore{DomainStore: domains}, cfg
}

func TestPresentActNowReadsOnlyOpenDomain(t *testing.T) {
	store, cfg := feragameSpy(t)
	got, err := PresentActNow(t.Context(), store, cfg, FeragameScope(), OperatorIdentity{
		Org: "feragame", Roles: []string{"administration"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if store.opens != 1 || store.lists != 0 {
		t.Fatalf("GetOpen calls = %d, entity list calls = %d, want 1 and 0", store.opens, store.lists)
	}
	if !actNowHas(got, "intake", "weightCheck", SeedTruckBID) {
		t.Fatalf("ActNow missing weightCheck@%s: %#v", SeedTruckBID, got)
	}

	empty, err := PresentActNow(t.Context(), nil, OrgConfig{}, Scope{}, OperatorIdentity{})
	if err != nil || len(empty.Cards) != 0 {
		t.Fatalf("nil store = %#v err=%v, want empty", empty, err)
	}
	unknown, err := PresentActNow(t.Context(), NewMemoryDomainStore(), cfg, Scope{Org: "nobody", Stream: "none"}, OperatorIdentity{})
	if err != nil || len(unknown.Cards) != 0 {
		t.Fatalf("scope without a Domain = %#v err=%v, want empty", unknown, err)
	}
}
