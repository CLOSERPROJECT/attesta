package sse

import (
	"fmt"
	"io"
	"net/http"
)

// RequireFlusher asserts http.Flusher. On failure it writes "streaming unsupported".
func RequireFlusher(w http.ResponseWriter) (http.Flusher, bool) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return nil, false
	}
	return flusher, true
}

// SetContentType sets Content-Type: text/event-stream.
func SetContentType(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/event-stream")
}

// PrepareResponse asserts http.Flusher and sets Content-Type: text/event-stream.
// On failure it writes "streaming unsupported" and returns ok=false.
func PrepareResponse(w http.ResponseWriter) (http.Flusher, bool) {
	flusher, ok := RequireFlusher(w)
	if !ok {
		return nil, false
	}
	SetContentType(w)
	return flusher, true
}

// WriteEvent writes one SSE event with the given name and data payload.
func WriteEvent(w io.Writer, eventName, data string) {
	_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", eventName, data)
}

// WriteComment writes an SSE comment block (e.g. keepalive).
func WriteComment(w io.Writer, comment string) {
	_, _ = fmt.Fprintf(w, ": %s\n\n", comment)
}
