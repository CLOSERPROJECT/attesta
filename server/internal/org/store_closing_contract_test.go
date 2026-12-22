package org

import (
	"context"
	"errors"
	"testing"
	"time"
)

var (
	closeT1 = time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	closeT2 = closeT1.Add(time.Hour)
)

// closingFixture is a plant with two trucks and a plant-scoped silo. Truck T1's
// lot L1 has weighed into the silo; truck T2 is untouched.
func closingFixture() Domain {
	d := EmptyDomain()
	putKind(&d, "truck", EntityMap{"T1": {"n": 1.0}, "T2": {"n": 2.0}})
	putKind(&d, "lot", EntityMap{"L1": {"truckId": "T1"}})
	putKind(&d, "silo", EntityMap{"S1": {"kg": 5.0}})
	d.JobInstances = []JobInstance{
		{JobID: "intake", ID: "T1", Label: "T1"},
		{JobID: "lot_processing", ID: "L1", Label: "L1"},
		{JobID: "intake", ID: "T2", Label: "T2"},
	}
	d.Submissions = []Submission{
		{JobID: "intake", TaskID: "arrive", JobInstanceID: "T1", EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "truck", ID: "T1"}}},
		{JobID: "lot_processing", TaskID: "weigh", JobInstanceID: "L1", EntitiesTouched: []EntityTouch{{Op: "patch", Entity: "silo", ID: "S1"}}},
		{JobID: "intake", TaskID: "arrive", JobInstanceID: "T2", EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "truck", ID: "T2"}}},
	}
	return d
}

// closeTruckT1 is the Commit that finishes T1: it appends its Submission, mints
// a label that closes with T1 and a container that T1 carries, patches the
// plant's silo, and stamps T1's Job instances and truck.
func closeTruckT1(_ context.Context, d Domain) (Domain, error) {
	d.Submissions = append(d.Submissions, Submission{
		JobID: "lot_processing", TaskID: "lock", JobInstanceID: "L1", Facts: map[string]any{},
		EntitiesTouched: []EntityTouch{
			{Op: "patch", Entity: "silo", ID: "S1"},
			{Op: "mint", Entity: "label", ID: "LB1"},
			{Op: "mint", Entity: "container", ID: "C1"},
		},
	})
	putKind(&d, "label", EntityMap{"LB1": {}})
	putKind(&d, "container", EntityMap{"C1": {"incomplete": true}})
	d.Entities["silo"]["S1"] = map[string]any{"kg": 9.0}
	setEntityClosing(&d, "label", "LB1", Closing{Instance: "T1", At: closeT1})
	setEntityClosing(&d, "container", "C1", Closing{Instance: "T1"})
	setEntityClosing(&d, "truck", "T1", Closing{Instance: "T1", At: closeT1})
	for i, inst := range d.JobInstances {
		if inst.ID == "T1" || inst.ID == "L1" {
			d.JobInstances[i].Closing = Closing{Instance: "T1", At: closeT1}
		}
	}
	return d, nil
}

func jobInstanceIDs(d Domain) []string {
	var out []string
	for _, inst := range d.JobInstances {
		out = append(out, inst.JobID+"/"+inst.ID)
	}
	return out
}

func submissionTasks(d Domain) []string {
	var out []string
	for _, sub := range d.Submissions {
		out = append(out, sub.JobInstanceID+"/"+sub.TaskID)
	}
	return out
}

func kindIDs(d Domain, kind string) map[string]bool {
	out := map[string]bool{}
	for id := range d.Kind(kind) {
		out[id] = true
	}
	return out
}

func wantSet(t *testing.T, what string, got map[string]bool, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s = %v, want %v", what, got, want)
	}
	for _, id := range want {
		if !got[id] {
			t.Fatalf("%s = %v, want %v", what, got, want)
		}
	}
}

func wantList(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s = %v, want %v", what, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s = %v, want %v", what, got, want)
		}
	}
}

func contractClosingSplitsOpenFromInstance(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	fixture := closingFixture()
	setCounter(&fixture, "truck", "day", 2)
	if err := s.Put(t.Context(), scope, fixture); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetInstance(t.Context(), scope, "T1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetInstance before closing = %v, want ErrNotFound", err)
	}

	next, _, err := s.Update(t.Context(), scope, closeTruckT1)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Submissions) != 4 {
		t.Fatalf("Update result kept %d Submissions, want 4", len(next.Submissions))
	}

	open, err := s.GetOpen(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	wantList(t, "open Job instances", jobInstanceIDs(open), "intake/T2")
	wantList(t, "open Submissions (the closing write's own is closed)", submissionTasks(open), "T2/arrive")
	wantSet(t, "open trucks", kindIDs(open, "truck"), "T2")
	wantSet(t, "open silos", kindIDs(open, "silo"), "S1")
	wantSet(t, "open containers (carried)", kindIDs(open, "container"), "C1")
	wantSet(t, "open labels", kindIDs(open, "label"))
	if got := open.EntityMeta["container"]["C1"].Closing; got.Instance != "T1" || got.Closed() {
		t.Fatalf("carried container stamp = %+v, want owned by T1 and open", got)
	}
	if open.Counters["truck"]["day"] != 2 {
		t.Fatalf("open read dropped counters: %#v", open.Counters)
	}

	owned, err := s.GetInstance(t.Context(), scope, "T1")
	if err != nil {
		t.Fatal(err)
	}
	wantList(t, "instance Job instances", jobInstanceIDs(owned), "intake/T1", "lot_processing/L1")
	wantList(t, "instance Submissions", submissionTasks(owned), "T1/arrive", "L1/weigh", "L1/lock")
	wantSet(t, "instance trucks", kindIDs(owned, "truck"), "T1")
	wantSet(t, "instance labels", kindIDs(owned, "label"), "LB1")
	wantSet(t, "instance containers", kindIDs(owned, "container"), "C1")
	wantSet(t, "instance lots (never stamped: the Put left it open)", kindIDs(owned, "lot"))
	wantSet(t, "instance silos (touched, owned by the plant)", kindIDs(owned, "silo"), "S1")
	if got := owned.Kind("silo")["S1"]["kg"]; got != 9.0 {
		t.Fatalf("touched silo = %v, want its current facts", got)
	}
	if got := owned.EntityMeta["truck"]["T1"].Closing; got.Instance != "T1" || !got.At.Equal(closeT1) {
		t.Fatalf("closed truck stamp = %+v", got)
	}
	if got := owned.JobInstances[0].Closing; got.Instance != "T1" || !got.At.Equal(closeT1) {
		t.Fatalf("closed Job instance stamp = %+v", got)
	}
	if len(owned.Counters) != 0 {
		t.Fatalf("GetInstance loaded counters: %#v", owned.Counters)
	}

	// The carried container closes in a later Commit, which another instance makes.
	if _, _, err := s.Update(t.Context(), scope, func(_ context.Context, d Domain) (Domain, error) {
		d.Submissions = append(d.Submissions, Submission{
			JobID: "intake", TaskID: "arrive", JobInstanceID: "T2", Facts: map[string]any{},
			EntitiesTouched: []EntityTouch{{Op: "patch", Entity: "container", ID: "C1"}},
		})
		d.Entities["container"]["C1"] = map[string]any{"incomplete": false}
		setEntityClosing(&d, "container", "C1", Closing{Instance: "T1", At: closeT2})
		return d, nil
	}); err != nil {
		t.Fatal(err)
	}
	open, err = s.GetOpen(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	wantSet(t, "open containers after the carried one closed", kindIDs(open, "container"))
	owned, err = s.GetInstance(t.Context(), scope, "T1")
	if err != nil {
		t.Fatal(err)
	}
	if got := owned.EntityMeta["container"]["C1"].Closing; !got.At.Equal(closeT2) || owned.Kind("container")["C1"]["incomplete"] != false {
		t.Fatalf("closed container = %+v %#v, want it closed at T2 with its last facts", got, owned.Kind("container")["C1"])
	}
	if _, err := s.GetInstance(t.Context(), scope, "T2"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetInstance of an instance that owns nothing = %v, want ErrNotFound", err)
	}
	if _, err := s.GetInstance(t.Context(), scope, ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetInstance with no id = %v, want ErrNotFound", err)
	}
}

func contractClosingRefusesRestamp(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	if err := s.Put(t.Context(), scope, closingFixture()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Update(t.Context(), scope, closeTruckT1); err != nil {
		t.Fatal(err)
	}
	revision, err := s.Revision(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	for name, restamp := range map[string]func(d *Domain){
		"unset a carried owner":                 func(d *Domain) { setEntityClosing(d, "container", "C1", Closing{}) },
		"reassign a carried record":             func(d *Domain) { setEntityClosing(d, "container", "C1", Closing{Instance: "T2"}) },
		"close a carried record for another":    func(d *Domain) { setEntityClosing(d, "container", "C1", Closing{Instance: "T2", At: closeT2}) },
		"stamp a Job instance without a time":   func(d *Domain) { d.JobInstances[0].Closing = Closing{Instance: "T9"} },
		"stamp a closing time without an owner": func(d *Domain) { setEntityClosing(d, "silo", "S1", Closing{At: closeT2}) },
	} {
		_, _, err := s.Update(t.Context(), scope, func(_ context.Context, d Domain) (Domain, error) {
			restamp(&d)
			return d, nil
		})
		if err == nil {
			t.Fatalf("%s: want it refused", name)
		}
	}
	if got, err := s.Revision(t.Context(), scope); err != nil || got != revision {
		t.Fatalf("refused Updates moved the revision to %d (err %v), want %d", got, err, revision)
	}
}

func contractOutcome(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	if err := s.Put(t.Context(), scope, closingFixture()); err != nil {
		t.Fatal(err)
	}
	late := Outcome{Key: "late", Reason: "after hours", UserName: "Ada"}
	if _, _, err := s.Update(t.Context(), scope, func(_ context.Context, d Domain) (Domain, error) {
		d.JobInstances[2].Outcome = late
		return d, nil
	}); err == nil {
		t.Fatal("an outcome on open work: want it refused")
	}
	anyOutcome := func(stream string) bool {
		t.Helper()
		found, err := s.AnyOutcome(t.Context(), Scope{Org: org, Stream: stream})
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	if err := s.Put(t.Context(), Scope{Org: org, Stream: "other"}, closingFixture()); err != nil {
		t.Fatal(err)
	}
	if anyOutcome("main") || anyOutcome("missing") {
		t.Fatal("an outcome was found where none is stored")
	}
	if _, _, err := s.Update(t.Context(), scope, func(_ context.Context, d Domain) (Domain, error) {
		d, err := closeTruckT1(t.Context(), d)
		d.JobInstances[0].Outcome = late
		d.JobInstances = append(d.JobInstances, JobInstance{JobID: "intake", ID: "T3", Closing: Closing{Instance: "T3", At: closeT1}, Outcome: late})
		return d, err
	}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"T1", "T3"} {
		owned, err := s.GetInstance(t.Context(), scope, id)
		if err != nil || owned.JobInstances[0].Outcome != late {
			t.Fatalf("%s = %+v err=%v, want its outcome", id, owned.JobInstances, err)
		}
	}
	if !anyOutcome("main") || anyOutcome("other") {
		t.Fatal("an outcome counts for its own stream, and only there")
	}
	copied, err := s.GetInstance(t.Context(), scope, "T1")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put(t.Context(), Scope{Org: org, Stream: "copy"}, copied); err != nil {
		t.Fatal(err)
	}
	listed, _, err := s.ListClosedJobInstances(t.Context(), Scope{Org: org, Stream: "copy"}, "intake", 0, 1)
	if err != nil || len(listed) != 1 || listed[0].Outcome != late {
		t.Fatalf("put and listed = %+v err=%v, want its outcome", listed, err)
	}
}

func contractClosedRecordsAreOutOfReach(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	if err := s.Put(t.Context(), scope, closingFixture()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Update(t.Context(), scope, closeTruckT1); err != nil {
		t.Fatal(err)
	}
	revision, _ := s.Revision(t.Context(), scope)

	// The open callback cannot see truck T1, so a patch of it is a patch of nothing.
	_, _, err := s.Update(t.Context(), scope, func(_ context.Context, d Domain) (Domain, error) {
		d.Submissions = append(d.Submissions, Submission{
			JobID: "intake", TaskID: "arrive", JobInstanceID: "T2", Facts: map[string]any{},
			EntitiesTouched: []EntityTouch{{Op: "patch", Entity: "truck", ID: "T1"}},
		})
		d.Entities["truck"]["T1"] = map[string]any{"n": 99.0}
		return d, nil
	})
	if err == nil || errors.Is(err, ErrClosedRecord) {
		t.Fatalf("patch of a closed entity = %v, want a plain refusal", err)
	}

	for name, mint := range map[string]func(d Domain) Domain{
		"entity": func(d Domain) Domain {
			d.Submissions = append(d.Submissions, Submission{
				JobID: "intake", TaskID: "arrive", JobInstanceID: "T2", Facts: map[string]any{},
				EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "truck", ID: "T1"}},
			})
			d.Entities["truck"]["T1"] = map[string]any{"n": 99.0}
			return d
		},
		"Job instance": func(d Domain) Domain {
			d.JobInstances = append(d.JobInstances, JobInstance{JobID: "intake", ID: "T1", Label: "again"})
			return d
		},
	} {
		calls := 0
		_, _, err := s.Update(t.Context(), scope, func(_ context.Context, d Domain) (Domain, error) {
			calls++
			return mint(d), nil
		})
		if !errors.Is(err, ErrClosedRecord) {
			t.Fatalf("mint of a closed %s id = %v, want ErrClosedRecord", name, err)
		}
		if calls != 1 {
			t.Fatalf("mint of a closed %s id ran fn %d times, want no retry", name, calls)
		}
	}
	if got, _ := s.Revision(t.Context(), scope); got != revision {
		t.Fatalf("refused Updates moved the revision to %d, want %d", got, revision)
	}
	owned, err := s.GetInstance(t.Context(), scope, "T1")
	if err != nil || owned.Kind("truck")["T1"]["n"] != 1.0 {
		t.Fatalf("closed truck = %#v err=%v, want it untouched", owned.Kind("truck")["T1"], err)
	}
}

func contractPutKeepsStamps(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	d := closingFixture()
	setEntityClosing(&d, "truck", "T1", Closing{Instance: "T1", At: closeT1})
	setEntityClosing(&d, "lot", "L1", Closing{Instance: "T1"})
	for i := range d.JobInstances[:2] {
		d.JobInstances[i].Closing = Closing{Instance: "T1", At: closeT1}
	}
	if err := s.Put(t.Context(), scope, d); err != nil {
		t.Fatal(err)
	}
	open, err := s.GetOpen(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	wantList(t, "open Job instances", jobInstanceIDs(open), "intake/T2")
	wantList(t, "open Submissions", submissionTasks(open), "T2/arrive")
	wantSet(t, "open trucks", kindIDs(open, "truck"), "T2")
	wantSet(t, "open lots", kindIDs(open, "lot"), "L1")
	owned, err := s.GetInstance(t.Context(), scope, "T1")
	if err != nil {
		t.Fatal(err)
	}
	wantList(t, "instance Submissions", submissionTasks(owned), "T1/arrive", "L1/weigh")
	wantList(t, "instance Job instances", jobInstanceIDs(owned), "intake/T1", "lot_processing/L1")
	for _, inst := range owned.JobInstances {
		if inst.Closing.Instance != "T1" || !inst.Closing.At.Equal(closeT1) {
			t.Fatalf("Job instance stamp = %+v", inst.Closing)
		}
	}
	if got := owned.EntityMeta["truck"]["T1"].Closing; !got.At.Equal(closeT1) {
		t.Fatalf("truck stamp = %+v", got)
	}
	if got := owned.EntityMeta["lot"]["L1"].Closing; got.Instance != "T1" || got.Closed() {
		t.Fatalf("carried lot stamp = %+v", got)
	}
	// An instance that owns only entities is still an instance.
	only := EmptyDomain()
	putKind(&only, "lot", EntityMap{"L1": {}})
	setEntityClosing(&only, "lot", "L1", Closing{Instance: "T5"})
	if err := s.Put(t.Context(), scope, only); err != nil {
		t.Fatal(err)
	}
	if got, err := s.GetInstance(t.Context(), scope, "T5"); err != nil || len(got.Kind("lot")) != 1 {
		t.Fatalf("GetInstance of an entity-only owner = %#v err=%v", got, err)
	}
}

func contractUpdateMayMutateItsArgument(t *testing.T, s DomainStore, org string) {
	scope := Scope{Org: org, Stream: "main"}
	if err := s.Put(t.Context(), scope, closingFixture()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Update(t.Context(), scope, func(_ context.Context, d Domain) (Domain, error) {
		d.Entities["silo"]["S1"]["kg"] = 42.0
		d.Submissions = append(d.Submissions, Submission{
			JobID: "intake", TaskID: "arrive", JobInstanceID: "T2", Facts: map[string]any{},
			EntitiesTouched: []EntityTouch{{Op: "patch", Entity: "silo", ID: "S1"}},
		})
		return d, nil
	}); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetOpen(t.Context(), scope)
	if err != nil || got.Kind("silo")["S1"]["kg"] != 42.0 {
		t.Fatalf("silo = %#v err=%v, want the in-place patch written", got.Kind("silo")["S1"], err)
	}

	// The store persists what the Submissions account for: a change made in place
	// without one is refused (memory) or never reaches the record (Mongo).
	_, _, _ = s.Update(t.Context(), scope, func(_ context.Context, d Domain) (Domain, error) {
		d.Entities["silo"]["S1"]["kg"] = 7.0
		return d, nil
	})
	got, err = s.GetOpen(t.Context(), scope)
	if err != nil || got.Kind("silo")["S1"]["kg"] != 42.0 {
		t.Fatalf("silo = %#v err=%v, want an unaccounted in-place change not stored", got.Kind("silo")["S1"], err)
	}
}

func contractInstanceReadsAreScoped(t *testing.T, s DomainStore, org string) {
	a := Scope{Org: org, Stream: "a"}
	b := Scope{Org: org, Stream: "b"}
	for _, scope := range []Scope{a, b} {
		if err := s.Put(t.Context(), scope, closingFixture()); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := s.Update(t.Context(), a, closeTruckT1); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetInstance(t.Context(), b, "T1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetInstance in a stream that closed nothing = %v, want ErrNotFound", err)
	}
	if open, err := s.GetOpen(t.Context(), b); err != nil || len(open.JobInstances) != 3 {
		t.Fatalf("other stream's open read = %#v err=%v, want it unchanged", open.JobInstances, err)
	}
	if _, err := s.GetInstance(t.Context(), Scope{Org: org, Stream: "missing"}, "T1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetInstance on a missing scope = %v, want ErrNotFound", err)
	}
	if _, err := s.GetInstance(t.Context(), Scope{}, "T1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetInstance with an invalid scope = %v, want ErrNotFound", err)
	}
}
