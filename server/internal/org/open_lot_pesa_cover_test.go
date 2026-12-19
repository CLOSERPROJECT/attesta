package org

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func classicQRProbeConfig(readyWhen string, streamExpr string) OrgConfig {
	rule := QrRule{
		ID:    "probe-start",
		Match: QrMatch{JobID: "probe", TaskID: "start"},
		Seed:  map[string]string{"note": `"hi"`},
	}
	if streamExpr != "" {
		rule.Stream = streamExpr
	}
	return OrgConfig{
		ID:       "probe",
		Timezone: "UTC",
		Version:  "1",
		Jobs: OrderedObject{
			Keys: []string{"probe"},
			Values: map[string]any{
				"probe": Job{
					Repeatable: true,
					InstanceID: `"P1"`,
					Label:      `"P1"`,
					Tasks: []TaskConfig{{
						"id":        "start",
						"roles":     []any{"logistic"},
						"readyWhen": readyWhen,
					}},
				},
			},
		},
		QR: &QrConfig{Rules: []QrRule{rule}},
	}
}

func TestResolveQRClassicSynthUsesStreamAndReadyWhen(t *testing.T) {
	op := OperatorIdentity{UserID: "u", Org: "o", Roles: []string{"logistic"}}

	ok := ResolveQR(classicQRProbeConfig("true", `"STREAM-1"`), EmptyDomain(), op, "entity-1")
	if ok.Error != nil || ok.Navigate == nil {
		t.Fatalf("ok = %#v", ok)
	}
	if ok.Navigate.JobInstanceID != "" || ok.Navigate.StreamInstanceID != "STREAM-1" {
		t.Fatalf("navigate = %#v", ok.Navigate)
	}
	if ok.Seed["note"] != "hi" {
		t.Fatalf("seed = %#v", ok.Seed)
	}

	blocked := ResolveQR(classicQRProbeConfig("false", `"STREAM-1"`), EmptyDomain(), op, "entity-1")
	if blocked.Error == nil || blocked.Error.Code != "ineligible" {
		t.Fatalf("blocked = %#v", blocked)
	}

	badStream := ResolveQR(classicQRProbeConfig("true", "1"), EmptyDomain(), op, "entity-1")
	if badStream.Error == nil || badStream.Error.Code != "stream" {
		t.Fatalf("badStream = %#v", badStream)
	}

	badStreamExpr := ResolveQR(classicQRProbeConfig("true", "1+"), EmptyDomain(), op, "entity-1")
	if badStreamExpr.Error == nil || badStreamExpr.Error.Code != "stream" {
		t.Fatalf("badStreamExpr = %#v", badStreamExpr)
	}
}

func TestResolveQRSeedEvalAndManyAndEmptyMatch(t *testing.T) {
	op := OperatorIdentity{UserID: "u", Org: "o", Roles: []string{"logistic"}}
	cfg := classicQRProbeConfig("true", "")
	cfg.QR.Rules[0].Seed = map[string]string{"note": "1+"}
	badSeed := ResolveQR(cfg, EmptyDomain(), op, "entity-1")
	if badSeed.Error == nil || badSeed.Error.Code != "seed" {
		t.Fatalf("badSeed = %#v", badSeed)
	}

	emptyMatch := classicQRProbeConfig("true", "")
	emptyMatch.QR.Rules[0].Match = QrMatch{}
	zero := ResolveQR(emptyMatch, EmptyDomain(), op, "entity-1")
	if zero.Error == nil || zero.Error.Code != "zero" {
		t.Fatalf("empty match = %#v", zero)
	}

	manyCfg := classicQRProbeConfig("true", "")
	domain := EmptyDomain()
	domain.JobInstances = []JobInstance{
		{JobID: "probe", ID: "A", Label: "A"},
		{JobID: "probe", ID: "B", Label: "B"},
	}
	many := ResolveQR(manyCfg, domain, op, "entity-1")
	if many.Error == nil || many.Error.Code != "many" {
		t.Fatalf("many = %#v", many)
	}
	if many.Error.Message != "Multiple destinations" {
		t.Fatalf("many message = %q", many.Error.Message)
	}
}

func TestResolveQRNoRulesAndRoleMissSkipsClassicSynth(t *testing.T) {
	if got := ResolveQR(OrgConfig{}, EmptyDomain(), OperatorIdentity{}, "x"); got.Error == nil || got.Error.Code != "no-rule" {
		t.Fatalf("no qr = %#v", got)
	}
	op := OperatorIdentity{UserID: "u", Org: "o", Roles: []string{"administration"}}
	got := ResolveQR(classicQRProbeConfig("true", `"S"`), EmptyDomain(), op, "entity-1")
	if got.Error == nil || got.Error.Code != "zero" {
		t.Fatalf("wrong role = %#v", got)
	}
}

func TestResolveQRSeedBoundGatedAndProvisionalSeedMatch(t *testing.T) {
	// SeedField Jobs never classic-synth: zero Worklist todos + projection seed +
	// matching first-Task roles → ineligible (Domain readyWhen gate), not zero.
	cfg := OrgConfig{
		ID:       "probe",
		Timezone: "UTC",
		Version:  "1",
		Jobs: OrderedObject{
			Keys: []string{"probe"},
			Values: map[string]any{
				"probe": Job{
					Repeatable: true,
					InstanceID: `$lookup($domain.lot, $.lotId).id`,
					SeedField:  "lotId",
					Label:      `"L"`,
					Tasks: []TaskConfig{{
						"id":        "start",
						"roles":     []any{"logistic"},
						"readyWhen": "false",
					}},
				},
			},
		},
		QR: &QrConfig{Rules: []QrRule{{
			ID:    "seed-bound",
			Match: QrMatch{JobID: "probe", TaskID: "start"},
			Seed:  map[string]string{"lotId": `"L-wait"`},
		}}},
	}
	op := OperatorIdentity{UserID: "u", Org: "o", Roles: []string{"logistic"}}

	got := ResolveQR(cfg, EmptyDomain(), op, "entity-1")
	if got.Error == nil || got.Error.Code != "ineligible" {
		t.Fatalf("seed-bound gated = %#v", got)
	}

	if provisionalStartSeedMatches(WorklistProvisionalStart{}, "L1") {
		t.Fatal("empty seed must not match")
	}
	if provisionalStartSeedMatches(WorklistProvisionalStart{Seed: map[string]string{"lotId": "L2"}}, "L1") {
		t.Fatal("mismatched seed must not match")
	}
	if !provisionalStartSeedMatches(WorklistProvisionalStart{Seed: map[string]string{"lotId": "L1"}}, "L1") {
		t.Fatal("matching seed")
	}
}

func TestQRHelperMissPathsAndEvalQrStream(t *testing.T) {
	cfg := OrgConfig{Jobs: OrderedObject{Keys: []string{"bad"}, Values: map[string]any{"bad": "nope"}}}
	if qrProjectionSeedID(cfg, "missing", map[string]any{"x": "y"}) != "" {
		t.Fatal("missing job scope")
	}
	if qrProjectionSeedID(cfg, "bad", map[string]any{"x": "y"}) != "" {
		t.Fatal("non-job scope")
	}
	if qrMatchHasSeedField(cfg, "missing") || qrMatchHasSeedField(cfg, "bad") {
		t.Fatal("seed field helpers")
	}
	if qrSeedBoundProvisionalGated(cfg, QrMatch{JobID: "missing", TaskID: "t"}, OperatorIdentity{Roles: []string{"logistic"}}, "S") {
		t.Fatal("gated missing job")
	}
	if qrSeedBoundProvisionalGated(cfg, QrMatch{JobID: "bad", TaskID: "t"}, OperatorIdentity{Roles: []string{"logistic"}}, "S") {
		t.Fatal("gated non-job")
	}
	if qrSeedBoundProvisionalGated(cfg, QrMatch{JobID: "probe", TaskID: "start"}, OperatorIdentity{Roles: []string{"logistic"}}, "") {
		t.Fatal("empty projection seed")
	}
	seedJob := OrgConfig{Jobs: OrderedObject{
		Keys: []string{"probe"},
		Values: map[string]any{"probe": Job{
			SeedField: "lotId",
			Tasks: []TaskConfig{
				{"id": "start", "roles": []any{"logistic"}},
				{"id": "next", "roles": []any{"logistic"}},
			},
		}},
	}}
	if qrSeedBoundProvisionalGated(seedJob, QrMatch{JobID: "probe", TaskID: "next"}, OperatorIdentity{Roles: []string{"logistic"}}, "L1") {
		t.Fatal("non-first task must not gate")
	}
	noRoles := OrgConfig{Jobs: OrderedObject{
		Keys:   []string{"probe"},
		Values: map[string]any{"probe": Job{SeedField: "lotId", Tasks: []TaskConfig{{"id": "start"}}}},
	}}
	if qrSeedBoundProvisionalGated(noRoles, QrMatch{JobID: "probe", TaskID: "start"}, OperatorIdentity{Roles: []string{"logistic"}}, "L1") {
		t.Fatal("no task roles")
	}
	ev := configExprDomain(OrgConfig{}, EmptyDomain(), time.Now())
	if qrProvisionalReadyWhenOk(cfg, ev, QrNavigate{JobID: "missing", TaskID: "t"}, nil, "") {
		t.Fatal("readyWhen missing job")
	}
	if qrProvisionalReadyWhenOk(cfg, ev, QrNavigate{JobID: "bad", TaskID: "t"}, nil, "") {
		t.Fatal("readyWhen non-job")
	}
	seeded := OrgConfig{Jobs: OrderedObject{
		Keys: []string{"probe"},
		Values: map[string]any{"probe": Job{
			SeedField: "lotId",
			Tasks:     []TaskConfig{{"id": "start", "roles": []any{"logistic"}, "readyWhen": "true"}},
		}},
	}}
	if !qrProvisionalReadyWhenOk(seeded, ev, QrNavigate{JobID: "probe", TaskID: "start"}, map[string]any{"lotId": "L1"}, "") {
		t.Fatal("seed-bound readyWhen scope")
	}
	if qrProvisionalReadyWhenOk(seeded, ev, QrNavigate{JobID: "probe", TaskID: "missing"}, nil, "") {
		t.Fatal("readyWhen missing task")
	}
	if qrProjectionSeedID(seeded, "probe", nil) != "" || qrProjectionSeedID(seeded, "probe", map[string]any{"lotId": 1}) != "" {
		t.Fatal("projection seed empty/non-string")
	}
	if qrProjectionSeedID(seeded, "probe", map[string]any{"lotId": " L1 "}) != "L1" {
		t.Fatal("projection seed trim")
	}
	if msgOr("", "fallback") != "fallback" || msgOr("  ", "fallback") != "fallback" {
		t.Fatal("msgOr fallback")
	}
	if msgOr("authored", "fallback") != "authored" {
		t.Fatal("msgOr authored")
	}

	id, err := evalQrStream(`"S1"`, ExprBindings{})
	if err != nil || id != "S1" {
		t.Fatalf("evalQrStream = %q err=%v", id, err)
	}
	if _, err := evalQrStream("1", ExprBindings{}); err == nil {
		t.Fatal("non-string stream")
	}
	if _, err := evalQrStream("1+", ExprBindings{}); err == nil {
		t.Fatal("bad stream expr")
	}
	if _, err := evalQrSeed(map[string]string{"x": "1+"}, ExprBindings{}); err == nil {
		t.Fatal("bad seed expr")
	}
	empty, err := evalQrSeed(nil, ExprBindings{})
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty seed = %#v err=%v", empty, err)
	}
}

func TestParseSeedQueryEdges(t *testing.T) {
	q := url.Values{}
	q.Set("other", "x")
	q.Add("seed.lotId", "L1")
	q.Set("seed.", "empty-field")
	q.Set("seed.a.b", "nested")
	q.Set("seed.ok([", "bad")
	q.Set("seed.ok", "v")
	got := parseSeedQuery(q)
	if len(got) != 2 || got["lotId"] != "L1" || got["ok"] != "v" {
		t.Fatalf("parseSeedQuery = %#v", got)
	}
	if parseSeedQuery(url.Values{}) != nil {
		t.Fatal("empty query should stay nil")
	}
}

func TestSeededStartHrefPlayAndReadOnly(t *testing.T) {
	play := TimelineHrefPolicyFromFocus("pv-recovery", TimelineBoot())
	withSeed := play.SeededStartHref("lot_processing", "weigh", "lotId", "L-wait")
	if !strings.Contains(withSeed, "/app/pv-recovery/new/") || !strings.Contains(withSeed, "seed.lotId=L-wait") {
		t.Fatalf("play seeded = %q", withSeed)
	}
	noField := play.SeededStartHref("lot_processing", "weigh", "", "L-wait")
	if strings.Contains(noField, "?") || !strings.HasSuffix(noField, "/weigh") {
		t.Fatalf("play without seed field = %q", noField)
	}
	ro := ReadOnlyTimelineHrefPolicy("pv-recovery", TimelineBoot())
	if ro.SeededStartHref("lot_processing", "weigh", "lotId", "L-wait") != "" {
		t.Fatal("read-only seeded href")
	}
}

func TestNumberingForTaskDraftUnknownPaths(t *testing.T) {
	cfg := OrgConfig{
		Jobs: OrderedObject{
			Keys:   []string{"job"},
			Values: map[string]any{"job": Job{Tasks: []TaskConfig{{"id": "t"}}}},
		},
	}
	if _, err := NumberingForTaskDraft(cfg, EmptyDomain(), "missing", "t", nil, "2026-01-01"); err == nil {
		t.Fatal("unknown job")
	}
	bad := OrgConfig{Jobs: OrderedObject{Keys: []string{"bad"}, Values: map[string]any{"bad": "x"}}}
	if _, err := NumberingForTaskDraft(bad, EmptyDomain(), "bad", "t", nil, "2026-01-01"); err == nil {
		t.Fatal("invalid job")
	}
	if _, err := NumberingForTaskDraft(cfg, EmptyDomain(), "job", "missing", nil, "2026-01-01"); err == nil {
		t.Fatal("unknown task")
	}
}

func TestProspectiveInstanceIDAndFlatLeafCounts(t *testing.T) {
	ev := configExprDomain(OrgConfig{}, EmptyDomain(), time.Now())
	if prospectiveInstanceID(Job{}, map[string]any{}, ev, nil) != "" {
		t.Fatal("empty instanceId")
	}
	if prospectiveInstanceID(Job{InstanceID: `"X"`}, map[string]any{}, nil, nil) != "" {
		t.Fatal("nil ev")
	}
	if prospectiveInstanceID(Job{InstanceID: "1+"}, map[string]any{}, ev, nil) != "" {
		t.Fatal("bad expr")
	}
	if prospectiveInstanceID(Job{InstanceID: "1"}, map[string]any{}, ev, nil) != "" {
		t.Fatal("non-string")
	}
	if got := prospectiveInstanceID(Job{InstanceID: `"P1"`}, map[string]any{}, ev, nil); got != "P1" {
		t.Fatalf("got %q", got)
	}

	counts := countFlatLeafSubmissions([]Submission{
		{JobID: "a", JobInstanceID: "1", TaskID: "t1"},
		{JobID: "a", JobInstanceID: "2", TaskID: "t1"},
		{JobID: "a", JobInstanceID: "1", TaskID: "t1"},
		{JobID: "a", JobInstanceID: "1", TaskID: "t2"},
	}, "a", "1")
	if counts["t1"] != 2 || counts["t2"] != 1 || len(counts) != 2 {
		t.Fatalf("counts = %#v", counts)
	}
	if countFlatLeafSubmissions(nil, "a", "1") != nil {
		t.Fatal("nil subs")
	}
}

func TestDecodeScanEntityIDEmpty(t *testing.T) {
	if DecodeScanEntityID("   ") != "" {
		t.Fatal("blank")
	}
}
