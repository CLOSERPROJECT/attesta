package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func testTimelineSubstep() TimelineSubstep {
	return TimelineSubstep{
		SubstepID: "1.1",
		Title:     "Capture batch data",
		Status:    "active",
	}
}

func TestSubstepShellTemplateRendersAccordion(t *testing.T) {
	tmpl := parseTestTemplates(t)
	cat := loadTestCatalogs(t)[page.DefaultLocale]

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "substep_shell", testTimelineSubstep()); err != nil {
		t.Fatalf("render substep_shell template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="substep" data-task-status="active"`,
		`class="substep-details"`,
		`<span class="status" aria-label="` + cat.T("stream_chrome_status_aria", "status", cat.Message(taskStatusMessage("active"))) + `">` + cat.Message(taskStatusMessage("active")) + `</span>`,
		"Capture batch data",
		`class="substep-accordion" aria-labelledby="substep-1-1-heading">`,
		`<span class="pill pill-panel">1.1</span>`,
	} {
		assertContainsHTML(t, body, want)
	}
}

func TestSubstepShellTemplateAccessibleAccordionName(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "substep_shell", testTimelineSubstep()); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`id="substep-1-1-heading"`,
		`aria-labelledby="substep-1-1-heading"`,
		`Capture batch data`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q, got: %s", want, body)
		}
	}
}

func TestSubstepShellSummaryIsFocusable(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "substep_shell", testTimelineSubstep()); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	if !strings.Contains(body, `class="substep-accordion-summary"`) {
		t.Fatalf("expected substep summary, got: %s", body)
	}
	if strings.Contains(body, `tabindex="-1"`) {
		t.Fatalf("substep summary must stay in tab order; got tabindex=-1: %s", body)
	}
}

func TestSubstepShellStatusHasAccessibleLabel(t *testing.T) {
	tmpl := parseTestTemplates(t)
	cat := loadTestCatalogs(t)[page.DefaultLocale]
	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "substep_shell", testTimelineSubstep()); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	if !strings.Contains(body, `aria-label="`+cat.T("stream_chrome_status_aria", "status", cat.Message(taskStatusMessage("active")))+`"`) {
		t.Fatalf("expected status aria-label, got: %s", body)
	}
}

func TestSubstepShellTemplateSaysWhenThereIsNothingToShow(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "substep_shell", testTimelineSubstep()); err != nil {
		t.Fatalf("render substep_shell template: %v", err)
	}
	body := out.String()

	if !strings.Contains(body, testCatalogT(t, "stream_chrome_no_substep_form")) {
		t.Fatalf("expected the empty substep copy, got: %s", body)
	}
}
