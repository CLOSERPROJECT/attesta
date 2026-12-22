package main

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestIsHTMXRequest(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("HX-Request", "TrUe")
	if !isHTMXRequest(req) {
		t.Fatal("expected HX-Request header to be case-insensitive true")
	}

	notHTMX := httptest.NewRequest(http.MethodGet, "/", nil)
	notHTMX.Header.Set("HX-Request", "false")
	if isHTMXRequest(notHTMX) {
		t.Fatal("expected HX-Request false to return false")
	}

	missing := httptest.NewRequest(http.MethodGet, "/", nil)
	if isHTMXRequest(missing) {
		t.Fatal("expected missing HX-Request header to return false")
	}
}

func TestEnvOr(t *testing.T) {
	if got := envOr("ATTESTA_TEST_ENV_OR_UNSET", "fallback"); got != "fallback" {
		t.Fatalf("envOr for unset value = %q, want fallback", got)
	}

	t.Setenv("ATTESTA_TEST_ENV_OR_SET", "configured")
	if got := envOr("ATTESTA_TEST_ENV_OR_SET", "fallback"); got != "configured" {
		t.Fatalf("envOr for set value = %q, want configured", got)
	}

	t.Setenv("ATTESTA_TEST_ENV_OR_EMPTY", "")
	if got := envOr("ATTESTA_TEST_ENV_OR_EMPTY", "fallback"); got != "fallback" {
		t.Fatalf("envOr for empty value = %q, want fallback", got)
	}
}

func TestLogRequests(t *testing.T) {
	var logs bytes.Buffer
	oldWriter := log.Writer()
	oldFlags := log.Flags()
	oldPrefix := log.Prefix()
	log.SetOutput(&logs)
	log.SetFlags(0)
	log.SetPrefix("")
	t.Cleanup(func() {
		log.SetOutput(oldWriter)
		log.SetFlags(oldFlags)
		log.SetPrefix(oldPrefix)
	})

	handler := logRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("ok"))
	}))

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusCreated)
	}
	if rec.Body.String() != "ok" {
		t.Fatalf("body = %q, want %q", rec.Body.String(), "ok")
	}
	line := strings.TrimSpace(logs.String())
	if !strings.Contains(line, "GET /ping") {
		t.Fatalf("log line = %q, want method and path", line)
	}
	if !strings.Contains(line, "/ping ") {
		t.Fatalf("log line = %q, want elapsed duration", line)
	}
}

func TestLogRequestsLetsAHandlerSetADeadline(t *testing.T) {
	server := httptest.NewServer(logRequests(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := http.NewResponseController(w).SetReadDeadline(time.Now().Add(time.Minute)); err != nil {
			t.Error("an upload that stalls would hold its place for ever: ", err)
		}
	})))
	defer server.Close()
	res, err := http.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
}

func TestPrefersJSONResponse(t *testing.T) {
	tests := []struct {
		name   string
		path   string
		accept string
		want   bool
	}{
		{name: "format json query", path: "/dpp?format=json", want: true},
		{name: "format json case insensitive", path: "/dpp?format=JSON", want: true},
		{name: "accept json header", path: "/dpp", accept: "text/html, application/json", want: true},
		{name: "accept text only", path: "/dpp", accept: "text/html", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if tc.accept != "" {
				req.Header.Set("Accept", tc.accept)
			}
			if got := prefersJSONResponse(req); got != tc.want {
				t.Fatalf("prefersJSONResponse() = %t, want %t", got, tc.want)
			}
		})
	}
}
