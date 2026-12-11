package main

import (
	"context"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestHandleProcessContentPartialSelectsSubstepInTimeline(t *testing.T) {
	store := NewMemoryStore()
	doneAt := time.Date(2026, 2, 26, 10, 0, 0, 0, time.UTC)
	processID := store.SeedProcess(Process{
		ID:          primitive.NewObjectID(),
		WorkflowKey: "workflow",
		CreatedAt:   time.Now().UTC(),
		Status:      "active",
		Progress: map[string]ProcessStep{
			"1_1": {State: "done", DoneAt: &doneAt, Data: map[string]interface{}{"value": 10.0}},
			"1_2": {State: "pending"},
			"1_3": {State: "pending"},
			"2_1": {State: "pending"},
			"2_2": {State: "pending"},
			"3_1": {State: "pending"},
			"3_2": {State: "pending"},
		},
	})
	server := &Server{
		store:      store,
		tmpl:       parseTestTemplates(t),
		authorizer: fakeAuthorizer{},
		configProvider: func() (RuntimeConfig, error) {
			return testFormataRuntimeConfig(), nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/instance/"+processID.Hex()+"/content?substep=1.2", nil)
	rec := httptest.NewRecorder()
	server.handleProcessRoutes(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	compactBody := strings.Join(strings.Fields(body), " ")

	if !strings.Contains(compactBody, `class="stream-timeline-step" id="stream-timeline-step-1" open`) {
		t.Fatalf("expected step 1 expanded, got: %s", body)
	}
	if !strings.Contains(compactBody, `class="substep-accordion js-process-substep-panel" data-substep-id="1.2" aria-labelledby="substep-1-2-heading" open`) {
		t.Fatalf("expected substep 1.2 accordion open, got: %s", body)
	}
}

func TestHandleProcessPageAndContentSuccess(t *testing.T) {
	store := NewMemoryStore()
	id := seedProcessWithPending(store)
	server := &Server{
		store: store,
		tmpl:  testTemplates(),
		configProvider: func() (RuntimeConfig, error) {
			return testRuntimeConfig(), nil
		},
	}

	pageReq := httptest.NewRequest(http.MethodGet, "/instance/"+id.Hex(), nil)
	pageRec := httptest.NewRecorder()
	server.handleProcessRoutes(pageRec, pageReq)
	if pageRec.Code != http.StatusOK {
		t.Fatalf("expected process page status %d, got %d", http.StatusOK, pageRec.Code)
	}
	if !strings.Contains(pageRec.Body.String(), "PROCESS "+id.Hex()) {
		t.Fatalf("expected process marker in page response, got %q", pageRec.Body.String())
	}
	if !strings.Contains(pageRec.Body.String(), "PROCESS_CONTENT "+id.Hex()) {
		t.Fatalf("expected process content in page response, got %q", pageRec.Body.String())
	}

	contentReq := httptest.NewRequest(http.MethodGet, "/instance/"+id.Hex()+"/content", nil)
	contentRec := httptest.NewRecorder()
	server.handleProcessRoutes(contentRec, contentReq)
	if contentRec.Code != http.StatusOK {
		t.Fatalf("expected process content status %d, got %d", http.StatusOK, contentRec.Code)
	}
	if !strings.Contains(contentRec.Body.String(), "PROCESS_CONTENT "+id.Hex()) {
		t.Fatalf("expected process content marker in response, got %q", contentRec.Body.String())
	}
}

func TestHandleProcessPageNotFoundCases(t *testing.T) {
	server := &Server{
		store: NewMemoryStore(),
		tmpl:  testTemplates(),
		configProvider: func() (RuntimeConfig, error) {
			return testRuntimeConfig(), nil
		},
	}

	badIDReq := httptest.NewRequest(http.MethodGet, "/instance/not-an-id", nil)
	badIDRec := httptest.NewRecorder()
	server.handleProcessRoutes(badIDRec, badIDReq)
	if badIDRec.Code != http.StatusNotFound {
		t.Fatalf("expected bad id status %d, got %d", http.StatusNotFound, badIDRec.Code)
	}

	missingID := primitive.NewObjectID().Hex()
	missingReq := httptest.NewRequest(http.MethodGet, "/instance/"+missingID, nil)
	missingRec := httptest.NewRecorder()
	server.handleProcessRoutes(missingRec, missingReq)
	if missingRec.Code != http.StatusNotFound {
		t.Fatalf("expected missing process status %d, got %d", http.StatusNotFound, missingRec.Code)
	}
}

func TestHandleProcessContentNotFoundCases(t *testing.T) {
	server := &Server{
		store: NewMemoryStore(),
		tmpl:  testTemplates(),
		configProvider: func() (RuntimeConfig, error) {
			return testRuntimeConfig(), nil
		},
	}

	badIDReq := httptest.NewRequest(http.MethodGet, "/instance/not-an-id/content", nil)
	badIDRec := httptest.NewRecorder()
	server.handleProcessRoutes(badIDRec, badIDReq)
	if badIDRec.Code != http.StatusNotFound {
		t.Fatalf("expected bad id status %d, got %d", http.StatusNotFound, badIDRec.Code)
	}

	missingID := primitive.NewObjectID().Hex()
	missingReq := httptest.NewRequest(http.MethodGet, "/instance/"+missingID+"/content", nil)
	missingRec := httptest.NewRecorder()
	server.handleProcessRoutes(missingRec, missingReq)
	if missingRec.Code != http.StatusNotFound {
		t.Fatalf("expected missing process status %d, got %d", http.StatusNotFound, missingRec.Code)
	}
}

func TestHandleProcessPageTemplateErrorReturns500(t *testing.T) {
	store := NewMemoryStore()
	id := seedProcessWithPending(store)
	tmpl := template.Must(template.New("broken").Parse(`{{define "process.html"}}{{template "missing" .}}{{end}}`))
	server := &Server{
		store: store,
		tmpl:  tmpl,
		configProvider: func() (RuntimeConfig, error) {
			return testRuntimeConfig(), nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/instance/"+id.Hex(), nil)
	rr := httptest.NewRecorder()
	server.handleProcessRoutes(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d", http.StatusInternalServerError, rr.Code)
	}
}

func TestHandleProcessContentTemplateErrorReturns500(t *testing.T) {
	store := NewMemoryStore()
	id := seedProcessWithPending(store)
	tmpl := template.Must(template.New("broken").Parse(`{{define "process_content.html"}}{{template "missing" .}}{{end}}`))
	server := &Server{
		store: store,
		tmpl:  tmpl,
		configProvider: func() (RuntimeConfig, error) {
			return testRuntimeConfig(), nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/instance/"+id.Hex()+"/content", nil)
	rr := httptest.NewRecorder()
	server.handleProcessRoutes(rr, req)

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("expected status %d, got %d", http.StatusInternalServerError, rr.Code)
	}
}

func TestHandleProcessRoutesRejectsWorkflowMismatch(t *testing.T) {
	store := NewMemoryStore()
	processID := store.SeedProcess(Process{
		ID:          primitive.NewObjectID(),
		WorkflowKey: "other",
		CreatedAt:   time.Now().UTC(),
		Status:      "active",
		Progress: map[string]ProcessStep{
			"1_1": {State: "pending"},
		},
	})
	server := &Server{
		store: store,
		tmpl:  testTemplates(),
		configProvider: func() (RuntimeConfig, error) {
			return testRuntimeConfig(), nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/instance/"+processID.Hex(), nil)
	req = req.WithContext(context.WithValue(req.Context(), workflowContextKey{}, workflowContextValue{
		Key: "workflow",
		Cfg: testRuntimeConfig(),
	}))
	rec := httptest.NewRecorder()
	server.handleProcessRoutes(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestHandleProcessPageIncludesDPPLinkWhenPresent(t *testing.T) {
	store := NewMemoryStore()
	processID := store.SeedProcess(Process{
		ID:        primitive.NewObjectID(),
		CreatedAt: time.Now().UTC(),
		Status:    "done",
		Progress: map[string]ProcessStep{
			"1_1": {State: "done"},
			"1_2": {State: "done"},
			"1_3": {State: "done"},
			"2_1": {State: "done"},
			"2_2": {State: "done"},
			"3_1": {State: "done"},
			"3_2": {State: "done"},
		},
		DPP: &ProcessDPP{
			GTIN:   "09506000134352",
			Lot:    "LOT-001",
			Serial: "SERIAL-001",
		},
	})
	server := &Server{
		store: store,
		tmpl:  testTemplates(),
		configProvider: func() (RuntimeConfig, error) {
			return testRuntimeConfig(), nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/instance/"+processID.Hex(), nil)
	rr := httptest.NewRecorder()
	server.handleProcessRoutes(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rr.Code)
	}
	if !strings.Contains(rr.Body.String(), "/01/") {
		t.Fatalf("expected DPP URL in response, got %q", rr.Body.String())
	}
}

func TestHandleProcessPageRendersDPPLabel(t *testing.T) {
	store := NewMemoryStore()
	processID := store.SeedProcess(Process{
		ID:          primitive.NewObjectID(),
		WorkflowKey: "workflow",
		CreatedAt:   time.Now().UTC(),
		Status:      "done",
		Progress: map[string]ProcessStep{
			"1_1": {State: "done"},
			"1_2": {State: "done"},
			"1_3": {State: "done"},
			"2_1": {State: "done"},
			"2_2": {State: "done"},
			"3_1": {State: "done"},
			"3_2": {State: "done"},
		},
		DPP: &ProcessDPP{
			GTIN:   "09506000134352",
			Lot:    "LOT-001",
			Serial: "SERIAL-001",
		},
	})
	tmpl := parseTestTemplates(t)
	server := &Server{
		store: store,
		tmpl:  tmpl,
		configProvider: func() (RuntimeConfig, error) {
			return testRuntimeConfig(), nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/instance/"+processID.Hex(), nil)
	rr := httptest.NewRecorder()
	server.handleProcessRoutes(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rr.Code)
	}
	body := rr.Body.String()
	if !strings.Contains(body, testCatalogT(t, "stream_chrome_dpp_panel_heading")) {
		t.Fatalf("expected DPP section heading in response, got %q", body)
	}
	if !strings.Contains(body, "(01)09506000134352(10)LOT-001(21)SERIAL-001") {
		t.Fatalf("expected GS1 element string in response, got %q", body)
	}
	if !strings.Contains(body, testCatalogT(t, "stream_chrome_view_dpp_data")) {
		t.Fatalf("expected DPP action button in response, got %q", body)
	}
}

func TestHandleProcessDownloadsPartialExcludesDPPSection(t *testing.T) {
	store := NewMemoryStore()
	processID := store.SeedProcess(Process{
		ID:          primitive.NewObjectID(),
		WorkflowKey: "workflow",
		CreatedAt:   time.Now().UTC(),
		Status:      "done",
		Progress:    map[string]ProcessStep{"1_1": {State: "done"}},
		DPP: &ProcessDPP{
			GTIN:   "09506000134352",
			Lot:    "LOT-001",
			Serial: "SERIAL-001",
		},
	})
	tmpl := parseTestTemplates(t)
	server := &Server{
		store: store,
		tmpl:  tmpl,
		configProvider: func() (RuntimeConfig, error) {
			return testRuntimeConfig(), nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/instance/"+processID.Hex()+"/downloads", nil)
	rr := httptest.NewRecorder()
	server.handleProcessRoutes(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rr.Code)
	}
	if strings.Contains(rr.Body.String(), "/01/") {
		t.Fatalf("expected downloads response to exclude DPP block, got %q", rr.Body.String())
	}
}

func TestHandleProcessDownloadsPartialBackfillsDPPForDoneProcess(t *testing.T) {
	store := NewMemoryStore()
	processID := primitive.NewObjectID()
	store.SeedProcess(Process{
		ID:          processID,
		WorkflowKey: "workflow",
		CreatedAt:   time.Now().UTC(),
		Status:      "active",
		Progress: map[string]ProcessStep{
			"1_1": {State: "done", Data: map[string]interface{}{"value": 10}},
			"1_2": {State: "done", Data: map[string]interface{}{"note": "LOT-SECONDARY"}},
			"1_3": {State: "done", Data: map[string]interface{}{"attachment": map[string]interface{}{"attachmentId": primitive.NewObjectID().Hex()}}},
			"2_1": {State: "done", Data: map[string]interface{}{"value": 20}},
			"2_2": {State: "done", Data: map[string]interface{}{"note": "ok"}},
			"3_1": {State: "done", Data: map[string]interface{}{"value": 30}},
			"3_2": {State: "done", Data: map[string]interface{}{"note": "done"}},
		},
		DPP: nil,
	})

	server := &Server{
		store: store,
		tmpl:  parseTestTemplates(t),
		configProvider: func() (RuntimeConfig, error) {
			cfg := testRuntimeConfig()
			cfg.DPP = DPPConfig{
				Enabled:        true,
				GTIN:           "09506000134352",
				LotInputKey:    "note",
				SerialStrategy: "process_id_hex",
			}
			return cfg, nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/instance/"+processID.Hex()+"/downloads", nil)
	rr := httptest.NewRecorder()
	server.handleProcessRoutes(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rr.Code)
	}
	if strings.Contains(rr.Body.String(), "/01/09506000134352/10/LOT-SECONDARY/21/") {
		t.Fatalf("expected downloads response to exclude DPP block, got %q", rr.Body.String())
	}

	snapshot, ok := store.processes[processID]
	if !ok {
		t.Fatal("expected process to still exist in memory store")
	}
	if snapshot.DPP == nil {
		t.Fatal("expected DPP to be backfilled and persisted")
	}
	if snapshot.Status != "done" {
		t.Fatalf("expected process status done after backfill, got %q", snapshot.Status)
	}
}

func TestHandleProcessDownloadsPartialNotFoundAndMismatch(t *testing.T) {
	t.Run("missing process", func(t *testing.T) {
		server := &Server{
			store: NewMemoryStore(),
			tmpl:  testTemplates(),
			configProvider: func() (RuntimeConfig, error) {
				return testRuntimeConfig(), nil
			},
		}

		req := httptest.NewRequest(http.MethodGet, "/instance/"+primitive.NewObjectID().Hex()+"/downloads", nil)
		rr := httptest.NewRecorder()
		server.handleProcessRoutes(rr, req)
		if rr.Code != http.StatusNotFound {
			t.Fatalf("expected status %d, got %d", http.StatusNotFound, rr.Code)
		}
	})

	t.Run("workflow mismatch", func(t *testing.T) {
		store := NewMemoryStore()
		processID := store.SeedProcess(Process{
			ID:          primitive.NewObjectID(),
			WorkflowKey: "other",
			CreatedAt:   time.Now().UTC(),
			Status:      "done",
			Progress:    map[string]ProcessStep{"1_1": {State: "done"}},
		})
		server := &Server{
			store: store,
			tmpl:  testTemplates(),
			configProvider: func() (RuntimeConfig, error) {
				return testRuntimeConfig(), nil
			},
		}

		req := httptest.NewRequest(http.MethodGet, "/instance/"+processID.Hex()+"/downloads", nil)
		req = req.WithContext(context.WithValue(req.Context(), workflowContextKey{}, workflowContextValue{
			Key: "workflow",
			Cfg: testRuntimeConfig(),
		}))
		rr := httptest.NewRecorder()
		server.handleProcessRoutes(rr, req)
		if rr.Code != http.StatusNotFound {
			t.Fatalf("expected status %d, got %d", http.StatusNotFound, rr.Code)
		}
	})
}

func TestHandleProcessDownloadsPartialTemplateAndConfigErrors(t *testing.T) {
	store := NewMemoryStore()
	processID := store.SeedProcess(Process{
		ID:          primitive.NewObjectID(),
		WorkflowKey: "workflow",
		CreatedAt:   time.Now().UTC(),
		Status:      "done",
		Progress:    map[string]ProcessStep{"1_1": {State: "done"}},
	})

	t.Run("template error", func(t *testing.T) {
		tmpl := template.Must(template.New("broken").Parse(`{{define "process_downloads"}}{{template "missing" .}}{{end}}`))
		server := &Server{
			store: store,
			tmpl:  tmpl,
			configProvider: func() (RuntimeConfig, error) {
				return testRuntimeConfig(), nil
			},
		}

		req := httptest.NewRequest(http.MethodGet, "/instance/"+processID.Hex()+"/downloads", nil)
		rr := httptest.NewRecorder()
		server.handleProcessRoutes(rr, req)
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("expected status %d, got %d", http.StatusInternalServerError, rr.Code)
		}
	})

	t.Run("config error", func(t *testing.T) {
		server := &Server{
			store: store,
			tmpl:  testTemplates(),
			configProvider: func() (RuntimeConfig, error) {
				return RuntimeConfig{}, context.DeadlineExceeded
			},
		}

		req := httptest.NewRequest(http.MethodGet, "/instance/"+processID.Hex()+"/downloads", nil)
		rr := httptest.NewRecorder()
		server.handleProcessRoutes(rr, req)
		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("expected status %d, got %d", http.StatusInternalServerError, rr.Code)
		}
	})
}

func seedProcessWithPending(store *MemoryStore) primitive.ObjectID {
	process := Process{
		ID:        primitive.NewObjectID(),
		CreatedAt: time.Now().UTC(),
		Status:    "active",
		Progress: map[string]ProcessStep{
			"1_1": {State: "pending"},
			"1_2": {State: "pending"},
			"1_3": {State: "pending"},
			"2_1": {State: "pending"},
			"2_2": {State: "pending"},
			"3_1": {State: "pending"},
			"3_2": {State: "pending"},
		},
	}
	return store.SeedProcess(process)
}
