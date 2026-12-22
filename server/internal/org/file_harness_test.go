package org

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"net/url"
	"slices"
	"testing"
	"time"
)

var (
	fileScope    = Scope{Org: "acme", Stream: "file-fields"}
	fileOperator = OperatorIdentity{UserID: "olga", Org: "acme", Roles: []string{"operator"}}
	fileInspect  = OperatorIdentity{UserID: "ivan", Org: "acme", Roles: []string{"inspector"}}
	fileClock    = time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
)

const fileTestLimit = 64 << 10

// roleAuthorizer is the Cerbos task policy: same Organization, a matching role, a stream, and for a
// Commit both gates.
type roleAuthorizer struct{}

func (a roleAuthorizer) AllowCommit(ctx context.Context, q AuthorizeCommit) (bool, error) {
	mayUpload, err := a.AllowUpload(ctx, AuthorizeUpload{Operator: q.Operator, Org: q.Org, Stream: q.Stream, RolesAllowed: q.RolesAllowed})
	actsInOwnRole := slices.Contains(q.Operator.Roles, q.Role) && slices.Contains(q.RolesAllowed, q.Role)
	return mayUpload && actsInOwnRole && q.SequenceOk && q.ReadyWhenOk, err
}

func (roleAuthorizer) AllowUpload(_ context.Context, q AuthorizeUpload) (bool, error) {
	hasRole := slices.ContainsFunc(q.Operator.Roles, func(role string) bool { return slices.Contains(q.RolesAllowed, role) })
	return q.Operator.Org == q.Org && hasRole && q.Stream != "", nil
}

type fileHarness struct {
	t         *testing.T
	committer *TaskCommitter
	access    *FileAccess
	domains   DomainStore
	files     FileStore
	now       time.Time
}

func newFileHarness(t *testing.T) *fileHarness {
	return newFileHarnessOn(t, NewMemoryDomainStore(), NewMemoryFileStore())
}

// newFileHarnessOn runs the same Config in two streams of acme and in one of globex.
func newFileHarnessOn(t *testing.T, domains DomainStore, files FileStore) *fileHarness {
	t.Helper()
	configs := NewMemoryConfigStore()
	for _, scope := range []Scope{fileScope, {Org: "acme", Stream: "other"}, {Org: "globex", Stream: "file-fields"}} {
		cfg := fileFieldsConfig(t)
		cfg.Org = scope.Org
		if err := configs.Put(t.Context(), scope, "1", cfg); err != nil {
			t.Fatal(err)
		}
		if err := configs.SetActiveVersion(t.Context(), scope, "1"); err != nil {
			t.Fatal(err)
		}
	}
	h := &fileHarness{t: t, domains: domains, files: files, now: fileClock}
	h.committer = &TaskCommitter{
		Domains: domains, Configs: configs, Authorizer: roleAuthorizer{},
		Files: files, MaxFileBytes: fileTestLimit,
		Now: func() time.Time { return h.now },
	}
	h.access = &FileAccess{
		Files: files, Domains: domains, Configs: configs, Authorizer: roleAuthorizer{},
		MaxBytes: fileTestLimit, Now: h.committer.Now,
	}
	return h
}

func (h *fileHarness) api(op OperatorIdentity) *API {
	return &API{
		TaskCommitter: h.committer,
		Files:         h.access,
		DomainLoader:  &DomainLoader{Domains: h.domains, Configs: h.committer.Configs},
		Gate:          func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) { return op, true },
	}
}

// open starts a Job in fileScope and returns its instance id.
func (h *fileHarness) open(code string) string {
	h.t.Helper()
	res, err := h.commit(fileOperator, "open", "", map[string]any{"code": code})
	if err != nil {
		h.t.Fatal(err)
	}
	return res.JobInstanceID
}

func (h *fileHarness) commit(op OperatorIdentity, task, instance string, value map[string]any) (CommitResult, error) {
	req := CommitRequest{TaskPath: "job/" + task, JobInstanceID: instance, StreamInstanceID: instance, Value: value}
	if instance == "" {
		req.Mint = startingNewMint()
	}
	return h.committer.Commit(h.t.Context(), Scope{Org: op.Org, Stream: fileScope.Stream}, op, req)
}

// close completes every Task of a Job, which closes its instance.
func (h *fileHarness) close(instance string) {
	h.t.Helper()
	photo := h.upload(fileInspect, "inspect", instance, "photo", "a.png", pngHead)
	for _, step := range []struct {
		op    OperatorIdentity
		task  string
		value map[string]any
	}{
		{fileInspect, "inspect", map[string]any{"photo": photo}},
		{fileOperator, "tool", map[string]any{"toolId": "T-" + instance}},
		{fileOperator, "use", map[string]any{"toolId": "T-" + instance}},
		{fileInspect, "approve", map[string]any{}},
	} {
		if _, err := h.commit(step.op, step.task, instance, step.value); err != nil {
			h.t.Fatalf("%s: %v", step.task, err)
		}
	}
}

type filePart struct{ name, contentType, content string }

func multipartBody(t testing.TB, parts ...filePart) (body []byte, contentType string) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for _, p := range parts {
		header := textproto.MIMEHeader{}
		disposition := `form-data; name="file"`
		if p.name != "" {
			disposition += fmt.Sprintf(`; filename="%s"`, p.name)
		}
		header.Set("Content-Disposition", disposition)
		header.Set("Content-Type", p.contentType)
		part, err := w.CreatePart(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(p.content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes(), w.FormDataContentType()
}

func uploadPath(task, instance, field string) string {
	q := url.Values{"stream": {fileScope.Stream}, "jobId": {"job"}, "taskId": {task}, "field": {field}}
	if instance != "" {
		q.Set("instance", instance)
		q.Set("jobInstanceId", instance)
	}
	return filesPath + "?" + q.Encode()
}

func (h *fileHarness) post(op OperatorIdentity, path string, parts ...filePart) *httptest.ResponseRecorder {
	h.t.Helper()
	body, contentType := multipartBody(h.t, parts...)
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()
	h.api(op).ServeHTTP(rec, req)
	return rec
}

// upload returns the file value of a successful upload.
func (h *fileHarness) upload(op OperatorIdentity, task, instance, field, name, content string) map[string]any {
	h.t.Helper()
	rec := h.post(op, uploadPath(task, instance, field), filePart{name, "application/x-lie", content})
	if rec.Code != http.StatusCreated {
		h.t.Fatalf("upload = %d %s", rec.Code, rec.Body)
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		h.t.Fatal(err)
	}
	return out
}

func (h *fileHarness) wantStored(n int) {
	h.t.Helper()
	all, err := h.files.ListUploadedBefore(h.t.Context(), h.now.AddDate(1, 0, 0), UploadCursor{}, 1000)
	if err != nil || len(all) != n {
		h.t.Fatalf("stored uploads = %d (%v), want %d", len(all), err, n)
	}
}
