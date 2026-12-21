package org

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

func TestEncodeDecodeMongoKey(t *testing.T) {
	if got := encodeMongoKey("1.1"); got != "1_1" {
		t.Fatalf("encode = %q", got)
	}
	if got := decodeMongoKey("1_1"); got != "1.1" {
		t.Fatalf("decode = %q", got)
	}
	facts := encodeStringKeyedMap(map[string]any{"a.b": 1, "plain": "x"})
	if _, ok := facts["a_b"]; !ok {
		t.Fatalf("encoded facts = %#v", facts)
	}
	decoded := decodeStringKeyedMap(facts)
	if decoded["a.b"] != 1 || decoded["plain"] != "x" {
		t.Fatalf("decoded = %#v", decoded)
	}
}

func TestDecodeStringKeyedMapPlainsDriverContainers(t *testing.T) {
	got := decodeStringKeyedMap(map[string]any{
		"lots":   bson.A{"a", bson.A{"b"}},
		"nested": bson.D{{Key: "k", Value: bson.A{"x"}}},
		"m":      bson.M{"k": bson.A{"y"}},
	})
	lots, ok := got["lots"].([]any)
	if !ok || len(lots) != 2 {
		t.Fatalf("lots = %#v", got["lots"])
	}
	if _, ok := lots[1].([]any); !ok {
		t.Fatalf("inner = %#v", lots[1])
	}
	nested, ok := got["nested"].(map[string]any)
	if !ok {
		t.Fatalf("nested = %#v", got["nested"])
	}
	if _, ok := nested["k"].([]any); !ok {
		t.Fatalf("nested k = %#v", nested["k"])
	}
	if m, ok := got["m"].(map[string]any); !ok || m["k"] == nil {
		t.Fatalf("m = %#v", got["m"])
	} else if _, ok := m["k"].([]any); !ok {
		t.Fatalf("m k = %#v", m["k"])
	}
}

func TestMongoCodecAndValidationWithoutDB(t *testing.T) {
	domains := NewMongoDomainStore(nil)
	if domains == nil {
		t.Fatal("NewMongoDomainStore")
	}
	if _, err := domains.GetOpen(context.Background(), Scope{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("empty org get = %v", err)
	}
	if err := domains.Put(context.Background(), Scope{}, EmptyDomain()); err == nil {
		t.Fatal("empty org put")
	}

	configs := NewMongoConfigStore(nil)
	if configs == nil {
		t.Fatal("NewMongoConfigStore")
	}
	if _, err := configs.Get(context.Background(), Scope{Stream: "main"}, "v1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("empty config get = %v", err)
	}
	if _, err := configs.Get(context.Background(), Scope{Org: "org", Stream: "main"}, ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("empty version get = %v", err)
	}
	if err := configs.Put(context.Background(), Scope{Org: "org", Stream: "main"}, "", OrgConfig{}); err == nil {
		t.Fatal("empty version put")
	}
	if err := configs.Put(context.Background(), Scope{Stream: "main"}, "v1", OrgConfig{}); err == nil {
		t.Fatal("empty org put")
	}
	if _, err := configs.ActiveVersion(context.Background(), Scope{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("empty active = %v", err)
	}
	if err := configs.SetActiveVersion(context.Background(), Scope{Org: "org", Stream: "main"}, ""); err == nil {
		t.Fatal("empty set active")
	}
	if err := configs.SetActiveVersion(context.Background(), Scope{Stream: "main"}, "v1"); err == nil {
		t.Fatal("empty org set active")
	}

	domain := domainFromKinds(map[string]EntityMap{
		"lot":    {"a.b": {"k.v": 1.5}},
		"kind.x": {"id.1": {"f.g": true}},
		"nil":    nil,
	})
	domain.EntityMeta = map[string]map[string]EntityMeta{
		"lot": {"a.b": {CreatedAt: time.Date(2026, 10, 29, 15, 0, 0, 0, time.UTC)}},
	}
	domain.Submissions = []Submission{
		{
			JobID: "intake", TaskID: "register", JobInstanceID: "a.b",
			UserID: "ada", Facts: map[string]any{"p.q": "r"},
			EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "lot", ID: "a.b"}},
		},
		{JobID: "intake", TaskID: "lock", JobInstanceID: "a.b", UserID: "bob", Facts: map[string]any{}},
	}
	domain.JobInstances = []JobInstance{{JobID: "intake", ID: "a.b", Label: "L"}}
	setCounter(&domain, "lot", "NO/2026-10-29", 3)
	scope := Scope{Org: "org", Stream: "main"}

	recs := newDomainRecords(scope, 7, wholeDomainWrite(domain))
	if len(recs.Submissions) != 2 || recs.Submissions[0].Rev != 7 || recs.Submissions[1].I != 1 || recs.Submissions[0].Facts["p_q"] != "r" {
		t.Fatalf("submission records = %#v", recs.Submissions)
	}
	if len(recs.JobInstances) != 1 || recs.JobInstances[0].Rev != 7 || recs.JobInstances[0].JobID != "intake" {
		t.Fatalf("job instance records = %#v", recs.JobInstances)
	}

	got := roundTripRecords(t, scope, domain)
	if got.Kind("lot")["a.b"]["k.v"] != 1.5 || got.Kind("kind.x")["id.1"]["f.g"] != true {
		t.Fatalf("decoded entities = %#v", got.Entities)
	}
	if !got.EntityMeta["lot"]["a.b"].CreatedAt.Equal(domain.EntityMeta["lot"]["a.b"].CreatedAt) {
		t.Fatalf("decoded meta = %#v", got.EntityMeta)
	}
	if got.Counters["lot"]["NO/2026-10-29"] != 3 {
		t.Fatalf("decoded counters = %#v", got.Counters)
	}
	if len(got.Submissions) != 2 || got.Submissions[0].Facts["p.q"] != "r" || got.Submissions[1].TaskID != "lock" {
		t.Fatalf("decoded submissions = %#v", got.Submissions)
	}
	if len(got.Submissions[0].EntitiesTouched) != 1 || got.Submissions[0].EntitiesTouched[0] != (EntityTouch{Op: "mint", Entity: "lot", ID: "a.b"}) {
		t.Fatalf("decoded entitiesTouched = %#v", got.Submissions[0].EntitiesTouched)
	}
	if len(got.JobInstances) != 1 || got.JobInstances[0] != domain.JobInstances[0] {
		t.Fatalf("decoded job instances = %#v", got.JobInstances)
	}

	empty := roundTripRecords(t, scope, Domain{})
	if empty.Entities == nil || empty.Submissions == nil || empty.JobInstances == nil {
		t.Fatalf("empty decode nils: %#v", empty)
	}
	if encodeStringKeyedMap(nil) == nil || decodeStringKeyedMap(nil) == nil {
		t.Fatal("nil string-keyed maps")
	}
}

// roundTripRecords sends d through the same BSON a store writes and reads.
func roundTripRecords(t testing.TB, scope Scope, d Domain) Domain {
	t.Helper()
	recs := newDomainRecords(scope, 1, wholeDomainWrite(d))
	asm := newDomainAssembler()
	for _, doc := range recs.Entities {
		asm.addEntity(bsonRoundTrip(t, doc))
	}
	for _, doc := range recs.Submissions {
		asm.addSubmission(bsonRoundTrip(t, doc))
	}
	for _, doc := range recs.JobInstances {
		asm.addJobInstance(bsonRoundTrip(t, doc))
	}
	for _, doc := range recs.Counters {
		asm.addCounter(bsonRoundTrip(t, doc))
	}
	return asm.domain
}

func bsonRoundTrip[T any](t testing.TB, doc T) T {
	t.Helper()
	raw, err := bson.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var out T
	if err := bson.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDomainTxnErrorNamesReplicaSet(t *testing.T) {
	standalone := mongo.CommandError{Code: 20, Name: "IllegalOperation", Message: "Transaction numbers are only allowed on a replica set member or mongos"}
	err := domainTxnError("get", standalone)
	if !strings.Contains(err.Error(), "replica set") || !errors.As(err, new(mongo.CommandError)) {
		t.Fatalf("err = %v, want the replica-set requirement with the cause wrapped", err)
	}
	other := domainTxnError("get", errors.New("boom"))
	if strings.Contains(other.Error(), "replica set") {
		t.Fatalf("err = %v, must not blame the topology for other errors", other)
	}
}
