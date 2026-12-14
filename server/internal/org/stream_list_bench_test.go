package org

import (
	"context"
	"fmt"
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
			benchCommit(b, c, scope, logi, CommitRequest{
				TaskPath: "lot_processing/startLot", Value: map[string]any{"lotId": lot},
				Mint: startingNewMint(), StreamInstanceID: truck,
			})
			nPal := benchPalletsPerLot
			if !finishAll {
				nPal = 5 // in progress: lot 0 partially weighed
			}
			progress := map[string]any{}
			for p := 1; p <= nPal; p++ {
				id := fmt.Sprintf("%s.%d", lot, p)
				benchCommit(b, c, scope, logi, CommitRequest{
					TaskPath: "lot_processing/weigh", JobInstanceID: lot, Value: weighValue(id, 10+float64(p)),
				})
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
			benchCommit(b, c, scope, admin, CommitRequest{TaskPath: "lot_processing/lock", JobInstanceID: lot, Value: map[string]any{"ack": true}})
		}
		d, err := domains.Get(context.Background(), scope)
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

func appendClone(dst *Domain, src Domain, from, to string, tsOffset int) {
	for kind, m := range src.Entities {
		if dst.Entities[kind] == nil {
			dst.Entities[kind] = EntityMap{}
		}
		for id, facts := range m {
			dst.Entities[kind][strings.ReplaceAll(id, from, to)] = rewriteIDs(facts, from, to).(map[string]any)
		}
	}
	for kind, m := range src.EntityMeta {
		for id, meta := range m {
			stampEntity(dst, kind, strings.ReplaceAll(id, from, to), meta.CreatedAt)
		}
	}
	for _, inst := range src.JobInstances {
		dst.JobInstances = append(dst.JobInstances, JobInstance{
			JobID: inst.JobID, ID: strings.ReplaceAll(inst.ID, from, to), Label: strings.ReplaceAll(inst.Label, from, to),
		})
	}
	for _, s := range src.Submissions {
		s.JobInstanceID = strings.ReplaceAll(s.JobInstanceID, from, to)
		s.Timestamp = fmt.Sprintf("%s#%d", s.Timestamp, tsOffset)
		s.Facts = rewriteIDs(s.Facts, from, to).(map[string]any)
		touched := make([]EntityTouch, len(s.EntitiesTouched))
		for i, t := range s.EntitiesTouched {
			touched[i] = EntityTouch{Op: t.Op, Entity: t.Entity, ID: strings.ReplaceAll(t.ID, from, to)}
		}
		s.EntitiesTouched = touched
		dst.Submissions = append(dst.Submissions, s)
	}
}

func benchDomain(n int, done, active Domain) Domain {
	d := EmptyDomain()
	dFrom, aFrom := templateTruckID(done), templateTruckID(active)
	nActive := n / 20
	for i := 0; i < n; i++ {
		if i >= n-nActive {
			appendClone(&d, active, aFrom, fmt.Sprintf("%s-x%d", aFrom, i), i)
		} else {
			appendClone(&d, done, dFrom, fmt.Sprintf("%s-x%d", dFrom, i), i)
		}
	}
	return d
}

// ListStreamInstances still grows about N^2 here (0.03 s at 5 trucks, 0.33 s at 20, 2 s at 50
// on an M1 Pro; 100 takes about 8 s), so sizes stay small; the record benchmarks use larger sizes
// because they stay linear.
var (
	benchListSizes = []int{5, 10, 20, 50}
	benchBSONSizes = []int{100, 1000, 5000}
)

func BenchmarkListStreamInstances(b *testing.B) {
	done, active, cfg := benchTemplates(b)
	op := FixtureAllRolesOp()
	b.Logf("template done: %d subs, %d jobInstances; active: %d subs", len(done.Submissions), len(done.JobInstances), len(active.Submissions))
	for _, n := range benchListSizes {
		d := benchDomain(n, done, active)
		b.Run(fmt.Sprintf("trucks=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			var got []StreamInstanceSummary
			for i := 0; i < b.N; i++ {
				got = ListStreamInstances(cfg, d, op)
			}
			if len(got) != n {
				b.Fatalf("got %d summaries want %d", len(got), n)
			}
			nd := 0
			for _, s := range got {
				if s.Status == StreamInstanceDone {
					nd++
				}
			}
			b.ReportMetric(float64(nd), "done")
		})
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
		d := benchDomain(n, done, active)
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

// Cost of one expression build, per piece: compile (what a cache would remove)
// versus domainBindingsWith (the per-evaluation Domain clone).
func BenchmarkExprPieces(b *testing.B) {
	done, active, _ := benchTemplates(b)
	b.Run("compile", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			if _, err := jsonata.Compile(`$count($domain.submissions[jobId = "intake" and taskId = "register"]) > 0`); err != nil {
				b.Fatal(err)
			}
		}
	})
	for _, n := range []int{100, 1000} {
		d := benchDomain(n, done, active)
		b.Run(fmt.Sprintf("domainBindingsWith/trucks=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = domainBindingsWith(d, "x", nil, "", nil)
			}
		})
	}
}
