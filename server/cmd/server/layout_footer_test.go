package main

import (
	"bytes"
	"html"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestLayoutRendersFooterContent(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var rendered bytes.Buffer
	view := page.Base{BuildVersion: "1.abc1234"}

	if err := tmpl.ExecuteTemplate(&rendered, "layout.html", view); err != nil {
		t.Fatalf("ExecuteTemplate() error = %v", err)
	}

	body := rendered.String()
	footerChrome := loadTestCatalogs(t)[page.DefaultLocale]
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
