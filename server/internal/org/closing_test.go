package org

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"testing"
	"time"
)

// closingAt is the Commit clock. Closing stamps equal it; a carried entity's At stays zero.
var closingAt = time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)

func closingScope() Scope { return Scope{Org: "close", Stream: "plant"} }

func closingOp() OperatorIdentity {
	return OperatorIdentity{UserID: "ada", Org: "close", Roles: []string{"op"}}
}

// closingPlantConfig is a stream with an anchor, an each step, and a job that
// no step names. ticketOpenWhile is the ticket kind's predicate; "" declares none.
func closingPlantConfig(ticketOpenWhile string) OrgConfig {
	ticket := EntityKindSpec{Fields: []string{"open", "note"}}
	ticket.OpenWhile = ticketOpenWhile
	return OrgConfig{
		ID:       "closing-plant",
		Timezone: "UTC",
		Domain: DomainConfig{Entities: map[string]EntityKindSpec{
			"shift":  {Fields: []string{"code", "sealed"}},
			"ticket": ticket,
			"bin":    {Fields: []string{"note"}},
			"row":    {Refs: map[string]string{"shiftId": "shift"}},
		}},
		Stream: &StreamConfig{
			Key:      "plant",
			Title:    "Plant",
			Instance: StreamInstance{Job: "shift", Entity: "shift"},
			Steps: []StreamStep{
				{Job: "shift"},
				{Job: "row", Each: &StreamEach{Kind: "row"}},
			},
		},
		Jobs: OrderedObject{
			Keys: []string{"shift", "row", "yard"},
			Values: map[string]any{
				"shift": Job{
					Repeatable: true,
					InstanceID: "$.code",
					Label:      "$.code",
					Tasks: []TaskConfig{
						closingTask("open", []any{
							map[string]any{"op": "mint", "entity": "shift", "id": "$.code", "set": map[string]any{"code": "$.code"}},
							map[string]any{"op": "mint", "entity": "ticket", "id": `"T-" & $.code`, "set": map[string]any{"open": true}},
						}),
						closingTask("seal", []any{
							map[string]any{"op": "patch", "entity": "shift", "id": "$instance.id", "set": map[string]any{"sealed": true}},
							map[string]any{"op": "patch", "entity": "bin", "id": `"B1"`, "set": map[string]any{"note": "$.note"}},
						}),
					},
				},
				"row": Job{
					Repeatable: true,
					InstanceID: "$.rowId",
					Label:      "$.rowId",
					Tasks: []TaskConfig{
						closingTask("start", []any{
							map[string]any{"op": "mint", "entity": "row", "id": "$.rowId", "set": map[string]any{"shiftId": "$.shiftId"}},
						}),
					},
				},
				// yard is not a stream step: its records are outside every instance.
				"yard": Job{
					Repeatable: true,
					InstanceID: "$.binId",
					Label:      "$.binId",
					Tasks: []TaskConfig{
						closingTask("drop", []any{
							map[string]any{"op": "mint", "entity": "bin", "id": "$.binId", "set": map[string]any{"note": `"fresh"`}},
						}),
						closingTask("note", []any{
							map[string]any{"op": "patch", "entity": "ticket", "id": "$.ticketId", "set": map[string]any{"note": "$.note"}},
						}),
						closingTask("end", []any{
							map[string]any{"op": "patch", "entity": "ticket", "id": "$.ticketId", "set": map[string]any{"open": false}},
						}),
						closingTask("remint", []any{
							map[string]any{"op": "mint", "entity": "ticket", "id": "$.ticketId", "set": map[string]any{"open": false, "note": `"again"`}},
						}),
					},
				},
			},
		},
	}
}

func closingTask(id string, transform []any) TaskConfig {
	return TaskConfig{"id": id, "roles": []any{"op"}, "onSubmit": map[string]any{"transform": transform}}
}

func closingCommitter(t *testing.T, cfg OrgConfig) (*TaskCommitter, *MemoryDomainStore) {
	t.Helper()
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	scope := closingScope()
	if err := configs.Put(t.Context(), scope, "v1", cfg); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(t.Context(), scope, "v1"); err != nil {
		t.Fatal(err)
	}
	c := &TaskCommitter{
		Domains:    domains,
		Configs:    configs,
		Authorizer: AllowAllAuthorizer{},
		Now:        func() time.Time { return closingAt },
	}
	return c, domains
}

func commitClosing(t *testing.T, c *TaskCommitter, req CommitRequest) CommitResult {
	t.Helper()
	result, err := c.Commit(t.Context(), closingScope(), closingOp(), req)
	if err != nil {
		t.Fatalf("commit %s: %v", req.TaskPath, err)
	}
	return result
}

func wantCommitErr(t *testing.T, err error, code RefusalCode, msg string) {
	t.Helper()
	var ce *Refusal
	if err == nil || !asRefusal(err, &ce) || ce.Code != code || !strings.Contains(ce.Message, msg) {
		t.Fatalf("err = %v, want %q containing %q", err, code, msg)
	}
}

func jobClosing(d Domain, jobID, id string) (Closing, bool) {
	for _, inst := range d.JobInstances {
		if inst.JobID == jobID && inst.ID == id {
			return inst.Closing, true
		}
	}
	return Closing{}, false
}

func countSubs(d Domain, jobID, instID string) int {
	n := 0
	for _, s := range d.Submissions {
		if s.JobID == jobID && s.JobInstanceID == instID {
			n++
		}
	}
	return n
}

// plantOutsideThenShift runs the records the finishing Commit must tell apart:
// a yard bin no step owns, a row the each does not select, a row it does, then
// the anchor's first Task (not yet finished).
func plantOutsideThenShift(t *testing.T, c *TaskCommitter) {
	t.Helper()
	commitClosing(t, c, CommitRequest{
		TaskPath: "yard/drop", Mint: startingNewMint(), Value: map[string]any{"binId": "B1"},
	})
	commitClosing(t, c, CommitRequest{
		TaskPath: "row/start", Mint: startingNewMint(),
		Value: map[string]any{"rowId": "R-out", "shiftId": "other"},
	})
	commitClosing(t, c, CommitRequest{
		TaskPath: "row/start", Mint: startingNewMint(),
		Value: map[string]any{"rowId": "R-in", "shiftId": "S1"},
	})
	commitClosing(t, c, CommitRequest{
		TaskPath: "shift/open", Mint: startingNewMint(), Value: map[string]any{"code": "S1"},
	})
}

func TestClosingStampsTheFinishedInstance(t *testing.T) {
	c, domains := closingCommitter(t, closingPlantConfig(""))
	plantOutsideThenShift(t, c)
	open, err := domains.GetOpen(t.Context(), closingScope())
	if err != nil {
		t.Fatal(err)
	}
	if stamp, ok := jobClosing(open, "shift", "S1"); !ok || stamp != (Closing{}) {
		t.Fatalf("shift before seal = %+v ok=%v, want still open", stamp, ok)
	}

	sealed := commitClosing(t, c, CommitRequest{
		TaskPath: "shift/seal", JobInstanceID: "S1", Value: map[string]any{"note": "seen"},
	})
	want := Closing{Instance: "S1", At: closingAt}
	for _, key := range []jobKey{{"shift", "S1"}, {"row", "R-in"}} {
		stamp, ok := jobClosing(sealed.Domain, key.jobID, key.id)
		if !ok || stamp != want {
			t.Fatalf("result %s/%s closing = %+v ok=%v, want %+v", key.jobID, key.id, stamp, ok, want)
		}
	}
	for _, kindID := range []entityKey{{"shift", "S1"}, {"ticket", "T-S1"}, {"row", "R-in"}} {
		if got := sealed.Domain.EntityMeta[kindID.kind][kindID.id].Closing; got != want {
			t.Fatalf("result %s/%s closing = %+v, want %+v", kindID.kind, kindID.id, got, want)
		}
	}
	// The seal only patched the bin; a mint from outside the instance is not its.
	if got := sealed.Domain.EntityMeta["bin"]["B1"].Closing; got != (Closing{}) {
		t.Fatalf("patched bin closing = %+v, want open", got)
	}

	stored, err := domains.GetOpen(t.Context(), closingScope())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := jobClosing(stored, "shift", "S1"); ok {
		t.Fatal("closed shift still in the Open Domain")
	}
	if _, ok := jobClosing(stored, "row", "R-in"); ok {
		t.Fatal("closed row still in the Open Domain")
	}
	if countSubs(stored, "shift", "S1") != 0 || countSubs(stored, "row", "R-in") != 0 {
		t.Fatalf("open submissions = %#v, want the closed instance's omitted", stored.Submissions)
	}
	if stored.Kind("shift")["S1"] != nil || stored.Kind("ticket")["T-S1"] != nil || stored.Kind("row")["R-in"] != nil {
		t.Fatal("closed minted entities still in the Open Domain")
	}
	if stored.Kind("bin")["B1"]["note"] != "seen" || stored.EntityMeta["bin"]["B1"].Closing != (Closing{}) {
		t.Fatalf("open bin = %#v meta=%+v, want the patch and no stamp", stored.Kind("bin")["B1"], stored.EntityMeta["bin"]["B1"])
	}
	if stamp, ok := jobClosing(stored, "yard", "B1"); !ok || stamp != (Closing{}) {
		t.Fatalf("yard closing = %+v ok=%v, want open", stamp, ok)
	}
	if stamp, ok := jobClosing(stored, "row", "R-out"); !ok || stamp != (Closing{}) {
		t.Fatalf("unselected row closing = %+v ok=%v, want open", stamp, ok)
	}
	if stored.Kind("row")["R-out"] == nil || stored.EntityMeta["row"]["R-out"].Closing != (Closing{}) {
		t.Fatal("unselected row entity must stay open")
	}

	owned, err := domains.GetInstance(t.Context(), closingScope(), "S1")
	if err != nil {
		t.Fatal(err)
	}
	if countSubs(owned, "shift", "S1") != 2 || countSubs(owned, "row", "R-in") != 1 {
		t.Fatalf("instance submissions = %#v, want the shift's two and the selected row", owned.Submissions)
	}
	if _, ok := jobClosing(owned, "row", "R-out"); ok {
		t.Fatal("GetInstance included a row the each did not select")
	}
	if _, ok := jobClosing(owned, "yard", "B1"); ok {
		t.Fatal("GetInstance included the yard job")
	}
}

func TestClosingWithNoStream(t *testing.T) {
	// ValidateOrgConfig rejects a nil stream, so Commit cannot load one. Closing
	// itself is what must no-op: a finished-looking Domain stays unstamped.
	cfg := closingPlantConfig("")
	cfg.Stream = nil
	before := EmptyDomain()
	before.JobInstances = []JobInstance{{JobID: "shift", ID: "S1", Label: "S1"}}
	putKind(&before, "shift", EntityMap{"S1": {"code": "S1"}})
	before.Submissions = []Submission{{
		JobID: "shift", TaskID: "seal", JobInstanceID: "S1", UserID: "ada",
		EntitiesTouched: []EntityTouch{{Op: "mint", Entity: "shift", ID: "S1"}},
	}}
	closed, err := taskCommit{cfg: cfg, at: closingAt}.close(EmptyDomain(), appliedCommit{Domain: before, JobID: "shift", JobInstanceID: "S1"})
	if err != nil {
		t.Fatal(err)
	}
	got := closed.Domain
	if stamp, _ := jobClosing(got, "shift", "S1"); stamp != (Closing{}) {
		t.Fatalf("job closing = %+v, want none", stamp)
	}
	if got.EntityMeta["shift"]["S1"].Closing != (Closing{}) {
		t.Fatalf("entity closing = %+v, want none", got.EntityMeta["shift"]["S1"].Closing)
	}
}

func TestOpenWhileCarriesThenClosesOnALaterTouch(t *testing.T) {
	c, domains := closingCommitter(t, closingPlantConfig("open = true"))
	plantOutsideThenShift(t, c)
	commitClosing(t, c, CommitRequest{
		TaskPath: "shift/seal", JobInstanceID: "S1", Value: map[string]any{"note": "seen"},
	})

	carried := Closing{Instance: "S1"}
	open, err := domains.GetOpen(t.Context(), closingScope())
	if err != nil {
		t.Fatal(err)
	}
	if open.Kind("ticket")["T-S1"]["open"] != true || open.EntityMeta["ticket"]["T-S1"].Closing != carried {
		t.Fatalf("carried ticket = %#v meta=%+v", open.Kind("ticket")["T-S1"], open.EntityMeta["ticket"]["T-S1"])
	}
	if _, ok := jobClosing(open, "shift", "S1"); ok {
		t.Fatal("carrying the ticket must not leave the shift open")
	}

	// A touch that leaves the predicate true keeps the carried stamp.
	commitClosing(t, c, CommitRequest{
		TaskPath: "yard/note", JobInstanceID: "B1",
		Value: map[string]any{"ticketId": "T-S1", "note": "still"},
	})
	open, err = domains.GetOpen(t.Context(), closingScope())
	if err != nil {
		t.Fatal(err)
	}
	if open.Kind("ticket")["T-S1"]["note"] != "still" || open.EntityMeta["ticket"]["T-S1"].Closing != carried {
		t.Fatalf("after a true touch = %#v meta=%+v", open.Kind("ticket")["T-S1"], open.EntityMeta["ticket"]["T-S1"])
	}

	commitClosing(t, c, CommitRequest{
		TaskPath: "yard/end", JobInstanceID: "B1", Value: map[string]any{"ticketId": "T-S1"},
	})
	open, err = domains.GetOpen(t.Context(), closingScope())
	if err != nil {
		t.Fatal(err)
	}
	if open.Kind("ticket")["T-S1"] != nil {
		t.Fatalf("ticket still open after openWhile went false: %#v", open.Kind("ticket"))
	}
	owned, err := domains.GetInstance(t.Context(), closingScope(), "S1")
	if err != nil {
		t.Fatal(err)
	}
	want := Closing{Instance: "S1", At: closingAt}
	if got := owned.EntityMeta["ticket"]["T-S1"].Closing; got != want || owned.Kind("ticket")["T-S1"]["open"] != false {
		t.Fatalf("closed ticket = %#v meta=%+v, want %+v", owned.Kind("ticket")["T-S1"], got, want)
	}
}

func TestOpenWhileRuntimeErrorFailsCommit(t *testing.T) {
	// $substring on a boolean fails at runtime. The kind still compiles, so the
	// failure is the Commit's, and closing must not guess.
	c, domains := closingCommitter(t, closingPlantConfig("$substring($.open, 0, 1)"))
	commitClosing(t, c, CommitRequest{
		TaskPath: "yard/drop", Mint: startingNewMint(), Value: map[string]any{"binId": "B1"},
	})
	commitClosing(t, c, CommitRequest{
		TaskPath: "shift/open", Mint: startingNewMint(), Value: map[string]any{"code": "S1"},
	})
	before, err := domains.GetOpen(t.Context(), closingScope())
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Commit(t.Context(), closingScope(), closingOp(), CommitRequest{
		TaskPath: "shift/seal", JobInstanceID: "S1", Value: map[string]any{"note": "seen"},
	})
	wantCommitErr(t, err, CodeConfigError, "Config")
	after, err := domains.GetOpen(t.Context(), closingScope())
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Submissions) != len(before.Submissions) {
		t.Fatalf("submissions %d → %d, want the failed Commit to leave the Domain", len(before.Submissions), len(after.Submissions))
	}
	if stamp, ok := jobClosing(after, "shift", "S1"); !ok || stamp != (Closing{}) {
		t.Fatalf("shift after the failed seal = %+v ok=%v", stamp, ok)
	}
}

func TestCommitOnClosedJobInstanceConflicts(t *testing.T) {
	c, _ := closingCommitter(t, closingPlantConfig(""))
	plantOutsideThenShift(t, c)
	commitClosing(t, c, CommitRequest{
		TaskPath: "shift/seal", JobInstanceID: "S1", Value: map[string]any{"note": "seen"},
	})
	_, err := c.Commit(t.Context(), closingScope(), closingOp(), CommitRequest{
		TaskPath: "shift/seal", JobInstanceID: "S1", Value: map[string]any{"note": "again"},
	})
	wantCommitErr(t, err, CodeClosed, "job instance is closed")
}

func TestPatchClosedEntityMutates(t *testing.T) {
	c, domains := closingCommitter(t, closingPlantConfig(""))
	plantOutsideThenShift(t, c)
	commitClosing(t, c, CommitRequest{
		TaskPath: "shift/seal", JobInstanceID: "S1", Value: map[string]any{"note": "seen"},
	})
	before, err := domains.Revision(t.Context(), closingScope())
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Commit(t.Context(), closingScope(), closingOp(), CommitRequest{
		TaskPath: "yard/note", JobInstanceID: "B1",
		Value: map[string]any{"ticketId": "T-S1", "note": "nope"},
	})
	wantCommitErr(t, err, CodeRecordMissing, "missing-id")
	if rev, revErr := domains.Revision(t.Context(), closingScope()); revErr != nil || rev != before {
		t.Fatalf("revision %d → %d, want the refused patch to leave it", before, rev)
	}
}

func TestMintClosedID(t *testing.T) {
	c, domains := closingCommitter(t, closingPlantConfig(""))
	plantOutsideThenShift(t, c)
	commitClosing(t, c, CommitRequest{
		TaskPath: "shift/seal", JobInstanceID: "S1", Value: map[string]any{"note": "seen"},
	})
	_, err := c.Commit(t.Context(), closingScope(), closingOp(), CommitRequest{
		TaskPath: "yard/remint", JobInstanceID: "B1", Value: map[string]any{"ticketId": "T-S1"},
	})
	wantCommitErr(t, err, CodeAlreadyExists, "belongs to closed work")
	open, getErr := domains.GetOpen(t.Context(), closingScope())
	if getErr != nil {
		t.Fatal(getErr)
	}
	if open.Kind("ticket")["T-S1"] != nil {
		t.Fatal("refused mint landed in the Open Domain")
	}
	owned, getErr := domains.GetInstance(t.Context(), closingScope(), "S1")
	if getErr != nil || owned.Kind("ticket")["T-S1"] == nil {
		t.Fatalf("closed ticket = %#v err=%v", owned.Kind("ticket"), getErr)
	}
}

// racingDomainStore loses the first try of an Update to whatever race writes in between.
type racingDomainStore struct {
	*MemoryDomainStore
	race func()
}

func (s racingDomainStore) Update(ctx context.Context, scope Scope, fn func(context.Context, Domain) (Domain, error), alongside ...StoreAlongside) (Domain, int64, error) {
	open, err := s.GetOpen(ctx, scope)
	if err != nil {
		return Domain{}, 0, err
	}
	if _, err := fn(ctx, open); err != nil {
		return Domain{}, 0, err
	}
	s.race()
	return s.MemoryDomainStore.Update(ctx, scope, fn, alongside...)
}

func TestClosingAfterALostRaceStampsWhatTheWinnerAdded(t *testing.T) {
	c, domains := closingCommitter(t, closingPlantConfig(""))
	plantOutsideThenShift(t, c)
	loser := *c
	loser.Domains = racingDomainStore{domains, func() {
		commitClosing(t, c, CommitRequest{
			TaskPath: "row/start", Mint: startingNewMint(),
			Value: map[string]any{"rowId": "R-late", "shiftId": "S1"},
		})
	}}
	sealed := commitClosing(t, &loser, CommitRequest{
		TaskPath: "shift/seal", JobInstanceID: "S1", Value: map[string]any{"note": "seen"},
	})
	owned, err := domains.GetInstance(t.Context(), closingScope(), "S1")
	if err != nil {
		t.Fatal(err)
	}
	want := Closing{Instance: "S1", At: closingAt}
	for name, d := range map[string]Domain{"result": sealed.Domain, "stored": owned} {
		for _, key := range []jobKey{{"shift", "S1"}, {"row", "R-in"}, {"row", "R-late"}} {
			if stamp, ok := jobClosing(d, key.jobID, key.id); !ok || stamp != want {
				t.Errorf("%s %s/%s closing = %+v ok=%v, want %+v", name, key.jobID, key.id, stamp, ok, want)
			}
		}
		if got := d.EntityMeta["row"]["R-late"].Closing; got != want {
			t.Errorf("%s row entity closing = %+v, want %+v", name, got, want)
		}
	}
	if got := countSubs(owned, "shift", "S1"); got != 2 {
		t.Errorf("shift submissions = %d, want the seal stored once", got)
	}
}

// Closing comes after every rule on what the Commit writes.
func TestClosingIsRefusedAfterTheWrite(t *testing.T) {
	failsOnBad := `note = "bad" ? $error("no answer") : open`
	seal := CommitRequest{TaskPath: "shift/seal", JobInstanceID: "S1", Value: map[string]any{"note": "seen"}}

	t.Run("record missing", func(t *testing.T) {
		c, _ := closingCommitter(t, closingPlantConfig("$substring($.open, 0, 1)"))
		commitClosing(t, c, CommitRequest{TaskPath: "shift/open", Mint: startingNewMint(), Value: map[string]any{"code": "S1"}})
		_, err := c.Commit(t.Context(), closingScope(), closingOp(), seal)
		wantCommitErr(t, err, CodeRecordMissing, "B1")
	})
	t.Run("start in another stream instance", func(t *testing.T) {
		cfg := closingPlantConfig(failsOnBad)
		row := cfg.Jobs.Values["row"].(Job)
		row.Tasks = []TaskConfig{closingTask("start", []any{
			map[string]any{"op": "mint", "entity": "row", "id": "$.rowId", "set": map[string]any{"shiftId": "$.shiftId"}},
			map[string]any{"op": "patch", "entity": "ticket", "id": `"T-S1"`, "set": map[string]any{"note": "$.note"}},
		})}
		cfg.Jobs.Values["row"] = row
		c, _ := closingCommitter(t, cfg)
		commitClosing(t, c, CommitRequest{TaskPath: "yard/drop", Mint: startingNewMint(), Value: map[string]any{"binId": "B1"}})
		for _, code := range []string{"S1", "S2"} {
			commitClosing(t, c, CommitRequest{TaskPath: "shift/open", Mint: startingNewMint(), Value: map[string]any{"code": code}})
		}
		commitClosing(t, c, seal)
		start := CommitRequest{
			TaskPath: "row/start", Mint: startingNewMint(), StreamInstanceID: "S2",
			Value: map[string]any{"rowId": "R1", "shiftId": "other", "note": "bad"},
		}
		_, err := c.Commit(t.Context(), closingScope(), closingOp(), start)
		wantCommitErr(t, err, CodeWrongInstance, "")
		start.Value["shiftId"] = "S2"
		_, err = c.Commit(t.Context(), closingScope(), closingOp(), start)
		wantCommitErr(t, err, CodeConfigRule, "no answer")
	})
}

func TestRefuseStoreKeepsTheStoreErrorOutOfTheAnswer(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	err := refuseStore(fmt.Errorf("%w: E11000 duplicate key error collection: attesta.org_entities", ErrClosedRecord))

	var refusal *Refusal
	if !errors.As(err, &refusal) || refusal.Code != CodeAlreadyExists || strings.Contains(refusal.Message, "E11000") {
		t.Fatalf("err = %v, want %q without the store error", err, CodeAlreadyExists)
	}
	if !strings.Contains(logged.String(), "E11000") {
		t.Fatalf("log = %q, want the store error", logged.String())
	}
}
