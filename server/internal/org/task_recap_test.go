package org

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLoadTaskRecapFactsWithoutLinks(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID := commitTruckArrive(t, c)

	table, err := loader.LoadTaskRecap(t.Context(), FeragameScope(), truckID, SubmissionAddress{
		JobID: "intake", JobInstanceID: truckID, TaskID: "truckArrive",
	}, TaskRecapPage{})
	if err != nil {
		t.Fatal(err)
	}
	if table.Mode != taskRecapModeSubmission {
		t.Fatalf("mode = %q", table.Mode)
	}
	if len(table.Rows) != 1 {
		t.Fatalf("rows = %#v", table.Rows)
	}
	row := table.Rows[0]
	if row.UserID != "ada" || row.Timestamp == "" || row.SubmissionID != row.Timestamp {
		t.Fatalf("actor/time = %#v", row)
	}
	if row.UserName != "ada" {
		t.Fatalf("userName = %#v (want UserID fallback)", row.UserName)
	}
	if row.Cells["truckWeight"] != 1000.0 {
		t.Fatalf("cells = %#v", row.Cells)
	}
	if _, has := row.Cells["date"]; has {
		t.Fatalf("truckArrive facts must omit date: %#v", row.Cells)
	}
	if _, has := row.Cells["turno"]; has {
		t.Fatalf("truckArrive facts must omit turno: %#v", row.Cells)
	}
	col := columnByKey(table.Columns, "truckWeight")
	if col == nil || col.Title != "Peso lordo camion" {
		t.Fatalf("columns = %#v", table.Columns)
	}
	if len(row.Links) != 0 {
		t.Fatalf("truckArrive has no links: %#v", row.Links)
	}
}

func TestLoadTaskRecapManySubmitEntityModeWithPerRowLinks(t *testing.T) {
	clock := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	port := &recordingHttpPort{
		responses: []HttpPortResponse{
			{URL: "blob:labels-1"},
			{URL: "blob:labels-2"},
		},
	}
	links := NewMemoryLinkStore()
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	c.HttpPort = port
	c.LinkStore = links
	loader.LinkStore = links
	c.Now = func() time.Time {
		now := clock
		clock = clock.Add(time.Second)
		return now
	}

	truckID := commitTruckArrive(t, c)
	_ = commitLotRegister(t, c, truckID, registerLotValue())
	lot2 := registerLotValue()
	lot2["client"] = "DA"
	lot2["numeroFir"] = "FIR-2"
	lot2["truckWeightAfter"] = 400.0
	_ = commitLotRegister(t, c, truckID, lot2)

	addr := SubmissionAddress{JobID: "intake", JobInstanceID: truckID, TaskID: "register"}
	table, err := loader.LoadTaskRecap(t.Context(), FeragameScope(), truckID, addr, TaskRecapPage{})
	if err != nil {
		t.Fatal(err)
	}
	if table.Mode != taskRecapModeEntity {
		t.Fatalf("mode = %q", table.Mode)
	}
	if len(table.Rows) != 2 {
		t.Fatalf("rows = %#v", table.Rows)
	}
	if table.Rows[0].Timestamp <= table.Rows[1].Timestamp {
		t.Fatalf("want newest first: %q then %q", table.Rows[0].Timestamp, table.Rows[1].Timestamp)
	}
	if table.Total != 2 || table.Offset != 0 {
		t.Fatalf("total/offset = %d/%d", table.Total, table.Offset)
	}
	if table.Rows[0].Cells["numeroFir"] != "FIR-2" || table.Rows[1].Cells["numeroFir"] != "FIR-1" {
		t.Fatalf("cells order = %#v %#v", table.Rows[0].Cells, table.Rows[1].Cells)
	}
	if table.Rows[0].Cells["id"] != table.Rows[0].Key || table.Rows[1].Cells["id"] != table.Rows[1].Key {
		t.Fatalf("id cells = %#v %#v", table.Rows[0].Cells["id"], table.Rows[1].Cells["id"])
	}
	if len(table.Rows[0].Links) != 1 || table.Rows[0].Links[0].URL != "blob:labels-2" {
		t.Fatalf("first links = %#v", table.Rows[0].Links)
	}
	if len(table.Rows[1].Links) != 1 || table.Rows[1].Links[0].URL != "blob:labels-1" {
		t.Fatalf("second links = %#v", table.Rows[1].Links)
	}

	page, err := loader.LoadTaskRecap(t.Context(), FeragameScope(), truckID, addr, TaskRecapPage{Offset: 1})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || page.Offset != 1 || len(page.Rows) != 1 ||
		page.Rows[0].Cells["numeroFir"] != "FIR-1" || len(page.Rows[0].Links) != 1 {
		t.Fatalf("page 2 = %#v", page)
	}
	wantCols := []TaskRecapCol{
		{Key: "id", Title: "Lotto"},
		{Key: "client", Title: "Cliente"},
		{Key: "numeroFir", Title: "Numero FIR"},
		{Key: "netWeight", Title: "Peso netto"},
		{Key: "palletCount", Title: "Bancali"},
	}
	if len(table.Columns) != len(wantCols) {
		t.Fatalf("columns = %#v", table.Columns)
	}
	for i, want := range wantCols {
		if table.Columns[i] != want {
			t.Fatalf("columns[%d] = %#v, want %#v (all=%#v)", i, table.Columns[i], want, table.Columns)
		}
	}
	if table.Rows[0].Key == "" || table.Rows[1].Key == "" {
		t.Fatalf("entity id keys missing: %#v %#v", table.Rows[0], table.Rows[1])
	}
}

func TestLoadTaskRecapRejectsNotDoneAndUnknown(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID := commitTruckArrive(t, c)

	_, err := loader.LoadTaskRecap(t.Context(), FeragameScope(), truckID, SubmissionAddress{
		JobID: "intake", JobInstanceID: truckID, TaskID: "register",
	}, TaskRecapPage{})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("not-done register = %v, want ErrNotFound", err)
	}

	_, err = loader.LoadTaskRecap(t.Context(), FeragameScope(), truckID, SubmissionAddress{
		JobID: "intake", JobInstanceID: "no-such", TaskID: "truckArrive",
	}, TaskRecapPage{})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown instance = %v, want ErrNotFound", err)
	}

	_, err = loader.LoadTaskRecap(t.Context(), FeragameScope(), truckID, SubmissionAddress{
		JobID: "intake", JobInstanceID: truckID, TaskID: "",
	}, TaskRecapPage{})
	if err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("invalid address err = %v", err)
	}
}

func TestHandleTaskRecapHTTP(t *testing.T) {
	port := &recordingHttpPort{
		responses: []HttpPortResponse{
			{URL: "blob:labels"},
		},
	}
	links := NewMemoryLinkStore()
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	c.HttpPort = port
	c.LinkStore = links
	loader.LinkStore = links

	admin := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"administration"}}
	h := &API{
		DomainLoader: loader, TaskCommitter: c,
		Gate: func(w http.ResponseWriter, r *http.Request) (OperatorIdentity, bool) {
			return admin, true
		},
	}

	truckID := commitTruckArrive(t, c)
	_ = commitLotRegister(t, c, truckID, registerLotValue())

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/task-recap?stream=pv-recovery&instance="+truckID+"&jobId=intake&taskId=register&jobInstanceId="+truckID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("register recap status = %d body=%s", rec.Code, rec.Body.String())
	}
	var wire TaskRecapTable
	if err := json.Unmarshal(rec.Body.Bytes(), &wire); err != nil {
		t.Fatal(err)
	}
	if wire.Mode != taskRecapModeEntity || len(wire.Rows) != 1 ||
		len(wire.Rows[0].Links) != 1 || wire.Rows[0].UserID != "ada" || wire.Limit != TaskRecapPageSize {
		t.Fatalf("wire = %#v", wire)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/task-recap?stream=pv-recovery&instance="+truckID+"&jobId=intake&taskId=truckArrive&jobInstanceId="+truckID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("flat recap = %d", rec.Code)
	}
	var onceWire TaskRecapTable
	if err := json.Unmarshal(rec.Body.Bytes(), &onceWire); err != nil {
		t.Fatal(err)
	}
	if onceWire.Mode != taskRecapModeSubmission || len(onceWire.Rows) != 1 || onceWire.Total != 1 {
		t.Fatalf("once wire = %#v", onceWire)
	}

	lot2 := registerLotValue()
	lot2["numeroFir"] = "FIR-2"
	lot2["truckWeightAfter"] = 400.0
	_ = commitLotRegister(t, c, truckID, lot2)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/task-recap?stream=pv-recovery&instance="+truckID+"&jobId=intake&taskId=register&jobInstanceId="+truckID+"&limit=1&offset=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("paged recap status = %d body=%s", rec.Code, rec.Body.String())
	}
	var pagedWire TaskRecapTable
	if err := json.Unmarshal(rec.Body.Bytes(), &pagedWire); err != nil {
		t.Fatal(err)
	}
	if pagedWire.Total != 2 || pagedWire.Offset != 1 || pagedWire.Limit != TaskRecapPageSize || len(pagedWire.Rows) != 1 {
		t.Fatalf("paged wire = %#v", pagedWire)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/task-recap?stream=pv-recovery&instance="+truckID+"&jobId=intake&taskId=register&jobInstanceId="+truckID+"&limit=1", nil))
	var strayLimit TaskRecapTable
	if err := json.Unmarshal(rec.Body.Bytes(), &strayLimit); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || len(strayLimit.Rows) != 2 || strayLimit.Limit != TaskRecapPageSize {
		t.Fatalf("stray limit must be ignored: %d %#v", rec.Code, strayLimit)
	}

	for _, bad := range []string{"&offset=-1", "&offset=y", "&limit=10&offset=1.5"} {
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
			"/api/org/task-recap?stream=pv-recovery&instance="+truckID+"&jobId=intake&taskId=register&jobInstanceId="+truckID+bad, nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s = %d, want 400", bad, rec.Code)
		}
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/task-recap?stream=pv-recovery&instance="+truckID+"&jobId=intake&taskId=weightCheck&jobInstanceId="+truckID, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("not done = %d, want 404", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/org/task-recap?stream=pv-recovery&instance="+truckID+"&taskId=truckArrive", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing params = %d", rec.Code)
	}

	// Load-level: any org Gate identity may read; no Cerbos Commit on this path.
	logH := &API{
		DomainLoader: loader, TaskCommitter: c,
		Gate: func(w http.ResponseWriter, r *http.Request) (OperatorIdentity, bool) {
			return OperatorIdentity{UserID: "log", Org: "feragame", Roles: []string{"logistic"}}, true
		},
	}
	rec = httptest.NewRecorder()
	logH.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/task-recap?stream=pv-recovery&instance="+truckID+"&jobId=intake&taskId=truckArrive&jobInstanceId="+truckID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("logistic recap = %d body=%s", rec.Code, rec.Body.String())
	}
}

func columnByKey(cols []TaskRecapCol, key string) *TaskRecapCol {
	for i := range cols {
		if cols[i].Key == key {
			return &cols[i]
		}
	}
	return nil
}
