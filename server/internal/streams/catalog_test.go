package streams

import (
	"context"
	"errors"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

// configStore counts loads and can fail or change under a load.
type configStore struct {
	*org.MemoryConfigStore
	mu      sync.Mutex
	gets    int
	listErr error
	getErr  error
	onGet   func()
}

func (s *configStore) ListActive(ctx context.Context) ([]org.ActiveConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listErr != nil {
		return nil, s.listErr
	}
	return s.MemoryConfigStore.ListActive(ctx)
}

func (s *configStore) Get(ctx context.Context, scope org.Scope, version string) (org.OrgConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gets++
	if s.onGet != nil {
		s.onGet()
	}
	if s.getErr != nil {
		return org.OrgConfig{}, s.getErr
	}
	return s.MemoryConfigStore.Get(ctx, scope, version)
}

func (s *configStore) put(t *testing.T, cfg org.OrgConfig) {
	t.Helper()
	at := org.Scope{Org: cfg.Org, Stream: cfg.Stream.Key}
	err := s.Put(t.Context(), at, "1", cfg)
	// A stored version is never overwritten: deleting the stream frees it, as a reseed does.
	if errors.Is(err, org.ErrConfigVersionTaken) {
		s.remove(t, scopeName(at))
		err = s.Put(t.Context(), at, "1", cfg)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetActiveVersion(t.Context(), at, "1"); err != nil {
		t.Fatal(err)
	}
}

func (s *configStore) remove(t *testing.T, name string) {
	t.Helper()
	if err := s.DeleteStream(t.Context(), scope(name)); err != nil {
		t.Fatal(err)
	}
}

// bench is a Catalog with the steps an admin takes.
type bench struct {
	*Catalog
	t       *testing.T
	configs *configStore
}

func newBench(t *testing.T, configs ...org.OrgConfig) *bench {
	store := &configStore{MemoryConfigStore: org.NewMemoryConfigStore()}
	for _, cfg := range configs {
		store.put(t, cfg)
	}
	return &bench{Catalog: NewCatalog(store, NewMemoryRecords()), t: t, configs: store}
}

func (b *bench) review(ref string) Review {
	b.t.Helper()
	overview, err := b.Overview(b.t.Context())
	if err != nil {
		b.t.Fatal(err)
	}
	r, err := overview.Find(ref)
	if err != nil {
		b.t.Fatal(err)
	}
	return r
}

func (b *bench) must(r Record, err error) Record {
	b.t.Helper()
	if err != nil {
		b.t.Fatal(err)
	}
	return r
}

func english(name string) Text {
	return Text{Names: localized.Text{"en": name}, SubCategory: SubCategory{Category: "metals", Slug: "tin"}}
}

func (b *bench) publish(streamKey, name string) string {
	b.t.Helper()
	id := b.must(b.SaveText(b.t.Context(), streamKey, 0, english(name))).ID
	b.must(b.Publish(b.t.Context(), id, b.review(id).Seen()))
	return id
}

// public writes each published stream as "slug: stages > products".
func (b *bench) public() string {
	b.t.Helper()
	published, err := b.Published(b.t.Context())
	if err != nil {
		b.t.Fatal(err)
	}
	var out []string
	for _, p := range published {
		out = append(out, p.Slug+": "+stageNames(p.Stages)+" > "+names(p.Products))
	}
	return strings.Join(out, " | ")
}

func (b *bench) wantPublic(want string) {
	b.t.Helper()
	if got := b.public(); got != want {
		b.t.Errorf("public = %q, want %q", got, want)
	}
}

func wantErr(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("err = %v, want %v", err, want)
	}
}

func TestCatalogNamesAndPublishes(t *testing.T) {
	b, ctx := newBench(t, stage("a", nil), stage("b", nil, "a")), t.Context()
	b.now = func() time.Time { return time.Date(2026, 12, 22, 10, 0, 0, 123456789, time.FixedZone("", 3600)) }

	fresh := b.review("b--s")
	if fresh.State != New || fresh.Ref() != "b--s" || fresh.Seen().Revision != 0 {
		t.Fatalf("review = %+v", fresh)
	}
	_, err := b.SaveText(ctx, "b--s", 0, Text{Names: localized.Text{"it": "Vetro", "en": "  "}})
	wantErr(t, err, ErrNameMissing)

	draft := b.must(b.SaveText(ctx, "b--s", 0, Text{Names: localized.Text{"en": " Green Glass ", "it": " "}}))
	if draft.Slug != "green-glass" || draft.Status != Draft || draft.Revision != 1 || len(draft.Names) != 1 || draft.Names["en"] != "Green Glass" {
		t.Errorf("draft = %+v", draft)
	}
	if want := time.Date(2026, 12, 22, 9, 0, 0, 123e6, time.UTC); draft.UpdatedAt != want {
		t.Errorf("updated at %v, want %v", draft.UpdatedAt, want)
	}
	b.wantPublic("")
	_, err = b.PublishedBySlug(ctx, "green-glass")
	wantErr(t, err, ErrNotFound)
	if byStream := b.review("b--s"); byStream.Record.ID != draft.ID || byStream.Ref() != draft.ID {
		t.Errorf("the stream gives %+v, want its record", byStream)
	}

	_, err = b.Publish(ctx, draft.ID, b.review(draft.ID).Seen())
	wantErr(t, err, ErrSubCategoryMissing)
	b.must(b.SaveText(ctx, draft.ID, 1, english("Green Glass")))
	b.must(b.Publish(ctx, draft.ID, b.review(draft.ID).Seen()))
	b.wantPublic("green-glass: a b > b")

	b.must(b.SaveText(ctx, draft.ID, 3, english("Clear Glass")))
	p, err := b.PublishedBySlug(ctx, "green-glass")
	if err != nil || p.Names["en"] != "Clear Glass" {
		t.Errorf("public = %+v, %v, want the new name at the old address", p, err)
	}

	unpublished := b.must(b.Unpublish(ctx, draft.ID, 4))
	if unpublished.Status != Draft || len(unpublished.Confirmed.Stages) != 2 {
		t.Errorf("unpublished = %+v", unpublished)
	}
	b.wantPublic("")
	b.must(b.Publish(ctx, draft.ID, b.review(draft.ID).Seen()))
	b.wantPublic("green-glass: a b > b")
}

func TestCatalogGivesEachStreamItsOwnSlug(t *testing.T) {
	b := newBench(t, stage("a", nil), stage("b", nil), stage("c", nil), stage("d", nil))
	var got []string
	for key, name := range map[string]string{"a--s": "Glass", "b--s": "glass!"} {
		got = append(got, b.must(b.SaveText(t.Context(), key, 0, english(name))).Slug)
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"glass", "glass-2"}) {
		t.Errorf("slugs = %v", got)
	}
	// The record of a stream that is gone keeps its address.
	b.configs.remove(t, "a")
	b.configs.remove(t, "b")
	if s := b.must(b.SaveText(t.Context(), "c--s", 0, english("Glass"))).Slug; s != "glass-3" {
		t.Errorf("slug = %q, want glass-3", s)
	}
	if s := b.must(b.SaveText(t.Context(), "d--s", 0, english("Public"))).Slug; s != "public-2" {
		t.Errorf("slug = %q: /streams/public is another page", s)
	}
}

func TestCatalogConfirmsOnlyWhatTheAdminSaw(t *testing.T) {
	b, ctx := newBench(t, stage("a", nil)), t.Context()
	id := b.must(b.SaveText(ctx, "a--s", 0, english("Glass"))).ID
	before := b.review(id).Seen()

	b.configs.put(t, stage("new", nil, "a"))
	_, err := b.Publish(ctx, id, before)
	wantErr(t, err, ErrStreamChanged)
	b.wantPublic("")

	b.must(b.Publish(ctx, id, b.review(id).Seen()))
	b.wantPublic("glass: a new > new")

	before = b.review(id).Seen()
	b.configs.put(t, stage("later", nil, "new"))
	b.wantPublic("glass: a new > new")
	_, err = b.Confirm(ctx, id, before)
	wantErr(t, err, ErrStreamChanged)

	b.must(b.SaveText(ctx, id, before.Revision, english("Green Glass")))
	b.wantPublic("glass: a new > new")
	if r := b.review(id); !r.NeedsReview() || len(r.Hidden) != 1 {
		t.Errorf("saving text confirmed the new stage: %s", describeReview(r))
	}
	b.must(b.Confirm(ctx, id, b.review(id).Seen()))
	b.wantPublic("glass: a new later > later")
	if b.review(id).NeedsReview() {
		t.Error("still needs a review after it was confirmed")
	}
}

func TestCatalogRefusesASecondAdmin(t *testing.T) {
	b, ctx := newBench(t, stage("a", nil)), t.Context()
	id := b.must(b.SaveText(ctx, "a--s", 0, english("Glass"))).ID
	_, err := b.SaveText(ctx, "a--s", 0, english("Steel"))
	wantErr(t, err, ErrRecordChanged)

	seen := b.review(id).Seen()
	b.must(b.SaveText(ctx, id, 1, english("Steel")))
	_, err = b.SaveText(ctx, id, 1, english("Copper"))
	wantErr(t, err, ErrRecordChanged)
	_, err = b.Publish(ctx, id, seen)
	wantErr(t, err, ErrRecordChanged)
	_, err = b.Unpublish(ctx, id, 1)
	wantErr(t, err, ErrRecordChanged)
	if r := b.review(id).Record; r.Names["en"] != "Steel" || r.Status != Draft {
		t.Errorf("record = %+v", r)
	}
}

func TestCatalogRefusesActionsOutOfState(t *testing.T) {
	b, ctx := newBench(t, stage("a", nil), stage("b", nil, "a")), t.Context()
	id := b.publish("b--s", "Glass")
	seen := b.review(id).Seen()
	_, err := b.SettleSplit(ctx, id, "b--s", seen)
	wantErr(t, err, ErrWrongState)
	_, err = b.SettleMerge(ctx, id, seen)
	wantErr(t, err, ErrWrongState)

	b.configs.put(t, stage("b", nil))
	seen = b.review(id).Seen()
	for _, act := range []func(context.Context, string, Seen) (Record, error){b.Publish, b.Confirm, b.SettleMerge} {
		_, err = act(ctx, id, seen)
		wantErr(t, err, ErrWrongState)
	}
	_, err = b.SettleSplit(ctx, id, "other--s", seen)
	wantErr(t, err, ErrNotFound)

	b.configs.remove(t, "a")
	b.configs.remove(t, "b")
	_, err = b.Publish(ctx, id, b.review(id).Seen())
	wantErr(t, err, ErrWrongState)

	b.configs.put(t, stage("c", nil))
	_, err = b.Publish(ctx, "c--s", b.review("c--s").Seen())
	wantErr(t, err, ErrWrongState)
	_, err = b.Unpublish(ctx, "c--s", 0)
	wantErr(t, err, ErrNotFound)
	_, err = b.SaveText(ctx, "nobody--s", 0, english("Glass"))
	wantErr(t, err, ErrNotFound)
}

func TestCatalogSettlesASplit(t *testing.T) {
	b, ctx := newBench(t, stage("a", nil), stage("b", nil, "a")), t.Context()
	id := b.publish("b--s", "Glass")
	b.configs.put(t, stage("p", nil, "b"))
	before := b.review(id).Seen()
	b.configs.put(t, stage("q", nil, "b"))
	b.wantPublic("glass: a b > b")

	_, err := b.SettleSplit(ctx, id, "p--s", before)
	wantErr(t, err, ErrStreamChanged)
	b.must(b.SettleSplit(ctx, id, "p--s", b.review(id).Seen()))
	b.wantPublic("glass: a b p > p")

	if r := b.review("q--s"); r.State != New {
		t.Fatalf("the rest of the split is %s, want new", r.State)
	}
	b.publish("q--s", "Steel")
	b.wantPublic("glass: a b p > p | steel: a b q > q")
	for _, key := range []string{"p--s", "q--s"} {
		if r := b.review(key); r.State != Matched || r.NeedsReview() {
			t.Errorf("%s: %s", key, describeReview(r))
		}
	}
}

func TestCatalogSettlesAMerge(t *testing.T) {
	b, ctx := newBench(t, stage("a", nil), stage("b", nil)), t.Context()
	keep, lose := b.publish("a--s", "Glass"), b.publish("b--s", "Steel")
	b.configs.put(t, stage("z", nil, "a", "b"))
	b.wantPublic("glass: a > a | steel: b > b")

	b.must(b.SettleMerge(ctx, keep, b.review(keep).Seen()))
	b.wantPublic("glass: a b z > z")
	lost := b.review(lose)
	if lost.State != Gone || lost.Record.Status != Draft || lost.Record.Names["en"] != "Steel" || lost.Record.Slug != "steel" {
		t.Errorf("the other record = %+v, want a draft without a stream that keeps its text", lost)
	}

	b.configs.put(t, stage("a:s2", nil, "z"))
	b.wantPublic("glass: a b z a:s2 > a:s2")
	if r := b.review(keep); r.State != Matched || b.review(lose).State != Gone {
		t.Errorf("the other record came back: %s", describeReview(r))
	}
	used, err := b.UsedSubCategories(ctx)
	tin := SubCategory{Category: "metals", Slug: "tin"}
	if err != nil || len(used) != 1 || used[tin] != (Use{Record: true}) {
		t.Errorf("sub-categories = %+v, %v, want that of the records", used, err)
	}
}

func TestCatalogNamesWhatUsesASubCategory(t *testing.T) {
	tin := stage("a", nil)
	tin.Stream.CategorySlug, tin.Stream.SubCategorySlug = "metals", "tin"
	half := stage("b", nil)
	half.Stream.CategorySlug = "metals"
	b := newBench(t, tin, half)
	b.publish("b--s", "Glass")
	b.records = &brokenRecords{Records: b.records}

	used, err := b.UsedSubCategories(t.Context())
	if want := (map[SubCategory]Use{{Category: "metals", Slug: "tin"}: {Stage: true, Record: true}}); err != nil || !maps.Equal(used, want) {
		t.Errorf("sub-categories = %+v, %v, want %+v", used, err, want)
	}

	b.configs.listErr = errDown
	_, err = b.UsedSubCategories(t.Context())
	wantErr(t, err, errDown)
}

func TestCatalogSettlesASplitBeforeAMerge(t *testing.T) {
	b, ctx := newBench(t, stage("a", nil), stage("b", nil)), t.Context()
	a, other := b.publish("a--s", "Glass"), b.publish("b--s", "Steel")
	b.configs.put(t, stage("b", nil, "a"))
	b.configs.put(t, stage("c", nil, "a"))

	if r := b.review(other); r.State != Merged || !r.SplitFirst {
		t.Fatalf("review = %s", describeReview(r))
	}
	_, err := b.SettleMerge(ctx, other, b.review(other).Seen())
	wantErr(t, err, ErrWrongState)
	b.must(b.SettleSplit(ctx, a, "b--s", b.review(a).Seen()))
	b.must(b.SettleMerge(ctx, other, b.review(other).Seen()))
	b.wantPublic("steel: a b > b")
	if b.review(a).State != Gone || b.review("c--s").State != New {
		t.Error("want the other record without a stream and the rest of the split new")
	}
}

// Whatever happens to the Configs, a few choices always bring every record to rest.
func TestCatalogSettlingEnds(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	for range 150 {
		configs := randomConfigs(random, nil)
		b, ctx := newBench(t, configs...), t.Context()
		overview, _ := b.Overview(ctx)
		for _, r := range overview.Reviews {
			b.publish(r.Ref(), "Glass")
		}
		for _, cfg := range configs {
			b.configs.remove(t, scopeName(org.Scope{Org: cfg.Org, Stream: cfg.Stream.Key}))
		}
		for _, cfg := range randomConfigs(random, configs) {
			b.configs.put(t, cfg)
		}
		for step := 0; ; step++ {
			overview, err := b.Overview(ctx)
			if err != nil {
				t.Fatal(err)
			}
			open := keep(overview.Reviews, func(r Review) bool { return r.NeedsReview() && !r.SplitFirst })
			if len(open) == 0 {
				if left := keep(overview.Reviews, Review.NeedsReview); len(left) > 0 {
					t.Fatalf("%s waits for a split that is not there", describeReview(left[0]))
				}
				break
			}
			if step > 50 {
				t.Fatalf("still open after %d choices: %s", step, describeReview(open[0]))
			}
			switch r := open[random.IntN(len(open))]; r.State {
			case Split:
				b.must(b.SettleSplit(ctx, r.Record.ID, r.Streams[random.IntN(len(r.Streams))].Key(), r.Seen()))
			case Merged:
				b.must(b.SettleMerge(ctx, r.Record.ID, r.Seen()))
			case Gone:
				b.must(b.Unpublish(ctx, r.Record.ID, r.Record.Revision))
			default:
				b.must(b.Confirm(ctx, r.Record.ID, r.Seen()))
			}
		}
	}
}

// brokenRecords fails the save after the first allowed ones.
type brokenRecords struct {
	Records
	allowed int
	listErr error
}

var errDown = errors.New("down")

func (r *brokenRecords) List(ctx context.Context) ([]Record, error) {
	if r.listErr != nil {
		return nil, r.listErr
	}
	return r.Records.List(ctx)
}

func (r *brokenRecords) Save(ctx context.Context, record Record) (Record, error) {
	if r.allowed == 0 {
		return Record{}, errDown
	}
	r.allowed--
	return r.Records.Save(ctx, record)
}

func TestCatalogMergeCanBeSettledAgainAfterAFailure(t *testing.T) {
	b, ctx := newBench(t, stage("a", nil), stage("b", nil)), t.Context()
	keep, lose := b.publish("a--s", "Glass"), b.publish("b--s", "Steel")
	b.configs.put(t, stage("z", nil, "a", "b"))
	working := b.records

	for allowed := range 2 {
		b.records = &brokenRecords{Records: working, allowed: allowed}
		_, err := b.SettleMerge(ctx, keep, b.review(keep).Seen())
		wantErr(t, err, errDown)
		if b.review(keep).State != Merged || b.review(lose).State != Merged {
			t.Errorf("after a failure at save %d the merge is lost", allowed+1)
		}
	}
	b.records = working
	b.must(b.SettleMerge(ctx, keep, b.review(keep).Seen()))
	b.wantPublic("glass: a b z > z")
}

func TestCatalogReportsFailures(t *testing.T) {
	b, ctx := newBench(t, stage("a", nil)), t.Context()
	fails := func(want error) {
		t.Helper()
		_, overview := b.Overview(ctx)
		_, published := b.Published(ctx)
		_, bySlug := b.PublishedBySlug(ctx, "glass")
		_, saved := b.SaveText(ctx, "a--s", 0, english("Glass"))
		for _, err := range []error{overview, published, bySlug, saved} {
			wantErr(t, err, want)
		}
	}
	b.configs.listErr = errors.New("no list")
	fails(b.configs.listErr)
	b.configs.listErr = nil
	b.configs.getErr = errors.New("no config")
	fails(b.configs.getErr)
	b.configs.getErr = nil

	b.records = &brokenRecords{Records: b.records, listErr: errDown}
	fails(errDown)
	_, err := b.UsedSubCategories(ctx)
	wantErr(t, err, errDown)
}

func TestCatalogReportsAFailureToListAgain(t *testing.T) {
	b := newBench(t, stage("a", nil))
	b.configs.onGet = func() { b.configs.listErr = errDown }
	_, err := b.Overview(t.Context())
	wantErr(t, err, errDown)
	b.configs.onGet, b.configs.listErr = nil, nil
	b.review("a--s")
}

func TestCatalogLoadsConfigsOnlyWhenTheyChange(t *testing.T) {
	b, ctx := newBench(t, stage("a", nil), stage("b", nil, "a")), t.Context()
	loads := func(want int) {
		t.Helper()
		before := b.configs.gets
		if _, err := b.Overview(ctx); err != nil {
			t.Fatal(err)
		}
		if got := b.configs.gets - before; got != want {
			t.Errorf("loaded %d Configs, want %d", got, want)
		}
	}
	loads(2)
	loads(0)
	b.publish("b--s", "Glass")
	loads(0)

	// The seed rewrites version 1 in place.
	b.configs.put(t, stage("b", nil))
	loads(2)
	b.configs.remove(t, "a")
	loads(1)
	loads(0)

	b.configs.put(t, stage("c", nil))
	b.configs.getErr = errDown
	if _, err := b.Overview(ctx); !errors.Is(err, errDown) {
		t.Errorf("err = %v", err)
	}
	b.configs.getErr = nil
	loads(2)
}

func TestCatalogSkipsAConfigDeletedWhileLoading(t *testing.T) {
	b := newBench(t, stage("a", nil), stage("b", nil))
	b.configs.onGet = func() { b.configs.remove(t, "a") }
	overview, err := b.Overview(t.Context())
	if err != nil || len(overview.Reviews) != 1 || overview.Reviews[0].Ref() != "b--s" {
		t.Fatalf("overview = %+v, %v, want b alone", overview, err)
	}
	b.configs.onGet = nil
	b.configs.put(t, stage("a", nil))
	if overview, _ = b.Overview(t.Context()); len(overview.Reviews) != 2 {
		t.Errorf("reviews = %d: a calculation made during a change was kept", len(overview.Reviews))
	}
}

func TestCatalogOverviewListsWhatIsOffTheMap(t *testing.T) {
	b := newBench(t, stage("a", []string{"tin"}, "b"), stage("b", []string{"zinc"}, "nobody"))
	overview, err := b.Overview(t.Context())
	if err != nil || stageNames(overview.Unplaced) != "b" || len(overview.Missing) != 1 {
		t.Fatalf("overview = %+v, %v", overview, err)
	}
}

func TestCatalogIsSafeForConcurrentUse(t *testing.T) {
	b, ctx := newBench(t, stage("a", nil), stage("b", nil, "a")), t.Context()
	var wg sync.WaitGroup
	var mu sync.Mutex
	created := 0
	for range 8 {
		wg.Go(func() {
			for range 20 {
				if _, err := b.Published(ctx); err != nil {
					t.Error(err)
				}
			}
		})
		wg.Go(func() {
			_, err := b.SaveText(ctx, "b--s", 0, english("Glass"))
			if err != nil && !errors.Is(err, ErrRecordChanged) {
				t.Error(err)
			}
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				created++
			}
		})
		wg.Go(func() { b.configs.put(t, stage("a", nil)) })
	}
	wg.Wait()
	records, _ := b.records.List(ctx)
	if created != 1 || len(records) != 1 {
		t.Errorf("created %d, stored %d records for one stream, want 1", created, len(records))
	}
}
