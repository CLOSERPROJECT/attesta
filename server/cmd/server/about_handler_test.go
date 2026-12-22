package main

import (
	"bytes"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLayoutRendersFooterContent(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var rendered bytes.Buffer
	view := PageBase{BuildVersion: "1.abc1234"}

	if err := tmpl.ExecuteTemplate(&rendered, "layout.html", view); err != nil {
		t.Fatalf("ExecuteTemplate() error = %v", err)
	}

	body := rendered.String()
	footerChrome := loadTestCatalogs(t)[defaultLocale]
	if !strings.Contains(body, footerChrome.T("site_footer_copyright")) {
		t.Fatalf("expected footer content, got %q", body)
	}
	if !strings.Contains(body, html.EscapeString(footerChrome.T("site_footer_eu_disclaimer"))) {
		t.Fatalf("expected footer legal text, got %q", body)
	}
	if !strings.Contains(body, "site-footer") {
		t.Fatalf("expected footer markup in layout, got %q", body)
	}
	if !strings.Contains(body, footerChrome.T("site_footer_version", "version", "1.abc1234")) {
		t.Fatalf("expected build version in footer, got %q", body)
	}
	if strings.Contains(body, `href="/about"`) {
		t.Fatalf("expected about link to be removed, got %q", body)
	}
}

func TestServerMuxAboutRouteReturnsNotFound(t *testing.T) {
	server := &Server{
		store: NewMemoryStore(),
		tmpl:  testTemplates(),
	}

	req := httptest.NewRequest(http.MethodGet, "/about", nil)
	rec := httptest.NewRecorder()
	server.newMux().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestHandleAboutAdditionalBranches(t *testing.T) {
	t.Run("not found on nested path", func(t *testing.T) {
		server := &Server{tmpl: testTemplates()}
		req := httptest.NewRequest(http.MethodGet, "/about/team", nil)
		rec := httptest.NewRecorder()

		server.newMux().ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})

	t.Run("not found on exact path", func(t *testing.T) {
		server := &Server{tmpl: testTemplates()}
		req := httptest.NewRequest(http.MethodGet, "/about", nil)
		rec := httptest.NewRecorder()

		server.newMux().ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})

	t.Run("not found on other methods", func(t *testing.T) {
		server := &Server{tmpl: testTemplates()}
		req := httptest.NewRequest(http.MethodPost, "/about", nil)
		rec := httptest.NewRecorder()

		server.newMux().ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})
}
