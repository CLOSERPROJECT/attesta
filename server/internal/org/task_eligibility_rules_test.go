package org

import (
	"bytes"
	"cmp"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

var (
	rulesScope = Scope{Org: "acme", Stream: "eligibility"}
	rulesClock = time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
)

func rulesConfig(t *testing.T) OrgConfig {
	t.Helper()
	raw, err := os.ReadFile("testdata/eligibility.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := ParseOrgConfigYAML(raw)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// rulesDomain holds visit V1 with lots L1 and L2, visit V2 with lot L3, and the closed visit V0.
// No lot has a Job instance yet.
func rulesDomain() Domain {
	d := EmptyDomain()
	putKind(&d, "visit", EntityMap{"V0": {"touched": "no"}, "V1": {"touched": "no"}, "V2": {"touched": "no"}})
	putKind(&d, "lot", EntityMap{
		"L1": {"visitId": "V1", "ready": true},
		"L2": {"visitId": "V1", "ready": false},
		"L3": {"visitId": "V2", "ready": true},
	})
	for _, id := range []string{"V0", "V1", "V2"} {
		started(&d, "visit", "open", id)
	}
	closing := Closing{Instance: "V0", At: rulesClock.Add(-time.Hour)}
	d.JobInstances[0].Closing = closing
	setEntityClosing(&d, "visit", "V0", closing)
	return d
}

func started(d *Domain, jobID, firstTask, id string) {
	d.JobInstances = append(d.JobInstances, JobInstance{JobID: jobID, ID: id, Label: id})
	submitted(d, jobID, firstTask, id)
}

func submitted(d *Domain, jobID, taskID, id string) {
	s := sub(jobID, taskID, id)
	s.Timestamp = rulesClock.Add(-2 * time.Hour).Format(time.RFC3339Nano)
	d.Submissions = append(d.Submissions, s)
}

func setFact(kind, id, field string, value any) func(*Domain) {
	return func(d *Domain) { d.Entities[kind][id][field] = value }
}

func alreadyStarted(jobID, firstTask, id string) func(*Domain) {
	return func(d *Domain) { started(d, jobID, firstTask, id) }
}

func alreadySubmitted(jobID, taskID, id string) func(*Domain) {
	return func(d *Domain) { submitted(d, jobID, taskID, id) }
}

// taskRule is one situation and the answer of every surface that decides about a Task.
// commit and form are HTTP status codes; upload is "stored" or the code of the refusal.
type taskRule struct {
	name  string
	given []func(*Domain)
	roles []string

	job, task string
	// instance is the Job instance; "" is a start, on row when the value names one.
	instance, row string
	stream        string

	// as is the role the Commit names; "" names none.
	as string

	commit int
	// code is the refusal code of the Commit; "" when it is stored.
	code RefusalCode
	// recorded is the role of the stored Submission; "" stands for operator.
	recorded string
	form     int
	upload   string
	// status is what the instance page shows for the Task on instance or row; "" when it has no such row.
	status TaskStatus
	// canStart is the Job's start affordance on the page; offered says that row is one of the
	// starts the page lists.
	canStart, offered bool
}

var (
	operatorOnly  = []string{"operator"}
	inspectorOnly = []string{"inspector"}
	bothRoles     = []string{"operator", "inspector"}
)

var taskRules = []taskRule{
	{
		name: "no gate", roles: operatorOnly, job: "visit", task: "once", instance: "V1", stream: "V1",
		commit: 200, form: 200, upload: "stored", status: TaskStatusTodo,
	},
	{
		name: "another role's Task", roles: inspectorOnly, job: "visit", task: "once", instance: "V1", stream: "V1",
		commit: 403, code: CodeRoleNotAllowed, form: 200, upload: "forbidden", status: TaskStatusActive,
	},
	{
		name: "no role", job: "visit", task: "once", instance: "V1", stream: "V1",
		commit: 403, code: CodeRoleNotAllowed, form: 200, upload: "forbidden", status: TaskStatusActive,
	},
	{
		name: "once, done", given: []func(*Domain){alreadySubmitted("visit", "once", "V1")}, roles: operatorOnly, job: "visit", task: "once", instance: "V1", stream: "V1",
		commit: 403, code: CodeTaskDone, form: 403, upload: "stored", status: TaskStatusDone,
	},
	{
		name: "once, done, another role's Task", given: []func(*Domain){alreadySubmitted("visit", "once", "V1")}, roles: inspectorOnly, job: "visit", task: "once", instance: "V1", stream: "V1",
		commit: 403, code: CodeRoleNotAllowed, form: 403, upload: "forbidden", status: TaskStatusDone,
	},
	{
		name: "readyWhen false", roles: operatorOnly, job: "visit", task: "ready", instance: "V1", stream: "V1",
		commit: 403, code: CodeNotReady, form: 200, upload: "stored", status: TaskStatusUpcoming,
	},
	{
		name: "readyWhen false, another role's Task", roles: inspectorOnly, job: "visit", task: "ready", instance: "V1", stream: "V1",
		commit: 403, code: CodeRoleNotAllowed, form: 200, upload: "forbidden", status: TaskStatusUpcoming,
	},
	{
		name: "readyWhen true", given: []func(*Domain){setFact("visit", "V1", "ready", true)}, roles: operatorOnly, job: "visit", task: "ready", instance: "V1", stream: "V1",
		commit: 200, form: 200, upload: "stored", status: TaskStatusTodo,
	},
	{
		name: "readyWhen fails to evaluate", roles: operatorOnly, job: "visit", task: "broken", instance: "V1", stream: "V1",
		commit: 403, code: CodeNotReady, form: 200, upload: "stored", status: TaskStatusUpcoming,
	},
	{
		name: "many, open, no entry yet", given: []func(*Domain){setFact("visit", "V1", "ready", true)}, roles: operatorOnly, job: "visit", task: "many", instance: "V1", stream: "V1",
		commit: 200, form: 200, upload: "stored", status: TaskStatusTodo,
	},
	{
		name: "many, open, with an entry", given: []func(*Domain){setFact("visit", "V1", "ready", true), alreadySubmitted("visit", "many", "V1")}, roles: operatorOnly, job: "visit", task: "many", instance: "V1", stream: "V1",
		commit: 200, form: 200, upload: "stored", status: TaskStatusTodo,
	},
	{
		name: "many, not ready, no entry yet", roles: operatorOnly, job: "visit", task: "many", instance: "V1", stream: "V1",
		commit: 403, code: CodeNotReady, form: 200, upload: "stored", status: TaskStatusUpcoming,
	},
	{
		name: "many, not ready, with an entry", given: []func(*Domain){alreadySubmitted("visit", "many", "V1")}, roles: operatorOnly, job: "visit", task: "many", instance: "V1", stream: "V1",
		commit: 403, code: CodeNotReady, form: 200, upload: "stored", status: TaskStatusIdle,
	},
	{
		name: "many, done", given: []func(*Domain){setFact("visit", "V1", "ready", true), setFact("visit", "V1", "sealed", true)}, roles: operatorOnly, job: "visit", task: "many", instance: "V1", stream: "V1",
		commit: 403, code: CodeTaskDone, form: 403, upload: "stored", status: TaskStatusDone,
	},
	{
		name: "many, done but not ready", given: []func(*Domain){setFact("visit", "V1", "sealed", true)}, roles: operatorOnly, job: "visit", task: "many", instance: "V1", stream: "V1",
		commit: 403, code: CodeTaskDone, form: 403, upload: "stored", status: TaskStatusDone,
	},
	{
		name: "closed instance", roles: operatorOnly, job: "visit", task: "once", instance: "V0", stream: "V0",
		commit: 409, code: CodeClosed, form: 403, upload: "closed",
	},
	{
		name: "closed instance, not ready", roles: operatorOnly, job: "visit", task: "ready", instance: "V0", stream: "V0",
		commit: 409, code: CodeClosed, form: 403, upload: "closed",
	},
	{
		name: "instance of another visit", roles: operatorOnly, job: "visit", task: "once", instance: "V2", stream: "V1",
		commit: 409, code: CodeWrongInstance, form: 403, upload: "wrong-instance",
	},
	{
		name: "unknown Job instance", roles: operatorOnly, job: "lot", task: "finish", instance: "L9", stream: "V1",
		commit: 409, code: CodeWrongInstance, form: 403, upload: "wrong-instance", canStart: true,
	},
	{
		name: "row not started, sent as an instance", roles: operatorOnly, job: "lot", task: "finish", instance: "L1", stream: "V1",
		commit: 409, code: CodeClosed, form: 403, upload: "closed", status: TaskStatusUpcoming, canStart: true,
	},
	{
		name: "unknown visit", roles: operatorOnly, job: "visit", task: "once", instance: "V7", stream: "V7",
		commit: 404, code: CodeInstanceNotFound, form: 404, upload: "instance-not-found",
	},
	{
		name: "start a visit", roles: operatorOnly, job: "visit", task: "open",
		commit: 200, form: 200, upload: "stored", canStart: true,
	},
	{
		name: "start a visit, another role's Task", roles: inspectorOnly, job: "visit", task: "open",
		commit: 403, code: CodeRoleNotAllowed, form: 403, upload: "forbidden",
	},
	{
		name: "start a visit from inside another", roles: operatorOnly, job: "visit", task: "open", stream: "V1",
		commit: 200, form: 200, upload: "stored",
	},
	{
		name: "start at a later Task", roles: operatorOnly, job: "visit", task: "once", stream: "V1",
		commit: 400, code: CodeBadRequest, form: 200, upload: "bad-request",
	},
	{
		name: "start a row", roles: operatorOnly, job: "lot", task: "take", row: "L1", stream: "V1",
		commit: 200, form: 200, upload: "stored", status: TaskStatusTodo, canStart: true, offered: true,
	},
	{
		name: "start a row, another role's Task", roles: inspectorOnly, job: "lot", task: "take", row: "L1", stream: "V1",
		commit: 403, code: CodeRoleNotAllowed, form: 403, upload: "forbidden", status: TaskStatusActive,
	},
	{
		name: "start a row that is not ready, another row is", roles: operatorOnly, job: "lot", task: "take", row: "L2", stream: "V1",
		commit: 403, code: CodeNotReady, form: 200, upload: "stored", status: TaskStatusUpcoming, canStart: true,
	},
	{
		name: "start a row that is not ready, no row is", given: []func(*Domain){setFact("lot", "L1", "ready", false)}, roles: operatorOnly, job: "lot", task: "take", row: "L2", stream: "V1",
		commit: 403, code: CodeNotReady, form: 403, upload: "stored", status: TaskStatusUpcoming,
	},
	{
		name: "start a row, none named", roles: operatorOnly, job: "lot", task: "take", stream: "V1",
		commit: 403, code: CodeNotReady, form: 200, upload: "stored", canStart: true,
	},
	{
		name: "start a row of another visit", roles: operatorOnly, job: "lot", task: "take", row: "L3", stream: "V1",
		commit: 409, code: CodeWrongInstance, form: 200, upload: "stored", canStart: true,
	},
	{
		name: "start a row that has started", given: []func(*Domain){alreadyStarted("lot", "take", "L1")}, roles: operatorOnly, job: "lot", task: "take", row: "L1", stream: "V1",
		commit: 400, code: CodeAlreadyExists, form: 403, upload: "stored", status: TaskStatusDone,
	},
	{
		name: "start a row from a closed visit", roles: operatorOnly, job: "lot", task: "take", row: "L1", stream: "V0",
		commit: 409, code: CodeClosed, form: 403, upload: "closed",
	},
	{
		name: "start a Job on no step", roles: operatorOnly, job: "loose", task: "start", row: "L1", stream: "V1",
		commit: 200, form: 403, upload: "stored", canStart: true,
	},
	{
		name: "Job on no step, started", given: []func(*Domain){alreadyStarted("loose", "start", "L1")}, roles: operatorOnly, job: "loose", task: "finish", instance: "L1", stream: "V1",
		commit: 409, code: CodeWrongInstance, form: 403, upload: "wrong-instance", canStart: true,
	},
	{
		name: "startsWhen some, none", roles: operatorOnly, job: "some", task: "start", row: "L1", stream: "V1",
		commit: 403, code: CodeJobNotStarted, form: 403, upload: "stored", status: TaskStatusUpcoming,
	},
	{
		name: "startsWhen some, met", given: []func(*Domain){alreadyStarted("lot", "take", "L1")}, roles: operatorOnly, job: "some", task: "start", row: "L2", stream: "V1",
		commit: 200, form: 200, upload: "stored", status: TaskStatusTodo, canStart: true, offered: true,
	},
	{
		name: "startsWhen some, met in another visit", given: []func(*Domain){alreadyStarted("lot", "take", "L3")}, roles: operatorOnly, job: "some", task: "start", row: "L2", stream: "V1",
		commit: 200, form: 200, upload: "stored", status: TaskStatusTodo, canStart: true, offered: true,
	},
	{
		name: "startsWhen all, none", roles: operatorOnly, job: "all", task: "start", row: "L1", stream: "V1",
		commit: 403, code: CodeJobNotStarted, form: 403, upload: "stored", status: TaskStatusUpcoming,
	},
	{
		name: "startsWhen all, met by every started row", given: []func(*Domain){alreadyStarted("lot", "take", "L1")}, roles: operatorOnly, job: "all", task: "start", row: "L2", stream: "V1",
		commit: 200, form: 200, upload: "stored", status: TaskStatusTodo, canStart: true, offered: true,
	},
	{
		name: "startsWhen all, one started row without it", given: []func(*Domain){alreadyStarted("lot", "take", "L1"), alreadyStarted("lot", "finish", "L2")}, roles: operatorOnly, job: "all", task: "start", row: "L1", stream: "V1",
		commit: 403, code: CodeJobNotStarted, form: 403, upload: "stored", status: TaskStatusUpcoming,
	},
	{
		name: "startsWhen no longer met, Job started", given: []func(*Domain){alreadyStarted("some", "start", "L1")}, roles: operatorOnly, job: "some", task: "finish", instance: "L1", stream: "V1",
		commit: 403, code: CodeJobNotStarted, form: 200, upload: "stored", status: TaskStatusTodo,
	},
	{
		name: "startsWhen met, Job started", given: []func(*Domain){alreadyStarted("some", "start", "L1"), alreadyStarted("lot", "take", "L1")}, roles: operatorOnly, job: "some", task: "finish", instance: "L1", stream: "V1",
		commit: 200, form: 200, upload: "stored", status: TaskStatusTodo, canStart: true,
	},
	{
		name: "not repeatable, first start", roles: operatorOnly, job: "single", task: "start", row: "L1", stream: "V1",
		commit: 200, form: 200, upload: "stored", status: TaskStatusTodo, canStart: true, offered: true,
	},
	{
		name: "not repeatable, second start", given: []func(*Domain){alreadyStarted("single", "start", "L1")}, roles: operatorOnly, job: "single", task: "start", row: "L2", stream: "V1",
		commit: 409, code: CodeJobStartsOnce, form: 403, upload: "stored", status: TaskStatusUpcoming,
	},
	{
		name: "not repeatable, second start, another role's Task", given: []func(*Domain){alreadyStarted("single", "start", "L1")}, roles: inspectorOnly, job: "single", task: "start", row: "L2", stream: "V1",
		commit: 403, code: CodeRoleNotAllowed, form: 403, upload: "forbidden", status: TaskStatusUpcoming,
	},
	{
		name: "not repeatable, started in another visit", given: []func(*Domain){alreadyStarted("single", "start", "L3")}, roles: operatorOnly, job: "single", task: "start", row: "L1", stream: "V1",
		commit: 409, code: CodeJobStartsOnce, form: 403, upload: "stored", status: TaskStatusUpcoming,
	},
	{
		name: "not repeatable, next Task", given: []func(*Domain){alreadyStarted("single", "start", "L1")}, roles: operatorOnly, job: "single", task: "finish", instance: "L1", stream: "V1",
		commit: 200, form: 200, upload: "stored", status: TaskStatusTodo,
	},
	{
		name: "two roles, the Task allows one", roles: bothRoles, job: "visit", task: "once", instance: "V1", stream: "V1",
		commit: 200, form: 200, upload: "stored", status: TaskStatusTodo,
	},
	{
		name: "two roles, the Task allows one, the other is named", roles: bothRoles, as: "inspector", job: "visit", task: "once", instance: "V1", stream: "V1",
		commit: 403, code: CodeRoleNotAllowed, form: 200, upload: "stored", status: TaskStatusTodo,
	},
	{
		name: "two roles match, none named", roles: bothRoles, job: "visit", task: "both", instance: "V1", stream: "V1",
		commit: 400, code: CodeRoleChoiceNeeded, form: 200, upload: "stored", status: TaskStatusTodo,
	},
	{
		name: "two roles match, one named", roles: bothRoles, as: "inspector", job: "visit", task: "both", instance: "V1", stream: "V1",
		commit: 200, recorded: "inspector", form: 200, upload: "stored", status: TaskStatusTodo,
	},
	{
		name: "two roles match, a third is named", roles: bothRoles, as: "driver", job: "visit", task: "both", instance: "V1", stream: "V1",
		commit: 403, code: CodeRoleNotAllowed, form: 200, upload: "stored", status: TaskStatusTodo,
	},
	{
		name: "the Task allows two roles, the person has one", roles: operatorOnly, job: "visit", task: "both", instance: "V1", stream: "V1",
		commit: 200, form: 200, upload: "stored", status: TaskStatusTodo,
	},
	{
		name: "the Task allows two roles, the one the person lacks is named", roles: operatorOnly, as: "inspector", job: "visit", task: "both", instance: "V1", stream: "V1",
		commit: 403, code: CodeRoleNotAllowed, form: 200, upload: "stored", status: TaskStatusTodo,
	},
	{
		name: "no role, an allowed one is named", as: "operator", job: "visit", task: "once", instance: "V1", stream: "V1",
		commit: 403, code: CodeRoleNotAllowed, form: 200, upload: "forbidden", status: TaskStatusActive,
	},
	{
		name: "two roles match, once, done", given: []func(*Domain){alreadySubmitted("visit", "both", "V1")}, roles: bothRoles, job: "visit", task: "both", instance: "V1", stream: "V1",
		commit: 403, code: CodeTaskDone, form: 403, upload: "stored", status: TaskStatusDone,
	},
	{
		name: "two roles match, not ready", roles: bothRoles, job: "visit", task: "bothReady", instance: "V1", stream: "V1",
		commit: 403, code: CodeNotReady, form: 200, upload: "stored", status: TaskStatusUpcoming,
	},
	{
		name: "two roles match, not ready, a third is named", roles: bothRoles, as: "driver", job: "visit", task: "bothReady", instance: "V1", stream: "V1",
		commit: 403, code: CodeRoleNotAllowed, form: 200, upload: "stored", status: TaskStatusUpcoming,
	},
	{
		name: "two roles match, closed instance", roles: bothRoles, job: "visit", task: "both", instance: "V0", stream: "V0",
		commit: 409, code: CodeClosed, form: 403, upload: "closed",
	},
	{
		name: "two roles match, not repeatable, first start", roles: bothRoles, job: "pair", task: "start", row: "L1", stream: "V1",
		commit: 400, code: CodeRoleChoiceNeeded, form: 200, upload: "stored", status: TaskStatusTodo, canStart: true, offered: true,
	},
	{
		name: "two roles match, not repeatable, second start", given: []func(*Domain){alreadyStarted("pair", "start", "L1")}, roles: bothRoles, job: "pair", task: "start", row: "L2", stream: "V1",
		commit: 409, code: CodeJobStartsOnce, form: 403, upload: "stored", status: TaskStatusUpcoming,
	},
}

type rulesHarness struct {
	domains *MemoryDomainStore
	api     *API
	cfg     OrgConfig
	op      OperatorIdentity
}

func newRulesHarness(t *testing.T, cfg OrgConfig, auth Authorizer, op OperatorIdentity, domain Domain) *rulesHarness {
	t.Helper()
	h := &rulesHarness{domains: NewMemoryDomainStore(), cfg: cfg, op: op}
	configs := NewMemoryConfigStore()
	if err := configs.Put(t.Context(), rulesScope, "1", cfg); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(t.Context(), rulesScope, "1"); err != nil {
		t.Fatal(err)
	}
	if err := h.domains.Put(t.Context(), rulesScope, domain); err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return rulesClock }
	files := NewMemoryFileStore()
	h.api = &API{
		TaskCommitter: &TaskCommitter{Domains: h.domains, Configs: configs, Authorizer: auth, Files: files, MaxFileBytes: fileTestLimit, Now: now},
		Files:         &FileAccess{Files: files, Domains: h.domains, Configs: configs, Authorizer: auth, MaxBytes: fileTestLimit, Now: now},
		DomainLoader:  &DomainLoader{Domains: h.domains, Configs: configs},
		Gate:          func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) { return op, true },
	}
	return h
}

func (h *rulesHarness) serve(method, path, contentType string, body []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()
	h.api.ServeHTTP(rec, req)
	return rec
}

func (r taskRule) query(seeded bool) string {
	q := url.Values{"stream": {rulesScope.Stream}, "jobId": {r.job}, "taskId": {r.task}, "field": {"photo"}}
	if r.stream != "" {
		q.Set("instance", r.stream)
	}
	q.Set("jobInstanceId", r.instance)
	if seeded && r.row != "" {
		q.Set("seed.lotId", r.row)
	}
	return "?" + q.Encode()
}

func (r taskRule) commitBody(t *testing.T) []byte {
	t.Helper()
	value := map[string]any{}
	switch {
	case r.job != "visit":
		value["lotId"] = r.row
		if r.instance != "" {
			value["lotId"] = r.instance
		}
	case r.task == "open":
		value["code"] = "V9"
	}
	req := CommitRequest{TaskPath: r.job + "/" + r.task, JobInstanceID: r.instance, Value: value, Role: r.as}
	if r.instance == "" {
		req.Mint = startingNewMint()
	}
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// testTaskRules runs every rule against auth, which answers as the Cerbos task policy does.
func testTaskRules(t *testing.T, auth Authorizer) {
	for _, rule := range taskRules {
		t.Run(rule.name, func(t *testing.T) {
			domain := rulesDomain()
			for _, change := range rule.given {
				change(&domain)
			}
			op := OperatorIdentity{UserID: "olga", Org: "acme", Roles: rule.roles}
			h := newRulesHarness(t, rulesConfig(t), auth, op, domain)

			open, err := h.domains.GetOpen(t.Context(), rulesScope)
			if err != nil {
				t.Fatal(err)
			}
			status, canStart, offered := h.page(rule, open)
			if status != rule.status || canStart != rule.canStart || offered != rule.offered {
				t.Errorf("page: status %q canStart %v offered %v, want %q %v %v", status, canStart, offered, rule.status, rule.canStart, rule.offered)
			}

			if rec := h.serve(http.MethodGet, "/api/org/task-form"+rule.query(true), "", nil); rec.Code != rule.form {
				t.Errorf("task-form = %d %s, want %d", rec.Code, rec.Body, rule.form)
			}

			body, contentType := multipartBody(t, filePart{"a.png", "image/png", pngHead})
			rec := h.serve(http.MethodPost, filesPath+rule.query(false), contentType, body)
			upload := "stored"
			if rec.Code != http.StatusCreated {
				var refusal struct{ Code string }
				if err := json.Unmarshal(rec.Body.Bytes(), &refusal); err != nil {
					t.Fatal(err)
				}
				upload = refusal.Code
			}
			if upload != rule.upload {
				t.Errorf("upload = %q (%d), want %q", upload, rec.Code, rule.upload)
			}

			commitURL := "/api/org/commit" + (taskRule{stream: rule.stream}).query(false)
			rec = h.serve(http.MethodPost, commitURL, "application/json", rule.commitBody(t))
			var answer Refusal
			if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
				t.Fatalf("commit body %.200s: %v", rec.Body, err)
			}
			if rec.Code != rule.commit || answer.Code != rule.code {
				t.Errorf("commit = %d %q %.200s, want %d %q", rec.Code, answer.Code, rec.Body, rule.commit, rule.code)
			}
			if rule.code == CodeRoleChoiceNeeded && !slices.Equal(answer.Roles, []string{"inspector", "operator"}) {
				t.Errorf("roles to choose from = %q, want those that match, as the Task lists them", answer.Roles)
			}

			after, err := h.domains.GetOpen(t.Context(), rulesScope)
			if err != nil {
				t.Fatal(err)
			}
			added := after.Submissions[len(open.Submissions):]
			if rec.Code != http.StatusOK {
				if len(added) != 0 {
					t.Errorf("a refused Commit stored %+v", added)
				}
				return
			}
			if want := cmp.Or(rule.recorded, "operator"); len(added) != 1 || added[0].Role != want || added[0].ConfigVersion != "1" {
				t.Errorf("stored %+v, want one Submission by %q under Config version 1", added, want)
			}
		})
	}
}

// page reads the instance page: the Task's status on its row, and whether its Job may start.
func (h *rulesHarness) page(rule taskRule, open Domain) (status TaskStatus, canStart, offered bool) {
	st := standInstance(h.cfg, configExprDomain(h.cfg, open, rulesClock), h.op, rule.stream)
	job, _ := worklistJobByID(st.wl, rule.job)
	for _, start := range job.ProvisionalStarts {
		offered = offered || (start.TaskID == rule.task && start.Seed["lotId"] == rule.row)
	}
	row := rule.instance
	if row == "" {
		row = rule.row
	}
	for _, step := range st.steps {
		for _, slot := range step.slots {
			if step.step.Job == rule.job && row != "" && slot.ID == row {
				status = slot.Tasks[rule.task]
			}
		}
	}
	return status, job.CanStart, offered
}

func TestTaskRules(t *testing.T) { testTaskRules(t, roleAuthorizer{}) }

// Over HTTP the scope comes from the person's own Organization, so a stream of another one is not
// found. The Organization check of the policy is what is left when a caller passes a scope itself.
func TestTaskRulesOtherOrganization(t *testing.T) {
	testTaskRulesOtherOrganization(t, roleAuthorizer{})
}

func testTaskRulesOtherOrganization(t *testing.T, auth Authorizer) {
	op := OperatorIdentity{UserID: "greta", Org: "globex", Roles: operatorOnly}
	rule := taskRule{job: "visit", task: "once", instance: "V1", stream: "V1"}
	h := newRulesHarness(t, rulesConfig(t), auth, op, rulesDomain())
	body, contentType := multipartBody(t, filePart{"a.png", "image/png", pngHead})
	for _, rec := range []*httptest.ResponseRecorder{
		h.serve(http.MethodGet, "/api/org/task-form"+rule.query(false), "", nil),
		h.serve(http.MethodPost, filesPath+rule.query(false), contentType, body),
		h.serve(http.MethodPost, "/api/org/commit"+rule.query(false), "application/json", rule.commitBody(t)),
	} {
		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d %s, want 404", rec.Code, rec.Body)
		}
	}
	for _, instance := range []string{"V1", "V0", "V7"} {
		_, err := h.api.TaskCommitter.Commit(t.Context(), rulesScope, op, CommitRequest{
			TaskPath: "visit/once", JobInstanceID: instance, StreamInstanceID: "V1", Value: map[string]any{},
		})
		var ce *Refusal
		if !asRefusal(err, &ce) || ce.Code != CodeForbidden {
			t.Errorf("commit on %s = %v, want forbidden", instance, err)
		}
	}
}

func TestUploadRule(t *testing.T) { testUploadRule(t, roleAuthorizer{}) }

// testUploadRule asks auth directly: the endpoint takes the Organization from the person, so it
// can never send two different ones.
func testUploadRule(t *testing.T, auth Authorizer) {
	may := func(edit func(*AuthorizeUpload)) bool {
		q := AuthorizeUpload{
			Operator: OperatorIdentity{UserID: "olga", Org: "acme", Roles: []string{"driver", "operator"}},
			Org:      "acme", Stream: "eligibility",
			Task:         TaskPathRef{JobID: "visit", TaskID: "once"},
			RolesAllowed: []string{"inspector", "operator"},
		}
		edit(&q)
		allowed, err := auth.AllowUpload(t.Context(), q)
		if err != nil {
			t.Fatal(err)
		}
		return allowed
	}
	if !may(func(*AuthorizeUpload) {}) {
		t.Error("one shared role is refused")
	}
	for name, edit := range map[string]func(*AuthorizeUpload){
		"another Organization": func(q *AuthorizeUpload) { q.Org = "globex" },
		"no shared role":       func(q *AuthorizeUpload) { q.Operator.Roles = []string{"driver"} },
		"no role":              func(q *AuthorizeUpload) { q.Operator.Roles = nil },
		"no role on the Task":  func(q *AuthorizeUpload) { q.RolesAllowed = nil },
		"no stream":            func(q *AuthorizeUpload) { q.Stream = "" },
	} {
		if may(edit) {
			t.Errorf("%s is allowed", name)
		}
	}
}

// Seeds and demos write history, so they complete Tasks no gate would let through.
func TestAllowAllAuthorizerSkipsEveryGate(t *testing.T) {
	h := newRulesHarness(t, rulesConfig(t), AllowAllAuthorizer{}, OperatorIdentity{UserID: "seed", Org: "acme", Roles: operatorOnly}, rulesDomain())
	for _, path := range []string{"visit/ready", "visit/broken", "visit/once", "visit/once"} {
		if _, err := h.api.TaskCommitter.Commit(t.Context(), rulesScope, h.op, CommitRequest{
			TaskPath: path, JobInstanceID: "V1", StreamInstanceID: "V1", Value: map[string]any{},
		}); err != nil {
			t.Errorf("%s: %v", path, err)
		}
	}
}

// Seeds skip the gates, not the role: what they store says who did it as truly as any Commit.
func TestAllowAllAuthorizerRecordsOnlyARealRole(t *testing.T) {
	for _, tc := range []struct {
		name string
		held []string
		as   string
		want RefusalCode
	}{
		{"no role", nil, "", CodeRoleNotAllowed},
		{"no role, one named", nil, "operator", CodeRoleNotAllowed},
		{"another role", []string{"driver"}, "", CodeRoleNotAllowed},
		{"another role, named", []string{"driver", "operator"}, "driver", CodeRoleNotAllowed},
		{"two roles, none named", bothRoles, "", CodeRoleChoiceNeeded},
	} {
		op := OperatorIdentity{UserID: "seed", Org: "acme", Roles: tc.held}
		h := newRulesHarness(t, rulesConfig(t), AllowAllAuthorizer{}, op, rulesDomain())
		_, err := h.api.TaskCommitter.Commit(t.Context(), rulesScope, op, CommitRequest{
			TaskPath: "visit/bothReady", JobInstanceID: "V1", StreamInstanceID: "V1", Value: map[string]any{}, Role: tc.as,
		})
		var refusal *Refusal
		if !asRefusal(err, &refusal) || refusal.Code != tc.want {
			t.Errorf("%s: %v, want %s", tc.name, err, tc.want)
		}
	}
}

func TestCommitRoleRule(t *testing.T) { testCommitRoleRule(t, roleAuthorizer{}) }

// testCommitRoleRule asks auth directly: authorize refuses a role that does not match whatever
// the answer is, so only here a policy that stopped checking it would show.
func testCommitRoleRule(t *testing.T, auth Authorizer) {
	for _, tc := range []struct {
		name          string
		held, allowed []string
		role          string
		want          bool
	}{
		{"held and allowed", bothRoles, []string{"inspector", "operator"}, "inspector", true},
		{"held, not allowed", bothRoles, operatorOnly, "inspector", false},
		{"allowed, not held", operatorOnly, []string{"inspector", "operator"}, "inspector", false},
		{"neither", operatorOnly, operatorOnly, "driver", false},
		{"none", operatorOnly, operatorOnly, "", false},
		{"none, and the lists are empty", nil, nil, "", false},
	} {
		allowed, err := auth.AllowCommit(t.Context(), AuthorizeCommit{
			Operator: OperatorIdentity{UserID: "olga", Org: "acme", Roles: tc.held},
			Org:      "acme", Stream: "eligibility", TaskPath: "visit/once", JobID: "visit", TaskID: "once",
			RolesAllowed: tc.allowed, Role: tc.role, SequenceOk: true, ReadyWhenOk: true,
		})
		if err != nil {
			t.Fatal(err)
		}
		if allowed != tc.want {
			t.Errorf("%s: allowed = %v, want %v", tc.name, allowed, tc.want)
		}
	}
}

// readyWhen is the slow part of a page (#476): a Task that is done does not evaluate it.
func TestWorklistSkipsReadyWhenOnceDone(t *testing.T) {
	cfg := rulesConfig(t)
	domain := rulesDomain()
	setFact("visit", "V1", "sealed", true)(&domain)
	submitted(&domain, "visit", "ready", "V1")
	submitted(&domain, "visit", "bothReady", "V1")
	started(&domain, "lot", "take", "L1")

	ev := configExprDomain(cfg, domain, rulesClock)
	ev.memoize()
	standInstance(cfg, ev, OperatorIdentity{Org: "acme", Roles: operatorOnly}, "V1")
	evaluated := map[string][]string{}
	ev.memo.Range(func(k, _ any) bool {
		key := k.(exprMemoKey)
		if key.kind == "readyWhen" {
			evaluated[key.instanceID] = append(evaluated[key.instanceID], key.expr)
		}
		return true
	})
	if len(evaluated["V1"]) != 1 || evaluated["V1"][0] != `$number("not a number") = 1` {
		t.Errorf("readyWhen evaluated on V1: %q, want only the Task that is not done", evaluated["V1"])
	}
	if len(evaluated["L1"]) != 0 || len(evaluated["L2"]) != 1 {
		t.Errorf("readyWhen evaluated on L1 %q and L2 %q, want none on the started row and one on the other", evaluated["L1"], evaluated["L2"])
	}
}

// Every card of every page is marked as served exactly when the form endpoint, asked at the
// address the card links to, serves it.
func TestTimelineFormServedIsWhatTheFormEndpointAnswers(t *testing.T) {
	served, refused := 0, 0
	check := func(t *testing.T, h *rulesHarness, page url.Values) {
		t.Helper()
		page.Set("stream", rulesScope.Stream)
		rec := h.serve(http.MethodGet, "/api/org/timeline?"+page.Encode(), "", nil)
		if rec.Code == http.StatusNotFound {
			return
		}
		var view TimelineView
		if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
			t.Fatalf("timeline = %d %.200s: %v", rec.Code, rec.Body, err)
		}
		cards := []TimelineSubstepDTO{}
		for _, step := range view.Steps {
			cards = append(cards, step.Substeps...)
			for _, row := range step.Rows {
				cards = append(cards, row.Substeps...)
			}
		}
		for _, card := range cards {
			if card.Href == "" {
				if card.FormServed {
					t.Errorf("%v: %s is served but has no address", page, card.SubstepID)
				}
				continue
			}
			href, err := url.Parse(card.Href)
			if err != nil {
				t.Fatal(err)
			}
			path := strings.Split(href.Path, "/")
			q := href.Query()
			maps.Copy(q, page)
			q.Set("jobId", path[len(path)-3])
			q.Set("jobInstanceId", path[len(path)-2])
			q.Set("taskId", path[len(path)-1])
			form := h.serve(http.MethodGet, "/api/org/task-form?"+q.Encode(), "", nil)
			if want := form.Code == http.StatusOK; card.FormServed != want {
				t.Errorf("%v: %s served = %v, the endpoint answers %d", page, card.Href, card.FormServed, form.Code)
			}
			if card.FormServed {
				served++
			} else {
				refused++
			}
		}
	}
	for _, rule := range taskRules {
		t.Run(rule.name, func(t *testing.T) {
			domain := rulesDomain()
			for _, change := range rule.given {
				change(&domain)
			}
			h := newRulesHarness(t, rulesConfig(t), AllowAllAuthorizer{}, OperatorIdentity{UserID: "olga", Org: "acme", Roles: rule.roles}, domain)
			check(t, h, url.Values{})
			check(t, h, url.Values{"preview": {"1"}})
			for _, visit := range []string{"V0", "V1", "V2", "V7"} {
				check(t, h, url.Values{"instance": {visit}})
			}
		})
	}
	if served == 0 || refused == 0 {
		t.Fatalf("compared %d served and %d refused forms, want both", served, refused)
	}
}
