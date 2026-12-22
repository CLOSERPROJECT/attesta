package org

import (
	"errors"
	"io"
	"net/http"
)

const maxJSONBodyBytes = 1 << 20

// maxDrainedJSONBytes covers a form with a large pasted text; past it the client may see a reset.
const maxDrainedJSONBytes = 8 << 20

// drainBody reads what is left of a refused body, up to limit. A browser that is still
// sending when the connection closes reports a network error instead of our answer.
func drainBody(r *http.Request, limit int64) {
	_, _ = io.CopyN(io.Discard, r.Body, limit)
}

// readJSONBody writes the HTTP error itself when ok is false.
func readJSONBody(w http.ResponseWriter, r *http.Request) (body []byte, ok bool) {
	body, refusal := jsonBody(w, r)
	if refusal != nil {
		writePlainRefusal(w, refusal)
		return nil, false
	}
	return body, true
}

func jsonBody(w http.ResponseWriter, r *http.Request) ([]byte, *Refusal) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxJSONBodyBytes))
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		drainBody(r, maxDrainedJSONBytes)
		refusal := refuse(http.StatusRequestEntityTooLarge, CodeRequestTooLarge, "the request is too large: a form can hold at most 1 MB of text")
		refusal.MaxBytes = maxJSONBodyBytes
		return nil, refusal
	case err != nil:
		return nil, refuse(http.StatusBadRequest, CodeBadRequest, "failed to read body")
	}
	return body, nil
}
