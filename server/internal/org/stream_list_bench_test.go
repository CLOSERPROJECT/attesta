package org

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/blues/jsonata-go"
	"go.mongodb.org/mongo-driver/bson"
)

// Template trucks are produced by the real TaskCommitter (so Submission/entity
// shapes are faithful) and then cloned N times with ids rewritten.

const (
	benchLotsPerTruck    = 3
	benchPalletsPerLot   = 30
	benchContainersPerLt = 4
)

func benchCommit(b testing.TB, c *TaskCommitter, scope Scope, op OperatorIdentity, req CommitRequest) CommitResult {
	b.Helper()
	res, err := c.Commit(context.Background(), scope, op, req)
	if err != nil {
		b.Fatalf("commit %s: %v", req.TaskPath, err)
	}
	return res
}

func benchTemplates(b testing.TB) (Domain, Domain, OrgConfig) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		b.Fatal(err)
	}
	build := func(finishAll bool) Domain {
		scope := FeragameScope()
		domains := NewMemoryDomainStore()
		configs := NewMemoryConfigStore()
		if _, err := SeedFixtureConfigStore(configs); err != nil {
			b.Fatal(err)
		}
		c := &TaskCommitter{
			Domains: domains, Configs: configs, Authorizer: AllowAllAuthorizer{},
			DPPs: NewMemoryDPPStore(),
			Now:  func() time.Time { return time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC) },
		}
		admin := OperatorIdentity{UserID: "u-admin", Org: "feragame", Roles: []string{"administration"}}
		logi := OperatorIdentity{UserID: "u-logi", Org: "feragame", Roles: []string{"logistic"}}
		line := OperatorIdentity{UserID: "u-line", Org: "feragame", Roles: []string{"line"}}
		truck := benchCommit(b, c, scope, admin, CommitRequest{
			TaskPath: "intake/truckArrive", Value: map[string]any{"truckWeight": 1000.0}, Mint: startingNewMint(),
		}).JobInstanceID
		clients := []string{"CO", "DA", "DI"}
		lots := []string{}
		for i := 0; i < benchLotsPerTruck; i++ {
			res := benchCommit(b, c, scope, admin, CommitRequest{
				TaskPath: "intake/register", JobInstanceID: truck,
				Value: seedLotRegisterValue(clients[i], fmt.Sprintf("FIR-%d", i), benchPalletsPerLot, 900-float64(i)*100),
			})
			for id, f := range res.Domain.Kind("lot") {
				if f["truckId"] == truck && !contains(lots, id) {
					lots = append(lots, id)
				}
			}
		}
		benchCommit(b, c, scope, admin, CommitRequest{TaskPath: "intake/weightCheck", JobInstanceID: truck, Value: map[string]any{}})
		for li, lot := range lots {
			if !finishAll && li == 1 {
				break
			}
			nPal := benchPalletsPerLot
			if !finishAll {
				nPal = 5 // in progress: lot 0 partially weighed
			}
			progress := map[string]any{}
			for p := 1; p <= nPal; p++ {
				id := fmt.Sprintf("%s.%d", lot, p)
				req := CommitRequest{
					TaskPath: "lot_processing/weigh", JobInstanceID: lot, Value: weighValue(id, 10+float64(p)),
				}
				if p == 1 {
					req.JobInstanceID = ""
					req.Mint = startingNewMint()
					req.StreamInstanceID = truck
				}
				benchCommit(b, c, scope, logi, req)
				progress[id] = "done"
			}
			if !finishAll {
				break
			}
			benchCommit(b, c, scope, line, CommitRequest{
				TaskPath: "lot_processing/markProgress", JobInstanceID: lot, Value: map[string]any{"progress": progress},
			})
			for k := 0; k < benchContainersPerLt; k++ {
				benchCommit(b, c, scope, logi, CommitRequest{
					TaskPath: "lot_processing/containerReg", JobInstanceID: lot,
					Value: map[string]any{"material": "polvereDiVetro", "weight": 10.0 + float64(k)},
				})
			}
			benchCommit(b, c, scope, logi, CommitRequest{TaskPath: "lot_processing/closeLot", JobInstanceID: lot, Value: map[string]any{}})
			benchCommit(b, c, scope, admin, CommitRequest{TaskPath: "lot_processing/lock", JobInstanceID: lot, Value: map[string]any{}})
		}
		if finishAll {
			// The finishing lock closes the truck; GetOpen drops it. Clones need the
			// stamped records, so read the instance by address.
			d, err := domains.GetInstance(context.Background(), scope, truck)
			if err != nil {
				b.Fatal(err)
			}
			return d
		}
		d, err := domains.GetOpen(context.Background(), scope)
		if err != nil {
			b.Fatal(err)
		}
		return d
	}
	return build(true), build(false), cfg
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func rewriteIDs(v any, from, to string) any {
	switch t := v.(type) {
	case string:
		return strings.ReplaceAll(t, from, to)
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			out[strings.ReplaceAll(k, from, to)] = rewriteIDs(x, from, to)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = rewriteIDs(x, from, to)
		}
		return out
	default:
		return v
	}
}

func templateTruckID(d Domain) string {
	for id := range d.Kind("truck") {
		return id
	}
	return ""
}

// cloneRecordID rewrites ids that embed the template truck id; otherwise it
// suffixes the destination id so plant-wide numbers (containers C-n) do not collide.
func cloneRecordID(id, from, to string) string {
	if from != "" && strings.Contains(id, from) {
		return strings.ReplaceAll(id, from, to)
	}
	if id == "" {
		return to
	}
	return id + "#" + to
}

func cloneClosing(c Closing, from, to string) Closing {
	if c.isZero() {
		return c
	}
	return Closing{Instance: cloneRecordID(c.Instance, from, to), At: c.At}
}

func appendClone(dst *Domain, src Domain, from, to string, tsOffset int) {
	for kind, m := range src.Entities {
		if dst.Entities[kind] == nil {
			dst.Entities[kind] = EntityMap{}
		}
		for id, facts := range m {
			dst.Entities[kind][cloneRecordID(id, from, to)] = rewriteIDs(facts, from, to).(map[string]any)
		}
	}
	for kind, m := range src.EntityMeta {
		for id, meta := range m {
			refs := make([]string, len(meta.Refs))
			for i, r := range meta.Refs {
				refs[i] = strings.ReplaceAll(r, from, to)
			}
			setEntityMeta(dst, kind, cloneRecordID(id, from, to), EntityMeta{
				CreatedAt: meta.CreatedAt,
				Closing:   cloneClosing(meta.Closing, from, to),
				Refs:      refs,
			})
		}
	}
	for _, inst := range src.JobInstances {
		dst.JobInstances = append(dst.JobInstances, JobInstance{
			JobID:   inst.JobID,
			ID:      cloneRecordID(inst.ID, from, to),
			Label:   strings.ReplaceAll(inst.Label, from, to),
			Closing: cloneClosing(inst.Closing, from, to),
		})
	}
	for _, s := range src.Submissions {
		s.JobInstanceID = cloneRecordID(s.JobInstanceID, from, to)
		s.Timestamp = fmt.Sprintf("%s#%d", s.Timestamp, tsOffset)
		s.Facts = rewriteIDs(s.Facts, from, to).(map[string]any)
		touched := make([]EntityTouch, len(s.EntitiesTouched))
		for i, t := range s.EntitiesTouched {
			touched[i] = EntityTouch{Op: t.Op, Entity: t.Entity, ID: cloneRecordID(t.ID, from, to)}
		}
		s.EntitiesTouched = touched
		dst.Submissions = append(dst.Submissions, s)
	}
}

// benchDomain builds n trucks: the last nOpen are in-progress clones; the rest
// are finished clones that carry Closing stamps (absent from the Open Domain).
func benchDomain(n, nOpen int, done, active Domain) Domain {
	d := EmptyDomain()
	dFrom, aFrom := templateTruckID(done), templateTruckID(active)
	if nOpen < 0 {
		nOpen = 0
	}
	if nOpen > n {
		nOpen = n
	}
	for i := 0; i < n; i++ {
		if i >= n-nOpen {
			appendClone(&d, active, aFrom, fmt.Sprintf("%s-x%d", aFrom, i), i)
		} else {
			appendClone(&d, done, dFrom, fmt.Sprintf("%s-x%d", dFrom, i), i)
		}
	}
	return d
}

var benchBSONSizes = []int{100, 1000, 5000}

func BenchmarkListStreamInstances(b *testing.B) {
	done, active, cfg := benchTemplates(b)
	op := FixtureAllRolesOp()
	scope := FeragameScope()
	b.Logf("template done: %d subs, %d jobInstances; active: %d subs", len(done.Submissions), len(done.JobInstances), len(active.Submissions))
	cases := []struct{ n, open int }{
		{20, 20},
		{1000, 20},
	}
	for _, tc := range cases {
		full := benchDomain(tc.n, tc.open, done, active)
		store := NewMemoryDomainStore()
		if err := store.Put(context.Background(), scope, full); err != nil {
			b.Fatal(err)
		}
		b.Run(fmt.Sprintf("trucks=%d/open=%d", tc.n, tc.open), func(b *testing.B) {
			b.ReportAllocs()
			var got []StreamInstanceSummary
			for i := 0; i < b.N; i++ {
				d, err := store.GetOpen(context.Background(), scope)
				if err != nil {
					b.Fatal(err)
				}
				got = ListStreamInstances(cfg, d, op)
			}
			if len(got) != tc.open {
				b.Fatalf("got %d summaries want %d open", len(got), tc.open)
			}
			b.ReportMetric(float64(tc.n), "stored")
			b.ReportMetric(float64(tc.open), "open")
		})
	}
}

func BenchmarkProjectActNow(b *testing.B) {
	done, active, cfg := benchTemplates(b)
	op := FixtureAllRolesOp()
	scope := FeragameScope()
	cases := []struct{ n, open int }{
		{20, 20},
		{1000, 20},
	}
	for _, tc := range cases {
		full := benchDomain(tc.n, tc.open, done, active)
		store := NewMemoryDomainStore()
		if err := store.Put(context.Background(), scope, full); err != nil {
			b.Fatal(err)
		}
		b.Run(fmt.Sprintf("trucks=%d/open=%d", tc.n, tc.open), func(b *testing.B) {
			b.ReportAllocs()
			var got ActNow
			for i := 0; i < b.N; i++ {
				d, err := store.GetOpen(context.Background(), scope)
				if err != nil {
					b.Fatal(err)
				}
				if got, err = ProjectActNow(cfg, d, op); err != nil {
					b.Fatal(err)
				}
			}
			if len(got.Groups) == 0 {
				b.Fatal("Act now groups empty")
			}
			b.ReportMetric(float64(tc.n), "stored")
			b.ReportMetric(float64(tc.open), "open")
		})
	}
}

// One truck's page on a plant with 20 trucks open: its lots that have not started are each
// offered through their first Task's readyWhen.
func BenchmarkProjectStreamTimeline(b *testing.B) {
	done, active, cfg := benchTemplates(b)
	op := FixtureAllRolesOp()
	const open = 20
	d := openDomain(benchDomain(open, open, done, active))
	focus, err := TimelineInstance(templateTruckID(active) + "-x0")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	var rows int
	for b.Loop() {
		tl := ProjectStreamTimeline(cfg, d, op, focus)
		rows = len(tl.Steps[1].Rows)
	}
	if rows != benchLotsPerTruck {
		b.Fatalf("got %d lot rows, want %d", rows, benchLotsPerTruck)
	}
}

func BenchmarkPresentHistory(b *testing.B) {
	done, active, cfg := benchTemplates(b)
	scope := FeragameScope()
	now := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	views := []struct {
		name  string
		query HistoryQuery
	}{
		{"rows", HistoryQuery{View: HistoryViewRows, Rows: HistoryRowsPageSize}},
		{"totals", HistoryQuery{View: HistoryViewTotals, Range: HistoryRange7Days}},
	}
	for _, tc := range []struct{ n, open int }{{100, 20}, {1000, 20}} {
		store := NewMemoryDomainStore()
		if err := store.Put(context.Background(), scope, benchDomain(tc.n, tc.open, done, active)); err != nil {
			b.Fatal(err)
		}
		for _, v := range views {
			b.Run(fmt.Sprintf("%s/trucks=%d/open=%d", v.name, tc.n, tc.open), func(b *testing.B) {
				b.ReportAllocs()
				var got History
				for i := 0; i < b.N; i++ {
					var err error
					if got, err = PresentHistory(context.Background(), store, nil, cfg, scope, v.query, now); err != nil {
						b.Fatal(err)
					}
				}
				if len(got.Rows) == 0 && got.Count == 0 {
					b.Fatal("empty history")
				}
			})
		}
	}
}

// rawRecords is the BSON a whole-Domain write sends, per record type.
type rawRecords struct{ entities, submissions, jobInstances [][]byte }

func marshalRecords(b testing.TB, recs domainRecords) rawRecords {
	b.Helper()
	marshalAll := func(n int, doc func(i int) any) [][]byte {
		raws := make([][]byte, n)
		for i := range raws {
			raw, err := bson.Marshal(doc(i))
			if err != nil {
				b.Fatal(err)
			}
			raws[i] = raw
		}
		return raws
	}
	return rawRecords{
		entities:     marshalAll(len(recs.Entities), func(i int) any { return recs.Entities[i] }),
		submissions:  marshalAll(len(recs.Submissions), func(i int) any { return recs.Submissions[i] }),
		jobInstances: marshalAll(len(recs.JobInstances), func(i int) any { return recs.JobInstances[i] }),
	}
}

func (r rawRecords) size() (records, bytes int) {
	for _, group := range [][][]byte{r.entities, r.submissions, r.jobInstances} {
		records += len(group)
		for _, raw := range group {
			bytes += len(raw)
		}
	}
	return records, bytes
}

func unmarshalRecords(b testing.TB, raws rawRecords) Domain {
	b.Helper()
	asm := newDomainAssembler()
	for _, raw := range raws.entities {
		var doc domainEntityDoc
		if err := bson.Unmarshal(raw, &doc); err != nil {
			b.Fatal(err)
		}
		asm.addEntity(doc)
	}
	for _, raw := range raws.submissions {
		var doc domainSubmissionDoc
		if err := bson.Unmarshal(raw, &doc); err != nil {
			b.Fatal(err)
		}
		asm.addSubmission(doc)
	}
	for _, raw := range raws.jobInstances {
		var doc domainJobInstanceDoc
		if err := bson.Unmarshal(raw, &doc); err != nil {
			b.Fatal(err)
		}
		asm.addJobInstance(doc)
	}
	return asm.domain
}

func BenchmarkDomainRecords(b *testing.B) {
	done, active, _ := benchTemplates(b)
	scope := FeragameScope()
	for _, n := range benchBSONSizes {
		d := benchDomain(n, max(1, n/20), done, active)
		raws := marshalRecords(b, newDomainRecords(scope, 1, wholeDomainWrite(d)))
		records, bytes := raws.size()
		b.Run(fmt.Sprintf("encode/trucks=%d", n), func(b *testing.B) {
			b.ReportMetric(float64(bytes)/1e6, "MB")
			b.ReportMetric(float64(records), "records")
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				marshalRecords(b, newDomainRecords(scope, 1, wholeDomainWrite(d)))
			}
		})
		b.Run(fmt.Sprintf("decode/trucks=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				unmarshalRecords(b, raws)
			}
		})
	}
}

type captureDomainStore struct {
	DomainStore
	before, after Domain
}

func (c *captureDomainStore) Update(ctx context.Context, scope Scope, fn func(context.Context, Domain) (Domain, error), alongside ...StoreAlongside) (Domain, int64, error) {
	return c.DomainStore.Update(ctx, scope, func(ctx context.Context, d Domain) (Domain, error) {
		next, err := fn(ctx, d)
		c.before, c.after = d, next
		return next, err
	}, alongside...)
}

func benchWeighCommitter(domains DomainStore) *TaskCommitter {
	configs := NewMemoryConfigStore()
	if _, err := SeedFixtureConfigStore(configs); err != nil {
		panic(err)
	}
	return &TaskCommitter{
		Domains: domains, Configs: configs, Authorizer: AllowAllAuthorizer{}, DPPs: NewMemoryDPPStore(),
		Now: func() time.Time { return time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC) },
	}
}

// benchWeighRequest weighs pallet p of a lot still in progress (the last clones
// are the in-progress trucks; their first five pallets are already weighed).
func benchWeighRequest(d Domain, n, p int) CommitRequest {
	suffix := fmt.Sprintf("-x%d", n-1)
	for _, inst := range d.JobInstances {
		if inst.JobID == "lot_processing" && strings.HasSuffix(inst.ID, suffix) {
			return CommitRequest{
				TaskPath: "lot_processing/weigh", JobInstanceID: inst.ID,
				Value: weighValue(fmt.Sprintf("%s.%d", inst.ID, p), 10+float64(p)),
			}
		}
	}
	panic("no in-progress lot in the benchmark Domain")
}

var benchLogisticOp = OperatorIdentity{UserID: "u-logi", Org: "feragame", Roles: []string{"logistic"}}

// weighWrite is one real weigh Commit against a Domain of n trucks with one open:
// the write it derives, and the bytes it sends against the whole-Domain rewrite.
func weighWrite(b testing.TB, n int) (write domainWrite, before Domain) {
	b.Helper()
	done, active, _ := benchTemplates(b)
	before = benchDomain(n, 1, done, active)
	store := &captureDomainStore{DomainStore: NewMemoryDomainStore()}
	if err := store.Put(context.Background(), FeragameScope(), before); err != nil {
		b.Fatal(err)
	}
	benchCommit(b, benchWeighCommitter(store), FeragameScope(), benchLogisticOp, benchWeighRequest(before, n, 6))
	write, err := deriveDomainWrite(store.before, store.after)
	if err != nil {
		b.Fatal(err)
	}
	return write, before
}

// weighWriteBytes counts what the Mongo store sends: inserted records plus the
// $set of each patched entity's facts.
func weighWriteBytes(b testing.TB, scope Scope, write domainWrite) (records, bytes int) {
	b.Helper()
	records, bytes = marshalRecords(b, newDomainRecords(scope, 2, write)).size()
	for _, e := range write.Entities {
		if e.Minted {
			continue
		}
		raw, err := bson.Marshal(bson.D{{Key: "$set", Value: bson.D{{Key: "facts", Value: encodeStringKeyedMap(e.Facts)}}}})
		if err != nil {
			b.Fatal(err)
		}
		records++
		bytes += len(raw)
	}
	return records, bytes
}

func BenchmarkWeighWrite(b *testing.B) {
	const n = 100
	write, before := weighWrite(b, n)
	scope := FeragameScope()
	_, wholeBytes := marshalRecords(b, newDomainRecords(scope, 1, wholeDomainWrite(before))).size()
	b.ResetTimer()
	b.ReportAllocs()
	var records, bytes int
	for i := 0; i < b.N; i++ {
		records, bytes = weighWriteBytes(b, scope, write)
	}
	b.ReportMetric(float64(records), "records")
	b.ReportMetric(float64(bytes), "writeBytes")
	b.ReportMetric(float64(wholeBytes)/1e6, "wholeDomainMB")
}

// BenchmarkMongoDomainStore needs MONGODB_URI (a replica set): it times a cold
// GetOpen and one weigh write against n trucks with one open. The write's
// callback applies the captured write, so Commit's gate evaluation stays out.
func BenchmarkMongoDomainStore(b *testing.B) {
	if os.Getenv("MONGODB_URI") == "" {
		b.Skip("MONGODB_URI not set")
	}
	const n = 100
	write, before := weighWrite(b, n)
	scope := FeragameScope()
	store := NewMongoDomainStore(contractMongoDB(b))
	if err := store.Put(context.Background(), scope, before); err != nil {
		b.Fatal(err)
	}
	b.Run(fmt.Sprintf("getOpen/trucks=%d/open=1", n), func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			got, err := store.GetOpen(context.Background(), scope)
			if err != nil {
				b.Fatal(err)
			}
			if len(got.Kind("truck")) != 1 {
				b.Fatalf("got %d open trucks, want 1", len(got.Kind("truck")))
			}
		}
	})
	b.Run(fmt.Sprintf("weighUpdate/trucks=%d/open=1", n), func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_, _, err := store.Update(context.Background(), scope, func(_ context.Context, d Domain) (Domain, error) {
				return write.applyTo(d), nil
			})
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}

// BenchmarkCommitOpenDomain times one weigh Commit: 1 truck versus 100 trucks
// with 99 closed. Open Domain binding should make them cost about the same.
func BenchmarkCommitOpenDomain(b *testing.B) {
	done, active, _ := benchTemplates(b)
	scope := FeragameScope()
	cases := []struct{ n, open int }{{1, 1}, {100, 1}}
	for _, tc := range cases {
		full := benchDomain(tc.n, tc.open, done, active)
		req := benchWeighRequest(full, tc.n, 6)
		b.Run(fmt.Sprintf("memory/trucks=%d/open=%d", tc.n, tc.open), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				b.StopTimer()
				store := NewMemoryDomainStore()
				if err := store.Put(context.Background(), scope, cloneDomain(full)); err != nil {
					b.Fatal(err)
				}
				c := benchWeighCommitter(store)
				b.StartTimer()
				benchCommit(b, c, scope, benchLogisticOp, req)
			}
		})
	}
	if os.Getenv("MONGODB_URI") == "" {
		return
	}
	mongo := NewMongoDomainStore(contractMongoDB(b))
	for _, tc := range cases {
		full := benchDomain(tc.n, tc.open, done, active)
		req := benchWeighRequest(full, tc.n, 6)
		b.Run(fmt.Sprintf("mongo/trucks=%d/open=%d", tc.n, tc.open), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				b.StopTimer()
				scopeI := Scope{Org: fmt.Sprintf("bench-%d-%d-%d", tc.n, tc.open, i), Stream: scope.Stream}
				if err := mongo.Put(context.Background(), scopeI, cloneDomain(full)); err != nil {
					b.Fatal(err)
				}
				c := benchWeighCommitter(mongo)
				b.StartTimer()
				benchCommit(b, c, scopeI, benchLogisticOp, req)
			}
		})
	}
}

// Cost of one expression build, per piece: compile (what a cache would remove)
// versus domainBindingsWith (the per-evaluation Domain clone).
func BenchmarkExprPieces(b *testing.B) {
	done, active, _ := benchTemplates(b)
	b.Run("compile", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if _, err := jsonata.Compile(`$count($domain.lot.*[truckId = $stream.id and status = "open"]) > 0`); err != nil {
				b.Fatal(err)
			}
		}
	})
	for _, n := range []int{100, 1000} {
		d := openDomain(benchDomain(n, max(1, n/20), done, active))
		b.Run(fmt.Sprintf("domainBindingsWith/open≈%d", max(1, n/20)), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = domainBindingsWith(d, "x", nil, "", nil)
			}
		})
	}
}
