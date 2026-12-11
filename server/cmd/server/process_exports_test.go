package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestHandleNotarizedJSON(t *testing.T) {
	store := NewMemoryStore()
	now := time.Date(2026, 2, 3, 9, 0, 0, 0, time.UTC)
	processID := primitive.NewObjectID()
	process := Process{
		ID:        processID,
		CreatedAt: now,
		Status:    "active",
		Progress: map[string]ProcessStep{
			"1_1": {
				State:  "done",
				DoneAt: ptrTime(now.Add(-10 * time.Minute)),
				DoneBy: &Actor{ID: "u1", Role: "dep1"},
				Data:   map[string]interface{}{"value": 42},
			},
		},
	}
	store.SeedProcess(process)

	server := &Server{
		store: store,
		configProvider: func() (RuntimeConfig, error) {
			return testRuntimeConfig(), nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/process/"+processID.Hex()+"/notarized.json", nil)
	rec := httptest.NewRecorder()
	server.handleNotarizedJSON(rec, req, processID.Hex())

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	var export NotarizedProcessExport
	if err := json.Unmarshal(rec.Body.Bytes(), &export); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if export.ProcessID != processID.Hex() {
		t.Fatalf("expected process id %s, got %s", processID.Hex(), export.ProcessID)
	}
	if export.Merkle.Root == "" {
		t.Fatalf("expected merkle root to be set")
	}
	if len(export.Steps) == 0 {
		t.Fatalf("expected steps in export")
	}
}

func TestHandleNotarizedJSONErrors(t *testing.T) {
	store := NewMemoryStore()
	server := &Server{
		store: store,
		configProvider: func() (RuntimeConfig, error) {
			return testRuntimeConfig(), nil
		},
	}

	tests := []struct {
		name      string
		processID string
		storeErr  error
	}{
		{name: "invalid object id", processID: "bad-id"},
		{name: "missing process", processID: primitive.NewObjectID().Hex()},
		{name: "store error", processID: primitive.NewObjectID().Hex(), storeErr: errors.New("boom")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store.LoadProcessErr = tc.storeErr
			req := httptest.NewRequest(http.MethodGet, "/process/"+tc.processID+"/notarized.json", nil)
			rec := httptest.NewRecorder()
			server.handleNotarizedJSON(rec, req, tc.processID)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
			}
		})
	}
}

func TestHandleMerkleJSON(t *testing.T) {
	store := NewMemoryStore()
	now := time.Date(2026, 2, 3, 9, 0, 0, 0, time.UTC)
	processID := primitive.NewObjectID()
	process := Process{
		ID:        processID,
		CreatedAt: now,
		Status:    "active",
		Progress: map[string]ProcessStep{
			"1_1": {
				State:  "done",
				DoneAt: ptrTime(now.Add(-10 * time.Minute)),
				DoneBy: &Actor{ID: "u1", Role: "dep1"},
				Data:   map[string]interface{}{"value": 42},
			},
		},
	}
	store.SeedProcess(process)

	server := &Server{
		store: store,
		configProvider: func() (RuntimeConfig, error) {
			return testRuntimeConfig(), nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/process/"+processID.Hex()+"/merkle.json", nil)
	rec := httptest.NewRecorder()
	server.handleMerkleJSON(rec, req, processID.Hex())

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("content-type = %q, want application/json", got)
	}

	var tree MerkleTree
	if err := json.Unmarshal(rec.Body.Bytes(), &tree); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if tree.Root == "" {
		t.Fatal("expected merkle root to be set")
	}
	if len(tree.Leaves) == 0 || len(tree.Levels) == 0 {
		t.Fatalf("expected non-empty merkle tree, got %#v", tree)
	}
}

func TestHandleMerkleJSONErrors(t *testing.T) {
	store := NewMemoryStore()
	server := &Server{
		store: store,
		configProvider: func() (RuntimeConfig, error) {
			return testRuntimeConfig(), nil
		},
	}

	tests := []struct {
		name      string
		processID string
		storeErr  error
	}{
		{name: "invalid object id", processID: "bad-id"},
		{name: "missing process", processID: primitive.NewObjectID().Hex()},
		{name: "store error", processID: primitive.NewObjectID().Hex(), storeErr: errors.New("boom")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store.LoadProcessErr = tc.storeErr
			req := httptest.NewRequest(http.MethodGet, "/process/"+tc.processID+"/merkle.json", nil)
			rec := httptest.NewRecorder()
			server.handleMerkleJSON(rec, req, tc.processID)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
			}
		})
	}
}

func TestHandleDownloadAllFilesZip(t *testing.T) {
	store := NewMemoryStore()
	now := time.Date(2026, 2, 3, 9, 0, 0, 0, time.UTC)
	processID := primitive.NewObjectID()

	attachment, err := store.SaveAttachment(context.Background(), AttachmentUpload{
		ProcessID:   processID,
		SubstepID:   "1.3",
		Filename:    "../alpha.txt",
		ContentType: "text/plain",
		MaxBytes:    1 << 20,
		UploadedAt:  now,
	}, bytes.NewReader([]byte("hello world")))
	if err != nil {
		t.Fatalf("save attachment: %v", err)
	}

	process := Process{
		ID:        processID,
		CreatedAt: now,
		Status:    "active",
		Progress: map[string]ProcessStep{
			"1_3": {
				State:  "done",
				DoneAt: ptrTime(now.Add(-5 * time.Minute)),
				Data: map[string]interface{}{
					"attachment": map[string]interface{}{
						"attachmentId": attachment.ID.Hex(),
						"filename":     attachment.Filename,
						"contentType":  attachment.ContentType,
						"size":         attachment.SizeBytes,
						"sha256":       attachment.SHA256,
					},
				},
			},
		},
	}
	store.SeedProcess(process)

	server := &Server{
		store: store,
		configProvider: func() (RuntimeConfig, error) {
			return testRuntimeConfig(), nil
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/process/"+processID.Hex()+"/files.zip", nil)
	rec := httptest.NewRecorder()
	server.handleDownloadAllFiles(rec, req, processID.Hex())

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/zip" {
		t.Fatalf("content-type = %q, want application/zip", got)
	}
	if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename="process-`+processID.Hex()+`-files.zip"` {
		t.Fatalf("content-disposition = %q, want process archive filename", got)
	}

	reader, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatalf("read zip: %v", err)
	}
	if len(reader.File) == 0 {
		t.Fatalf("expected zip entries")
	}
	foundManifest := false
	foundExpectedFile := false
	for _, file := range reader.File {
		if file.Name == "manifest.json" {
			foundManifest = true
			continue
		}
		if file.Name == "1_3-.._alpha.txt" {
			foundExpectedFile = true
		}
	}
	if !foundManifest {
		t.Fatalf("expected manifest.json in zip")
	}
	if !foundExpectedFile {
		t.Fatalf("expected sanitized attachment entry name in zip")
	}
}

func TestCollectProcessAttachmentsIncludesNestedFormataAttachments(t *testing.T) {
	store := NewMemoryStore()
	now := time.Date(2026, 2, 3, 9, 0, 0, 0, time.UTC)
	processID := primitive.NewObjectID()

	attachment, err := store.SaveAttachment(context.Background(), AttachmentUpload{
		ProcessID:   processID,
		SubstepID:   "3.1",
		Filename:    "evidence.txt",
		ContentType: "text/plain",
		MaxBytes:    1 << 20,
		UploadedAt:  now,
	}, bytes.NewReader([]byte("formata file")))
	if err != nil {
		t.Fatalf("save attachment: %v", err)
	}

	process := &Process{
		ID:        processID,
		CreatedAt: now,
		Status:    "active",
		Progress: map[string]ProcessStep{
			"3.1": {
				State: "done",
				Data: map[string]interface{}{
					"qaChecklist": map[string]interface{}{
						"notes": "ok",
						"evidenceFile": map[string]interface{}{
							"attachmentId": attachment.ID.Hex(),
							"filename":     attachment.Filename,
							"contentType":  attachment.ContentType,
							"size":         attachment.SizeBytes,
							"sha256":       attachment.SHA256,
						},
					},
				},
			},
		},
	}

	def := WorkflowDef{
		Steps: []WorkflowStep{
			{
				StepID: "3",
				Order:  1,
				Substep: []WorkflowSub{
					{
						SubstepID: "3.1",
						Order:     1,
						InputKey:  "qaChecklist",
						InputType: "formata",
					},
				},
			},
		},
	}

	files := collectProcessAttachments(def, process)
	if len(files) != 1 {
		t.Fatalf("attachment count = %d, want 1", len(files))
	}
	if files[0].AttachmentID != attachment.ID.Hex() {
		t.Fatalf("attachment id = %q, want %q", files[0].AttachmentID, attachment.ID.Hex())
	}
	if files[0].SubstepID != "3.1" {
		t.Fatalf("substep id = %q, want %q", files[0].SubstepID, "3.1")
	}
}

func TestHandleDownloadAllFilesConfigError(t *testing.T) {
	server := &Server{
		store: NewMemoryStore(),
		configProvider: func() (RuntimeConfig, error) {
			return RuntimeConfig{}, errors.New("config down")
		},
	}

	req := httptest.NewRequest(http.MethodGet, "/process/"+primitive.NewObjectID().Hex()+"/files.zip", nil)
	rec := httptest.NewRecorder()
	server.handleDownloadAllFiles(rec, req, primitive.NewObjectID().Hex())

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestProcessExportHandlersConfigError(t *testing.T) {
	server := &Server{
		store: NewMemoryStore(),
		configProvider: func() (RuntimeConfig, error) {
			return RuntimeConfig{}, errors.New("config down")
		},
	}
	processID := primitive.NewObjectID().Hex()

	tests := []struct {
		name string
		call func(*httptest.ResponseRecorder, *http.Request)
	}{
		{
			name: "notarized",
			call: func(rec *httptest.ResponseRecorder, req *http.Request) {
				server.handleNotarizedJSON(rec, req, processID)
			},
		},
		{
			name: "merkle",
			call: func(rec *httptest.ResponseRecorder, req *http.Request) {
				server.handleMerkleJSON(rec, req, processID)
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/process/"+processID+"/"+tc.name+".json", nil)
			rec := httptest.NewRecorder()
			tc.call(rec, req)
			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
			}
		})
	}
}

func TestCollectProcessAttachmentsAdditionalBranches(t *testing.T) {
	if got := collectProcessAttachments(WorkflowDef{}, nil); got != nil {
		t.Fatalf("collectProcessAttachments(nil) = %#v, want nil", got)
	}

	def := WorkflowDef{
		Steps: []WorkflowStep{
			{
				StepID: "1",
				Order:  1,
				Substep: []WorkflowSub{
					{SubstepID: "1.1", Order: 1, InputKey: "attachment", InputType: "formata"},
					{SubstepID: "1.2", Order: 2, InputKey: "attachment", InputType: "formata"},
				},
			},
		},
	}
	process := &Process{
		Progress: map[string]ProcessStep{
			"1.1": {
				State: "done",
				Data: map[string]interface{}{
					"attachment": map[string]interface{}{
						"attachmentId": "att-1",
						"filename":     "proof.pdf",
					},
					"duplicate": map[string]interface{}{
						"attachmentId": "att-1",
						"filename":     "proof.pdf",
					},
				},
			},
			"1.2": {State: "pending"},
		},
	}

	files := collectProcessAttachments(def, process)
	if len(files) != 1 || files[0].AttachmentID != "att-1" {
		t.Fatalf("files = %#v", files)
	}
}

func TestBuildProcessDownloadAttachmentsAdditionalOrdering(t *testing.T) {
	process := &Process{ID: primitive.NewObjectID()}
	files := []ProcessAttachmentExport{
		{SubstepID: "1.1", AttachmentID: "b", Filename: "same.pdf"},
		{SubstepID: "1.1", AttachmentID: "a", Filename: "same.pdf"},
	}

	views := buildProcessDownloadAttachments("workflow", "", process, files)
	if len(views) != 2 {
		t.Fatalf("views = %#v", views)
	}
	if !strings.Contains(views[0].URL, "/attachment/a/file") || !strings.Contains(views[1].URL, "/attachment/b/file") {
		t.Fatalf("views = %#v", views)
	}
}

func TestAttachmentsFromValueCollectsNestedPrimitiveValues(t *testing.T) {
	files := attachmentsFromValue(primitive.A{
		primitive.M{
			"attachmentId": "a1",
			"filename":     "a.pdf",
			"contentType":  "application/pdf",
			"size":         int64(12),
			"sha256":       "abc",
		},
		map[string]interface{}{
			"nested": []interface{}{
				map[string]interface{}{
					"attachmentId": "a2",
					"filename":     "b.pdf",
				},
			},
		},
	})

	if len(files) != 2 {
		t.Fatalf("expected 2 files, got %#v", files)
	}
	if files[0].AttachmentID != "a1" || files[1].AttachmentID != "a2" {
		t.Fatalf("unexpected attachment ids: %#v", files)
	}
}
