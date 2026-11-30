package sse

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPrepareResponseSetsContentType(t *testing.T) {
	rec := httptest.NewRecorder()
	flusher, ok := PrepareResponse(rec)
	if !ok {
		t.Fatal("expected ok")
	}
	if flusher == nil {
		t.Fatal("expected flusher")
	}
	if got := rec.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Fatalf("Content-Type = %q", got)
	}
}

func TestRequireFlusherDoesNotSetContentType(t *testing.T) {
	rec := httptest.NewRecorder()
	flusher, ok := RequireFlusher(rec)
	if !ok || flusher == nil {
		t.Fatal("expected flusher")
	}
	if got := rec.Header().Get("Content-Type"); got != "" {
		t.Fatalf("Content-Type = %q, want empty", got)
	}
	SetContentType(rec)
	if got := rec.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Fatalf("Content-Type = %q", got)
	}
}

func TestPrepareResponseStreamingUnsupported(t *testing.T) {
	w := &nonFlusher{header: make(http.Header)}
	flusher, ok := PrepareResponse(w)
	if ok || flusher != nil {
		t.Fatalf("expected failure, got flusher=%v ok=%v", flusher, ok)
	}
	if w.code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", w.code, http.StatusInternalServerError)
	}
	if !strings.Contains(w.body.String(), "streaming unsupported") {
		t.Fatalf("body = %q", w.body.String())
	}
}

func TestWriteEventFraming(t *testing.T) {
	var buf bytes.Buffer
	WriteEvent(&buf, "domain-revision", `{"revision":3}`)
	if got := buf.String(); got != "event: domain-revision\ndata: {\"revision\":3}\n\n" {
		t.Fatalf("framing = %q", got)
	}
}

func TestWriteCommentFraming(t *testing.T) {
	var buf bytes.Buffer
	WriteComment(&buf, "keepalive")
	if got := buf.String(); got != ": keepalive\n\n" {
		t.Fatalf("comment = %q", got)
	}
}

type nonFlusher struct {
	header http.Header
	body   bytes.Buffer
	code   int
}

func (w *nonFlusher) Header() http.Header { return w.header }

func (w *nonFlusher) Write(p []byte) (int, error) {
	if w.code == 0 {
		w.code = http.StatusOK
	}
	return w.body.Write(p)
}

func (w *nonFlusher) WriteHeader(code int) { w.code = code }
