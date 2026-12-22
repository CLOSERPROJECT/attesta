package org

import (
	"maps"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

var (
	loadScope = Scope{Org: "acme", Stream: "loads"}
	loadOp    = OperatorIdentity{UserID: "olga", DisplayName: "Olga B.", Org: "acme", Roles: []string{"operator"}}
	loadClock = time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	rejected  = Outcome{Key: "rejected", Reason: "wet cardboard", UserName: "Olga B."}
)

// loadHarness commits on testdata/early-close.yaml.
type loadHarness struct {
	t         *testing.T
	committer *TaskCommitter
	domains   DomainStore
	http      *recordingHttpPort
}

func earlyCloseConfig(t *testing.T) OrgConfig {
	t.Helper()
	raw, err := os.ReadFile("testdata/early-close.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := ParseOrgConfigYAML(raw)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func newLoadHarness(t *testing.T, domains DomainStore, cfg OrgConfig) *loadHarness {
	t.Helper()
	configs := NewMemoryConfigStore()
	if err := configs.Put(t.Context(), loadScope, "1", cfg); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(t.Context(), loadScope, "1"); err != nil {
		t.Fatal(err)
	}
	h := &loadHarness{t: t, domains: domains, http: &recordingHttpPort{}}
	h.committer = &TaskCommitter{
		Domains: domains, Configs: configs, Authorizer: roleAuthorizer{},
		HttpPort: h.http, LinkStore: NewMemoryLinkStore(),
		Now: func() time.Time { return loadClock },
	}
	return h
}

func (h *loadHarness) register(value map[string]any) (CommitResult, error) {
	return h.committer.Commit(h.t.Context(), loadScope, loadOp, CommitRequest{TaskPath: "load/register", Value: value, Mint: startingNewMint()})
}

func (h *loadHarness) commit(task, load string, value map[string]any) (CommitResult, error) {
	return h.committer.Commit(h.t.Context(), loadScope, loadOp, CommitRequest{
		TaskPath: "load/" + task, JobInstanceID: load, StreamInstanceID: load, Value: value,
	})
}

func (h *loadHarness) openPallet(load, pallet string) (CommitResult, error) {
	return h.committer.Commit(h.t.Context(), loadScope, loadOp, CommitRequest{
		TaskPath: "pallet/open", StreamInstanceID: load, Value: map[string]any{"palletId": pallet}, Mint: startingNewMint(),
	})
}

func (h *loadHarness) must(res CommitResult, err error) CommitResult {
	h.t.Helper()
	if err != nil {
		h.t.Fatal(err)
	}
	return res
}

func (h *loadHarness) open() Domain {
	h.t.Helper()
	open, err := h.domains.GetOpen(h.t.Context(), loadScope)
	if err != nil {
		h.t.Fatal(err)
	}
	return open
}

func (h *loadHarness) closed(load string) Domain {
	h.t.Helper()
	owned, err := h.domains.GetInstance(h.t.Context(), loadScope, load)
	if err != nil {
		h.t.Fatal(err)
	}
	return owned
}

func outcomeOf(t *testing.T, d Domain, jobID, id string) Outcome {
	t.Helper()
	for _, inst := range d.JobInstances {
		if inst.key() == (jobKey{jobID, id}) {
			if !inst.Closing.Closed() {
				t.Fatalf("%s/%s is still open", jobID, id)
			}
			return inst.Outcome
		}
	}
	t.Fatalf("no Job instance %s/%s", jobID, id)
	return Outcome{}
}

func wantOffersNothing(t *testing.T, res CommitResult) {
	t.Helper()
	if res.Navigation != CommitNextHome || res.ContinueNavigation != "" || res.NextTaskFormBundle != nil {
		t.Errorf("next = %q, then %q, form %v; want home and no form", res.Navigation, res.ContinueNavigation, res.NextTaskFormBundle != nil)
	}
	for _, job := range res.Worklist.Jobs {
		if job.CanStart || len(job.ProvisionalStarts) > 0 {
			t.Errorf("Job %s is offered: canStart=%v starts=%v", job.JobID, job.CanStart, job.ProvisionalStarts)
		}
		for _, inst := range job.Instances {
			for task, status := range inst.Tasks {
				if status != TaskStatusDone {
					t.Errorf("Worklist shows %s/%s on %s as %s", job.JobID, task, inst.ID, status)
				}
			}
		}
	}
}

func TestDeclaredOutcomeClosesUnfinishedWork(t *testing.T) {
	testDeclaredOutcomeClosesUnfinishedWork(t, NewMemoryDomainStore())
}

func testDeclaredOutcomeClosesUnfinishedWork(t *testing.T, domains DomainStore) {
	h := newLoadHarness(t, domains, earlyCloseConfig(t))
	h.must(h.register(map[string]any{"code": "L1"}))
	h.must(h.register(map[string]any{"code": "L2"}))
	h.must(h.commit("plan", "L1", map[string]any{}))
	h.must(h.openPallet("L1", "L1-P1"))

	res := h.must(h.commit("decide", "L1", map[string]any{"decision": "rejected", "rejectionReason": "  wet cardboard\n"}))
	wantOffersNothing(t, res)
	if len(h.http.calls) != 1 || len(res.Links) != 1 {
		t.Errorf("http calls = %d, links = %v; want the letter sent", len(h.http.calls), res.Links)
	}

	open := h.open()
	wantList(t, "open Job instances", jobInstanceIDs(open), "load/L2")
	wantList(t, "open Submissions", submissionTasks(open), "L2/register")
	wantSet(t, "open pallets", kindIDs(open, "pallet"))
	wantSet(t, "open tags", kindIDs(open, "tag"))
	wantSet(t, "open permits", kindIDs(open, "permit"), "PERMIT-L1", "PERMIT-L2")

	owned := h.closed("L1")
	wantSet(t, "closed pallets", kindIDs(owned, "pallet"), "L1-P1", "L1-P2")
	wantSet(t, "closed tags", kindIDs(owned, "tag"), "TAG-L1-P1")
	if carried := owned.EntityMeta["permit"]["PERMIT-L1"].Closing; carried.Instance != "L1" || carried.Closed() {
		t.Errorf("permit = %+v, want it carried by L1", carried)
	}
	for name, d := range map[string]Domain{"result": res.Domain, "stored": owned} {
		if got := outcomeOf(t, d, "load", "L1"); got != rejected {
			t.Errorf("%s outcome = %+v, want %+v", name, got, rejected)
		}
		if got := outcomeOf(t, d, "pallet", "L1-P1"); got != (Outcome{}) {
			t.Errorf("%s pallet outcome = %+v, want it on the load only", name, got)
		}
	}
	listed, total, err := h.domains.ListClosedJobInstances(t.Context(), loadScope, "load", 0, 10)
	if err != nil || total != 1 || listed[0].Outcome != rejected {
		t.Errorf("closed instances = %+v (%d) err=%v, want L1 with its outcome", listed, total, err)
	}

	_, err = h.commit("ship", "L1", map[string]any{})
	wantCommitErr(t, err, CodeClosed, "")
	_, err = h.openPallet("L1", "L1-P2")
	wantCommitErr(t, err, CodeClosed, "")
	_, err = h.register(map[string]any{"code": "L1"})
	wantCommitErr(t, err, CodeAlreadyExists, "")
}

func TestOutcomeWhoseConditionDoesNotHoldChangesNothing(t *testing.T) {
	plain := earlyCloseConfig(t)
	delete(earlyCloseTask(t, plain, "load", "decide")["onSubmit"].(map[string]any), "close")
	var results []CommitResult
	for _, cfg := range []OrgConfig{plain, earlyCloseConfig(t)} {
		h := newLoadHarness(t, NewMemoryDomainStore(), cfg)
		h.must(h.register(map[string]any{"code": "L1"}))
		h.must(h.commit("plan", "L1", map[string]any{}))
		// The reason is not asked for, nor kept as one.
		results = append(results, h.must(h.commit("decide", "L1", map[string]any{"decision": "accepted", "rejectionReason": "none"})))
		wantList(t, "open Job instances", jobInstanceIDs(h.open()), "load/L1")
	}
	if results[1].Navigation != CommitNextTask {
		t.Errorf("navigation = %q, want the next form", results[1].Navigation)
	}
	if !reflect.DeepEqual(results[0], results[1]) {
		t.Errorf("the declaration changed the result:\n%+v\n%+v", results[0], results[1])
	}
}

func TestOutcomeNeedsAReason(t *testing.T) {
	for name, value := range map[string]map[string]any{
		"missing": {"decision": "rejected"},
		"empty":   {"decision": "rejected", "rejectionReason": ""},
		"blank":   {"decision": "rejected", "rejectionReason": " \n\t"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newLoadHarness(t, NewMemoryDomainStore(), earlyCloseConfig(t))
			before := h.must(h.register(map[string]any{"code": "L1"}))
			_, err := h.commit("decide", "L1", value)
			wantCommitErr(t, err, CodeReasonRequired, "")
			var refusal *Refusal
			asRefusal(err, &refusal)
			if refusal.status != http.StatusBadRequest || !slices.Equal(refusal.Field, []string{"rejectionReason"}) || refusal.Label != "Reason" {
				t.Errorf("refusal = %+v, want 400 on rejectionReason", refusal)
			}
			if revision, _ := h.domains.Revision(t.Context(), loadScope); revision != before.Revision || len(h.http.calls) != 0 {
				t.Errorf("revision = %d, http = %d; want nothing stored or sent", revision, len(h.http.calls))
			}
		})
	}
}

func TestOutcomeConditionThatFailsRefusesTheCommit(t *testing.T) {
	h := newLoadHarness(t, NewMemoryDomainStore(), earlyCloseConfig(t))
	h.must(h.register(map[string]any{"code": "L1"}))
	_, err := h.commit("decide", "L1", map[string]any{"decision": "no rule", "rejectionReason": "x"})
	wantCommitErr(t, err, CodeConfigRule, "nobody decides that")
	_, err = h.commit("decide", "L1", map[string]any{"decision": "broken", "rejectionReason": "x"})
	wantCommitErr(t, err, CodeConfigError, "")
	wantList(t, "open Submissions", submissionTasks(h.open()), "L1/register")
}

func TestFirstTaskCanStartAndEndAnInstance(t *testing.T) {
	testFirstTaskCanStartAndEndAnInstance(t, NewMemoryDomainStore())
}

func testFirstTaskCanStartAndEndAnInstance(t *testing.T, domains DomainStore) {
	cfg := earlyCloseConfig(t)
	earlyCloseTask(t, cfg, "load", "register")["onCommit"] = map[string]any{"navigation": "stay"}
	h := newLoadHarness(t, domains, cfg)
	res := h.must(h.register(map[string]any{"code": "L1", "refuse": true, "why": "no papers"}))
	wantOffersNothing(t, res)
	want := Outcome{Key: "withdrawn", Reason: "no papers", UserName: "Olga B."}
	if got := outcomeOf(t, h.closed("L1"), "load", "L1"); got != want {
		t.Errorf("outcome = %+v, want %+v", got, want)
	}
	wantList(t, "open Job instances", jobInstanceIDs(h.open()))
	_, err := h.register(map[string]any{"code": "L1"})
	wantCommitErr(t, err, CodeAlreadyExists, "")
}

func TestOutcomeSendsHomeWhateverTheTaskSays(t *testing.T) {
	for _, navigation := range []string{"stay", "advance", "home"} {
		cfg := earlyCloseConfig(t)
		earlyCloseTask(t, cfg, "load", "decide")["onCommit"] = map[string]any{"navigation": navigation}
		h := newLoadHarness(t, NewMemoryDomainStore(), cfg)
		h.must(h.register(map[string]any{"code": "L1"}))
		h.must(h.commit("plan", "L1", map[string]any{}))
		wantOffersNothing(t, h.must(h.commit("decide", "L1", map[string]any{"decision": "rejected", "rejectionReason": "x"})))
	}
}

// Without a page the Worklist is the whole stream's, where other loads are still work.
func TestOutcomeLeavesTheOtherInstancesOnTheBoard(t *testing.T) {
	h := newLoadHarness(t, NewMemoryDomainStore(), earlyCloseConfig(t))
	h.must(h.register(map[string]any{"code": "L1"}))
	h.must(h.register(map[string]any{"code": "L2"}))
	res := h.must(h.committer.Commit(t.Context(), loadScope, loadOp, CommitRequest{
		TaskPath: "load/decide", JobInstanceID: "L1", Value: map[string]any{"decision": "rejected", "rejectionReason": "x"},
	}))
	job, _ := worklistJobByID(res.Worklist, "load")
	if len(job.Instances) != 1 || job.Instances[0].ID != "L2" {
		t.Errorf("instances = %+v, want L2 only", job.Instances)
	}
}

func TestRepeatedTaskCanEndAnInstance(t *testing.T) {
	h := newLoadHarness(t, NewMemoryDomainStore(), earlyCloseConfig(t))
	h.must(h.register(map[string]any{"code": "L1"}))
	h.must(h.commit("sample", "L1", map[string]any{"note": "fine"}))
	wantOffersNothing(t, h.must(h.commit("sample", "L1", map[string]any{"bad": true, "note": "wet cardboard"})))
	owned := h.closed("L1")
	if got := outcomeOf(t, owned, "load", "L1"); got != rejected {
		t.Errorf("outcome = %+v, want %+v", got, rejected)
	}
	wantList(t, "Submissions", submissionTasks(owned), "L1/register", "L1/sample", "L1/sample")
}

func TestOutcomeWinsOverFinished(t *testing.T) {
	for name, tc := range map[string]struct {
		last map[string]any
		want Outcome
	}{
		"declared": {map[string]any{"lost": true, "note": "stolen"}, Outcome{Key: "withdrawn", Reason: "stolen", UserName: "Olga B."}},
		"finished": {map[string]any{"note": "all fine"}, Outcome{}},
	} {
		t.Run(name, func(t *testing.T) {
			h := newLoadHarness(t, NewMemoryDomainStore(), earlyCloseConfig(t))
			h.must(h.register(map[string]any{"code": "L1"}))
			h.must(h.commit("plan", "L1", map[string]any{}))
			for _, pallet := range []string{"L1-P1", "L1-P2"} {
				h.must(h.openPallet("L1", pallet))
				h.must(h.committer.Commit(t.Context(), loadScope, loadOp, CommitRequest{
					TaskPath: "pallet/weigh", JobInstanceID: pallet, StreamInstanceID: "L1", Value: map[string]any{"weight": 1.0},
				}))
			}
			h.must(h.commit("sample", "L1", map[string]any{"last": true}))
			h.must(h.commit("decide", "L1", map[string]any{"decision": "accepted"}))
			h.must(h.commit("ship", "L1", tc.last))
			if got := outcomeOf(t, h.closed("L1"), "load", "L1"); got != tc.want {
				t.Errorf("outcome = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestOutcomeAfterALostRaceClosesWhatTheWinnerAdded(t *testing.T) {
	domains := NewMemoryDomainStore()
	h := newLoadHarness(t, domains, earlyCloseConfig(t))
	h.must(h.register(map[string]any{"code": "L1"}))
	h.must(h.commit("plan", "L1", map[string]any{}))
	loser := *h.committer
	loser.Domains = racingDomainStore{domains, func() { h.must(h.openPallet("L1", "L1-P1")) }}
	h.must(loser.Commit(t.Context(), loadScope, loadOp, CommitRequest{
		TaskPath: "load/decide", JobInstanceID: "L1", StreamInstanceID: "L1",
		Value: map[string]any{"decision": "rejected", "rejectionReason": "wet cardboard"},
	}))
	owned := h.closed("L1")
	if got := outcomeOf(t, owned, "load", "L1"); got != rejected {
		t.Errorf("outcome = %+v, want %+v", got, rejected)
	}
	outcomeOf(t, owned, "pallet", "L1-P1")
	wantList(t, "Submissions", submissionTasks(owned), "L1/register", "L1/plan", "L1-P1/open", "L1/decide")
	wantList(t, "open Job instances", jobInstanceIDs(h.open()))
}

func TestUploadToAnInstanceEndedEarlyIsClosed(t *testing.T) {
	h := newLoadHarness(t, NewMemoryDomainStore(), earlyCloseConfig(t))
	h.must(h.register(map[string]any{"code": "L1"}))
	h.must(h.commit("sample", "L1", map[string]any{"bad": true, "note": "wet"}))
	access := &FileAccess{
		Files: NewMemoryFileStore(), Domains: h.domains, Configs: h.committer.Configs, Authorizer: roleAuthorizer{},
		MaxBytes: fileTestLimit, Now: h.committer.Now,
	}
	cfg := earlyCloseConfig(t)
	job, _, err := lookupLeafTask(cfg, TaskPathRef{JobID: "load", TaskID: "decide"})
	if err != nil {
		t.Fatal(err)
	}
	refusal := access.uploadInstance(t.Context(), loadScope, cfg, job, TaskPathRef{JobID: "load", TaskID: "decide"}, "L1", "L1")
	if refusal == nil || refusal.Code != CodeClosed {
		t.Errorf("upload = %+v, want %q", refusal, CodeClosed)
	}
}

func TestFormLeavesTheReasonForEndingWorkToThePerson(t *testing.T) {
	cfg := earlyCloseConfig(t)
	earlyCloseTask(t, cfg, "load", "decide")["initialData"] = `{"decision": "rejected", "rejectionReason": "as before"}`
	h := newLoadHarness(t, NewMemoryDomainStore(), cfg)
	h.must(h.register(map[string]any{"code": "L1"}))
	bundle, err := BuildTaskFormBundle(cfg, h.open(), ActionableTaskRef{JobID: "load", TaskID: "decide", JobInstanceID: "L1", StreamInstanceID: "L1"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]any{"decision": "rejected"}; !maps.Equal(bundle.InitialData, want) {
		t.Errorf("initial data = %v, want %v", bundle.InitialData, want)
	}
}

func TestOutcomeLabel(t *testing.T) {
	stream := earlyCloseConfig(t).Stream
	for key, want := range map[string]string{"rejected": "Respinto", "gone": "gone"} {
		if got := stream.OutcomeLabel(key); got != want {
			t.Errorf("label of %q = %q, want %q", key, got, want)
		}
	}
}

func earlyCloseTask(t *testing.T, cfg OrgConfig, jobID, taskID string) map[string]any {
	t.Helper()
	_, task, err := lookupLeafTask(cfg, TaskPathRef{JobID: jobID, TaskID: taskID})
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func TestValidateSubmitClose(t *testing.T) {
	decide := func(edit func(task, onSubmit, declared map[string]any)) func(*testing.T, *OrgConfig) {
		return func(t *testing.T, cfg *OrgConfig) {
			task := earlyCloseTask(t, *cfg, "load", "decide")
			onSubmit := task["onSubmit"].(map[string]any)
			edit(task, onSubmit, onSubmit["close"].(map[string]any))
		}
	}
	set := func(key string, value any) func(*testing.T, *OrgConfig) {
		return decide(func(_, _, declared map[string]any) { declared[key] = value })
	}
	reasonSchema := func(node map[string]any) func(*testing.T, *OrgConfig) {
		return decide(func(task, _, _ map[string]any) {
			task["schema"].(map[string]any)["properties"].(map[string]any)["rejectionReason"] = node
		})
	}
	for name, tc := range map[string]struct {
		edit func(*testing.T, *OrgConfig)
		want string
	}{
		"as written":         {func(*testing.T, *OrgConfig) {}, ""},
		"unused outcome":     {func(_ *testing.T, cfg *OrgConfig) { cfg.Stream.Outcomes["lost"] = StreamOutcome{Label: "Perso"} }, ""},
		"outcome no label":   {func(_ *testing.T, cfg *OrgConfig) { cfg.Stream.Outcomes["rejected"] = StreamOutcome{Label: " "} }, "stream.outcomes.rejected.label is required"},
		"outcome blank key":  {func(_ *testing.T, cfg *OrgConfig) { cfg.Stream.Outcomes[" "] = StreamOutcome{Label: "x"} }, "stream.outcomes key is required"},
		"not an object":      {decide(func(_, onSubmit, _ map[string]any) { onSubmit["close"] = true }), "must be {outcome, when, reason}"},
		"null":               {decide(func(_, onSubmit, _ map[string]any) { onSubmit["close"] = nil }), "must be {outcome, when, reason}"},
		"unknown key":        {set("whenn", "true"), `unknown key "whenn"`},
		"no outcome":         {decide(func(_, _, declared map[string]any) { delete(declared, "outcome") }), "close.outcome must be a non-empty string"},
		"no when":            {decide(func(_, _, declared map[string]any) { delete(declared, "when") }), "close.when must be a non-empty string"},
		"when not text":      {set("when", true), "close.when must be a non-empty string"},
		"no reason":          {set("reason", " "), "close.reason must be a non-empty string"},
		"undeclared outcome": {set("outcome", "lost"), `outcome "lost" is not in stream.outcomes`},
		"when broken":        {set("when", "$.decision = "), "close.when"},
		"when on history":    {set("when", "$count($domain.submissions) > 1"), "$domain.submissions is not bound"},
		"with a Passport":    {decide(func(_, onSubmit, _ map[string]any) { onSubmit["passport"] = map[string]any{} }), "passport"},
		"on an each step": {func(t *testing.T, cfg *OrgConfig) {
			from := earlyCloseTask(t, *cfg, "load", "decide")["onSubmit"].(map[string]any)["close"]
			earlyCloseTask(t, *cfg, "pallet", "weigh")["onSubmit"].(map[string]any)["close"] = from
		}, `only allowed on a Task of stream.instance.job "load"`},
		"reason unknown":     {set("reason", "why"), `reason "why" is not a property of the schema`},
		"reason a number":    {reasonSchema(map[string]any{"type": "number"}), "must be plain text"},
		"reason a file":      {set("reason", "photo"), "must be plain text"},
		"reason a choice":    {reasonSchema(map[string]any{"type": "string", "enum": []any{"a"}}), "must be plain text"},
		"reason a oneOf":     {reasonSchema(map[string]any{"type": "string", "oneOf": []any{map[string]any{"const": "a"}}}), "must be plain text"},
		"reason a reference": {reasonSchema(map[string]any{"type": "string", "$ref": "#/properties/decision"}), "must be plain text"},
		"reason an allOf":    {reasonSchema(map[string]any{"type": "string", "allOf": []any{map[string]any{"enum": []any{"a"}}}}), "must be plain text"},
		"reason an if":       {reasonSchema(map[string]any{"type": "string", "if": true, "then": map[string]any{"enum": []any{"a"}}}), "must be plain text"},
		"reason derived": {decide(func(task, _, _ map[string]any) {
			task["derived"] = map[string]any{"rejectionReason": map[string]any{"expr": "$.decision"}}
		}), "must not be derived"},
		"reason with a default": {reasonSchema(map[string]any{"type": "string", "default": "x"}), "must have no default"},
		"dynamicProperties": {decide(func(task, _, _ map[string]any) {
			delete(task["schema"].(map[string]any)["properties"].(map[string]any), "photo")
			task["dynamicProperties"] = map[string]any{"rows": map[string]any{"read": "pallets"}}
		}), "onSubmit.close is not allowed on a Task with dynamicProperties"},
		"misspelled close": {decide(func(_, onSubmit, declared map[string]any) {
			delete(onSubmit, "close")
			onSubmit["closes"] = declared
		}), `jobs.load.tasks[3] "decide": onSubmit: unknown key "closes" (known: transform, http, passport, close)`},
		"reason a catalog": {decide(func(task, _, _ map[string]any) { task["enumCatalogs"] = map[string]any{"rejectionReason": "reasons"} }), "must be plain text"},
		"reason not submitted": {decide(func(task, _, _ map[string]any) {
			task["uiSchema"] = map[string]any{"rejectionReason": map[string]any{"ui:options": map[string]any{"submit": false}}}
		}), "left out of the facts"},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := earlyCloseConfig(t)
			tc.edit(t, &cfg)
			err := ValidateOrgConfig(cfg)
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}
}
