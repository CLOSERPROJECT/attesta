package org

import (
	"strings"
	"testing"
	"time"
)

func writeTestBefore() Domain {
	d := domainFromKinds(map[string]EntityMap{
		"lot": {"L1": {"client": "NO", "note": "x"}},
	})
	d.Submissions = []Submission{{JobID: "intake", TaskID: "register", UserID: "ada"}}
	d.JobInstances = []JobInstance{{JobID: "intake", ID: "L1", Label: "L1"}}
	return d
}

func writeTestAfter(t *testing.T, before Domain, req MutateRequest) Domain {
	t.Helper()
	after, err := Mutate(before, req)
	if err != nil {
		t.Fatal(err)
	}
	return after
}

func TestDeriveDomainWriteFromMutate(t *testing.T) {
	created := time.Date(2026, 10, 29, 15, 0, 0, 0, time.UTC)
	before := writeTestBefore()
	after := writeTestAfter(t, before, MutateRequest{
		JobID: "lot_processing", TaskID: "weigh", JobInstanceID: "L1", UserID: "ada",
		CreatedAt:      created,
		Facts:          map[string]any{"p.1": 10},
		NewJobInstance: &JobInstance{JobID: "lot_processing", ID: "L1", Label: "L1"},
		Ops: []MutateOp{
			MintOp{Entity: "pallet", ID: "L1.1", Set: map[string]any{"weight": 10}},
			PatchOp{Entity: "lot", ID: "L1", Set: map[string]any{"client": "SU", "note": nil}},
			PatchOp{Entity: "pallet", ID: "L1.1", Set: map[string]any{"done": true}},
		},
	})

	write, err := deriveDomainWrite(before, after)
	if err != nil {
		t.Fatal(err)
	}
	if len(write.Submissions) != 1 || write.Submissions[0].TaskID != "weigh" {
		t.Fatalf("submissions = %#v", write.Submissions)
	}
	if len(write.JobInstances) != 1 || write.JobInstances[0].JobID != "lot_processing" {
		t.Fatalf("job instances = %#v", write.JobInstances)
	}
	if len(write.Entities) != 2 {
		t.Fatalf("entities = %#v, want the pallet (mint then patch, deduped) and the lot in touch order", write.Entities)
	}
	pallet, lot := write.Entities[0], write.Entities[1]
	if pallet.Kind != "pallet" || pallet.ID != "L1.1" || !pallet.Minted || !pallet.Meta.CreatedAt.Equal(created) {
		t.Fatalf("pallet write = %#v", pallet)
	}
	if pallet.Facts["weight"] != 10 || pallet.Facts["done"] != true {
		t.Fatalf("pallet facts = %#v, want after-facts", pallet.Facts)
	}
	if lot.Kind != "lot" || lot.Minted || !lot.Meta.CreatedAt.IsZero() {
		t.Fatalf("lot write = %#v, want an unstamped patch", lot)
	}
	if _, kept := lot.Facts["note"]; kept || lot.Facts["client"] != "SU" {
		t.Fatalf("lot facts = %#v, want the null patch already unset", lot.Facts)
	}

	if !domainsEquivalent(write.applyTo(before), after) {
		t.Fatalf("applyTo(before) = %#v, want %#v", write.applyTo(before), after)
	}
	if len(before.Submissions) != 1 || len(before.Kind("pallet")) != 0 {
		t.Fatalf("applyTo must not change its input: %#v", before)
	}
}

func TestDeriveDomainWriteAcceptsNoSubmission(t *testing.T) {
	before := writeTestBefore()
	write, err := deriveDomainWrite(before, cloneDomain(before))
	if err != nil {
		t.Fatal(err)
	}
	if len(write.Submissions)+len(write.JobInstances)+len(write.Entities) != 0 {
		t.Fatalf("write = %#v, want empty", write)
	}
}

func TestDeriveDomainWriteAcceptsSeveralSubmissions(t *testing.T) {
	before := writeTestBefore()
	mid := writeTestAfter(t, before, MutateRequest{
		JobID: "j", TaskID: "a", UserID: "ada",
		Ops: []MutateOp{MintOp{Entity: "pallet", ID: "P1"}},
	})
	after := writeTestAfter(t, mid, MutateRequest{
		JobID: "j", TaskID: "b", UserID: "ada",
		Ops: []MutateOp{PatchOp{Entity: "pallet", ID: "P1", Set: map[string]any{"w": 1}}},
	})
	write, err := deriveDomainWrite(before, after)
	if err != nil {
		t.Fatal(err)
	}
	if len(write.Submissions) != 2 || len(write.Entities) != 1 || !write.Entities[0].Minted {
		t.Fatalf("write = %#v", write)
	}
	if !domainsEquivalent(write.applyTo(before), after) {
		t.Fatal("applyTo(before) must reproduce after")
	}
}

func TestDeriveDomainWriteRejectsWhatSubmissionsDoNotAccountFor(t *testing.T) {
	sub := func(touches ...EntityTouch) Submission {
		return Submission{JobID: "j", TaskID: "t", UserID: "ada", EntitiesTouched: touches}
	}
	tests := []struct {
		name   string
		mutate func(after *Domain)
		want   string
	}{
		{"submission list shrank", func(d *Domain) { d.Submissions = nil }, "dropped Submissions"},
		{"job instance list shrank", func(d *Domain) { d.JobInstances = nil }, "dropped Job instances"},
		{"touched entity missing", func(d *Domain) {
			d.Submissions = append(d.Submissions, sub(EntityTouch{Op: "patch", Entity: "lot", ID: "gone"}))
		}, "not in the result"},
		{"mint of an existing id", func(d *Domain) {
			d.Submissions = append(d.Submissions, sub(EntityTouch{Op: "mint", Entity: "lot", ID: "L1"}))
		}, "already exists"},
		{"mint twice in one write", func(d *Domain) {
			d.Entities["lot"]["L2"] = map[string]any{}
			d.Submissions = append(d.Submissions, sub(
				EntityTouch{Op: "mint", Entity: "lot", ID: "L2"},
				EntityTouch{Op: "mint", Entity: "lot", ID: "L2"},
			))
		}, "already exists"},
		{"patch of an unknown id", func(d *Domain) {
			d.Entities["lot"]["L2"] = map[string]any{}
			d.Submissions = append(d.Submissions, sub(EntityTouch{Op: "patch", Entity: "lot", ID: "L2"}))
		}, "neither existed nor was minted"},
		{"unknown op", func(d *Domain) {
			d.Submissions = append(d.Submissions, sub(EntityTouch{Op: "close", Entity: "lot", ID: "L1"}))
		}, "unknown op"},
		{"untouched entity added", func(d *Domain) {
			d.Entities["lot"]["L2"] = map[string]any{}
			d.Submissions = append(d.Submissions, sub())
		}, "beyond its Submissions"},
		{"untouched entity removed", func(d *Domain) {
			delete(d.Entities["lot"], "L1")
			d.Submissions = append(d.Submissions, sub())
		}, "beyond its Submissions"},
		{"untouched new kind", func(d *Domain) {
			d.Entities["pallet"] = EntityMap{"P1": {}}
		}, "beyond its Submissions"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			before := writeTestBefore()
			after := cloneDomain(before)
			tc.mutate(&after)
			_, err := deriveDomainWrite(before, after)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestMemoryDomainStoreUpdateRejectsUndeclaredFactChange(t *testing.T) {
	s := NewMemoryDomainStore()
	scope := Scope{Org: "acme", Stream: "main"}
	if err := s.Put(t.Context(), scope, writeTestBefore()); err != nil {
		t.Fatal(err)
	}

	_, _, err := s.Update(t.Context(), scope, func(d Domain) (Domain, error) {
		d.Entities["lot"]["L1"]["client"] = "SU"
		d.Submissions = append(d.Submissions, Submission{JobID: "j", TaskID: "t", UserID: "ada"})
		return d, nil
	})
	if err == nil || !strings.Contains(err.Error(), "differs from the write derived") {
		t.Fatalf("err = %v, want the full-check failure", err)
	}
	revision, err := s.Revision(t.Context(), scope)
	if err != nil || revision != 1 {
		t.Fatalf("revision = %d err=%v, want the failed Update unwritten", revision, err)
	}
	got, err := s.GetOpen(t.Context(), scope)
	if err != nil || got.Kind("lot")["L1"]["client"] != "NO" || len(got.Submissions) != 1 {
		t.Fatalf("stored = %#v err=%v", got, err)
	}
}

func TestMemoryDomainStoreUpdateRejectsUndeclaredEntityChange(t *testing.T) {
	s := NewMemoryDomainStore()
	_, _, err := s.Update(t.Context(), Scope{Org: "acme", Stream: "main"}, func(d Domain) (Domain, error) {
		putKind(&d, "lot", EntityMap{"L9": {}})
		return d, nil
	})
	if err == nil || !strings.Contains(err.Error(), "beyond its Submissions") {
		t.Fatalf("err = %v, want the structural failure", err)
	}
}

func TestDeriveDomainWriteCounters(t *testing.T) {
	mintLot := func(id string) MutateRequest {
		return MutateRequest{JobID: "j", TaskID: "t", UserID: "ada", Ops: []MutateOp{MintOp{Entity: "lot", ID: id}}}
	}
	before := writeTestBefore()
	before.Counters = map[string]map[string]int64{"lot": {"NO/2026-10-29": 3, "SU/2026-10-29": 1}}

	after := writeTestAfter(t, before, mintLot("L2"))
	setCounter(&after, "lot", "NO/2026-10-29", 4)
	setCounter(&after, "lot", "SU/2026-10-30", 1)
	if _, err := deriveDomainWrite(before, after); err == nil || !strings.Contains(err.Error(), "advanced") {
		t.Fatalf("two increments for one mint: err = %v", err)
	}

	setCounter(&after, "lot", "SU/2026-10-30", 0)
	delete(after.Counters["lot"], "SU/2026-10-30")
	write, err := deriveDomainWrite(before, after)
	if err != nil {
		t.Fatal(err)
	}
	if len(write.Counters) != 1 || write.Counters[0] != (counterWrite{Kind: "lot", Bucket: "NO/2026-10-29", N: 4}) {
		t.Fatalf("counters = %#v, want only the bucket that moved", write.Counters)
	}
	if !domainsEquivalent(write.applyTo(before), after) {
		t.Fatalf("applyTo(before) = %#v, want %#v", write.applyTo(before).Counters, after.Counters)
	}
	if before.Counters["lot"]["NO/2026-10-29"] != 3 {
		t.Fatalf("applyTo must not change its input: %#v", before.Counters)
	}

	mintTwo := writeTestAfter(t, before, MutateRequest{
		JobID: "j", TaskID: "t", UserID: "ada",
		Ops: []MutateOp{MintOp{Entity: "lot", ID: "L2"}, MintOp{Entity: "lot", ID: "L3"}},
	})
	setCounter(&mintTwo, "lot", "NO/2026-10-29", 4)
	setCounter(&mintTwo, "lot", "CO/2026-10-29", 1)
	write, err = deriveDomainWrite(before, mintTwo)
	if err != nil {
		t.Fatal(err)
	}
	if len(write.Counters) != 2 || write.Counters[0].Bucket != "CO/2026-10-29" || write.Counters[1].N != 4 {
		t.Fatalf("counters = %#v, want a new bucket and an advanced one, sorted", write.Counters)
	}
}

func TestDeriveDomainWriteRejectsCounterChangesNoMintAccountsFor(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(after *Domain)
		want   string
	}{
		{"counter went down", func(d *Domain) { setCounter(d, "lot", "b", 1) }, "back"},
		{"bucket removed", func(d *Domain) { delete(d.Counters["lot"], "b") }, "removed counter"},
		{"kind removed", func(d *Domain) { d.Counters = nil }, "removed counter"},
		{"increment without a mint", func(d *Domain) { setCounter(d, "lot", "b", 3) }, "advanced"},
		{"new bucket without a mint", func(d *Domain) { setCounter(d, "lot", "c", 1) }, "advanced"},
		{"increment for another kind's mint", func(d *Domain) {
			putKind(d, "pallet", EntityMap{"P1": {}})
			d.Submissions = append(d.Submissions, Submission{JobID: "j", TaskID: "t", UserID: "ada", EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "pallet", ID: "P1"}}})
			setCounter(d, "lot", "b", 3)
		}, "advanced"},
		{"zero counter", func(d *Domain) { setCounter(d, "lot", "c", 0) }, "to 0"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			before := writeTestBefore()
			setCounter(&before, "lot", "b", 2)
			after := cloneDomain(before)
			tc.mutate(&after)
			_, err := deriveDomainWrite(before, after)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}
