package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

// TestRoutes asks for the built files; this is about the server that builds them as they change.
func TestAppSPAAsksTheDevServer(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/app/dev" || r.Header.Get("Origin") != "http://localhost:5173" {
			t.Errorf("asked for %q from %q", r.URL.Path, r.Header.Get("Origin"))
		}
		w.Header().Set("X-Dev", "1")
		_, _ = w.Write([]byte("from-dev"))
	}))
	t.Cleanup(backend.Close)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/app/dev", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	appSPA(backend.URL, "")(rec, req, access.Verified{})
	if rec.Code != http.StatusOK || rec.Body.String() != "from-dev" || rec.Header().Get("X-Dev") != "1" {
		t.Fatalf("dev server = %d %q hdr=%v", rec.Code, rec.Body.String(), rec.Header())
	}

	for devServer, want := range map[string]string{"://bad": "invalid APP_DEV_SERVER", "http://127.0.0.1:1": "unavailable"} {
		rec := httptest.NewRecorder()
		appSPA(devServer, "")(rec, httptest.NewRequest(http.MethodGet, "/app", nil), access.Verified{})
		if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s = %d %q, want %q", devServer, rec.Code, rec.Body.String(), want)
		}
	}
}

func TestServeAppStaticSPAFallback(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "index.html"), []byte("<html>app-shell</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	assets := filepath.Join(root, "_app")
	if err := os.MkdirAll(assets, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(assets, "entry.js"), []byte("console.log(1)"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("root serves index", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/app", nil)
		serveAppStatic(rec, req, root)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "app-shell") {
			t.Fatalf("body = %q", rec.Body.String())
		}
	})

	t.Run("HEAD has no body", func(t *testing.T) {
		rec := httptest.NewRecorder()
		serveAppStatic(rec, httptest.NewRequest(http.MethodHead, "/app", nil), root)
		if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
			t.Fatalf("HEAD = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("client route falls back to index", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/app/about", nil)
		serveAppStatic(rec, req, root)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "app-shell") {
			t.Fatalf("body = %q", rec.Body.String())
		}
	})

	t.Run("asset is served", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/app/_app/entry.js", nil)
		serveAppStatic(rec, req, root)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body=%q", rec.Code, rec.Body.String())
		}
		if got := rec.Body.String(); got != "console.log(1)" {
			t.Fatalf("body = %q", got)
		}
	})

	t.Run("missing asset 404", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/app/_app/missing.js", nil)
		serveAppStatic(rec, req, root)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d", rec.Code)
		}
	})

	t.Run("path escape rejected", func(t *testing.T) {
		_, _, err := readAppBuildAsset(root, "../outside")
		if err == nil {
			t.Fatal("expected escape error")
		}
	})
}
