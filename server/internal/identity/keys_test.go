package identity

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWaitAppwriteReadyAccepts200And401(t *testing.T) {
	t.Parallel()
	for _, code := range []int{http.StatusOK, http.StatusUnauthorized} {
		code := code
		t.Run(http.StatusText(code), func(t *testing.T) {
			t.Parallel()
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/health" {
					t.Fatalf("path = %q", r.URL.Path)
				}
				w.WriteHeader(code)
			}))
			t.Cleanup(srv.Close)
			err := WaitAppwriteReady(t.Context(), srv.Client(), srv.URL+"/v1/health", 5)
			if err != nil {
				t.Fatalf("waitAppwriteReady: %v", err)
			}
		})
	}
}

func TestWaitAppwriteReadyTimesOut(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	err := WaitAppwriteReady(ctx, srv.Client(), srv.URL+"/v1/health", 1)
	if err == nil {
		t.Fatal("expected timeout error")
	}
}

func TestResolveAppwriteRuntimeEnvFile(t *testing.T) {
	rootA := t.TempDir()
	rootB := t.TempDir()
	t.Setenv("ATTESTA_ROOT_DIR", rootA)
	if got := ResolveAppwriteRuntimeEnvFile(); got != filepath.Join(rootA, ".env.appwrite") {
		t.Fatalf("root A path = %q", got)
	}
	t.Setenv("ATTESTA_ROOT_DIR", rootB)
	if got := ResolveAppwriteRuntimeEnvFile(); got != filepath.Join(rootB, ".env.appwrite") {
		t.Fatalf("root B path = %q", got)
	}
}

func TestApplyAppwriteRuntimeEnvFile(t *testing.T) {
	t.Setenv("APPWRITE_API_KEY", "stale")
	t.Setenv("APPWRITE_PROJECT_ID", "stale-project")

	if err := ApplyAppwriteRuntimeEnvFile(filepath.Join(t.TempDir(), "missing.env")); err != nil {
		t.Fatalf("missing file: %v", err)
	}
	if got := os.Getenv("APPWRITE_API_KEY"); got != "stale" {
		t.Fatalf("missing file mutated APPWRITE_API_KEY=%q", got)
	}

	root := t.TempDir()
	t.Setenv("ATTESTA_ROOT_DIR", root)
	path := ResolveAppwriteRuntimeEnvFile()
	content := "# comment\n\nAPPWRITE_PROJECT_ID=attesta\nAPPWRITE_API_KEY=fresh\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ApplyAppwriteRuntimeEnvFile(path); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got := os.Getenv("APPWRITE_API_KEY"); got != "fresh" {
		t.Fatalf("APPWRITE_API_KEY=%q, want fresh", got)
	}
	if got := os.Getenv("APPWRITE_PROJECT_ID"); got != "attesta" {
		t.Fatalf("APPWRITE_PROJECT_ID=%q, want attesta", got)
	}
}
