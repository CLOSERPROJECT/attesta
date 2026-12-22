package org

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/mongoenv"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestMemoryDomainStoreContract(t *testing.T) {
	runDomainStoreContract(t, func(*testing.T) DomainStore { return NewMemoryDomainStore() })
}

// The Mongo run is the coverage gate for the record store, so an unreachable
// MONGODB_URI fails instead of skipping.
func TestMongoDomainStoreContract(t *testing.T) {
	if os.Getenv("MONGODB_URI") == "" {
		t.Skip("MONGODB_URI not set")
	}
	db := contractMongoDB(t)
	runDomainStoreContract(t, func(*testing.T) DomainStore { return NewMongoDomainStore(db) })
}

func contractMongoDB(t testing.TB) *mongo.Database {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(mongoenv.URI()))
	if err != nil {
		t.Fatalf("connect mongo: %v", err)
	}
	t.Cleanup(func() { _ = client.Disconnect(context.Background()) })
	if err := client.Ping(ctx, nil); err != nil {
		t.Fatalf("ping mongo: %v", err)
	}
	db := client.Database(fmt.Sprintf("attesta_contract_%d", time.Now().UnixNano()))
	t.Cleanup(func() { _ = db.Drop(context.Background()) })
	return db
}

// runDomainStoreContract holds every DomainStore to the same behavior. Each case
// uses its own org (t.Name()) so cases share one database without seeing each other.
func runDomainStoreContract(t *testing.T, newStore func(t *testing.T) DomainStore) {
	cases := []struct {
		name string
		run  func(t *testing.T, s DomainStore, org string)
	}{
		{"get on a missing scope is not found", contractGetMissing},
		{"invalid scopes are refused", contractInvalidScope},
		{"put and get round trip", contractPutGetRoundTrip},
		{"revision goes up by one per write", contractRevision},
		{"update error is returned and writes nothing", contractUpdateError},
		{"update on a missing scope starts from an empty domain", contractUpdateMissing},
		{"update rejects undeclared fact edits", contractUpdateRejectsUndeclaredFactEdit},
		{"mint then patch with a null unset", contractMintThenPatch},
		{"creation time persists and a patch keeps it", contractCreatedAt},
		{"counters round trip through put and update", contractCounters},
		{"a failed update leaves counters unchanged", contractCountersUpdateError},
		{"delete except stream", contractDeleteExceptStream},
		{"scopes are independent", contractIndependentScopes},
		{"closing splits the open read from the instance read", contractClosingSplitsOpenFromInstance},
		{"closing stamps are never unset or reassigned", contractClosingRefusesRestamp},
		{"an outcome is stored with the closing and only then", contractOutcome},
		{"closed records are out of reach of a write", contractClosedRecordsAreOutOfReach},
		{"put keeps closing stamps", contractPutKeepsStamps},
		{"update may mutate its argument in place", contractUpdateMayMutateItsArgument},
		{"instance reads are scoped", contractInstanceReadsAreScoped},
		{"list entities by created at window", contractListEntitiesByCreatedAt},
		{"list entities by kind includes open and closed", contractListEntitiesByKind},
		{"list entities isolate kind and scope", contractListEntitiesKindAndScope},
		{"list entities newest first with id ties", contractListEntitiesNewestOrder},
		{"list entities newest pages by cursor", contractListEntitiesNewestPages},
		{"list entities newest isolates kind and scope", contractListEntitiesNewestIsolation},
		{"list entities by declared ref", contractListEntitiesByRef},
		{"a record without refs is invisible to ref reads", contractListEntitiesByRefIgnoresRecordsWithoutRefs},
		{"list closed job instances pages newest first", contractListClosedJobInstances},
		{"files in submissions, open and closed", contractFilesInSubmissions},
		{"a file is taken once", contractFileTakenOnce},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.run(t, newStore(t), t.Name())
		})
	}
}

func appendSubmission(id string) func(context.Context, Domain) (Domain, error) {
	return func(_ context.Context, d Domain) (Domain, error) {
		d.Submissions = append(d.Submissions, Submission{JobID: "j", TaskID: "t", JobInstanceID: id})
		return d, nil
	}
}

func contractGetMissing(t *testing.T, s DomainStore, org string) {
	if _, err := s.GetOpen(t.Context(), Scope{Org: org, Stream: "main"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get = %v, want ErrNotFound", err)
	}
	revision, err := s.Revision(t.Context(), Scope{Org: org, Stream: "main"})
	if err != nil || revision != 0 {
		t.Fatalf("Revision = %d err=%v, want 0", revision, err)
	}
}

func contractInvalidScope(t *testing.T, s DomainStore, _ string) {
	if _, err := s.GetOpen(t.Context(), Scope{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get = %v, want ErrNotFound", err)
	}
	if _, err := s.Revision(t.Context(), Scope{}); err == nil {
		t.Fatal("Revision must refuse an empty scope")
	}
	if err := s.Put(t.Context(), Scope{}, EmptyDomain()); err == nil {
		t.Fatal("Put must refuse an empty scope")
	}
	if _, _, err := s.Update(t.Context(), Scope{}, func(_ context.Context, d Domain) (Domain, error) { return d, nil }); err == nil {
		t.Fatal("Update must refuse an empty scope")
	}
	if err := s.DeleteExceptStream(t.Context(), "", "main"); err == nil {
		t.Fatal("DeleteExceptStream must refuse an empty org")
	}
}

func contractPutGetRoundTrip(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	domain := EmptyDomain()
	putKind(&domain, "lot", EntityMap{
		"NIR-1": {"client": "NO", "a.b": 1.5},
		"a.b":   {"flag": true},
		"x_y":   {"under": "score"},
	})
	putKind(&domain, "kind.x", EntityMap{"id.1": {"k.v": true}})
	putKind(&domain, "snake_kind", EntityMap{"snake_id.2": {"n": 2.0}})
	domain.EntityMeta = map[string]map[string]EntityMeta{
		"lot": {"NIR-1": {CreatedAt: time.Date(2026, 10, 29, 15, 0, 0, 0, time.UTC)}},
	}
	// Descending timestamps: order is insertion order, not a sort of any field.
	domain.Submissions = []Submission{
		{JobID: "intake", TaskID: "register", JobInstanceID: "NIR-1", Timestamp: "2026-10-29T15:00:03Z", UserID: "ada", UserName: "Ada", Role: "logistic", ConfigVersion: "v.1", Facts: map[string]any{"f.g": "h"}, EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "lot", ID: "NIR-1"}}},
		{JobID: "intake", TaskID: "weightCheck", JobInstanceID: "NIR-1", Timestamp: "2026-10-29T15:00:02Z", UserID: "ada", Facts: map[string]any{}, EntitiesTouched: nil},
		{JobID: "intake", TaskID: "lock", JobInstanceID: "a.b", Timestamp: "2026-10-29T15:00:01Z", UserID: "bob", Facts: map[string]any{"p.q": 2.0}, EntitiesTouched: []EntityTouch{{Op: "patch", Entity: "lot", ID: "a.b"}}},
	}
	domain.JobInstances = []JobInstance{
		{JobID: "intake", ID: "NIR-1", Label: "L1"},
		{JobID: "intake", ID: "a.b", Label: "L0"},
	}

	if err := s.Put(t.Context(), scope, domain); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetOpen(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	if first := got.Submissions[0]; first.Role != "logistic" || first.ConfigVersion != "v.1" {
		t.Fatalf("role %q, Config version %q", first.Role, first.ConfigVersion)
	}
	if !domainsEquivalent(got, domain) {
		t.Fatalf("round trip\n got %#v\nwant %#v", got, domain)
	}

	if err := s.Put(t.Context(), scope, EmptyDomain()); err != nil {
		t.Fatal(err)
	}
	got, err = s.GetOpen(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	if !domainsEquivalent(got, EmptyDomain()) {
		t.Fatalf("Put must replace the whole Domain, got %#v", got)
	}
}

func contractRevision(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	want := func(step string, revision int64) {
		t.Helper()
		got, err := s.Revision(t.Context(), scope)
		if err != nil || got != revision {
			t.Fatalf("after %s: revision = %d err=%v, want %d", step, got, err, revision)
		}
	}

	want("nothing", 0)
	if err := s.Put(t.Context(), scope, EmptyDomain()); err != nil {
		t.Fatal(err)
	}
	want("Put", 1)

	got, revision, err := s.Update(t.Context(), scope, appendSubmission("a"))
	if err != nil {
		t.Fatal(err)
	}
	if revision != 2 || len(got.Submissions) != 1 {
		t.Fatalf("Update = revision %d domain %#v, want revision 2 with one Submission", revision, got)
	}
	want("Update", 2)

	_, revision, err = s.Update(t.Context(), scope, func(_ context.Context, d Domain) (Domain, error) { return d, nil })
	if err != nil || revision != 3 {
		t.Fatalf("no-op Update = revision %d err=%v, want 3", revision, err)
	}
	want("no-op Update", 3)

	if err := s.Put(t.Context(), scope, EmptyDomain()); err != nil {
		t.Fatal(err)
	}
	want("second Put", 4)
}

func contractUpdateError(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	boom := errors.New("boom")
	_, _, err := s.Update(t.Context(), scope, func(_ context.Context, d Domain) (Domain, error) {
		return appendSubmission("a")(t.Context(), d)
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = s.Update(t.Context(), scope, func(_ context.Context, d Domain) (Domain, error) {
		d, _ = appendSubmission("b")(t.Context(), d)
		return d, boom
	})
	if err != boom {
		t.Fatalf("err = %v, want the fn error unchanged", err)
	}
	got, err := s.GetOpen(t.Context(), scope)
	if err != nil || len(got.Submissions) != 1 {
		t.Fatalf("stored = %#v err=%v, want the failed Update unwritten", got, err)
	}
	if revision, err := s.Revision(t.Context(), scope); err != nil || revision != 1 {
		t.Fatalf("revision = %d err=%v, want 1", revision, err)
	}

	missing := Scope{Org: org, Stream: "missing"}
	if _, _, err := s.Update(t.Context(), missing, func(context.Context, Domain) (Domain, error) { return Domain{}, boom }); err != boom {
		t.Fatalf("err = %v, want the fn error unchanged", err)
	}
	if _, err := s.GetOpen(t.Context(), missing); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after failed first Update = %v, want ErrNotFound", err)
	}
}

func contractUpdateMissing(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	var seen Domain
	got, revision, err := s.Update(t.Context(), scope, func(_ context.Context, d Domain) (Domain, error) {
		seen = d
		return appendSubmission("a")(t.Context(), d)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen.Submissions) != 0 || len(seen.JobInstances) != 0 || seen.Entities == nil {
		t.Fatalf("fn input = %#v, want EmptyDomain", seen)
	}
	if revision != 1 || len(got.Submissions) != 1 {
		t.Fatalf("Update = revision %d domain %#v", revision, got)
	}
	stored, err := s.GetOpen(t.Context(), scope)
	if err != nil || len(stored.Submissions) != 1 {
		t.Fatalf("stored = %#v err=%v", stored, err)
	}
}

// Undeclared fact edits are only caught by the applyTo/equivalence gate after
// deriveDomainWrite; both Memory and Mongo must refuse and leave the head alone.
func contractUpdateRejectsUndeclaredFactEdit(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	seed := EmptyDomain()
	putKind(&seed, "lot", EntityMap{"L1": {"client": "NO"}})
	seed.Submissions = []Submission{{JobID: "intake", TaskID: "register", UserID: "ada"}}
	if err := s.Put(t.Context(), scope, seed); err != nil {
		t.Fatal(err)
	}

	_, _, err := s.Update(t.Context(), scope, func(_ context.Context, d Domain) (Domain, error) {
		d.Entities["lot"]["L1"]["client"] = "SU"
		d.Submissions = append(d.Submissions, Submission{JobID: "j", TaskID: "t", UserID: "ada"})
		return d, nil
	})
	want := "org: update result differs from the write derived from its Submissions"
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
	if revision, err := s.Revision(t.Context(), scope); err != nil || revision != 1 {
		t.Fatalf("revision = %d err=%v, want 1", revision, err)
	}
	got, err := s.GetOpen(t.Context(), scope)
	if err != nil || got.Kind("lot")["L1"]["client"] != "NO" || len(got.Submissions) != 1 {
		t.Fatalf("stored = %#v err=%v, want original facts and submissions", got, err)
	}
}

func contractMintThenPatch(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	if _, _, err := s.Update(t.Context(), scope, func(_ context.Context, d Domain) (Domain, error) {
		return Mutate(d, MutateRequest{
			JobID: "intake", TaskID: "register", JobInstanceID: "L1", UserID: "ada",
			Timestamp:      "2026-10-29T15:00:00Z",
			NewJobInstance: &JobInstance{JobID: "intake", ID: "L1", Label: "L1"},
			Ops: []MutateOp{
				MintOp{Entity: "lot", ID: "L1", Set: map[string]any{"client": "NO", "note": "x"}},
				MintOp{Entity: "pallet", ID: "L1.1", Set: map[string]any{"lotId": "L1"}},
			},
		})
	}); err != nil {
		t.Fatal(err)
	}
	_, revision, err := s.Update(t.Context(), scope, func(_ context.Context, d Domain) (Domain, error) {
		return Mutate(d, MutateRequest{
			JobID: "intake", TaskID: "weightCheck", JobInstanceID: "L1", UserID: "ada",
			Timestamp: "2026-10-29T15:00:01Z",
			Ops:       []MutateOp{PatchOp{Entity: "lot", ID: "L1", Set: map[string]any{"client": "SU", "note": nil}}},
		})
	})
	if err != nil || revision != 2 {
		t.Fatalf("patch Update = revision %d err=%v", revision, err)
	}

	got, err := s.GetOpen(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	if lot := got.Kind("lot")["L1"]; len(lot) != 1 || lot["client"] != "SU" {
		t.Fatalf("lot = %#v, want only client=SU (null unsets note)", lot)
	}
	if got.Kind("pallet")["L1.1"]["lotId"] != "L1" || len(got.Kind("pallet")) != 1 || len(got.Kind("lot")) != 1 {
		t.Fatalf("entities = %#v, want the untouched pallet unchanged", got.Entities)
	}
	if len(got.Submissions) != 2 || got.Submissions[0].TaskID != "register" || got.Submissions[1].TaskID != "weightCheck" {
		t.Fatalf("submissions = %#v, want both in write order", got.Submissions)
	}
	if len(got.JobInstances) != 1 || got.JobInstances[0].ID != "L1" {
		t.Fatalf("job instances = %#v", got.JobInstances)
	}
}

func contractCreatedAt(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	// Whole seconds: Mongo dates keep milliseconds.
	minted := time.Date(2026, 10, 29, 15, 0, 0, 0, time.UTC)
	patched := minted.Add(time.Hour)
	if _, _, err := s.Update(t.Context(), scope, func(_ context.Context, d Domain) (Domain, error) {
		return Mutate(d, MutateRequest{
			JobID: "intake", TaskID: "register", UserID: "ada", CreatedAt: minted,
			Ops: []MutateOp{
				MintOp{Entity: "lot", ID: "L1", Set: map[string]any{"client": "NO"}},
				MintOp{Entity: "pallet", ID: "L1.1"},
			},
		})
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Update(t.Context(), scope, func(_ context.Context, d Domain) (Domain, error) {
		return Mutate(d, MutateRequest{
			JobID: "intake", TaskID: "weightCheck", UserID: "ada", CreatedAt: patched,
			Ops: []MutateOp{PatchOp{Entity: "lot", ID: "L1", Set: map[string]any{"client": "SU"}}},
		})
	}); err != nil {
		t.Fatal(err)
	}

	got, err := s.GetOpen(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range [][2]string{{"lot", "L1"}, {"pallet", "L1.1"}} {
		if at := got.EntityMeta[id[0]][id[1]].CreatedAt; !at.Equal(minted) {
			t.Fatalf("%s/%s CreatedAt = %v, want the mint time %v", id[0], id[1], at, minted)
		}
	}
	if got.Kind("lot")["L1"]["client"] != "SU" {
		t.Fatalf("lot = %#v, want the patch applied", got.Kind("lot")["L1"])
	}
}

func contractDeleteExceptStream(t *testing.T, s DomainStore, org string) {
	keep := Scope{Org: org, Stream: "keep"}
	drop := Scope{Org: org, Stream: "drop"}
	otherOrg := Scope{Org: org + "-other", Stream: "drop"}
	for _, scope := range []Scope{keep, drop, otherOrg} {
		if err := s.Put(t.Context(), scope, domainFromKinds(map[string]EntityMap{"lot": {"L1": {"client": "NO"}}})); err != nil {
			t.Fatal(err)
		}
	}

	if err := s.DeleteExceptStream(t.Context(), org, "keep"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetOpen(t.Context(), drop); !errors.Is(err, ErrNotFound) {
		t.Fatalf("dropped stream Get = %v, want ErrNotFound", err)
	}
	if revision, err := s.Revision(t.Context(), drop); err != nil || revision != 0 {
		t.Fatalf("dropped stream revision = %d err=%v, want 0", revision, err)
	}
	for _, scope := range []Scope{keep, otherOrg} {
		got, err := s.GetOpen(t.Context(), scope)
		if err != nil || got.Kind("lot")["L1"]["client"] != "NO" {
			t.Fatalf("%v must survive: %#v err=%v", scope, got, err)
		}
	}
}

func contractIndependentScopes(t *testing.T, s DomainStore, org string) {
	a := Scope{Org: org, Stream: "a"}
	b := Scope{Org: org, Stream: "b"}
	if err := s.Put(t.Context(), a, domainFromKinds(map[string]EntityMap{"truck": {"T-A": {"mark": "a"}}})); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Update(t.Context(), b, appendSubmission("x")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Update(t.Context(), b, appendSubmission("y")); err != nil {
		t.Fatal(err)
	}

	gotA, err := s.GetOpen(t.Context(), a)
	if err != nil || gotA.Kind("truck")["T-A"]["mark"] != "a" || len(gotA.Submissions) != 0 {
		t.Fatalf("scope a = %#v err=%v", gotA, err)
	}
	gotB, err := s.GetOpen(t.Context(), b)
	if err != nil || len(gotB.Kind("truck")) != 0 || len(gotB.Submissions) != 2 {
		t.Fatalf("scope b = %#v err=%v", gotB, err)
	}
	revA, _ := s.Revision(t.Context(), a)
	revB, _ := s.Revision(t.Context(), b)
	if revA != 1 || revB != 2 {
		t.Fatalf("revisions = %d, %d, want 1, 2", revA, revB)
	}
}

// mintCounting mints one lot and takes its bucket's next number, the way a numbered Commit does.
func mintCounting(id, bucket string) func(context.Context, Domain) (Domain, error) {
	return func(_ context.Context, d Domain) (Domain, error) {
		next, err := Mutate(d, MutateRequest{
			JobID: "intake", TaskID: "register", UserID: "ada",
			Ops: []MutateOp{MintOp{Entity: "lot", ID: id}},
		})
		if err != nil {
			return Domain{}, err
		}
		setCounter(&next, "lot", bucket, next.Counters["lot"][bucket]+1)
		return next, nil
	}
}

func contractCounters(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	// Buckets are values, so separators and dots must survive storage.
	buckets := []string{"NO/2026-10-29", "a.b", "", "x_y"}
	seeded := EmptyDomain()
	for i, bucket := range buckets {
		setCounter(&seeded, "lot", bucket, int64(i+1))
	}
	setCounter(&seeded, "kind.x", "b.c", 7)
	if err := s.Put(t.Context(), scope, seeded); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetOpen(t.Context(), scope)
	if err != nil || !domainsEquivalent(got, seeded) {
		t.Fatalf("Put/Get counters = %#v err=%v, want %#v", got.Counters, err, seeded.Counters)
	}

	if _, _, err := s.Update(t.Context(), scope, mintCounting("L1", "a.b")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Update(t.Context(), scope, mintCounting("L2", "NEW/bucket")); err != nil {
		t.Fatal(err)
	}
	got, err = s.GetOpen(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]int64{
		"lot":    {"NO/2026-10-29": 1, "a.b": 3, "": 3, "x_y": 4, "NEW/bucket": 1},
		"kind.x": {"b.c": 7},
	}
	if !reflect.DeepEqual(got.Counters, want) {
		t.Fatalf("counters = %#v, want %#v", got.Counters, want)
	}

	if err := s.Put(t.Context(), scope, domainFromKinds(map[string]EntityMap{"lot": {"L9": {}}})); err != nil {
		t.Fatal(err)
	}
	got, err = s.GetOpen(t.Context(), scope)
	if err != nil || len(got.Counters) != 0 {
		t.Fatalf("Put must replace counters, got %#v err=%v", got.Counters, err)
	}

	other := Scope{Org: org, Stream: "other"}
	if _, _, err := s.Update(t.Context(), other, mintCounting("L1", "b")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Update(t.Context(), scope, mintCounting("L1", "b")); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteExceptStream(t.Context(), org, "main"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetOpen(t.Context(), other); !errors.Is(err, ErrNotFound) {
		t.Fatalf("dropped stream Get = %v, want ErrNotFound", err)
	}
	// Recreating a dropped scope starts its counters at zero, and the kept one is untouched.
	if _, _, err := s.Update(t.Context(), other, mintCounting("L1", "b")); err != nil {
		t.Fatal(err)
	}
	for _, scope := range []Scope{scope, other} {
		got, err = s.GetOpen(t.Context(), scope)
		if err != nil || got.Counters["lot"]["b"] != 1 {
			t.Fatalf("%v counters = %#v err=%v, want b=1", scope, got.Counters, err)
		}
	}
}

func contractCountersUpdateError(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	boom := errors.New("boom")
	if _, _, err := s.Update(t.Context(), scope, mintCounting("L1", "b")); err != nil {
		t.Fatal(err)
	}
	_, _, err := s.Update(t.Context(), scope, func(_ context.Context, d Domain) (Domain, error) {
		next, err := mintCounting("L2", "b")(t.Context(), d)
		if err != nil {
			return Domain{}, err
		}
		return next, boom
	})
	if err != boom {
		t.Fatalf("err = %v, want the fn error unchanged", err)
	}
	// A write that changes a counter without the mint that accounts for it is refused whole.
	if _, _, err := s.Update(t.Context(), scope, func(_ context.Context, d Domain) (Domain, error) {
		d = cloneDomain(d)
		d.Submissions = append(d.Submissions, Submission{JobID: "j", TaskID: "t", UserID: "ada"})
		setCounter(&d, "lot", "b", 5)
		return d, nil
	}); err == nil {
		t.Fatal("want a counter write no mint accounts for refused")
	}
	got, err := s.GetOpen(t.Context(), scope)
	if err != nil || got.Counters["lot"]["b"] != 1 || len(got.Kind("lot")) != 1 {
		t.Fatalf("stored = %#v err=%v, want the failed Updates unwritten", got, err)
	}
	if revision, err := s.Revision(t.Context(), scope); err != nil || revision != 1 {
		t.Fatalf("revision = %d err=%v, want 1", revision, err)
	}
}

func contractListEntitiesByCreatedAt(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	day0 := time.Date(2026, 3, 10, 10, 0, 0, 0, time.UTC)
	day1 := time.Date(2026, 3, 11, 10, 0, 0, 0, time.UTC)
	day2 := time.Date(2026, 3, 12, 10, 0, 0, 0, time.UTC)
	domain := EmptyDomain()
	closedAt := time.Date(2026, 3, 11, 18, 0, 0, 0, time.UTC)
	putKind(&domain, "lot", EntityMap{
		"in":     {"n": 1},
		"closed": {"n": 9},
		"early":  {"n": 0},
		"late":   {"n": 2},
	})
	domain.EntityMeta = map[string]map[string]EntityMeta{
		"lot": {
			"early":  {CreatedAt: day0},
			"in":     {CreatedAt: day1},
			"closed": {CreatedAt: day1, Closing: Closing{Instance: "T1", At: closedAt}},
			"late":   {CreatedAt: day2},
		},
	}
	if err := s.Put(t.Context(), scope, domain); err != nil {
		t.Fatal(err)
	}

	from := time.Date(2026, 3, 11, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 3, 12, 0, 0, 0, 0, time.UTC)
	got, meta, err := s.ListEntitiesByCreatedAt(t.Context(), scope, "lot", from, to)
	if err != nil {
		t.Fatal(err)
	}
	// Mongo decodes numeric facts as float64, Memory keeps int.
	if len(got) != 2 || fmt.Sprint(got["in"]["n"]) != "1" || fmt.Sprint(got["closed"]["n"]) != "9" {
		t.Fatalf("window = %#v, want in and closed", got)
	}
	if !meta["in"].CreatedAt.Equal(day1) {
		t.Fatalf("meta = %#v", meta)
	}
	if !meta["closed"].Closing.Closed() || meta["closed"].Closing.Instance != "T1" {
		t.Fatalf("closed meta = %#v", meta["closed"])
	}

	if _, _, err := s.ListEntitiesByCreatedAt(t.Context(), Scope{Org: org, Stream: "missing"}, "lot", from, to); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing scope = %v, want ErrNotFound", err)
	}
}

func contractListEntitiesByKind(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	created := time.Date(2026, 3, 11, 10, 0, 0, 0, time.UTC)
	closedAt := time.Date(2026, 3, 11, 18, 0, 0, 0, time.UTC)
	domain := EmptyDomain()
	putKind(&domain, "lot", EntityMap{
		"open":   {"locked": false},
		"closed": {"locked": true},
	})
	domain.EntityMeta = map[string]map[string]EntityMeta{
		"lot": {
			"open":   {CreatedAt: created},
			"closed": {CreatedAt: created, Closing: Closing{Instance: "T1", At: closedAt}},
		},
	}
	if err := s.Put(t.Context(), scope, domain); err != nil {
		t.Fatal(err)
	}

	got, meta, err := s.ListEntitiesByKind(t.Context(), scope, "lot")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["open"] == nil || got["closed"] == nil {
		t.Fatalf("by kind = %#v, want open and closed", got)
	}
	if meta["closed"].Closing.Instance != "T1" || !meta["closed"].Closing.Closed() {
		t.Fatalf("closed meta = %#v", meta["closed"])
	}

	empty, emptyMeta, err := s.ListEntitiesByKind(t.Context(), scope, "missing")
	if err != nil || len(empty) != 0 || len(emptyMeta) != 0 {
		t.Fatalf("empty kind = %#v %#v err=%v", empty, emptyMeta, err)
	}
}

func contractListEntitiesKindAndScope(t *testing.T, s DomainStore, org string) {
	a := Scope{Org: org, Stream: "a"}
	b := Scope{Org: org, Stream: "b"}
	created := time.Date(2026, 3, 11, 10, 0, 0, 0, time.UTC)
	da := EmptyDomain()
	putKind(&da, "lot", EntityMap{"L-a": {"x": 1}})
	putKind(&da, "pallet", EntityMap{"P-a": {"lotId": "L-a"}})
	da.EntityMeta = map[string]map[string]EntityMeta{
		"lot":    {"L-a": {CreatedAt: created}},
		"pallet": {"P-a": {CreatedAt: created}},
	}
	db := EmptyDomain()
	putKind(&db, "lot", EntityMap{"L-b": {"x": 2}})
	db.EntityMeta = map[string]map[string]EntityMeta{
		"lot": {"L-b": {CreatedAt: created}},
	}
	if err := s.Put(t.Context(), a, da); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(t.Context(), b, db); err != nil {
		t.Fatal(err)
	}

	lots, _, err := s.ListEntitiesByKind(t.Context(), a, "lot")
	if err != nil || len(lots) != 1 || lots["L-a"] == nil {
		t.Fatalf("scope a lots = %#v err=%v", lots, err)
	}
	pallets, _, err := s.ListEntitiesByKind(t.Context(), a, "pallet")
	if err != nil || len(pallets) != 1 || pallets["P-a"] == nil {
		t.Fatalf("scope a pallets = %#v err=%v", pallets, err)
	}
	from := time.Date(2026, 3, 11, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 3, 12, 0, 0, 0, 0, time.UTC)
	blots, _, err := s.ListEntitiesByCreatedAt(t.Context(), b, "lot", from, to)
	if err != nil || len(blots) != 1 || blots["L-b"] == nil {
		t.Fatalf("scope b window = %#v err=%v", blots, err)
	}
}

// newestPage reads one page and returns its ids in the order the caller restores.
func newestPage(t *testing.T, s DomainStore, scope Scope, kind string, after EntityCursor, limit int) ([]string, map[string]EntityMeta) {
	t.Helper()
	got, meta, err := s.ListEntitiesNewest(t.Context(), scope, kind, after, limit)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(got))
	for id := range got {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := meta[ids[i]].CreatedAt, meta[ids[j]].CreatedAt
		if !a.Equal(b) {
			return a.After(b)
		}
		return ids[i] > ids[j]
	})
	return ids, meta
}

func putNewestFixture(t *testing.T, s DomainStore, scope Scope) {
	t.Helper()
	day := func(d int) time.Time { return time.Date(2026, 3, d, 10, 0, 0, 0, time.UTC) }
	domain := EmptyDomain()
	putKind(&domain, "lot", EntityMap{"a": {"n": 1}, "b": {"n": 2}, "c": {"n": 3}, "d": {"n": 4}, "e": {"n": 5}})
	domain.EntityMeta = map[string]map[string]EntityMeta{
		"lot": {
			"a": {CreatedAt: day(10)},
			"b": {CreatedAt: day(12)},
			"c": {CreatedAt: day(12)},
			"d": {CreatedAt: day(11), Closing: Closing{Instance: "T1", At: day(13)}},
			"e": {CreatedAt: day(12)},
		},
	}
	if err := s.Put(t.Context(), scope, domain); err != nil {
		t.Fatal(err)
	}
}

func contractListEntitiesNewestOrder(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	putNewestFixture(t, s, scope)
	// Newest first; the three entities created together fall back to id, descending.
	ids, meta := newestPage(t, s, scope, "lot", EntityCursor{}, 10)
	if got := strings.Join(ids, ","); got != "e,c,b,d,a" {
		t.Fatalf("order=%s, want e,c,b,d,a (closed d included)", got)
	}
	if !meta["d"].Closing.Closed() {
		t.Fatalf("meta=%#v", meta["d"])
	}
	if ids, _ := newestPage(t, s, scope, "lot", EntityCursor{}, 0); len(ids) != 0 {
		t.Fatalf("limit 0 returned %v", ids)
	}
	if ids, _ := newestPage(t, s, scope, "lot", EntityCursor{}, 2); strings.Join(ids, ",") != "e,c" {
		t.Fatalf("limit 2 returned %v", ids)
	}
	if _, _, err := s.ListEntitiesNewest(t.Context(), Scope{Org: org, Stream: "missing"}, "lot", EntityCursor{}, 5); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing scope = %v, want ErrNotFound", err)
	}
}

func contractListEntitiesNewestPages(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	putNewestFixture(t, s, scope)
	var walked []string
	cursor := EntityCursor{}
	for pages := 0; pages < 10; pages++ {
		ids, meta := newestPage(t, s, scope, "lot", cursor, 2)
		if len(ids) == 0 {
			break
		}
		walked = append(walked, ids...)
		last := ids[len(ids)-1]
		cursor = EntityCursor{CreatedAt: meta[last].CreatedAt, ID: last}
	}
	if got := strings.Join(walked, ","); got != "e,c,b,d,a" {
		t.Fatalf("paged walk=%s, want every entity once in order", got)
	}
	// The cursor is exclusive, and a tie on creation time resumes by id.
	day12 := time.Date(2026, 3, 12, 10, 0, 0, 0, time.UTC)
	if ids, _ := newestPage(t, s, scope, "lot", EntityCursor{CreatedAt: day12, ID: "c"}, 10); strings.Join(ids, ",") != "b,d,a" {
		t.Fatalf("after c: %v, want b,d,a", ids)
	}
	if ids, _ := newestPage(t, s, scope, "lot", EntityCursor{CreatedAt: day12, ID: "a"}, 10); strings.Join(ids, ",") != "d,a" {
		t.Fatalf("a cursor id below the tie keeps only older entities: %v", ids)
	}
}

func contractListEntitiesNewestIsolation(t *testing.T, s DomainStore, org string) {
	a, b := Scope{Org: org, Stream: "a"}, Scope{Org: org, Stream: "b"}
	created := time.Date(2026, 3, 11, 10, 0, 0, 0, time.UTC)
	da, db := EmptyDomain(), EmptyDomain()
	putKind(&da, "lot", EntityMap{"L-a": {"x": 1}})
	putKind(&da, "pallet", EntityMap{"P-a": {"x": 1}})
	putKind(&db, "lot", EntityMap{"L-b": {"x": 2}})
	da.EntityMeta = map[string]map[string]EntityMeta{"lot": {"L-a": {CreatedAt: created}}, "pallet": {"P-a": {CreatedAt: created}}}
	db.EntityMeta = map[string]map[string]EntityMeta{"lot": {"L-b": {CreatedAt: created}}}
	if err := s.Put(t.Context(), a, da); err != nil {
		t.Fatal(err)
	}
	if err := s.Put(t.Context(), b, db); err != nil {
		t.Fatal(err)
	}
	if ids, _ := newestPage(t, s, a, "lot", EntityCursor{}, 10); strings.Join(ids, ",") != "L-a" {
		t.Fatalf("scope a lots=%v", ids)
	}
	if ids, _ := newestPage(t, s, a, "pallet", EntityCursor{}, 10); strings.Join(ids, ",") != "P-a" {
		t.Fatalf("scope a pallets=%v", ids)
	}
	if ids, _ := newestPage(t, s, b, "pallet", EntityCursor{}, 10); len(ids) != 0 {
		t.Fatalf("scope b has no pallets: %v", ids)
	}
}

func contractListClosedJobInstances(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	closedEarly := time.Date(2026, 3, 11, 18, 0, 0, 0, time.UTC)
	closedLate := time.Date(2026, 3, 12, 9, 0, 0, 0, time.UTC)
	domain := EmptyDomain()
	domain.JobInstances = []JobInstance{
		{JobID: "intake", ID: "T1", Label: "Truck 1", Closing: Closing{Instance: "T1", At: closedEarly}},
		{JobID: "lot_processing", ID: "L1", Label: "Lot 1", Closing: Closing{Instance: "L1", At: closedEarly}},
		{JobID: "intake", ID: "T2", Label: "Truck 2", Closing: Closing{Instance: "T2", At: closedLate}},
		{JobID: "intake", ID: "T3", Label: "Truck 3"},
		{JobID: "intake", ID: "T4", Label: "Truck 4", Closing: Closing{Instance: "T4", At: closedLate.Add(time.Hour)}},
	}
	if err := s.Put(t.Context(), scope, domain); err != nil {
		t.Fatal(err)
	}

	first, total, err := s.ListClosedJobInstances(t.Context(), scope, "intake", 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	wantList(t, "first page", jobInstanceIDs(Domain{JobInstances: first}), "intake/T4", "intake/T2")
	if total != 3 {
		t.Fatalf("total = %d, want 3 closed intake (open T3 omitted)", total)
	}
	second, total, err := s.ListClosedJobInstances(t.Context(), scope, "intake", 2, 2)
	if err != nil || total != 3 {
		t.Fatalf("second page total = %d err=%v", total, err)
	}
	wantList(t, "second page", jobInstanceIDs(Domain{JobInstances: second}), "intake/T1")
	if got := second[0]; got.Label != "Truck 1" || got.Closing.Instance != "T1" || !got.Closing.At.Equal(closedEarly) {
		t.Fatalf("closed Job instance = %+v", got)
	}
	past, total, err := s.ListClosedJobInstances(t.Context(), scope, "intake", 9, 2)
	if err != nil || total != 3 || len(past) != 0 {
		t.Fatalf("offset past the end = %+v total=%d err=%v", past, total, err)
	}

	none, total, err := s.ListClosedJobInstances(t.Context(), scope, "intake", 0, 0)
	if err != nil || len(none) != 0 || total != len(first)+len(second) {
		t.Fatalf("limit 0 counts only: page=%v total=%d err=%v", none, total, err)
	}
	if _, _, err := s.ListClosedJobInstances(t.Context(), Scope{Org: org, Stream: "missing"}, "intake", 0, 2); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing scope = %v, want ErrNotFound", err)
	}
}

func contractListEntitiesByRef(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	created := time.Date(2026, 3, 11, 10, 0, 0, 0, time.UTC)
	closedAt := time.Date(2026, 3, 11, 18, 0, 0, 0, time.UTC)
	entities := map[string]EntityKindSpec{
		"container": {Refs: map[string]string{"sourceLotId": "lot", "secondarySourceLotId": "lot"}},
	}
	mint := func(id string, facts map[string]any) func(context.Context, Domain) (Domain, error) {
		return func(_ context.Context, d Domain) (Domain, error) {
			return Mutate(d, MutateRequest{
				JobID: "j", TaskID: "t", UserID: "ada", CreatedAt: created, Entities: entities,
				Ops: []MutateOp{MintOp{Entity: "container", ID: id, Set: facts}},
			})
		}
	}
	for id, facts := range map[string]map[string]any{
		"C-open":      {"sourceLotId": "L1"},
		"C-closed":    {"sourceLotId": "L1"},
		"C-secondary": {"sourceLotId": "L2", "secondarySourceLotId": "L1"},
		"C-other":     {"sourceLotId": "L2"},
		"C-moving":    {"sourceLotId": "L3"},
		"C-nonstring": {"sourceLotId": 7},
	} {
		if _, _, err := s.Update(t.Context(), scope, mint(id, facts)); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := s.Update(t.Context(), scope, func(_ context.Context, d Domain) (Domain, error) {
		setEntityClosing(&d, "container", "C-closed", Closing{Instance: "T1", At: closedAt})
		d.Submissions = append(d.Submissions, Submission{JobID: "j", TaskID: "close", UserID: "ada"})
		return d, nil
	}); err != nil {
		t.Fatal(err)
	}

	got, meta, err := s.ListEntitiesByRef(t.Context(), scope, "container", "sourceLotId", []string{"L1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["C-open"] == nil || got["C-closed"] == nil {
		t.Fatalf("sourceLotId L1 = %#v, want C-open and C-closed (the secondary ref is a different field)", got)
	}
	if !meta["C-closed"].Closing.Closed() {
		t.Fatalf("closed meta = %#v", meta["C-closed"])
	}
	if want := []string{refValue("sourceLotId", "L1")}; !reflect.DeepEqual(meta["C-open"].Refs, want) {
		t.Fatalf("C-open refs = %#v, want %#v", meta["C-open"].Refs, want)
	}

	got, _, err = s.ListEntitiesByRef(t.Context(), scope, "container", "secondarySourceLotId", []string{"L1", "L9"})
	if err != nil || len(got) != 1 || got["C-secondary"] == nil {
		t.Fatalf("secondarySourceLotId L1 = %#v err=%v", got, err)
	}
	got, _, err = s.ListEntitiesByRef(t.Context(), scope, "container", "sourceLotId", []string{"L1", "L2"})
	if err != nil || len(got) != 4 {
		t.Fatalf("sourceLotId L1,L2 = %#v err=%v, want 4 (not the non-string ref)", got, err)
	}

	if _, _, err := s.Update(t.Context(), scope, func(_ context.Context, d Domain) (Domain, error) {
		return Mutate(d, MutateRequest{
			JobID: "j", TaskID: "t", UserID: "ada", Entities: entities,
			Ops: []MutateOp{PatchOp{Entity: "container", ID: "C-moving", Set: map[string]any{"sourceLotId": "L4"}}},
		})
	}); err != nil {
		t.Fatal(err)
	}
	if old, _, err := s.ListEntitiesByRef(t.Context(), scope, "container", "sourceLotId", []string{"L3"}); err != nil || len(old) != 0 {
		t.Fatalf("after the patch L3 = %#v err=%v, want none", old, err)
	}
	if moved, movedMeta, err := s.ListEntitiesByRef(t.Context(), scope, "container", "sourceLotId", []string{"L4"}); err != nil || len(moved) != 1 || moved["C-moving"] == nil {
		t.Fatalf("after the patch L4 = %#v err=%v", moved, err)
	} else if !movedMeta["C-moving"].CreatedAt.Equal(created) {
		t.Fatalf("a patch moved CreatedAt to %v", movedMeta["C-moving"].CreatedAt)
	}

	empty, emptyMeta, err := s.ListEntitiesByRef(t.Context(), scope, "container", "sourceLotId", nil)
	if err != nil || len(empty) != 0 || len(emptyMeta) != 0 {
		t.Fatalf("empty ids = %#v %#v err=%v", empty, emptyMeta, err)
	}
	if _, _, err := s.ListEntitiesByRef(t.Context(), Scope{Org: org, Stream: "missing"}, "container", "sourceLotId", []string{"L1"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing scope = %v, want ErrNotFound", err)
	}
}

func contractListEntitiesByRefIgnoresRecordsWithoutRefs(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	domain := EmptyDomain()
	putKind(&domain, "pallet", EntityMap{"P-old": {"lotId": "L1"}})
	if err := s.Put(t.Context(), scope, domain); err != nil {
		t.Fatal(err)
	}
	got, _, err := s.ListEntitiesByRef(t.Context(), scope, "pallet", "lotId", []string{"L1"})
	if err != nil || len(got) != 0 {
		t.Fatalf("a record written without refs = %#v err=%v, want it invisible", got, err)
	}
}

func takeFilesInJob(jobInstanceID string, files ...string) func(context.Context, Domain) (Domain, error) {
	return func(_ context.Context, d Domain) (Domain, error) {
		d.Submissions = append(d.Submissions, Submission{JobID: "job", TaskID: "t", JobInstanceID: jobInstanceID, Files: files})
		return d, nil
	}
}

func contractFilesInSubmissions(t *testing.T, s DomainStore, org string) {
	// Dots and underscores: a scope or an id must never be encoded like a fact key.
	scope := Scope{Org: org + ".a_b", Stream: "main.v1_x"}
	listed := func(scope Scope, ids ...string) string {
		t.Helper()
		got, err := s.FilesInSubmissions(t.Context(), scope, ids)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(sortedKeys(got), " ")
	}
	if got := listed(scope, "f1"); got != "" {
		t.Fatalf("a scope without a Domain lists %q", got)
	}
	closed := Closing{Instance: "J1", At: time.Date(2026, 3, 11, 18, 0, 0, 0, time.UTC)}
	domain := EmptyDomain()
	domain.JobInstances = []JobInstance{{JobID: "job", ID: "J1", Closing: closed}, {JobID: "job", ID: "J2"}}
	domain.Submissions = []Submission{{JobID: "job", TaskID: "t", JobInstanceID: "J1", Files: []string{"f1", "f2"}}}
	if err := s.Put(t.Context(), scope, domain); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Update(t.Context(), scope, takeFilesInJob("J2", "f3")); err != nil {
		t.Fatal(err)
	}
	open, err := s.GetOpen(t.Context(), scope)
	if err != nil || len(open.Submissions) != 1 || !slices.Equal(open.Submissions[0].Files, []string{"f3"}) {
		t.Fatalf("open Submissions = %+v, %v", open.Submissions, err)
	}
	if got := listed(Scope{Org: " " + scope.Org, Stream: scope.Stream + " "}, "f0", "f1", "f3"); got != "f1 f3" {
		t.Fatalf("listed = %q, want the closed f1 and the open f3", got)
	}
	if got := listed(Scope{Org: scope.Org, Stream: "other"}, "f1", "f3"); got != "" {
		t.Fatalf("another stream lists %q", got)
	}
	if _, err := s.FilesInSubmissions(t.Context(), Scope{Org: org}, []string{"f1"}); err == nil {
		t.Fatal("a scope without a stream must be an error, not an empty answer")
	}
}

func contractFileTakenOnce(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	closed := Closing{Instance: "J1", At: time.Date(2026, 3, 11, 18, 0, 0, 0, time.UTC)}
	domain := EmptyDomain()
	domain.JobInstances = []JobInstance{{JobID: "job", ID: "J1", Closing: closed}, {JobID: "job", ID: "J2"}}
	domain.Submissions = []Submission{{JobID: "job", TaskID: "t", JobInstanceID: "J1", Files: []string{"f1"}}}
	if err := s.Put(t.Context(), scope, domain); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Update(t.Context(), scope, takeFilesInJob("J2", "f2", "f1")); !errors.Is(err, ErrFileTaken) {
		t.Fatalf("taking a file of a closed Submission = %v", err)
	}
	// Both are wrong here: the stores must name the same one.
	_, _, err := s.Update(t.Context(), scope, func(ctx context.Context, d Domain) (Domain, error) {
		d.JobInstances = append(d.JobInstances, JobInstance{JobID: "job", ID: "J1"})
		return takeFilesInJob("J2", "f1")(ctx, d)
	})
	if !errors.Is(err, ErrFileTaken) {
		t.Fatalf("a taken file and the id of a closed record = %v", err)
	}
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Go(func() { _, _, errs[i] = s.Update(t.Context(), scope, takeFilesInJob("J2", "f2")) })
	}
	wg.Wait()
	won := 0
	for _, err := range errs {
		switch {
		case err == nil:
			won++
		case !errors.Is(err, ErrFileTaken):
			t.Errorf("a loser got %v", err)
		}
	}
	open, err := s.GetOpen(t.Context(), scope)
	if won != 1 || err != nil || len(open.Submissions) != 1 {
		t.Fatalf("%d writes took the file, %d Submissions, %v", won, len(open.Submissions), err)
	}
}
