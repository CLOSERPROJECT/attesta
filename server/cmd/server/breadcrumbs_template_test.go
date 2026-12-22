package main

import (
	"bytes"
	"html"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestProcessPageHeaderRendersBreadcrumbs(t *testing.T) {
	tmpl := parseTestTemplates(t)
	view := ProcessPageView{
		Base: page.Base{
			Body:         "process_body",
			WorkflowName: "Alpha Stream",
		},
		ProcessID:    "abc123",
		InstanceName: "Batch 1",
		Breadcrumbs:  buildAdminChromeBreadcrumbs("/admin/streams/org/acme/alpha", "Alpha Stream", "alpha", "/admin/streams/org/acme/alpha/abc123", "Batch 1", "abc123"),
	}
	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "process_body", view); err != nil {
		t.Fatalf("render process_body: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`class="breadcrumbs"`,
		">" + testCatalogInHTML(t, "chrome_dashboard") + "<",
		">" + html.EscapeString(testCatalogT(t, "stream_breadcrumb_stream", "name", "Alpha Stream")) + "<",
		html.EscapeString(testCatalogT(t, "stream_breadcrumb_instance", "name", "Batch 1")),
		`href="/admin/streams/org/acme/alpha/abc123"`,
		`aria-current="page"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in process header, got:\n%s", want, body)
		}
	}
	if strings.Contains(body, "page-header-back") || strings.Contains(body, ">Back<") {
		t.Fatalf("expected Back link removed, got:\n%s", body)
	}
}
