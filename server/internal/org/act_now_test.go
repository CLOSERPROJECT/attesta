package org

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"
)

func actNowDualRoleCfg() OrgConfig {
	cfg := streamWorklistCfg()
	intake := cfg.Jobs.Values["intake"].(Job)
	intake.Tasks = []TaskConfig{
		{"id": "arrive", "roles": []any{"ops"}, "submit": "once", "title": "Arrivo"},
		{"id": "audit", "roles": []any{"audit"}, "submit": "once", "title": "Verifica"},
		{"id": "check", "roles": []any{"ops"}, "submit": "once", "title": "Controllo"},
	}
	cfg.Jobs.Values["intake"] = intake
	lp := cfg.Jobs.Values["lot_processing"].(Job)
	lp.Tasks = []TaskConfig{
		{
			"id": "start", "roles": []any{"ops"}, "title": "Apri lotto",
			"readyWhen": `$count($domain.lot.*[truckId = $stream.id and $not(status = "open")]) >= 1`,
		},
		{"id": "weigh", "roles": []any{"ops"}, "submit": "many", "doneWhen": "false", "title": "Pesa"},
		{"id": "close", "roles": []any{"ops"}, "submit": "once", "title": "Chiudi"},
	}
	cfg.Jobs.Values["lot_processing"] = lp
	return cfg
}

// actNowCardCfg adds the card (measures, chips, progress) to the dual-role stream.
func actNowCardCfg() OrgConfig {
	cfg := actNowDualRoleCfg()
	hist := validHistoryCfg()
	cfg.Domain, cfg.Catalogs, cfg.Stream.Measures, cfg.Stream.Card = hist.Domain, hist.Catalogs, hist.Stream.Measures, hist.Stream.Card
	cfg.Domain.Entities["lot"] = EntityKindSpec{
		Label:  &EntityLabel{One: "lotto", Other: "lotti"},
		Refs:   map[string]string{"truckId": "truck"},
		Fields: []string{"locked", "netWeight", "palletCount", "status"},
	}
	cfg.Domain.Entities["truck"] = EntityKindSpec{Label: &EntityLabel{One: "Camion", Other: "Camion"}, Fields: []string{}}
	return cfg
}

var (
	actOps    = OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}
	actAudit  = OperatorIdentity{UserID: "a", Org: "synth", Roles: []string{"audit"}}
	actOther  = OperatorIdentity{UserID: "x", Org: "synth", Roles: []string{"other"}}
	actViewer = OperatorIdentity{UserID: "admin", Org: "synth", RoleBlind: true}
)

func actNowDomain(trucks ...string) Domain {
	d := EmptyDomain()
	for _, id := range trucks {
		d.JobInstances = append(d.JobInstances, JobInstance{JobID: "intake", ID: id, Label: id})
	}
	return d
}

func addLots(d *Domain, truck string, lots map[string]map[string]any) {
	if d.Entities["lot"] == nil {
		d.Entities["lot"] = EntityMap{}
	}
	for id, facts := range lots {
		facts["truckId"] = truck
		d.Entities["lot"][id] = facts
	}
}

func addSubs(d *Domain, jobID, instanceID string, tasks ...string) {
	for _, task := range tasks {
		d.Submissions = append(d.Submissions, sub(jobID, task, instanceID))
	}
}

func addLotJobs(d *Domain, ids ...string) {
	for _, id := range ids {
		d.JobInstances = append(d.JobInstances, JobInstance{JobID: "lot_processing", ID: id, Label: id})
	}
}

func mustActNow(t *testing.T, cfg OrgConfig, d Domain, op OperatorIdentity) ActNow {
	t.Helper()
	got, err := ProjectActNow(cfg, d, op)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// actNowCard finds the card of an instance and the group it sits in.
func actNowCard(board ActNow, instanceID string) (ActNowGroupKind, ActNowCard, bool) {
	for _, g := range board.Groups {
		for _, c := range g.Cards {
			if c.InstanceID == instanceID {
				return g.Kind, c, true
			}
		}
	}
	return "", ActNowCard{}, false
}

func actNowIDs(board ActNow, kind ActNowGroupKind) []string {
	for _, g := range board.Groups {
		if g.Kind != kind {
			continue
		}
		ids := make([]string, len(g.Cards))
		for i, c := range g.Cards {
			ids[i] = c.InstanceID
		}
		return ids
	}
	return nil
}

func actNowKinds(board ActNow) []ActNowGroupKind {
	out := make([]ActNowGroupKind, len(board.Groups))
	for i, g := range board.Groups {
		out[i] = g.Kind
	}
	return out
}

func forYouTitles(c ActNowCard) []string {
	out := make([]string, len(c.ForYou))
	for i, t := range c.ForYou {
		out[i] = t.Title
		if t.Count > 1 {
			out[i] += "×" + string(rune('0'+t.Count))
		}
	}
	return out
}

func TestProjectActNowEmptyDomain(t *testing.T) {
	got := mustActNow(t, actNowDualRoleCfg(), EmptyDomain(), actOps)
	if len(got.Groups) != 0 {
		t.Fatalf("groups = %#v, want none", got.Groups)
	}
}

func TestProjectActNowNoStream(t *testing.T) {
	cfg := actNowDualRoleCfg()
	cfg.Stream = nil
	got := mustActNow(t, cfg, actNowDomain("T1"), actOps)
	if len(got.Groups) != 0 {
		t.Fatalf("groups = %#v, want none", got.Groups)
	}
}

func TestProjectActNowGroupsNowThenLater(t *testing.T) {
	cfg := actNowDualRoleCfg()
	intake := cfg.Jobs.Values["intake"].(Job)
	// audit is ready on T1 only: todo there, upcoming on the other trucks.
	intake.Tasks[1]["readyWhen"] = `$stream.id = "T1"`
	cfg.Jobs.Values["intake"] = intake

	domain := actNowDomain("T3", "T2", "T1")
	got := mustActNow(t, cfg, domain, actAudit)
	if kinds := actNowKinds(got); !slices.Equal(kinds, []ActNowGroupKind{ActNowGroupNow, ActNowGroupLater}) {
		t.Fatalf("groups = %v, want now then later", kinds)
	}
	if ids := actNowIDs(got, ActNowGroupNow); !slices.Equal(ids, []string{"T1"}) {
		t.Fatalf("now = %v", ids)
	}
	if ids := actNowIDs(got, ActNowGroupLater); !slices.Equal(ids, []string{"T2", "T3"}) {
		t.Fatalf("later = %v, want T2 and T3 (no stamps: by id)", ids)
	}
	_, now, _ := actNowCard(got, "T1")
	_, later, _ := actNowCard(got, "T2")
	if !slices.Equal(forYouTitles(now), []string{"Verifica"}) || !slices.Equal(forYouTitles(later), []string{"Verifica"}) {
		t.Fatalf("for you now=%v later=%v, want the audit Task on both", forYouTitles(now), forYouTitles(later))
	}
}

func TestProjectActNowHidesInstanceWithNothingForViewer(t *testing.T) {
	domain := actNowDomain("T1")
	addLots(&domain, "T1", map[string]map[string]any{"L1": {"status": "registered"}})
	if got := mustActNow(t, actNowDualRoleCfg(), domain, actOther); len(got.Groups) != 0 {
		t.Fatalf("a viewer with no Task on the stream sees nothing, got %#v", got.Groups)
	}
	if got := mustActNow(t, actNowDualRoleCfg(), domain, OperatorIdentity{UserID: "n", Org: "synth"}); len(got.Groups) != 0 {
		t.Fatalf("empty roles without RoleBlind see an empty board (not open list), got %#v", got.Groups)
	}
}

func TestProjectActNowHidesWhenAllMembersFinishedAndNoAnchorTask(t *testing.T) {
	cfg := actNowDualRoleCfg()
	lp := cfg.Jobs.Values["lot_processing"].(Job)
	lp.Tasks = []TaskConfig{{"id": "start", "roles": []any{"ops"}}, {"id": "close", "roles": []any{"ops"}}}
	cfg.Jobs.Values["lot_processing"] = lp

	domain := actNowDomain("T1")
	addSubs(&domain, "intake", "T1", "arrive", "check")
	addLots(&domain, "T1", map[string]map[string]any{"L1": {}, "L2": {}})
	addLotJobs(&domain, "L1", "L2")
	addSubs(&domain, "lot_processing", "L1", "start", "close")
	addSubs(&domain, "lot_processing", "L2", "start", "close")

	// The viewer's intake Tasks are done and every lot is finished: no virtual member
	// stands in for a step that has members, so the instance has nothing for them.
	if got := mustActNow(t, cfg, domain, actOps); len(got.Groups) != 0 {
		t.Fatalf("ops must not see a truck whose work is done, got %#v", got.Groups)
	}
	// audit still has its intake Task there.
	if got := mustActNow(t, cfg, domain, actAudit); len(got.Groups) != 1 || got.Groups[0].Kind != ActNowGroupNow {
		t.Fatalf("audit has its own todo, got %#v", got.Groups)
	}
}

func TestProjectActNowEachStepWithoutMembersIsLaterForEligibleRole(t *testing.T) {
	cfg := actNowDualRoleCfg()
	lp := cfg.Jobs.Values["lot_processing"].(Job)
	// The audit viewer's first Task of the Job is not its first Task.
	lp.Tasks = append(lp.Tasks, TaskConfig{"id": "inspect", "roles": []any{"audit"}, "title": "Ispeziona"})
	cfg.Jobs.Values["lot_processing"] = lp

	domain := actNowDomain("T1")
	addSubs(&domain, "intake", "T1", "arrive", "audit", "check")

	// The truck has no lots yet: start is not ready (no lot to open), so for ops it is coming up.
	got := mustActNow(t, cfg, domain, actOps)
	kind, card, ok := actNowCard(got, "T1")
	if !ok || kind != ActNowGroupLater || !slices.Equal(forYouTitles(card), []string{"Apri lotto"}) {
		t.Fatalf("ops = %v %q %v, want coming up with Apri lotto", ok, kind, forYouTitles(card))
	}
	got = mustActNow(t, cfg, domain, actAudit)
	kind, card, ok = actNowCard(got, "T1")
	if !ok || kind != ActNowGroupLater || !slices.Equal(forYouTitles(card), []string{"Ispeziona"}) {
		t.Fatalf("audit = %v %q %v, want coming up with its own first Task, not start", ok, kind, forYouTitles(card))
	}
	if len(card.Members) != 0 || card.MemberCount != 0 {
		t.Fatalf("a truck with no lots has no chips: %#v", card)
	}
}

func TestProjectActNowEachStepWithoutMembersStartReadyIsNow(t *testing.T) {
	cfg := actNowDualRoleCfg()
	lp := cfg.Jobs.Values["lot_processing"].(Job)
	lp.Tasks[0]["readyWhen"] = "true"
	cfg.Jobs.Values["lot_processing"] = lp

	domain := actNowDomain("T1")
	addSubs(&domain, "intake", "T1", "arrive", "audit", "check")
	got := mustActNow(t, cfg, domain, actOps)
	kind, card, ok := actNowCard(got, "T1")
	if !ok || kind != ActNowGroupNow || !slices.Equal(forYouTitles(card), []string{"Apri lotto"}) {
		t.Fatalf("ops = %v %q %v, want now with Apri lotto", ok, kind, forYouTitles(card))
	}
}

func TestProjectActNowLaterNamesNextSubstepPerMember(t *testing.T) {
	cfg := actNowDualRoleCfg()
	lp := cfg.Jobs.Values["lot_processing"].(Job)
	lp.Tasks[1]["readyWhen"] = "false"
	lp.Tasks[2]["readyWhen"] = "false"
	cfg.Jobs.Values["lot_processing"] = lp

	domain := actNowDomain("T1")
	addSubs(&domain, "intake", "T1", "arrive", "audit", "check")
	addLots(&domain, "T1", map[string]map[string]any{"L1": {}, "L2": {}})
	addLotJobs(&domain, "L1", "L2")
	addSubs(&domain, "lot_processing", "L1", "start")
	addSubs(&domain, "lot_processing", "L2", "start")

	got := mustActNow(t, cfg, domain, actOps)
	kind, card, ok := actNowCard(got, "T1")
	if !ok || kind != ActNowGroupLater {
		t.Fatalf("ops = %v %q, want coming up", ok, kind)
	}
	// weigh is next on both lots; close, behind it, is not named.
	if !slices.Equal(forYouTitles(card), []string{"Pesa×2"}) {
		t.Fatalf("for you = %v, want only the next substep, once per member", forYouTitles(card))
	}
}

func TestProjectActNowCountsOnlyStreamStepSlots(t *testing.T) {
	cfg := actNowDualRoleCfg()
	cfg.Jobs.Keys = append(cfg.Jobs.Keys, "extra")
	cfg.Jobs.Values["extra"] = Job{Repeatable: true, InstanceID: "$truck.id", Label: "$truck.id", Tasks: []TaskConfig{{"id": "solo", "roles": []any{"other"}}}}

	domain := actNowDomain("T1")
	addSubs(&domain, "intake", "T1", "arrive", "audit", "check")
	addLots(&domain, "T1", map[string]map[string]any{"L1": {}})
	addLotJobs(&domain, "L1")
	addSubs(&domain, "lot_processing", "L1", "start", "close")
	// The viewer can start a Job that no stream step names; that never puts the truck on their board.
	if got := mustActNow(t, cfg, domain, actOther); len(got.Groups) != 0 {
		t.Fatalf("a Job outside stream.steps must not count, got %#v", got.Groups)
	}
}

func TestProjectActNowGroupsOldestFirst(t *testing.T) {
	cfg := actNowDualRoleCfg()
	domain := actNowDomain("T1", "T2", "T3", "T4")
	domain.EntityMeta = map[string]map[string]EntityMeta{"truck": {
		"T1": {CreatedAt: time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)},
		"T2": {CreatedAt: time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC)},
		// T3 has no stamp and sorts after the stamped ones; T4 ties with T3 and goes by id.
	}}
	for _, id := range []string{"T1", "T2", "T3", "T4"} {
		addSubs(&domain, "intake", id, "arrive")
	}
	got := mustActNow(t, cfg, domain, actOps)
	if ids := actNowIDs(got, ActNowGroupNow); !slices.Equal(ids, []string{"T2", "T1", "T3", "T4"}) {
		t.Fatalf("now = %v, want oldest first, unstamped last", ids)
	}
	for _, g := range got.Groups {
		if len(g.Cards) == 0 {
			t.Fatalf("an empty group must be omitted: %#v", got.Groups)
		}
	}
}

func TestProjectActNowObserverOneOpenGroupNoForYou(t *testing.T) {
	cfg := actNowDualRoleCfg()
	domain := actNowDomain("T1", "T2")
	domain.EntityMeta = map[string]map[string]EntityMeta{"truck": {
		"T1": {CreatedAt: time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)},
		"T2": {CreatedAt: time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC)},
	}}
	addLots(&domain, "T1", map[string]map[string]any{"L1": {"status": "registered"}})
	got := mustActNow(t, cfg, domain, actViewer)
	if len(got.Groups) != 1 || got.Groups[0].Kind != ActNowGroupOpen {
		t.Fatalf("observer groups = %#v, want one open group", got.Groups)
	}
	if ids := actNowIDs(got, ActNowGroupOpen); !slices.Equal(ids, []string{"T2", "T1"}) {
		t.Fatalf("open = %v, want every open instance oldest first", ids)
	}
	for _, c := range got.Groups[0].Cards {
		if len(c.ForYou) != 0 {
			t.Fatalf("observer has no For you: %#v", c)
		}
	}
	// Even a viewer with every role is shown nothing special: RoleBlind is read-only.
	all := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops", "audit"}}
	if kind, _, _ := actNowCard(mustActNow(t, cfg, domain, all), "T1"); kind != ActNowGroupNow {
		t.Fatalf("a viewer with roles sits in Now, got %q", kind)
	}
}

func TestProjectActNowForYouDedupesWithCount(t *testing.T) {
	cfg := actNowDualRoleCfg()
	domain := actNowDomain("T1")
	addSubs(&domain, "intake", "T1", "arrive", "audit")
	addLots(&domain, "T1", map[string]map[string]any{"L1": {}, "L2": {}, "L3": {}})
	addLotJobs(&domain, "L1", "L2")
	addSubs(&domain, "lot_processing", "L1", "start")
	addSubs(&domain, "lot_processing", "L2", "start")

	got := mustActNow(t, cfg, domain, actOps)
	_, card, ok := actNowCard(got, "T1")
	if !ok {
		t.Fatalf("missing T1: %#v", got)
	}
	// check on the anchor once; weigh and close on the two started lots; start on the lot that has not.
	want := []string{"Controllo", "Pesa×2", "Chiudi×2", "Apri lotto"}
	if got := forYouTitles(card); !slices.Equal(got, want) {
		t.Fatalf("for you = %v, want %v", got, want)
	}
}

func TestProjectActNowCardTotalsChipsProgress(t *testing.T) {
	cfg := actNowCardCfg()
	lp := cfg.Jobs.Values["lot_processing"].(Job)
	lp.Tasks = []TaskConfig{
		{"id": "start", "roles": []any{"ops"}, "title": "Apri lotto", "readyWhen": "true"},
		{"id": "close", "roles": []any{"ops"}, "title": "Chiudi"},
	}
	cfg.Jobs.Values["lot_processing"] = lp

	domain := actNowDomain("T1")
	addSubs(&domain, "intake", "T1", "arrive", "check")
	addLots(&domain, "T1", map[string]map[string]any{
		"L1": {"netWeight": 1000.0, "palletCount": 2.0},
		"L2": {"netWeight": 500.0, "palletCount": 4.0},
		"L3": {"netWeight": 250.0, "palletCount": 0.0},
	})
	domain.Entities["pallet"] = EntityMap{
		"P1": {"lotId": "L1", "weight": 10.0}, "P2": {"lotId": "L1", "weight": 10.0},
		"P3": {"lotId": "L2", "weight": 10.0}, "P4": {"lotId": "L2", "weight": 10.0}, "P5": {"lotId": "L2", "weight": 10.0},
		"P6": {"lotId": "L2"},
	}
	addLotJobs(&domain, "L1", "L2")
	addSubs(&domain, "lot_processing", "L1", "start", "close")
	addSubs(&domain, "lot_processing", "L2", "start")

	_, card, ok := actNowCard(mustActNow(t, cfg, domain, actOps), "T1")
	if !ok {
		t.Fatal("missing T1")
	}
	if card.Noun != "Camion" || card.MemberCount != 3 || card.MemberNoun != "lotti" {
		t.Fatalf("head = %q %d %q", card.Noun, card.MemberCount, card.MemberNoun)
	}
	if len(card.Totals) != 1 || card.Totals[0].Key != "netto" || card.Totals[0].Value != 1750 || card.Totals[0].Unit != MeasureUnitKg {
		t.Fatalf("totals = %#v, want netto summed over the three lots", card.Totals)
	}
	if len(card.Members) != 3 {
		t.Fatalf("members = %#v", card.Members)
	}
	want := map[string]TaskStatus{"L1": TaskStatusDone, "L2": TaskStatusTodo, "L3": TaskStatusTodo}
	for _, m := range card.Members {
		if m.Status != want[m.ID] {
			t.Fatalf("member %s = %q, want %q", m.ID, m.Status, want[m.ID])
		}
	}
	byID := map[string]ActNowMember{}
	for _, m := range card.Members {
		byID[m.ID] = m
	}
	// Progress is for work still open: the finished lot shows none, and a lot with no pallet count has none.
	if byID["L1"].Progress != nil || byID["L3"].Progress != nil {
		t.Fatalf("progress on done or zero-denominator lots: %#v %#v", byID["L1"].Progress, byID["L3"].Progress)
	}
	if p := byID["L2"].Progress; p == nil || p.Done != 3 || p.Total != 4 || p.Label != "bancali" {
		t.Fatalf("L2 progress = %#v, want 3 of 4 bancali (the unweighed pallet does not count)", p)
	}

	// For a viewer who cannot act on them the lots are not todo: active once started,
	// upcoming while the lot's Job has not started (L3).
	wantRest := map[string]TaskStatus{"L1": TaskStatusDone, "L2": TaskStatusActive, "L3": TaskStatusUpcoming}
	for name, op := range map[string]OperatorIdentity{"audit": actAudit, "observer": actViewer} {
		_, c, _ := actNowCard(mustActNow(t, cfg, domain, op), "T1")
		for _, m := range c.Members {
			if m.Status != wantRest[m.ID] {
				t.Fatalf("%s member %s = %q, want %q", name, m.ID, m.Status, wantRest[m.ID])
			}
		}
	}
	_, obsCard, _ := actNowCard(mustActNow(t, cfg, domain, actViewer), "T1")
	if len(obsCard.Totals) != 1 {
		t.Fatalf("observer still sees the card totals: %#v", obsCard.Totals)
	}
}

func TestProjectActNowCardCountsARepeatedJobsMembersAndTotalsOnce(t *testing.T) {
	domain := actNowDomain("T1")
	addSubs(&domain, "intake", "T1", "arrive", "check")
	addLots(&domain, "T1", map[string]map[string]any{
		"L1": {"netWeight": 1000.0, "palletCount": 2.0},
		"L2": {"netWeight": 500.0, "palletCount": 4.0},
	})
	addLotJobs(&domain, "L1")
	addSubs(&domain, "lot_processing", "L1", "start")
	cardOf := func(cfg OrgConfig) ActNowCard {
		_, card, ok := actNowCard(mustActNow(t, cfg, domain, actOps), "T1")
		if !ok {
			t.Fatal("missing T1")
		}
		return card
	}

	once := actNowCardCfg()
	repeated := actNowCardCfg()
	for _, step := range append([]StreamStep(nil), repeated.Stream.Steps...) {
		if step.Each != nil {
			repeated.Stream.Steps = append(repeated.Stream.Steps, step)
		}
	}
	want, got := cardOf(once), cardOf(repeated)
	if len(want.Members) != 2 {
		t.Fatalf("baseline members = %#v, want both lots", want.Members)
	}
	if !reflect.DeepEqual(got.Members, want.Members) || !reflect.DeepEqual(got.Totals, want.Totals) {
		t.Fatalf("repeated card = %#v %#v, want the single-step card %#v %#v", got.Members, got.Totals, want.Members, want.Totals)
	}
}

func TestProjectActNowChipStatusMatchesTimeline(t *testing.T) {
	cfg := actNowCardCfg()
	domain := actNowDomain("T1")
	addSubs(&domain, "intake", "T1", "arrive", "check")
	addLots(&domain, "T1", map[string]map[string]any{"L1": {}, "L2": {}, "L3": {}})
	addLotJobs(&domain, "L1", "L2")
	addSubs(&domain, "lot_processing", "L1", "start")
	addSubs(&domain, "lot_processing", "L2", "start", "close")

	for _, op := range []OperatorIdentity{actOps, actAudit} {
		_, card, ok := actNowCard(mustActNow(t, cfg, domain, op), "T1")
		if !ok {
			continue
		}
		rows := ProjectStreamTimeline(cfg, domain, op, mustTimelineInstance(t, "T1")).Steps[1].Rows
		if len(rows) != len(card.Members) {
			t.Fatalf("%v: chips %d, timeline rows %d", op.Roles, len(card.Members), len(rows))
		}
		for i, row := range rows {
			want := TaskStatusActive
			if !slices.ContainsFunc(domain.JobInstances, func(ji JobInstance) bool { return ji.JobID == "lot_processing" && ji.ID == row.ID }) {
				want = TaskStatusUpcoming
			}
			if row.Finished {
				want = TaskStatusDone
			}
			for _, task := range row.Tasks {
				if !row.Finished && task.State == TaskStatusTodo {
					want = TaskStatusTodo
				}
			}
			if card.Members[i].ID != row.ID || card.Members[i].Status != want {
				t.Fatalf("%v: chip %#v disagrees with timeline row %s (%q)", op.Roles, card.Members[i], row.ID, want)
			}
		}
	}
}

func TestProjectActNowCardPlanErrorSurfaces(t *testing.T) {
	cfg := actNowCardCfg()
	cfg.Stream.Measures["netto"] = StreamMeasure{Label: "Netto", Expr: "$.("}
	if _, err := ProjectActNow(cfg, actNowDomain("T1"), actOps); err == nil {
		t.Fatal("a measure that does not compile must surface, not draw an empty card")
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
	board := func(role string) ActNow {
		return mustActNow(t, cfg, open, OperatorIdentity{UserID: role, Org: "feragame", Roles: []string{role}})
	}
	admin, logistic, line := board("administration"), board("logistic"), board("line")
	observer := mustActNow(t, cfg, open, OperatorIdentity{UserID: "platform", Org: "feragame", RoleBlind: true})

	for _, g := range admin.Groups {
		for _, card := range g.Cards {
			if card.Noun != "Camion" {
				t.Fatalf("feragame Noun = %q, want Camion", card.Noun)
			}
		}
	}
	if kind, _, ok := actNowCard(admin, SeedTruckBID); !ok || kind != ActNowGroupNow {
		t.Fatalf("administration must act now on truck B (weightCheck), got %v %q", ok, kind)
	}
	if kind, card, ok := actNowCard(logistic, SeedTruckID); !ok || kind != ActNowGroupNow {
		t.Fatalf("logistic must act now on truck A (weigh), got %v %q %v", ok, kind, forYouTitles(card))
	}
	// Lots open per truck on their first weigh, so truck B's lot is weighable for
	// logistic while truck A's is on the line.
	if kind, card, ok := actNowCard(logistic, SeedTruckBID); !ok || kind != ActNowGroupNow || !slices.Contains(forYouTitles(card), "Pesa bancali") {
		t.Fatalf("logistic must act now on truck B (Pesa bancali), got %v %q %v", ok, kind, forYouTitles(card))
	}
	// Line's Tasks come further on in the same Job.
	if kind, card, ok := actNowCard(line, SeedTruckBID); !ok || kind != ActNowGroupLater || len(card.ForYou) == 0 {
		t.Fatalf("line must see truck B coming up with a next substep, got %v %q %#v", ok, kind, card)
	}
	if len(observer.Groups) != 1 || observer.Groups[0].Kind != ActNowGroupOpen || len(observer.Groups[0].Cards) < 2 {
		t.Fatalf("observer = %#v, want one open group with every truck", observer.Groups)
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

	board := mustActNow(t, cfg, open, OperatorIdentity{
		UserID: "administration", Org: "feragame", Roles: []string{"administration"},
	})
	if _, _, ok := actNowCard(board, closedTruck); ok {
		t.Fatalf("closed instance in Act now: %#v", board)
	}
	if kind, _, ok := actNowCard(board, SeedTruckBID); !ok || kind != ActNowGroupNow {
		t.Fatalf("open seed work missing after close: %#v", board)
	}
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

// openOnly fails to compile if PresentActNow asks for more than the Open Domain port.
type openOnly struct{ OpenDomainStore }

func TestPresentActNowNeedsOnlyOpenDomainStore(t *testing.T) {
	store, cfg := feragameSpy(t)
	got, err := PresentActNow(t.Context(), openOnly{store}, cfg, FeragameScope(), OperatorIdentity{
		Org: "feragame", Roles: []string{"administration"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := actNowCard(got, SeedTruckBID); !ok {
		t.Fatalf("ActNow missing truck %s: %#v", SeedTruckBID, got)
	}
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
	if _, _, ok := actNowCard(got, SeedTruckBID); !ok {
		t.Fatalf("ActNow missing truck %s: %#v", SeedTruckBID, got)
	}

	empty, err := PresentActNow(t.Context(), nil, OrgConfig{}, Scope{}, OperatorIdentity{})
	if err != nil || len(empty.Groups) != 0 {
		t.Fatalf("nil store = %#v err=%v, want empty", empty, err)
	}
	unknown, err := PresentActNow(t.Context(), NewMemoryDomainStore(), cfg, Scope{Org: "nobody", Stream: "none"}, OperatorIdentity{})
	if err != nil || len(unknown.Groups) != 0 {
		t.Fatalf("scope without a Domain = %#v err=%v, want empty", unknown, err)
	}
}
