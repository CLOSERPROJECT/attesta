//go:build integration
// +build integration

package org

import (
	"context"
	"errors"
	"fmt"
	"github.com/CLOSERPROJECT/attesta/server/internal/mongoenv"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestMongoDomainAndConfigStoreRoundTrip(t *testing.T) {
	db := livingTestMongoDB(t)
	ctx := t.Context()
	domains := NewMongoDomainStore(db)
	configs := NewMongoConfigStore(db)

	org := "mongo-roundtrip-" + t.Name()
	domain := domainFromKinds(map[string]EntityMap{
		"lot": {
			"NIR-1": {"client": "NO", "a.b": 42},
		},
		"kind.x": {"id.1": {"k.v": true}},
	})
	domain.Submissions = []Submission{{
		JobID: "intake", TaskID: "register", JobInstanceID: "NIR-1",
		UserID: "ada", Facts: map[string]any{"f.g": "h"},
		EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "lot", ID: "NIR-1"}},
	}}
	domain.JobInstances = []JobInstance{{JobID: "intake", ID: "NIR-1", Label: "L"}}
	if err := domains.Put(ctx, Scope{Org: org, Stream: "main"}, domain); err != nil {
		t.Fatal(err)
	}
	got, err := domains.GetOpen(ctx, Scope{Org: org, Stream: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind("lot")["NIR-1"]["client"] != "NO" {
		t.Fatalf("load = %#v", got.Kind("lot"))
	}
	switch got.Kind("lot")["NIR-1"]["a.b"].(type) {
	case int, int32, int64, float64:
	default:
		t.Fatalf("dotted fact = %#v", got.Kind("lot")["NIR-1"]["a.b"])
	}
	if got.Kind("kind.x")["id.1"]["k.v"] != true {
		t.Fatalf("extra entity = %#v", got.Entities)
	}
	if len(got.Submissions) != 1 || got.Submissions[0].Facts["f.g"] != "h" {
		t.Fatalf("submissions = %#v", got.Submissions)
	}

	cfg := submitCardinalityConfig()
	if err := configs.Put(ctx, Scope{Org: org, Stream: "main"}, "v1", cfg); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(ctx, Scope{Org: org, Stream: "main"}, "v1"); err != nil {
		t.Fatal(err)
	}
	loaded, err := configs.Get(ctx, Scope{Org: org, Stream: "main"}, "v1")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Version != "v1" || loaded.Org != org {
		t.Fatalf("loaded = %#v", loaded)
	}
	sessionVal, ok := loaded.Jobs.Get("session")
	if !ok || len(loaded.Jobs.Keys) != 1 || loaded.Jobs.Keys[0] != "session" {
		t.Fatalf("jobs = %#v", loaded.Jobs)
	}
	if _, typed := sessionVal.(Job); !typed {
		t.Fatalf("Get should normalize Job, got %T", sessionVal)
	}
	active, err := configs.ActiveVersion(ctx, Scope{Org: org, Stream: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if active != "v1" {
		t.Fatalf("active = %q", active)
	}
	if err := configs.SetActiveVersion(ctx, Scope{Org: org, Stream: "main"}, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("set active missing: %v", err)
	}
	if _, err := domains.GetOpen(ctx, Scope{Org: "no-such-org", Stream: "main"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing domain: %v", err)
	}
}

func TestMongoStoresSurviveReconnect(t *testing.T) {
	db := livingTestMongoDB(t)
	ctx := t.Context()
	org := "mongo-survive-" + t.Name()

	domains := NewMongoDomainStore(db)
	configs := NewMongoConfigStore(db)
	if err := domains.Put(ctx, Scope{Org: org, Stream: "main"}, domainFromKinds(map[string]EntityMap{"lot": {"L1": {"client": "NO"}}})); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Org = org
	if err := configs.Put(ctx, Scope{Org: org, Stream: "main"}, cfg.Version, cfg); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(ctx, Scope{Org: org, Stream: "main"}, cfg.Version); err != nil {
		t.Fatal(err)
	}

	// New store handles on the same DB simulate process restart with shared cluster.
	domains2 := NewMongoDomainStore(db)
	configs2 := NewMongoConfigStore(db)
	got, err := domains2.GetOpen(ctx, Scope{Org: org, Stream: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind("lot")["L1"]["client"] != "NO" {
		t.Fatalf("domain after reconnect = %#v", got)
	}
	active, err := configs2.ActiveVersion(ctx, Scope{Org: org, Stream: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if active != cfg.Version {
		t.Fatalf("active = %q", active)
	}
	loaded, err := configs2.Get(ctx, Scope{Org: org, Stream: "main"}, cfg.Version)
	if err != nil {
		t.Fatal(err)
	}
	intakeVal, ok := loaded.Jobs.Get("intake")
	if !ok {
		t.Fatalf("config jobs = %#v", loaded.Jobs.Keys)
	}
	if _, typed := intakeVal.(Job); !typed {
		t.Fatalf("Get should normalize Job, got %T", intakeVal)
	}
	_, task, err := lookupLeafTask(loaded, TaskPathRef{JobID: "intake", TaskID: "register"})
	if err != nil {
		t.Fatalf("lookupLeafTask after Mongo Get: %v", err)
	}
	if task == nil {
		t.Fatal("register task nil")
	}
}

func TestMongoSeedDemoWipe(t *testing.T) {
	db := livingTestMongoDB(t)
	ctx := t.Context()
	domains := NewMongoDomainStore(db)
	configs := NewMongoConfigStore(db)

	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	if err := domains.Put(ctx, Scope{Org: cfg.Org, Stream: cfg.Stream.Key}, domainFromKinds(map[string]EntityMap{"lot": {"L1": {"client": "NO"}}})); err != nil {
		t.Fatal(err)
	}
	seeded, err := SeedDemo(ctx, domains, configs, SeedOptions{WipeDomain: true})
	if err != nil {
		t.Fatal(err)
	}
	got, err := domains.GetOpen(ctx, Scope{Org: seeded.Org, Stream: seeded.Stream.Key})
	if err != nil {
		t.Fatal(err)
	}
	assertStagedPlanDomain(t, got)
	active, err := configs.ActiveVersion(ctx, Scope{Org: seeded.Org, Stream: seeded.Stream.Key})
	if err != nil {
		t.Fatal(err)
	}
	if active != fixtureVersion(t) {
		t.Fatalf("active = %q", active)
	}
}

func TestMongoDomainUpdateConcurrentAppendsAllLand(t *testing.T) {
	db := livingTestMongoDB(t)
	ctx := t.Context()
	domains := NewMongoDomainStore(db)
	org := "mongo-update-concurrent"

	// Fewer writers than maxDomainUpdateAttempts so a fair retry loop cannot exhaust.
	const n = maxDomainUpdateAttempts
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := domains.Update(ctx, Scope{Org: org, Stream: "main"}, appendSubmission(string(rune('a'+i)))); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	got, err := domains.GetOpen(ctx, Scope{Org: org, Stream: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Submissions) != n {
		t.Fatalf("submissions = %d, want %d", len(got.Submissions), n)
	}
}

func TestMongoCommitConcurrentMintsDistinctIDs(t *testing.T) {
	domains := NewMongoDomainStore(livingTestMongoDB(t))
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	c.Domains = domains
	op := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"administration"}}

	// Under maxDomainUpdateAttempts so jittered retries cannot exhaust.
	const n = 4
	var wg sync.WaitGroup
	ids := make(chan string, n)
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := c.Commit(context.Background(), FeragameScope(), op, CommitRequest{
				TaskPath: "intake/truckArrive", Value: truckArriveValue(), Mint: startingNewMint(),
			})
			if err != nil {
				t.Error(err)
				return
			}
			ids <- res.JobInstanceID
		}()
	}
	wg.Wait()
	close(ids)
	seen := map[string]bool{}
	for id := range ids {
		if seen[id] {
			t.Fatalf("duplicate minted id %q", id)
		}
		seen[id] = true
	}
	// A lost race retries without consuming its number, so the ids have no gaps.
	for i := 1; i <= n; i++ {
		if id := fmt.Sprintf("261029-%d", i); !seen[id] {
			t.Fatalf("minted ids = %v, want exactly 261029-1 to 261029-%d", seen, n)
		}
	}
	got, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if got.Counters["truck"]["2026-10-29"] != int64(n) {
		t.Fatalf("truck counters = %#v, want %d", got.Counters["truck"], n)
	}
	if len(got.Submissions) != n || len(got.Kind("truck")) != n {
		t.Fatalf("submissions=%d trucks=%d, want %d each", len(got.Submissions), len(got.Kind("truck")), n)
	}
}

func TestMongoJobThatIsNotRepeatableStartsOnce(t *testing.T) {
	testJobStartsOnceUnderConcurrentCommits(t, NewMongoDomainStore(livingTestMongoDB(t)))
}

func mongoParcelStores(t *testing.T) (DomainStore, DPPStore) {
	db := livingTestMongoDB(t)
	passports := NewMongoDPPStore(db)
	if err := passports.EnsureIndexes(t.Context()); err != nil {
		t.Fatal(err)
	}
	return NewMongoDomainStore(db), passports
}

func TestMongoPassportIsStoredWithTheDomainOrNotAtAll(t *testing.T) {
	testPassportIsStoredWithTheDomainOrNotAtAll(t, mongoParcelStores)
}

func TestMongoIssuedPassportIsSigned(t *testing.T) { testIssuedPassportIsSigned(t, mongoParcelStores) }

func TestMongoStoredPassportsAgreeWithTheirSignedText(t *testing.T) {
	testStoredPassportsAgreeWithTheirSignedText(t, mongoParcelStores)
}

func TestMongoPassportThatCannotBeSignedIsNotIssued(t *testing.T) {
	testPassportThatCannotBeSignedIsNotIssued(t, mongoParcelStores)
}

func TestMongoOfTwoCommitsIssuingTogetherOneIsStored(t *testing.T) {
	testOfTwoCommitsIssuingTogetherOneIsStored(t, mongoParcelStores)
}

// overtakenDPPStore lets another Commit store first, between a Commit's read of the Domain and its
// first Passport lookup.
type overtakenDPPStore struct {
	DPPStore
	overtake func()
}

func (s *overtakenDPPStore) Get(ctx context.Context, scope Scope, subjectID string) (DPPRecord, error) {
	if overtake := s.overtake; overtake != nil {
		s.overtake = nil
		overtake()
	}
	return s.DPPStore.Get(ctx, scope, subjectID)
}

func TestMongoACommitDecidesOnOneStateOfDomainAndPassports(t *testing.T) {
	h := newParcelHarnessOn(t, mongoParcelStores)
	parcel := h.sealed(map[string]any{"code": "P1", "serial": "S1"})
	winner := *h.committer
	overtaken := &overtakenDPPStore{DPPStore: h.passports}
	overtaken.overtake = func() {
		h.committer = &winner
		if _, err := h.commit("lock", parcel); err != nil {
			t.Errorf("the winning Commit: %v", err)
		}
	}
	loser := winner
	loser.DPPs = overtaken
	h.committer = &loser
	_, err := h.commit("lock", parcel)
	wantCommitErr(t, err, CodeClosed, "")
}

// A read inside the transaction can fail the way a write does.
func TestMongoUpdateRunsAgainWhenAReadInItLosesARace(t *testing.T) {
	store := NewMongoDomainStore(livingTestMongoDB(t))
	runs := 0
	_, _, err := store.Update(t.Context(), parcelScope, func(_ context.Context, d Domain) (Domain, error) {
		if runs++; runs == 1 {
			return Domain{}, fmt.Errorf("lookup: %w", mongo.CommandError{Labels: []string{"TransientTransactionError"}})
		}
		return d, nil
	})
	if err != nil || runs != 2 {
		t.Errorf("err = %v after %d runs, want stored on the second", err, runs)
	}
}

func TestMongoTheCommitThatClosesIssuesItsPassport(t *testing.T) {
	testTheCommitThatClosesIssuesItsPassport(t, mongoParcelStores)
}

func TestMongoDeclaredOutcomeClosesUnfinishedWork(t *testing.T) {
	db := livingTestMongoDB(t)
	store := NewMongoDomainStore(db)
	testDeclaredOutcomeClosesUnfinishedWork(t, store)
	for collection, want := range map[*mongo.Collection]int64{store.entities(): 0, store.submissions(): 0, store.jobInstances(): 1} {
		stamped, err := collection.CountDocuments(t.Context(), bson.D{{Key: "outcome", Value: bson.D{{Key: "$exists", Value: true}}}})
		if err != nil {
			t.Fatal(err)
		}
		if stamped != want {
			t.Errorf("%s has %d records with an outcome, want %d", collection.Name(), stamped, want)
		}
	}
}

func TestMongoFirstTaskCanStartAndEndAnInstance(t *testing.T) {
	testFirstTaskCanStartAndEndAnInstance(t, NewMongoDomainStore(livingTestMongoDB(t)))
}

func TestMongoAttemptThatLostLeavesNoPassport(t *testing.T) {
	domains, passports := mongoParcelStores(t)
	attempts := 0
	_, revision, err := domains.Update(t.Context(), parcelScope, func(_ context.Context, d Domain) (Domain, error) {
		return d, nil
	}, func(ctx context.Context) error {
		attempts++
		if err := passports.Create(ctx, DPPRecord{Org: "acme", Stream: "parcels", SubjectID: "P1", GTIN: "1", Lot: "A", Serial: "S1"}); err != nil {
			return err
		}
		if attempts == 1 {
			return errDomainRetry
		}
		return nil
	})
	if err != nil || revision != 1 || attempts != 2 {
		t.Fatalf("revision %d after %d attempts: %v", revision, attempts, err)
	}
	if _, err := passports.Get(t.Context(), parcelScope, "P1"); err != nil {
		t.Fatal(err)
	}
}

// The streams share no head, so only the Passport itself can stop the second one.
func TestMongoStreamsIssuingOneIdentityTogetherStoreItOnce(t *testing.T) {
	domains, passports := mongoParcelStores(t)
	const n = 4
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			scope := Scope{Org: "acme", Stream: fmt.Sprintf("s%d", i)}
			_, _, errs[i] = domains.Update(context.Background(), scope, func(_ context.Context, d Domain) (Domain, error) {
				return d, nil
			}, func(ctx context.Context) error {
				return passports.Create(ctx, DPPRecord{Org: scope.Org, Stream: scope.Stream, SubjectID: "P", GTIN: "1", Lot: "A", Serial: "S1"})
			})
		})
	}
	wg.Wait()
	stored := 0
	for i, err := range errs {
		scope := Scope{Org: "acme", Stream: fmt.Sprintf("s%d", i)}
		revision, revErr := domains.Revision(t.Context(), scope)
		if revErr != nil {
			t.Fatal(revErr)
		}
		_, getErr := passports.Get(t.Context(), scope, "P")
		switch {
		case err == nil:
			stored++
			if revision != 1 || getErr != nil {
				t.Errorf("%s stored: revision %d, passport %v", scope.Stream, revision, getErr)
			}
		case errors.Is(err, ErrDPPExists) || errors.Is(err, ErrDomainConflict):
			if revision != 0 || !errors.Is(getErr, ErrNotFound) {
				t.Errorf("%s refused: revision %d, passport %v", scope.Stream, revision, getErr)
			}
		default:
			t.Errorf("%s: %v", scope.Stream, err)
		}
	}
	if stored != 1 {
		t.Errorf("%d stored, want 1", stored)
	}
}

func TestMongoDomainPutBumpsRevisionSoStaleUpdateRetries(t *testing.T) {
	db := livingTestMongoDB(t)
	ctx := t.Context()
	domains := NewMongoDomainStore(db)
	org := "mongo-update-stale"

	if err := domains.Put(ctx, Scope{Org: org, Stream: "main"}, EmptyDomain()); err != nil {
		t.Fatal(err)
	}
	calls := 0
	_, _, err := domains.Update(ctx, Scope{Org: org, Stream: "main"}, func(_ context.Context, d Domain) (Domain, error) {
		calls++
		if calls == 1 {
			// Lands between this Update's read and its conditional write.
			if err := domains.Put(ctx, Scope{Org: org, Stream: "main"}, domainFromKinds(map[string]EntityMap{"lot": {"L1": {"client": "NO"}}})); err != nil {
				t.Fatal(err)
			}
		}
		return appendSubmission("a")(t.Context(), d)
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("fn calls = %d, want 2 (stale attempt retried)", calls)
	}
	got, err := domains.GetOpen(ctx, Scope{Org: org, Stream: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind("lot")["L1"]["client"] != "NO" || len(got.Submissions) != 1 {
		t.Fatalf("retry must build on the Put: %#v", got)
	}
}

func TestMongoDomainUpdateConflictWhenRetriesExhausted(t *testing.T) {
	db := livingTestMongoDB(t)
	ctx := t.Context()
	domains := NewMongoDomainStore(db)
	org := "mongo-update-exhausted"

	if err := domains.Put(ctx, Scope{Org: org, Stream: "main"}, EmptyDomain()); err != nil {
		t.Fatal(err)
	}
	_, _, err := domains.Update(ctx, Scope{Org: org, Stream: "main"}, func(_ context.Context, d Domain) (Domain, error) {
		if err := domains.Put(ctx, Scope{Org: org, Stream: "main"}, EmptyDomain()); err != nil {
			t.Fatal(err)
		}
		return d, nil
	})
	if !errors.Is(err, ErrDomainConflict) {
		t.Fatalf("err = %v, want ErrDomainConflict", err)
	}
}

func TestMongoStreamsOfOneOrgKeepSeparateDomainsAndActiveVersions(t *testing.T) {
	db := livingTestMongoDB(t)
	ctx := t.Context()
	domains := NewMongoDomainStore(db)
	configs := NewMongoConfigStore(db)

	recycling, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	other, err := LoadSecondStreamConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	org := "mongo-two-streams-" + t.Name()
	recycling.Org = org
	other.Org = org
	recycling.Version = "recycle-v1"
	other.Version = "other-v1"

	scopeA, err := ScopeFromConfig(recycling)
	if err != nil {
		t.Fatal(err)
	}
	scopeB, err := ScopeFromConfig(other)
	if err != nil {
		t.Fatal(err)
	}
	if err := configs.Put(ctx, scopeA, recycling.Version, recycling); err != nil {
		t.Fatal(err)
	}
	if err := configs.Put(ctx, scopeB, other.Version, other); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(ctx, scopeA, recycling.Version); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(ctx, scopeB, other.Version); err != nil {
		t.Fatal(err)
	}
	if err := domains.Put(ctx, scopeA, domainFromKinds(map[string]EntityMap{"truck": {"T-A": {"mark": "a"}}})); err != nil {
		t.Fatal(err)
	}
	if err := domains.Put(ctx, scopeB, domainFromKinds(map[string]EntityMap{"item": {"I-B": {"mark": "b"}}})); err != nil {
		t.Fatal(err)
	}

	streams, err := configs.ListStreams(ctx, org)
	if err != nil {
		t.Fatal(err)
	}
	wantStreams := []string{scopeA.Stream, scopeB.Stream}
	slices.Sort(wantStreams)
	if !slices.Equal(streams, wantStreams) {
		t.Fatalf("ListStreams = %v, want %v", streams, wantStreams)
	}
	activeA, err := configs.ActiveVersion(ctx, scopeA)
	if err != nil || activeA != recycling.Version {
		t.Fatalf("active A = %q err=%v", activeA, err)
	}
	activeB, err := configs.ActiveVersion(ctx, scopeB)
	if err != nil || activeB != other.Version {
		t.Fatalf("active B = %q err=%v", activeB, err)
	}
	gotA, err := domains.GetOpen(ctx, scopeA)
	if err != nil || gotA.Kind("truck")["T-A"]["mark"] != "a" || len(gotA.Kind("item")) != 0 {
		t.Fatalf("domain A = %#v err=%v", gotA, err)
	}
	gotB, err := domains.GetOpen(ctx, scopeB)
	if err != nil || gotB.Kind("item")["I-B"]["mark"] != "b" || len(gotB.Kind("truck")) != 0 {
		t.Fatalf("domain B = %#v err=%v", gotB, err)
	}
}

func TestMongoListActiveSeesARewriteFromAnotherProcess(t *testing.T) {
	db := livingTestMongoDB(t)
	ctx := t.Context()
	server, seed := NewMongoConfigStore(db), NewMongoConfigStore(db)
	digestOf := func() string {
		t.Helper()
		active, err := server.ListActive(ctx)
		if err != nil || len(active) != 1 {
			t.Fatalf("active = %+v err=%v, want one", active, err)
		}
		return active[0].Digest
	}

	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SeedFixtureConfigStore(seed); err != nil {
		t.Fatal(err)
	}
	first := digestOf()
	if _, err := SeedFixtureConfigStore(seed); err != nil {
		t.Fatal(err)
	}
	if digestOf() != first {
		t.Fatal("seeding the same Config again changed its digest")
	}
	cfg.Stream.Materials = []string{"glass"}
	if err := seed.Put(ctx, FeragameScope(), cfg.Version, cfg); !errors.Is(err, ErrConfigVersionTaken) {
		t.Fatalf("Put of other content = %v, want ErrConfigVersionTaken", err)
	}
	if digestOf() != first {
		t.Fatal("a refused Put changed the stored digest")
	}
}

func TestMongoListActiveOnIncompleteDocuments(t *testing.T) {
	db := livingTestMongoDB(t)
	ctx := t.Context()
	configs := NewMongoConfigStore(db)
	if _, err := SeedFixtureConfigStore(configs); err != nil {
		t.Fatal(err)
	}

	if _, err := configs.configs().UpdateMany(ctx, bson.M{}, bson.M{"$unset": bson.M{"payload": ""}}); err != nil {
		t.Fatal(err)
	}
	if active, err := configs.ListActive(ctx); err != nil || len(active) != 1 {
		t.Fatalf("active = %+v err=%v, want the list without reading a payload", active, err)
	}

	if _, err := configs.configs().UpdateMany(ctx, bson.M{}, bson.M{"$unset": bson.M{"digest": ""}}); err != nil {
		t.Fatal(err)
	}
	if _, err := configs.ListActive(ctx); err == nil || !strings.Contains(err.Error(), "seed it again") {
		t.Fatalf("err = %v, want a Config without a digest refused", err)
	}

	if _, err := configs.configs().DeleteMany(ctx, bson.M{}); err != nil {
		t.Fatal(err)
	}
	if active, err := configs.ListActive(ctx); err != nil || len(active) != 0 {
		t.Fatalf("active = %+v err=%v, want a pointer to a deleted Config left out", active, err)
	}
}

func TestMongoStreamsOfOneOrgKeepSeparateDPPsAndLinks(t *testing.T) {
	db := livingTestMongoDB(t)
	ctx := t.Context()
	passports := NewMongoDPPStore(db)
	links := NewMongoLinkStore(db)

	scopeA := Scope{Org: "mongo-dpp-" + t.Name(), Stream: "pv-recovery"}
	scopeB := Scope{Org: scopeA.Org, Stream: "other"}
	addr := SubmissionAddress{JobID: "intake", JobInstanceID: "T1", TaskID: "register"}
	ts := "2026-11-19T12:00:00.000000000Z"

	if err := passports.Create(ctx, DPPRecord{
		Org: scopeA.Org, Stream: scopeA.Stream, SubjectID: "L-A",
		GTIN: "09506000134352", Lot: "LOT-A", Serial: "L-A",
		Snapshot: map[string]any{}, IssuedAt: "t", DigitalLink: "/a",
	}); err != nil {
		t.Fatal(err)
	}
	if err := passports.Create(ctx, DPPRecord{
		Org: scopeB.Org, Stream: scopeB.Stream, SubjectID: "L-A",
		GTIN: "09506000134352", Lot: "LOT-B", Serial: "L-A",
		Snapshot: map[string]any{}, IssuedAt: "t", DigitalLink: "/b",
	}); err != nil {
		t.Fatal(err)
	}
	gotA, err := passports.Get(ctx, scopeA, "L-A")
	if err != nil || gotA.Lot != "LOT-A" || gotA.Stream != scopeA.Stream {
		t.Fatalf("passport A = %#v err=%v", gotA, err)
	}
	gotB, err := passports.Get(ctx, scopeB, "L-A")
	if err != nil || gotB.Lot != "LOT-B" || gotB.Stream != scopeB.Stream {
		t.Fatalf("passport B = %#v err=%v", gotB, err)
	}

	dup := DPPRecord{
		Org: scopeB.Org, Stream: scopeB.Stream, SubjectID: "L-dup",
		GTIN: "09506000134352", Lot: "LOT-A", Serial: "L-A",
		Snapshot: map[string]any{}, IssuedAt: "t", DigitalLink: "/dup",
	}
	if err := passports.Create(ctx, dup); !errors.Is(err, ErrDPPExists) {
		t.Fatalf("cross-stream identity = %v, want ErrDPPExists", err)
	}
	byID, err := passports.GetByIdentity(ctx, "09506000134352", "LOT-A", "L-A")
	if err != nil || byID.Stream != scopeA.Stream {
		t.Fatalf("GetByIdentity = %#v err=%v", byID, err)
	}

	if err := links.Put(ctx, scopeA, addr, ts, []HttpLinkItem{{Label: "A", URL: "blob:a", Action: HttpActionLink}}); err != nil {
		t.Fatal(err)
	}
	if err := links.Put(ctx, scopeB, addr, ts, []HttpLinkItem{{Label: "B", URL: "blob:b", Action: HttpActionDownload, Filename: "b.csv"}}); err != nil {
		t.Fatal(err)
	}
	storedA, err := links.Get(ctx, scopeA, addr, ts)
	if err != nil || len(storedA) != 1 || storedA[0].URL != "blob:a" {
		t.Fatalf("links A = %#v err=%v", storedA, err)
	}
	storedB, err := links.Get(ctx, scopeB, addr, ts)
	if err != nil || len(storedB) != 1 || storedB[0].Filename != "b.csv" {
		t.Fatalf("links B = %#v err=%v", storedB, err)
	}
}

func livingTestMongoDB(t *testing.T) *mongo.Database {
	t.Helper()
	// Only a missing Mongo that nobody named is a reason to skip.
	unavailable := t.Skipf
	if os.Getenv("MONGODB_URI") != "" {
		unavailable = t.Fatalf
	}
	uri := mongoenv.URI()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		unavailable("mongo store test: connect: %v", err)
	}
	t.Cleanup(func() { _ = client.Disconnect(context.Background()) })
	if err := client.Ping(ctx, nil); err != nil {
		unavailable("mongo store test: ping: %v", err)
	}
	dbName := "living_store_test"
	if override := os.Getenv("MONGODB_DATABASE"); override != "" {
		dbName = override + "_living_store_test"
	}
	db := client.Database(dbName)
	t.Cleanup(func() { _ = db.Drop(context.Background()) })
	return db
}
