package org

import (
	"encoding/json"
	"testing"
	"time"
)

func TestDomainEntitiesWireRoundTripWellKnownAndExtra(t *testing.T) {
	d := EmptyDomain()
	putKind(&d, "lot", EntityMap{"L1": {"client": "NO"}})
	putKind(&d, "pallet", EntityMap{"L1.1": {"lotId": "L1"}})
	putKind(&d, "custom.kind", EntityMap{"c.1": {"n": 1}})

	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	entities, _ := wire["entities"].(map[string]any)
	if entities["lot"] == nil || entities["pallet"] == nil || entities["custom.kind"] == nil {
		t.Fatalf("wire entities = %s", raw)
	}
	if _, has := wire["lot"]; has {
		t.Fatalf("contract wire must omit privileged load key: %s", raw)
	}

	var got Domain
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	maps := got.EntityMaps()
	if maps["lot"]["L1"]["client"] != "NO" {
		t.Fatalf("load = %#v", maps["lot"])
	}
	if maps["pallet"]["L1.1"]["lotId"] != "L1" {
		t.Fatalf("pallet = %#v", maps["pallet"])
	}
	if maps["custom.kind"]["c.1"]["n"] != float64(1) {
		t.Fatalf("custom = %#v", maps["custom.kind"])
	}
}

func TestEntityMapsMutateClonePreferEntities(t *testing.T) {
	d := EmptyDomain()
	putKind(&d, "widget", EntityMap{"w1": {"ok": true}})

	maps := d.EntityMaps()
	if !maps["widget"]["w1"]["ok"].(bool) {
		t.Fatalf("EntityMaps = %#v", maps)
	}

	got, err := Mutate(d, MutateRequest{
		UserID: "u", JobID: "j", TaskID: "t", Timestamp: "ts",
		Facts: map[string]any{},
		Ops: []MutateOp{
			MintOp{Entity: EntityType("lot"), ID: "L1", Set: map[string]any{"client": "NO"}},
			MintOp{Entity: EntityType("widget"), ID: "w2", Set: map[string]any{"ok": false}},
			PatchOp{Entity: EntityType("widget"), ID: "w1", Set: map[string]any{"ok": false}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Entities["lot"]["L1"]["client"] != "NO" {
		t.Fatalf("mutate load via Entities = %#v", got.Entities)
	}
	if got.Entities["widget"]["w1"]["ok"] != false || got.Entities["widget"]["w2"]["ok"] != false {
		t.Fatalf("mutate widget = %#v", got.Entities["widget"])
	}

	cloned := cloneDomain(got)
	cloned.Entities["lot"]["L1"]["client"] = "SU"
	if got.Entities["lot"]["L1"]["client"] != "NO" {
		t.Fatal("cloneDomain must deep-copy Entities")
	}

	got.EntityMeta = map[string]map[string]EntityMeta{"lot": {"L1": {CreatedAt: time.Unix(1, 0)}}}
	cloned = cloneDomain(got)
	cloned.EntityMeta["lot"]["L1"] = EntityMeta{}
	if got.EntityMeta["lot"]["L1"].CreatedAt.IsZero() {
		t.Fatal("cloneDomain must deep-copy EntityMeta")
	}
}

func TestRecordCodecKeepsKindsAndIDsVerbatim(t *testing.T) {
	domain := EmptyDomain()
	putKind(&domain, "lot", EntityMap{"a.b": {"k.v": 1.5}, "x_y": {"n": 2.0}})
	putKind(&domain, "kind.x", EntityMap{"id.1": {"f.g": true}})
	putKind(&domain, "snake_kind", EntityMap{"snake_id": {"plain": "p"}})

	recs := newDomainRecords(Scope{Org: "org", Stream: "main"}, 1, wholeDomainWrite(domain))
	byKey := map[[2]string]domainEntityDoc{}
	for _, doc := range recs.Entities {
		byKey[[2]string{doc.Kind, doc.ID}] = doc
	}
	if len(byKey) != 4 {
		t.Fatalf("entity records = %#v, want one per entity", recs.Entities)
	}
	if byKey[[2]string{"lot", "a.b"}].Facts["k_v"] != 1.5 {
		t.Fatalf("top-level fact keys keep the . to _ rewrite: %#v", byKey[[2]string{"lot", "a.b"}])
	}
	if byKey[[2]string{"kind.x", "id.1"}].Facts["f_g"] != true {
		t.Fatalf("kind.x record = %#v", byKey[[2]string{"kind.x", "id.1"}])
	}

	got := roundTripRecords(t, Scope{Org: "org", Stream: "main"}, domain)
	if !domainsEquivalent(got, domain) {
		t.Fatalf("round trip\n got %#v\nwant %#v", got, domain)
	}
}
