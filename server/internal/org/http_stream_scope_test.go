package org

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestHandleLoadScopedToStreamInstance(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	truckA := commitTruckArrive(t, c)
	truckB := commitTruckArrive(t, c)
	_ = commitLotRegister(t, c, truckA, registerLotValue())

	h := &API{
		DomainLoader:  loader,
		TaskCommitter: c,
		Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
			return adminOp(), true
		},
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/domain?stream=pv-recovery&instance="+truckA, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var got LoadResult
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	intake, ok := worklistJobByID(got.Worklist, "intake")
	if !ok || len(intake.Instances) != 1 || intake.Instances[0].ID != truckA {
		t.Fatalf("scoped intake = %#v (want only %s)", intake, truckA)
	}
	for _, inst := range intake.Instances {
		if inst.ID == truckB {
			t.Fatalf("truck B leaked into truck A load: %#v", intake.Instances)
		}
	}
}

func TestHandleTimelineBoot(t *testing.T) {
	_, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	h := &API{
		DomainLoader: loader,
		Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
			return adminOp(), true
		},
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/timeline?stream=pv-recovery", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("boot status = %d body=%s", rec.Code, rec.Body.String())
	}
	var got TimelineView
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Mode != TimelineModeBoot {
		t.Fatalf("mode = %q, want %q", got.Mode, TimelineModeBoot)
	}
	if got.Stream != "pv-recovery" || got.Instance != "" {
		t.Fatalf("boot scope = %#v", got)
	}
	if len(got.Steps) == 0 || len(got.Steps[0].Substeps) == 0 {
		t.Fatalf("boot steps = %#v", got.Steps)
	}
	start := got.Steps[0].Substeps[0]
	if !start.OrgActionable {
		t.Fatalf("boot start must be orgActionable: %#v", start)
	}
	wantHref := AppOrgPlayTaskPath("pv-recovery", "intake", "", "truckArrive")
	if start.Href != wantHref {
		t.Fatalf("boot href = %q, want %q", start.Href, wantHref)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/timeline?stream=pv-recovery&instance=", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("blank instance boot = %d body=%s", rec.Code, rec.Body.String())
	}
	var blank TimelineView
	if err := json.Unmarshal(rec.Body.Bytes(), &blank); err != nil {
		t.Fatal(err)
	}
	if blank.Mode != TimelineModeBoot {
		t.Fatalf("blank instance mode = %q, want %q", blank.Mode, TimelineModeBoot)
	}
}

func TestHandleTimelineBootPreview(t *testing.T) {
	_, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	h := &API{
		DomainLoader: loader,
		Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
			return adminOp(), true
		},
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/timeline?stream=pv-recovery&preview=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("preview status = %d body=%s", rec.Code, rec.Body.String())
	}
	var got TimelineView
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Mode != TimelineModeBoot || got.Instance != "" {
		t.Fatalf("preview scope = %#v", got)
	}
	if len(got.Steps) < 2 {
		t.Fatalf("preview steps = %#v", got.Steps)
	}
	if got.Steps[0].Substeps[0].OrgActionable {
		t.Fatalf("preview start must not be orgActionable: %#v", got.Steps[0].Substeps[0])
	}
	lots := got.Steps[1]
	if len(lots.Rows) != 0 {
		t.Fatalf("preview each rows = %#v", lots.Rows)
	}
	if len(lots.Substeps) == 0 {
		t.Fatal("preview each must expose Task substeps")
	}
	for _, sub := range lots.Substeps {
		if sub.OrgActionable {
			t.Fatalf("preview substep must stay non-actionable: %#v", sub)
		}
	}
}

func TestHandleTimelineScopedToStreamInstance(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	truckA := commitTruckArrive(t, c)
	_ = commitLotRegister(t, c, truckA, registerLotValue())

	h := &API{
		DomainLoader: loader,
		Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
			return adminOp(), true
		},
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/timeline?stream=pv-recovery&instance="+truckA, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var got TimelineView
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Mode != TimelineModeInstance {
		t.Fatalf("mode = %q, want %q", got.Mode, TimelineModeInstance)
	}
	if got.Stream != "pv-recovery" || got.Instance != truckA {
		t.Fatalf("scope = %#v", got)
	}
	if len(got.Steps) == 0 {
		t.Fatalf("expected steps, got %#v", got)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/timeline?stream=pv-recovery&instance=missing-truck", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing instance = %d, want 404", rec.Code)
	}
}

func TestHandleTaskFormPlayWithoutInstance(t *testing.T) {
	_, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	h := &API{
		DomainLoader: loader,
		Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
			return adminOp(), true
		},
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/task-form?stream=pv-recovery&jobId=intake&taskId=truckArrive", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("Play task-form = %d body=%s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/task-form?stream=pv-recovery&jobId=intake&taskId=register", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("non-Play without instance = %d, want 400", rec.Code)
	}
	if body := strings.TrimSpace(rec.Body.String()); body != "instance required" {
		t.Fatalf("non-Play body = %q, want instance required", body)
	}
}

// BootPreview leaf hrefs are Play-shaped (no stream instance). Schema TaskForm must
// hydrate with preview=1 — otherwise every non-anchor substep surfaces "instance required".
func TestHandleTaskFormBootPreviewWithoutInstance(t *testing.T) {
	_, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	h := &API{
		DomainLoader: loader,
		Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
			return adminOp(), true
		},
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/timeline?stream=pv-recovery&preview=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("preview timeline = %d body=%s", rec.Code, rec.Body.String())
	}
	var view TimelineView
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	var hrefs []string
	for _, step := range view.Steps {
		for _, sub := range step.Substeps {
			if strings.TrimSpace(sub.Href) != "" {
				hrefs = append(hrefs, sub.Href)
			}
		}
	}
	if len(hrefs) < 2 {
		t.Fatalf("preview hrefs = %#v, want several locked leaves", hrefs)
	}
	hydrated := 0
	for _, href := range hrefs {
		path := strings.TrimPrefix(href, "/app/")
		path = strings.Split(path, "?")[0]
		parts := strings.Split(path, "/")
		// {stream}/new/{job}/{jobInstance}/{task}
		if len(parts) != 5 || parts[1] != "new" {
			t.Fatalf("unexpected preview href %q", href)
		}
		jobID, jobInstanceID, taskID := parts[2], parts[3], parts[4]
		q := "stream=pv-recovery&preview=1&jobId=" + jobID + "&taskId=" + taskID + "&jobInstanceId=" + jobInstanceID
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/org/task-form?"+q, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("preview task-form %s → %d body=%q (want schema, not instance required)",
				q, rec.Code, strings.TrimSpace(rec.Body.String()))
		}
		if strings.Contains(rec.Body.String(), "instance required") {
			t.Fatalf("preview task-form %s still says instance required", q)
		}
		var wire TaskFormBundle
		if err := json.Unmarshal(rec.Body.Bytes(), &wire); err != nil {
			t.Fatalf("preview task-form %s json: %v", q, err)
		}
		if wire.TaskID != taskID || wire.JobID != jobID {
			t.Fatalf("preview wire = %#v, want %s/%s", wire, jobID, taskID)
		}
		hydrated++
	}
	if hydrated == 0 {
		t.Fatal("expected to hydrate at least one BootPreview form")
	}
}

func TestHandleCommitPlayWithoutInstance(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	h := &API{DomainLoader: loader, TaskCommitter: c, Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
		return adminOp(), true
	}}
	body := `{"taskPath":"intake/truckArrive","jobInstanceId":"","mint":{"kind":"startingNew"},"value":{"truckWeight":1000}}`
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/org/commit?stream=pv-recovery", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("Play commit = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandleQrResolveColdScanRequiresStreamOnly(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID, loadID, _ := commitIntakeThroughLotsClosed(t, c)
	_ = commitFirstWeigh(t, c, loadID) // weighs .1
	h := &API{
		DomainLoader:  loader,
		TaskCommitter: c,
		Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
			return OperatorIdentity{UserID: "log", Org: "feragame", Roles: []string{"logistic"}}, true
		},
	}
	palletID := loadID + ".2"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/org/qr-resolve?stream=pv-recovery",
		strings.NewReader(`{"raw":"https://plant.example/app?entityId=`+palletID+`"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("cold scan = %d body=%s", rec.Code, rec.Body.String())
	}
	var wire QrResolveResult
	if err := json.Unmarshal(rec.Body.Bytes(), &wire); err != nil {
		t.Fatal(err)
	}
	if wire.Navigate == nil || wire.Navigate.StreamInstanceID != truckID {
		t.Fatalf("cold scan navigate = %#v, want stream instance %s", wire.Navigate, truckID)
	}
}

func TestHandleCommitRejectsNonMemberJobInstance(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	truckA := commitTruckArrive(t, c)
	truckB := commitTruckArrive(t, c)
	h := &API{DomainLoader: loader, TaskCommitter: c, Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
		return adminOp(), true
	}}
	body := `{"taskPath":"intake/register","jobInstanceId":"` + truckB + `","value":` + mustJSON(t, registerLotValue()) + `}`
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost,
		"/api/org/commit?stream=pv-recovery&instance="+truckA, strings.NewReader(body)))
	if rec.Code != http.StatusConflict {
		t.Fatalf("non-member = %d body=%s, want 409", rec.Code, rec.Body.String())
	}
}

func TestHandleCommitStreamIsolation(t *testing.T) {
	configs := NewMemoryConfigStore()
	domains := NewMemoryDomainStore()
	recycling, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	other, err := LoadSecondStreamConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	other.Org = recycling.Org
	recScope, err := ScopeFromConfig(recycling)
	if err != nil {
		t.Fatal(err)
	}
	otherScope, err := ScopeFromConfig(other)
	if err != nil {
		t.Fatal(err)
	}
	if err := configs.Put(t.Context(), recScope, recycling.Version, recycling); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(t.Context(), recScope, recycling.Version); err != nil {
		t.Fatal(err)
	}
	if err := configs.Put(t.Context(), otherScope, other.Version, other); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(t.Context(), otherScope, other.Version); err != nil {
		t.Fatal(err)
	}
	if err := domains.Put(t.Context(), otherScope, EmptyDomain()); err != nil {
		t.Fatal(err)
	}

	if err := domains.Put(t.Context(), recScope, EmptyDomain()); err != nil {
		t.Fatal(err)
	}
	c := &TaskCommitter{Domains: domains, Configs: configs, Authorizer: AllowAllAuthorizer{}, Now: func() time.Time { return time.Date(2026, 10, 29, 15, 0, 0, 0, time.UTC) }}
	loader := &DomainLoader{Domains: domains, Configs: configs}

	h := &API{DomainLoader: loader, TaskCommitter: c, Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
		return adminOp(), true
	}}
	body := `{"taskPath":"intake/truckArrive","jobInstanceId":"","mint":{"kind":"startingNew"},"value":{"truckWeight":1000}}`
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/org/commit?stream=pv-recovery", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("recycling commit = %d body=%s", rec.Code, rec.Body.String())
	}
	otherDomain, err := domains.GetOpen(t.Context(), otherScope)
	if err != nil {
		t.Fatal(err)
	}
	if len(otherDomain.JobInstances) != 0 || len(otherDomain.Kind("item")) != 0 || len(otherDomain.Kind("truck")) != 0 {
		t.Fatalf("other stream domain touched: %#v", otherDomain)
	}
	recDomain, err := domains.GetOpen(t.Context(), recScope)
	if err != nil {
		t.Fatal(err)
	}
	if len(recDomain.JobInstances) == 0 {
		t.Fatal("recycling domain missing commit")
	}
}

func TestHandleStreamsListsOrgStreams(t *testing.T) {
	configs := NewMemoryConfigStore()
	domains := NewMemoryDomainStore()
	if _, err := SeedFixtureConfigStore(configs); err != nil {
		t.Fatal(err)
	}
	other, err := LoadSecondStreamConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	other.Org = "feragame"
	otherScope, err := ScopeFromConfig(other)
	if err != nil {
		t.Fatal(err)
	}
	if err := configs.Put(t.Context(), otherScope, other.Version, other); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(t.Context(), otherScope, other.Version); err != nil {
		t.Fatal(err)
	}
	h := &API{
		DomainLoader: &DomainLoader{Domains: domains, Configs: configs},
		Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
			return adminOp(), true
		},
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/org/streams", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var got []StreamListItem
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("streams = %#v", got)
	}
	byKey := map[string]string{}
	for _, s := range got {
		byKey[s.Key] = s.Title
	}
	if byKey["pv-recovery"] == "" || byKey["other"] != "Other stream" {
		t.Fatalf("streams = %#v", got)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
