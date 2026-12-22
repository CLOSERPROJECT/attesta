package org

import (
	"slices"
	"testing"
)

func belongsToStream(cfg OrgConfig, domain Domain, jobID, jobInstanceID, streamInstanceID string) bool {
	return resolveStreamMembers(cfg, newExprDomain(domain, cfg.Catalogs, ""), streamInstanceID).has(jobID, jobInstanceID)
}

func TestJobInstanceBelongsToStreamAnchor(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	domain := EmptyDomain()
	domain.JobInstances = []JobInstance{
		{JobID: "intake", ID: "T-A", Label: "Truck A"},
		{JobID: "intake", ID: "T-B", Label: "Truck B"},
	}

	if !belongsToStream(cfg, domain, "intake", "T-A", "T-A") {
		t.Fatal("anchor instance must belong to itself")
	}
	if belongsToStream(cfg, domain, "intake", "T-B", "T-A") {
		t.Fatal("other anchor instance must not belong")
	}
}

func TestResolveStreamInstanceID(t *testing.T) {
	cfg := validStreamCfg()
	domain := EmptyDomain()
	domain.Entities = map[string]EntityMap{
		"lot": {"L-A1": {"truckId": "T-A"}},
	}
	domain.JobInstances = []JobInstance{
		{JobID: "intake", ID: "T-A", Label: "T-A"},
		{JobID: "lot_processing", ID: "L-A1", Label: "L-A1"},
	}
	if got := ResolveStreamInstanceID(cfg, domain, "intake", "T-A"); got != "T-A" {
		t.Fatalf("anchor = %q, want T-A", got)
	}
	if got := ResolveStreamInstanceID(cfg, domain, "lot_processing", "L-A1"); got != "T-A" {
		t.Fatalf("each row = %q, want T-A", got)
	}
	if got := ResolveStreamInstanceID(cfg, domain, "lot_processing", ""); got != "" {
		t.Fatalf("provisional each start = %q, want empty", got)
	}
}

func TestEffectiveStreamInstanceID(t *testing.T) {
	cfg := validStreamCfg()
	domain := EmptyDomain()
	domain.Entities = map[string]EntityMap{
		"lot": {"L-A1": {"truckId": "T-A"}},
	}
	domain.JobInstances = []JobInstance{
		{JobID: "intake", ID: "T-A", Label: "T-A"},
		{JobID: "lot_processing", ID: "L-A1", Label: "L-A1"},
	}
	if got := EffectiveStreamInstanceID(cfg, domain, "lot_processing", "L-A1", "ignored"); got != "T-A" {
		t.Fatalf("resolved wins = %q, want T-A", got)
	}
	if got := EffectiveStreamInstanceID(cfg, domain, "lot_processing", "", "T-A"); got != "T-A" {
		t.Fatalf("provisional fallback = %q, want T-A", got)
	}
	if got := EffectiveStreamInstanceID(cfg, domain, "lot_processing", "", "  T-A  "); got != "T-A" {
		t.Fatalf("trimmed fallback = %q, want T-A", got)
	}
	if got := EffectiveStreamInstanceID(cfg, domain, "lot_processing", "", ""); got != "" {
		t.Fatalf("unbound = %q, want empty", got)
	}
}

func TestResolveReadBindsStream(t *testing.T) {
	domain := EmptyDomain()
	domain.Entities = map[string]EntityMap{
		"lot": {
			"L-A1": {"truckId": "T-A"},
			"L-B1": {"truckId": "T-B"},
		},
	}
	ids, err := newExprDomain(domain, nil, "").resolveRead(ReadDef{
		Entity: "lot",
		Where:  "truckId = $stream.id",
		Key:    "id",
	}, "", "", &streamBinding{Key: "pv-recovery", ID: "T-A"})
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != "L-A1" {
		t.Fatalf("ids = %#v, want [L-A1]", ids)
	}
}

func TestJobInstanceBelongsToStreamEachRows(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	domain := EmptyDomain()
	putKind(&domain, "lot", EntityMap{
		"L-A1": {"truckId": "T-A", "status": "registered"},
		"L-A2": {"truckId": "T-A", "status": "registered"},
		"L-B1": {"truckId": "T-B", "status": "registered"},
	})
	domain.JobInstances = []JobInstance{
		{JobID: "intake", ID: "T-A", Label: "Truck A"},
		{JobID: "intake", ID: "T-B", Label: "Truck B"},
		{JobID: "lot_processing", ID: "L-A1", Label: "Lotto L-A1"},
		{JobID: "lot_processing", ID: "L-B1", Label: "Lotto L-B1"},
	}

	if !belongsToStream(cfg, domain, "lot_processing", "L-A1", "T-A") {
		t.Fatal("each row for truck A lot must belong to T-A")
	}
	if !belongsToStream(cfg, domain, "lot_processing", "L-A2", "T-A") {
		t.Fatal("each-selected entity id belongs even before a Job instance exists (start row)")
	}
	if belongsToStream(cfg, domain, "lot_processing", "L-B1", "T-A") {
		t.Fatal("truck B lot must not belong to T-A")
	}
}

// feragameMembershipDomain: two trucks, three lots, and lots whose truckId is
// not a member ref (wrong truck, non-string, absent).
func feragameMembershipDomain() Domain {
	domain := EmptyDomain()
	putKind(&domain, "lot", EntityMap{
		"L-A1": {"truckId": "T-A"},
		"L-A2": {"truckId": "T-A"},
		"L-B1": {"truckId": "T-B"},
		"L-X1": {"truckId": "T-ghost"},
		"L-X2": {"truckId": 42},
		"L-X3": {"status": "registered"},
	})
	domain.JobInstances = []JobInstance{
		{JobID: "intake", ID: "T-A", Label: "Truck A"},
		{JobID: "intake", ID: "T-B", Label: "Truck B"},
		{JobID: "lot_processing", ID: "L-A1", Label: "L-A1"},
		{JobID: "lot_processing", ID: "L-B1", Label: "L-B1"},
		{JobID: "lot_processing", ID: "L-X1", Label: "L-X1"},
		{JobID: "lot_processing", ID: "L-X2", Label: "L-X2"},
		{JobID: "lot_processing", ID: "L-X3", Label: "L-X3"},
	}
	return domain
}

func TestStreamMembershipResolvesThroughRefs(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	domain := feragameMembershipDomain()
	ev := newExprDomain(domain, nil, "")
	eachStep := cfg.Stream.Steps[1]

	for truck, want := range map[string][]string{"T-A": {"L-A1", "L-A2"}, "T-B": {"L-B1"}, "T-none": nil} {
		if got := resolveStreamMembers(cfg, ev, truck).eachIDs(eachStep); !slices.Equal(got, want) {
			t.Fatalf("eachIDs(%s) = %v, want %v", truck, got, want)
		}
	}
	for lot, want := range map[string]string{"L-A1": "T-A", "L-A2": "T-A", "L-B1": "T-B", "L-X1": "", "L-X2": "", "L-X3": ""} {
		if got := ResolveStreamInstanceID(cfg, domain, "lot_processing", lot); got != want {
			t.Fatalf("ResolveStreamInstanceID(%s) = %q, want %q", lot, got, want)
		}
	}
	// A lot with a wrong or non-string truckId is nobody's member.
	m := resolveStreamMembers(cfg, ev, "T-A")
	for _, lot := range []string{"L-B1", "L-X1", "L-X2", "L-X3", "L-missing"} {
		if m.has("lot_processing", lot) {
			t.Fatalf("has(%s) = true, want false", lot)
		}
	}
	if ResolveStreamInstanceID(cfg, domain, "lot_processing", "L-A2") != "T-A" {
		t.Fatal("a lot owns a stream before its Job instance exists")
	}
}

func TestListStreamInstancesMembershipThroughRefs(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	domain := feragameMembershipDomain()
	ev := newExprDomain(domain, cfg.Catalogs, "")
	got := map[string]int{}
	for _, summary := range ListStreamInstances(cfg, domain, FixtureAllRolesOp()) {
		members := resolveStreamMembers(cfg, ev, summary.ID)
		for _, step := range cfg.Stream.Steps {
			if step.Job == "lot_processing" {
				got[summary.ID] = len(members.eachIDs(step))
			}
		}
	}
	if got["T-A"] != 2 || got["T-B"] != 1 || len(got) != 2 {
		t.Fatalf("each membership = %v, want T-A:2 T-B:1", got)
	}
}

// Membership reads facts, not Meta.Refs: a fact alone still grants membership;
// a stamped Meta.Refs alone without the fact does not.
func TestStreamMembershipFactsNotMetaRefs(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	eachStep := cfg.Stream.Steps[1]
	via, err := cfg.Domain.JoinVia("lot", cfg.Stream.Instance.Entity, "")
	if err != nil {
		t.Fatal(err)
	}

	factOnly := EmptyDomain()
	putKind(&factOnly, "lot", EntityMap{"L-fact": {via: "T-A"}})
	factOnly.JobInstances = []JobInstance{{JobID: "intake", ID: "T-A", Label: "T-A"}}
	mFact := resolveStreamMembers(cfg, newExprDomain(factOnly, nil, ""), "T-A")
	if !mFact.has("lot_processing", "L-fact") {
		t.Fatal("fact with empty Meta.Refs must still grant membership")
	}
	if got := mFact.eachIDs(eachStep); !slices.Equal(got, []string{"L-fact"}) {
		t.Fatalf("eachIDs fact-only = %v, want [L-fact]", got)
	}

	metaOnly := EmptyDomain()
	putKind(&metaOnly, "lot", EntityMap{"L-meta": {"status": "registered"}})
	setEntityRefs(&metaOnly, "lot", "L-meta", []string{refValue(via, "T-A")})
	metaOnly.JobInstances = []JobInstance{{JobID: "intake", ID: "T-A", Label: "T-A"}}
	mMeta := resolveStreamMembers(cfg, newExprDomain(metaOnly, nil, ""), "T-A")
	if mMeta.has("lot_processing", "L-meta") {
		t.Fatal("Meta.Refs alone without the fact must not grant membership")
	}
	if got := mMeta.eachIDs(eachStep); len(got) != 0 {
		t.Fatalf("eachIDs meta-only = %v, want empty", got)
	}
}
