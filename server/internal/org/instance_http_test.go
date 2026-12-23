package org

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// feragameAPI serves a member of Feragame with the role administration.
func feragameAPI(t *testing.T, auth Authorizer) *API {
	t.Helper()
	committer, _, loader := testTaskCommitter(t, auth)
	links := NewMemoryLinkStore()
	committer.HttpPort, committer.LinkStore, loader.LinkStore = NewFakeHttpPort(), links, links
	return &API{
		DomainLoader:  loader,
		TaskCommitter: committer,
		Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
			return OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"administration"}}, true
		},
	}
}

func TestHandleLoadShowsTheWorklistOfTheInstance(t *testing.T) {
	api := feragameAPI(t, AllowAllAuthorizer{})
	truckID := commitTruckArrive(t, api.TaskCommitter)

	req := httptest.NewRequest(http.MethodGet, "/api/org/domain?stream=pv-recovery&instance="+truckID, nil)
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var wire map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &wire); err != nil {
		t.Fatal(err)
	}
	if wire["org"] != "feragame" || wire["activeConfigVersion"] != fixtureVersion(t) {
		t.Fatalf("got = %#v", wire)
	}
	if wire["configId"] != "feragame-config" {
		t.Fatalf("configId = %#v", wire["configId"])
	}
	if _, has := wire["domain"]; has {
		t.Fatalf("Load JSON must omit domain: %#v", wire["domain"])
	}
	if _, has := wire["config"]; has {
		t.Fatalf("Load JSON must omit config: %#v", wire["config"])
	}
	wl, _ := wire["worklist"].(map[string]any)
	jobs, _ := wl["jobs"].([]any)
	if len(jobs) != 2 {
		t.Fatalf("worklist jobs = %#v, want 2 (intake lot_processing)", wl)
	}
	wantIDs := []string{"intake", "lot_processing"}
	for i, raw := range jobs {
		job, _ := raw.(map[string]any)
		if job["jobId"] != wantIDs[i] {
			t.Fatalf("jobs[%d].jobId = %#v, want %q; worklist=%#v", i, job["jobId"], wantIDs[i], wl)
		}
	}
	intakeJob, _ := jobs[0].(map[string]any)
	instances, _ := intakeJob["instances"].([]any)
	if len(instances) != 1 {
		t.Fatalf("scoped intake instances = %#v", instances)
	}
	lpJob, _ := jobs[1].(map[string]any)
	taskIDs, _ := lpJob["taskIds"].([]any)
	var hasLock bool
	for _, id := range taskIDs {
		if id == "lock" {
			hasLock = true
			break
		}
	}
	if !hasLock {
		t.Fatalf("lot_processing taskIds = %#v, want lock", taskIDs)
	}
}

func TestHandleCommitGivesTheLinksAndTheNextWorklist(t *testing.T) {
	api := feragameAPI(t, AllowAllAuthorizer{})
	truckID := commitTruckArrive(t, api.TaskCommitter)

	body := `{"taskPath":"intake/register","jobInstanceId":"` + truckID + `","value":{"client":"CO","wasteCode":"160214","numeroFir":"FIR-1","palletCount":2,"truckWeightAfter":700,"notes":""}}`
	req := httptest.NewRequest(http.MethodPost, "/api/org/commit?stream=pv-recovery&instance="+truckID, strings.NewReader(body))
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("commit status = %d body=%s", rec.Code, rec.Body.String())
	}
	var committed CommitResult
	if err := json.Unmarshal(rec.Body.Bytes(), &committed); err != nil {
		t.Fatal(err)
	}
	var commitWire map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &commitWire); err != nil {
		t.Fatal(err)
	}
	if _, has := commitWire["domain"]; has {
		t.Fatalf("Commit JSON must omit domain: %#v", commitWire["domain"])
	}
	domain, err := api.TaskCommitter.Domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if domain.Kind("truck")[truckID]["lastScaleReading"] != 700.0 {
		t.Fatalf("stored truck = %#v", domain.Kind("truck"))
	}
	if len(domain.Kind("lot")) != 1 {
		t.Fatalf("loads = %#v", domain.Kind("lot"))
	}
	if len(domain.Submissions) < 2 || domain.Submissions[len(domain.Submissions)-1].TaskID != "register" {
		t.Fatalf("submissions = %#v", domain.Submissions)
	}
	if len(committed.Links) != 1 {
		t.Fatalf("wired HttpPort links = %#v", committed.Links)
	}
	if committed.Links[0].Label != "Stampa etichette" || committed.Links[0].Action != HttpActionLink {
		t.Fatalf("link0 = %#v", committed.Links[0])
	}
	if !strings.HasPrefix(committed.Links[0].URL, "data:application/pdf;base64,") {
		t.Fatalf("labels url = %q", committed.Links[0].URL)
	}
	if len(committed.FailedEffects) != 0 {
		t.Fatalf("failedEffects = %#v", committed.FailedEffects)
	}
	if len(committed.Worklist.Jobs) == 0 {
		t.Fatal("Commit JSON missing worklist jobs")
	}
	var registerOpen bool
	for _, j := range committed.Worklist.Jobs {
		if j.JobID != "intake" || len(j.Instances) != 1 {
			continue
		}
		if j.Instances[0].Tasks["register"] == TaskStatusTodo {
			registerOpen = true
		}
	}
	if !registerOpen {
		t.Fatalf("Commit worklist intake register not todo: %#v", committed.Worklist)
	}

	loadReq := httptest.NewRequest(http.MethodGet, "/api/org/domain?stream=pv-recovery&instance="+truckID, nil)
	loadRec := httptest.NewRecorder()
	api.ServeHTTP(loadRec, loadReq)
	if loadRec.Code != http.StatusOK {
		t.Fatalf("load status = %d body=%s", loadRec.Code, loadRec.Body.String())
	}
	var loadWire map[string]any
	if err := json.Unmarshal(loadRec.Body.Bytes(), &loadWire); err != nil {
		t.Fatal(err)
	}
	if _, has := loadWire["domain"]; has {
		t.Fatalf("Load JSON must omit domain after Commit")
	}
	if _, has := loadWire["config"]; has {
		t.Fatalf("Load JSON must omit config after Commit")
	}
	var loaded LoadResult
	if err := json.Unmarshal(loadRec.Body.Bytes(), &loaded); err != nil {
		t.Fatal(err)
	}
	if len(loaded.Worklist.Jobs) == 0 {
		t.Fatal("Load JSON missing worklist jobs")
	}
	var intakeCanStart bool
	for _, j := range loaded.Worklist.Jobs {
		if j.JobID == "intake" {
			intakeCanStart = j.CanStart
			if len(j.Instances) != 1 || j.Instances[0].Tasks["truckArrive"] != TaskStatusDone ||
				j.Instances[0].Tasks["register"] != TaskStatusTodo {
				t.Fatalf("intake worklist = %#v", j)
			}
		}
	}
	if intakeCanStart {
		t.Fatal("intake canStart want false on instance Load (Play owns Nuovo camion)")
	}
}

func TestHandleCommitRejectsWhenTheAuthorizerDenies(t *testing.T) {
	api := feragameAPI(t, DenyAllAuthorizer{})
	body := `{"taskPath":"intake/truckArrive","jobInstanceId":"","mint":{"kind":"startingNew"},"value":{"truckWeight":1000}}`
	req := httptest.NewRequest(http.MethodPost, "/api/org/commit?stream=pv-recovery", strings.NewReader(body))
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}

	domain, err := api.TaskCommitter.Domains.GetOpen(t.Context(), FeragameScope())
	if err != nil && !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err == nil && (len(domain.Submissions) != 0 || len(domain.Kind("lot")) != 0 || len(domain.JobInstances) != 0) {
		t.Fatalf("domain should be unchanged after deny: %#v", domain)
	}
}

func TestHandleTaskFormNumberingNeedsAnInstance(t *testing.T) {
	rec := httptest.NewRecorder()
	feragameAPI(t, AllowAllAuthorizer{}).ServeHTTP(rec, httptest.NewRequest(http.MethodPost,
		"/api/org/task-form/numbering?stream=pv-recovery&jobId=intake&taskId=register", strings.NewReader(`{"draft":{"client":"CO"}}`)))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "instance required") {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}
