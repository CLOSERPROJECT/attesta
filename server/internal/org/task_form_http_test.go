package org

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoadTaskBundleProvisionalAndTodo(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	admin := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"administration"}}

	provisional, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), admin, "intake", "truckArrive", "")
	if err != nil {
		t.Fatal(err)
	}
	if provisional.JobID != "intake" || provisional.TaskID != "truckArrive" || provisional.JobInstanceID != "" {
		t.Fatalf("provisional = %s", bundleAddress(provisional))
	}

	viaNew, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), admin, "intake", "truckArrive", "new")
	if err != nil {
		t.Fatal(err)
	}
	if viaNew.JobInstanceID != "" {
		t.Fatalf("new must normalize to empty instance; got %q", viaNew.JobInstanceID)
	}

	truckID := commitTruckArrive(t, c)
	spawn, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), admin, "intake", "register", truckID)
	if err != nil {
		t.Fatal(err)
	}
	if spawn.TaskID != "register" || spawn.JobInstanceID != truckID {
		t.Fatalf("register = %#v", spawn)
	}
}

// Addressed fetch must not depend on LoadResult.TaskFormBundles (home may omit bulk).
func TestLoadTaskBundleIndependentOfHomeBulk(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	admin := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"administration"}}
	truckID := commitTruckArrive(t, c)

	bundle, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), admin, "intake", "register", truckID)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.TaskID != "register" || bundle.JobInstanceID != truckID {
		t.Fatalf("addressed = %s", bundleAddress(bundle))
	}

	loaded, err := loader.Load(t.Context(), FeragameScope(), admin)
	if err != nil {
		t.Fatal(err)
	}
	loaded.TaskFormBundles = nil
	again, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), admin, "intake", "register", truckID)
	if err != nil {
		t.Fatal(err)
	}
	if again.TaskID != "register" {
		t.Fatalf("remount after empty bulk = %s", bundleAddress(again))
	}
}

func TestLoadTaskBundleMountsActiveRegardlessOfRole(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	_, loadID, _ := commitIntakeThroughLotsClosed(t, c)
	_ = commitFirstWeigh(t, c, loadID)

	admin := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"administration"}}
	adminBundle, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), admin, "lot_processing", "weigh", loadID)
	if err != nil {
		t.Fatalf("admin weigh must mount active: %v", err)
	}
	if adminBundle.TaskID != "weigh" {
		t.Fatalf("admin bundle = %s", bundleAddress(adminBundle))
	}

	logistic := OperatorIdentity{UserID: "log", Org: "feragame", Roles: []string{"logistic"}}
	bundle, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), logistic, "lot_processing", "weigh", loadID)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.TaskID != "weigh" {
		t.Fatalf("logistic bundle = %s", bundleAddress(bundle))
	}
}

func TestHandleTaskFormHTTP(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	admin := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"administration"}}
	h := &API{
		DomainLoader: loader, TaskCommitter: c,
		Gate: func(w http.ResponseWriter, r *http.Request) (OperatorIdentity, bool) {
			return admin, true
		},
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/org/task-form?stream=pv-recovery&jobId=intake&taskId=truckArrive", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("provisional status = %d body=%s", rec.Code, rec.Body.String())
	}
	var wire TaskFormBundle
	if err := json.Unmarshal(rec.Body.Bytes(), &wire); err != nil {
		t.Fatal(err)
	}
	if wire.TaskID != "truckArrive" || wire.JobInstanceID != "" {
		t.Fatalf("wire = %#v", wire)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/org/task-form?stream=pv-recovery&jobId=intake&taskId=truckArrive&jobInstanceId=new", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("new provisional = %d", rec.Code)
	}

	truckID, loadID, _ := commitIntakeThroughLotsClosed(t, c)
	_ = commitFirstWeigh(t, c, loadID)

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/task-form?stream=pv-recovery&instance="+truckID+"&jobId=lot_processing&taskId=weigh&jobInstanceId="+loadID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("admin weigh = %d body=%s, want 200 (same-org other-role mount)", rec.Code, rec.Body.String())
	}

	logH := &API{
		DomainLoader: loader, TaskCommitter: c,
		Gate: func(w http.ResponseWriter, r *http.Request) (OperatorIdentity, bool) {
			return OperatorIdentity{UserID: "log", Org: "feragame", Roles: []string{"logistic"}}, true
		},
	}
	rec = httptest.NewRecorder()
	logH.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/task-form?stream=pv-recovery&instance="+truckID+"&jobId=lot_processing&taskId=weigh&jobInstanceId="+loadID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("logistic weigh = %d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/org/task-form?stream=pv-recovery&taskId=truckArrive", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing jobId = %d", rec.Code)
	}
}

func TestCommitNextTaskFormBundleAdvanceHandoffFinished(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	admin := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"administration"}}

	arrive, err := c.Commit(t.Context(), FeragameScope(), admin, CommitRequest{
		TaskPath: "intake/truckArrive", Value: truckArriveValue(), Mint: startingNewMint(),
	})
	if err != nil {
		t.Fatal(err)
	}
	truckID := arrive.JobInstanceID
	// Open group first leaf with downloads → stay/home law; without FakeHttp links → home.
	if arrive.Navigation != CommitNextHome && arrive.Navigation != CommitNextTask {
		t.Fatalf("after arrive Navigation = %q", arrive.Navigation)
	}

	lot, err := c.Commit(t.Context(), FeragameScope(), admin, CommitRequest{
		TaskPath:      "intake/register",
		JobInstanceID: truckID,
		Value:         registerLotValue(),
	})
	if err != nil {
		t.Fatal(err)
	}
	loadID := firstLoadID(lot.Domain)
	if loadID == "" {
		t.Fatal("expected lot")
	}
	if lot.Navigation != CommitNextStay {
		t.Fatalf("after lot Navigation = %q, want stay", lot.Navigation)
	}
	if lot.ContinueNavigation != CommitNextTask {
		t.Fatalf("after lot ContinueNavigation = %q, want task (weightCheck)", lot.ContinueNavigation)
	}

	done := plantCommitWeightCheck(t, c, truckID)
	if done.Navigation != CommitNextHome {
		t.Fatalf("finished Navigation = %q, want home", done.Navigation)
	}

	_ = commitFirstWeigh(t, c, loadID)
	logistic := OperatorIdentity{UserID: "log", Org: "feragame", Roles: []string{"logistic"}}
	pw, err := c.Commit(t.Context(), FeragameScope(), logistic, CommitRequest{
		TaskPath:      "lot_processing/weigh",
		JobInstanceID: loadID,
		Value:         weighValue(loadID+".1", 11),
	})
	if err != nil {
		t.Fatal(err)
	}
	if pw.Navigation != CommitNextStay && pw.Navigation != CommitNextHome && pw.Navigation != CommitNextTask {
		t.Fatalf("logistic Navigation = %q", pw.Navigation)
	}
}

func mustCommitWire(t *testing.T, result CommitResult) map[string]any {
	t.Helper()
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	return wire
}

func TestTaskFormHandlerAsksLocale(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	var asked int
	h := &API{
		DomainLoader:  loader,
		TaskCommitter: c,
		Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
			return adminOp(), true
		},
		Locale: func(*http.Request) string {
			asked++
			return "it"
		},
	}
	truck := commitTruckArrive(t, c)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/task-form?stream=pv-recovery&jobId=intake&taskId=register&jobInstanceId="+truck+"&instance="+truck, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("task-form = %d body=%s", rec.Code, rec.Body.String())
	}
	if asked == 0 {
		t.Fatal("GET task-form did not ask for the locale")
	}

	before := asked
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/org/commit?stream=pv-recovery",
		strings.NewReader(`{"taskPath":"intake/truckArrive","jobInstanceId":"","mint":{"kind":"startingNew"},"value":{"truckWeight":1000}}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("commit = %d body=%s", rec.Code, rec.Body.String())
	}
	if asked == before {
		t.Fatal("POST commit did not ask for the locale")
	}
}

func TestTaskFormHandlerNilLocale(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	h := &API{
		DomainLoader: loader,
		Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
			return adminOp(), true
		},
	}
	truck := commitTruckArrive(t, c)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/task-form?stream=pv-recovery&jobId=intake&taskId=register&jobInstanceId="+truck+"&instance="+truck, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("task-form = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestTaskFormHandlerPaintsMeasuresInViewerLocale(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID, lotID, _ := commitIntakeThroughLotsClosed(t, c)
	_ = commitFirstWeigh(t, c, lotID)
	open, err := c.Domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	open.Kind("lot")[lotID]["netWeight"] = 4850.5
	if err := c.Domains.Put(t.Context(), FeragameScope(), open); err != nil {
		t.Fatal(err)
	}
	h := &API{
		DomainLoader:  loader,
		TaskCommitter: c,
		Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
			return adminOp(), true
		},
		Locale: func(*http.Request) string { return "it" },
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/task-form?stream=pv-recovery&jobId=lot_processing&taskId=closeLot&jobInstanceId="+lotID+"&instance="+truckID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("task-form = %d body=%s", rec.Code, rec.Body.String())
	}
	var wire struct {
		Bindings struct {
			ChromeDisplay map[string]struct {
				Rows []struct{ Label, Value string }
			}
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &wire); err != nil {
		t.Fatal(err)
	}
	for _, row := range wire.Bindings.ChromeDisplay["lotSummary"].Rows {
		if row.Label == "Netto" {
			if row.Value != "4.850,5 kg" {
				t.Fatalf("Netto = %q, want the it-formatted 4.850,5 kg", row.Value)
			}
			return
		}
	}
	t.Fatal("lotSummary has no Netto row")
}
