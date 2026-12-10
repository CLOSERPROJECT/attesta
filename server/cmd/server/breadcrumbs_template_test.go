package main

import (
	"bytes"
	"html"
	"strings"
	"testing"
)

func TestBreadcrumbsTemplateRendersLinksAndCurrent(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	view := BreadcrumbsView{Items: []BreadcrumbItem{
		{Label: catalogMessage("chrome_dashboard"), Href: appHomePath},
		{Label: catalogMessage("stream_breadcrumb_stream", "name", "Alpha"), Href: streamPath("alpha")},
		{Label: literalMessage("Literal Crumb"), Href: streamInstancePath("alpha", "abc123"), Current: true},
	}}
	if err := tmpl.ExecuteTemplate(&out, "breadcrumbs", view); err != nil {
		t.Fatalf("render breadcrumbs: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`aria-label="` + testCatalogInHTML(t, "chrome_breadcrumb_aria") + `"`,
		`class="breadcrumbs"`,
		`href="/my"`,
		">" + testCatalogInHTML(t, "chrome_dashboard") + "<",
		`href="/my/streams/alpha"`,
		">" + html.EscapeString(testCatalogT(t, "stream_breadcrumb_stream", "name", "Alpha")) + "<",
		`href="/my/streams/alpha/instance/abc123"`,
		`aria-current="page"`,
		">Literal Crumb<",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in breadcrumbs, got:\n%s", want, body)
		}
	}
	if strings.Contains(body, "breadcrumbs-current") || strings.Contains(body, "<span") {
		t.Fatalf("expected current crumb to be a link, got:\n%s", body)
	}
}

func TestBreadcrumbsTemplateEmptyItemsRendersNothing(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "breadcrumbs", BreadcrumbsView{}); err != nil {
		t.Fatalf("render breadcrumbs: %v", err)
	}
	if strings.TrimSpace(out.String()) != "" {
		t.Fatalf("expected empty output, got: %q", out.String())
	}
}

func TestProcessPageHeaderRendersBreadcrumbs(t *testing.T) {
	tmpl := parseTestTemplates(t)
	view := ProcessPageView{
		PageBase: PageBase{
			Body:         "process_body",
			WorkflowKey:  "wf-a",
			WorkflowName: "Alpha Stream",
		},
		ProcessID:    "abc123",
		InstanceName: "Batch 1",
		Breadcrumbs:  buildProcessBreadcrumbs("wf-a", "Alpha Stream", "Batch 1", "abc123"),
		Detail: StreamInstanceDetailView{
			WorkflowKey: "wf-a",
			ProcessID:   "abc123",
		},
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
		`href="/my/streams/wf-a/instance/abc123"`,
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
