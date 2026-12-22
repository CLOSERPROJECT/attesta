package org

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func wantRefusal(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var got struct{ Code, Message string }
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}
	if rec.Code != status || got.Code != code || got.Message == "" {
		t.Fatalf("answer = %d %+v, want %d %s", rec.Code, got, status, code)
	}
}

func TestUploadStoresWhatTheServerSaw(t *testing.T) {
	h := newFileHarness(t)
	job := h.open("J1")
	content := jpegHead + strings.Repeat("x", 10_000)
	rec := h.post(fileInspect, uploadPath("inspect", job, "panels[].thermography"), filePart{`C:\pics\Termò 1.jpg`, "text/html", content})
	if rec.Code != http.StatusCreated || rec.Header().Get("Content-Type") != "application/json" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("answer = %d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	var value map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(content))
	id, _ := value["fileId"].(string)
	want := map[string]any{"fileId": id, "name": "Termò 1.jpg", "type": "image/jpeg", "size": float64(len(content)), "sha256": hex.EncodeToString(sum[:])}
	if !reflect.DeepEqual(value, want) {
		t.Fatalf("value = %v, want %v", value, want)
	}
	stored, err := h.files.Get(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	wantUpload := Upload{
		ID: id, Org: "acme", Stream: "file-fields", JobID: "job", JobInstanceID: job, TaskID: "inspect", Field: "panels[].thermography", UserID: "ivan",
		Name: "Termò 1.jpg", Type: "image/jpeg", Size: int64(len(content)), SHA256: want["sha256"].(string), UploadedAt: fileClock,
	}
	if stored != wantUpload {
		t.Fatalf("stored = %#v, want %#v", stored, wantUpload)
	}
}

func TestUploadForATaskThatStartsAJobNeedsNoInstance(t *testing.T) {
	h := newFileHarness(t)
	if v := h.upload(fileOperator, "open", "", "cover", "c.png", pngHead); v["type"] != "image/png" {
		t.Fatalf("value = %v", v)
	}
}

func TestUploadDecidesTheTypeFromTheContent(t *testing.T) {
	h := newFileHarness(t)
	job := h.open("J1")
	for _, tc := range []struct {
		name, field string
		part        filePart
	}{
		{"html as jpeg", "panels[].thermography", filePart{"a.jpg", "image/jpeg", "<html><script>alert(1)</script>"}},
		{"html as pdf", "photo", filePart{"a.pdf", "application/pdf", "<html><script>alert(1)</script>"}},
		{"svg as jpeg", "panels[].thermography", filePart{"a.jpg", "image/jpeg", `<svg onload="alert(1)"/>`}},
		{"zip as pdf", "photo", filePart{"a.pdf", "application/pdf", zipHead}},
		{"png where only jpeg is taken", "panels[].thermography", filePart{"a.jpg", "image/jpeg", pngHead}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantRefusal(t, h.post(fileInspect, uploadPath("inspect", job, tc.field), tc.part), http.StatusUnsupportedMediaType, "wrong-type")
		})
	}
	h.wantStored(0)
	if v := h.upload(fileInspect, "inspect", job, "photo", "a.png", `<svg onload="alert(1)"/>`); v["type"] != mimeSVG {
		t.Fatalf("an SVG called .png is stored as %v", v["type"])
	}
}

func TestUploadRefusesBeforeReadingTheFile(t *testing.T) {
	h := newFileHarness(t)
	job := h.open("J1")
	other := OperatorIdentity{UserID: "gina", Org: "globex", Roles: []string{"inspector", "operator"}}
	path := func(edit func(q map[string]string)) string {
		q := map[string]string{"stream": "file-fields", "jobId": "job", "taskId": "inspect", "field": "photo", "instance": job, "jobInstanceId": job}
		edit(q)
		var pairs []string
		for k, v := range q {
			pairs = append(pairs, k+"="+v)
		}
		return filesPath + "?" + strings.Join(pairs, "&")
	}
	set := func(k, v string) string { return path(func(q map[string]string) { q[k] = v }) }
	for _, tc := range []struct {
		name, path string
		op         OperatorIdentity
		status     int
		code       string
	}{
		{"wrong role", set("", ""), fileOperator, http.StatusForbidden, "forbidden"},
		{"no organization", set("", ""), OperatorIdentity{UserID: "x"}, http.StatusForbidden, "forbidden"},
		{"another Organization", set("", ""), other, http.StatusNotFound, "instance-not-found"},
		{"another stream", set("stream", "other"), fileInspect, http.StatusNotFound, "instance-not-found"},
		{"unknown stream", set("stream", "nope"), fileInspect, http.StatusNotFound, "stream-not-found"},
		{"no stream", set("stream", ""), fileInspect, http.StatusBadRequest, "bad-request"},
		{"unknown Task", set("taskId", "nope"), fileInspect, http.StatusNotFound, "task-not-found"},
		{"unknown Job", set("jobId", "nope"), fileInspect, http.StatusNotFound, "task-not-found"},
		{"no field", set("field", ""), fileInspect, http.StatusBadRequest, "bad-request"},
		{"not a file field", set("field", "note"), fileInspect, http.StatusBadRequest, "unknown-field"},
		{"field of another Task", set("field", "cover"), fileInspect, http.StatusBadRequest, "unknown-field"},
		{"no instance", set("instance", ""), fileInspect, http.StatusBadRequest, "bad-request"},
		{"unknown instance", set("instance", "nope"), fileInspect, http.StatusNotFound, "instance-not-found"},
		{"no job instance", set("jobInstanceId", ""), fileInspect, http.StatusBadRequest, "bad-request"},
		{"job instance of another instance", set("jobInstanceId", h.open("J2")), fileInspect, http.StatusConflict, "wrong-instance"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantRefusal(t, h.post(tc.op, tc.path, filePart{"a.png", "image/png", pngHead}), tc.status, tc.code)
		})
	}
	h.wantStored(0)
}

func TestUploadToAClosedInstanceIsRefused(t *testing.T) {
	h := newFileHarness(t)
	job := h.open("J1")
	h.close(job)
	wantRefusal(t, h.post(fileInspect, uploadPath("approve", job, "photo"), filePart{"a.png", "image/png", pngHead}), http.StatusConflict, "closed")
}

func TestUploadRefusesABadBody(t *testing.T) {
	h := newFileHarness(t)
	job := h.open("J1")
	path := uploadPath("approve", job, "photo")
	png := filePart{"a.png", "image/png", pngHead}
	wantRefusal(t, h.post(fileInspect, path), http.StatusBadRequest, "interrupted")
	wantRefusal(t, h.post(fileInspect, path, filePart{"", "text/plain", "x"}), http.StatusBadRequest, "bad-request")
	wantRefusal(t, h.post(fileInspect, path, png, png), http.StatusBadRequest, "bad-request")
	wantRefusal(t, h.post(fileInspect, path, filePart{"a.png", "image/png", ""}), http.StatusBadRequest, "empty")
	big := filePart{"a.bin", "image/png", strings.Repeat("", fileTestLimit+1)}
	wantRefusal(t, h.post(fileInspect, path, big), http.StatusRequestEntityTooLarge, "too-large")

	rec := httptest.NewRecorder()
	h.api(fileInspect).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(pngHead)))
	wantRefusal(t, rec, http.StatusBadRequest, "bad-request")

	body, contentType := multipartBody(t, filePart{"a.bin", "", strings.Repeat("", 20_000)})
	for name, cut := range map[string]int{"in the head": 100, "after the head": 10_000, "before the last boundary": len(body) - 10} {
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body[:cut]))
		req.Header.Set("Content-Type", contentType)
		rec := httptest.NewRecorder()
		h.api(fileInspect).ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("cut %s = %d %s", name, rec.Code, rec.Body)
		}
	}
	h.wantStored(0)

	exact := filePart{"a.bin", "", strings.Repeat("", fileTestLimit)}
	if rec := h.post(fileInspect, path, exact); rec.Code != http.StatusCreated {
		t.Fatalf("a file of exactly the limit = %d %s", rec.Code, rec.Body)
	}
}

func TestUploadAbortedByTheClientLeavesNothing(t *testing.T) {
	h := newFileHarness(t)
	job := h.open("J1")
	body, contentType := multipartBody(t, filePart{"a.bin", "", strings.Repeat("", 30_000)})
	ctx, cancel := context.WithCancel(t.Context())
	req := httptest.NewRequest(http.MethodPost, uploadPath("approve", job, "photo"),
		io.MultiReader(bytes.NewReader(body[:20_000]), readerFunc(func([]byte) (int, error) { cancel(); return 0, errors.New("connection reset") }))).WithContext(ctx)
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()
	h.api(fileInspect).ServeHTTP(rec, req)
	wantRefusal(t, rec, http.StatusBadRequest, "interrupted")
	h.wantStored(0)
}

func TestTooLargeAnswerReachesAClientThatIsStillSending(t *testing.T) {
	h := newFileHarness(t)
	h.access.MaxBytes = 4 << 20
	job := h.open("J1")
	server := httptest.NewServer(h.api(fileInspect))
	defer server.Close()
	for _, size := range []int{4<<20 + 1, 7 << 20} {
		body, contentType := multipartBody(t, filePart{"a.bin", "", strings.Repeat("", size)})
		res := postLikeABrowser(t, server, uploadPath("approve", job, "photo"), contentType, bytes.NewReader(body), int64(len(body)))
		var got struct {
			Code     string
			MaxBytes int64
		}
		if err := json.NewDecoder(res.Body).Decode(&got); err != nil || res.StatusCode != http.StatusRequestEntityTooLarge || got.Code != "too-large" || got.MaxBytes != 4<<20 {
			t.Fatalf("%d bytes = %d %+v, %v", size, res.StatusCode, got, err)
		}
	}
	h.wantStored(0)
}

func TestSignedOutAnswerReachesAClientThatIsStillSending(t *testing.T) {
	h := newFileHarness(t)
	h.access.MaxBytes = 4 << 20
	api := h.api(fileInspect)
	api.Gate = func(w http.ResponseWriter, _ *http.Request) (OperatorIdentity, bool) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return OperatorIdentity{}, false
	}
	server := httptest.NewServer(api)
	defer server.Close()
	body, contentType := multipartBody(t, filePart{"a.png", "", strings.Repeat("x", 4<<20)})
	res := postLikeABrowser(t, server, uploadPath("approve", "J1", "photo"), contentType, bytes.NewReader(body), int64(len(body)))
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d", res.StatusCode)
	}
}

func TestNotConfiguredAnswerReachesAClientThatIsStillSending(t *testing.T) {
	h := newFileHarness(t)
	h.access.MaxBytes = 4 << 20
	h.access.Files = nil
	server := httptest.NewServer(h.api(fileInspect))
	defer server.Close()
	body, contentType := multipartBody(t, filePart{"a.png", "", strings.Repeat("x", 4<<20)})
	res := postLikeABrowser(t, server, uploadPath("approve", "J1", "photo"), contentType, bytes.NewReader(body), int64(len(body)))
	if res.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d", res.StatusCode)
	}
}

func TestUploadNeedsAStore(t *testing.T) {
	h := newFileHarness(t)
	job := h.open("J1")
	path := uploadPath("approve", job, "photo")
	rec := httptest.NewRecorder()
	h.api(fileInspect).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	wantRefusal(t, rec, http.StatusMethodNotAllowed, "method-not-allowed")

	h.access.Files = failingFileStore{h.files}
	wantRefusal(t, h.post(fileInspect, path, filePart{"a.png", "", pngHead}), http.StatusInternalServerError, "failed")
	h.access.Files = nil
	wantRefusal(t, h.post(fileInspect, path, filePart{"a.png", "", pngHead}), http.StatusInternalServerError, "not-configured")
	h.access = nil
	wantRefusal(t, h.post(fileInspect, path, filePart{"a.png", "", pngHead}), http.StatusInternalServerError, "not-configured")
}

type uploadDownAuthorizer struct {
	Authorizer
	err error
}

func (a uploadDownAuthorizer) AllowUpload(context.Context, AuthorizeUpload) (bool, error) {
	return false, a.err
}

func TestUploadSaysNothingOfWhatBrokeWhileChecking(t *testing.T) {
	down := errors.New("mongo at 10.0.0.7 is down")
	for name, breakIt := range map[string]func(*FileAccess){
		"authorizer":   func(a *FileAccess) { a.Authorizer = uploadDownAuthorizer{a.Authorizer, down} },
		"Domain store": func(a *FileAccess) { a.Domains = &errDomainStore{down} },
		"Config store": func(a *FileAccess) { a.Configs = activeConfigDownStore{a.Configs, down} },
	} {
		t.Run(name, func(t *testing.T) {
			h := newFileHarness(t)
			path := uploadPath("inspect", h.open("J1"), "photo")
			breakIt(h.access)
			logged := captureLog(t)
			rec := h.post(fileInspect, path, filePart{"a.png", "", pngHead})
			wantRefusal(t, rec, http.StatusInternalServerError, "failed")
			if strings.Contains(rec.Body.String(), "10.0.0.7") || strings.Contains(rec.Body.String(), "stored") {
				t.Errorf("answer = %s", rec.Body)
			}
			if !strings.Contains(logged.String(), "10.0.0.7") {
				t.Errorf("the log misses the error: %q", logged)
			}
			h.wantStored(0)
		})
	}
}

type failingFileStore struct{ FileStore }

var errFileStoreDown = errors.New("file store down")

func (failingFileStore) Save(context.Context, Upload, io.Reader, int64, AdmitUpload) (Upload, error) {
	return Upload{}, errFileStoreDown
}
func (failingFileStore) Get(context.Context, string) (Upload, error) {
	return Upload{}, errFileStoreDown
}
func (failingFileStore) Open(context.Context, string) (io.ReadCloser, error) {
	return nil, errFileStoreDown
}
func (failingFileStore) ListUploadedBefore(context.Context, time.Time, UploadCursor, int) ([]Upload, error) {
	return nil, errFileStoreDown
}
