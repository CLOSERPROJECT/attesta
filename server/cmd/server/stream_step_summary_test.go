package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestStepSummaryTemplateRendersSubstepCount(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	summary := stepSummaryView{StepID: "1", Title: "Production", SubstepCount: 3}
	if err := tmpl.ExecuteTemplate(&out, "stream_step_summary", summary); err != nil {
		t.Fatalf("render stream_step_summary template: %v", err)
	}
	body := out.String()
	compactBody := strings.Join(strings.Fields(body), " ")

	for _, want := range []string{
		`class="stream-step-summary-main"`,
		`class="stream-step-summary-title"`,
		`class="stream-step-summary-meta"`,
		`stream-step-summary-meta-icon`,
		`data-tooltip="` + testCatalogT(t, "stream_chrome_tip_steps") + `"`,
		`aria-label="` + testCatalogT(t, "stream_chrome_tip_steps") + `"`,
		"Production",
		`</span> 3 </span>`,
	} {
		if !strings.Contains(compactBody, want) {
			t.Fatalf("expected %q in rendered step summary, got: %s", want, body)
		}
	}
}

func TestStepSummaryTemplateOmitsMetaWithoutSubsteps(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "stream_step_summary", stepSummaryView{StepID: "2", Title: "Review"}); err != nil {
		t.Fatalf("render stream_step_summary template: %v", err)
	}
	if body := out.String(); strings.Contains(body, "stream-step-summary-meta") || !strings.Contains(body, "Review") {
		t.Fatalf("expected the title alone, got: %s", body)
	}
}
