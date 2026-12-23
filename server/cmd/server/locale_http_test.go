package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandleLocaleMethodNotAllowed(t *testing.T) {
	server := &testServer{}
	req := httptest.NewRequest(http.MethodPost, "/locale?lang=en", nil)
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}
