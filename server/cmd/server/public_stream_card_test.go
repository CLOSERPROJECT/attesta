package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestPublicStreamCardTemplateRendersCoreFields(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	card := PublicStreamCardView{
		Name:        "PV Module Tracing",
		Description: "End-to-end tracing of photovoltaic modules",
	}
	if err := tmpl.ExecuteTemplate(&out, "public_stream_card", card); err != nil {
		t.Fatalf("render public_stream_card template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="public-stream-card"`,
		"PV Module Tracing",
		"End-to-end tracing of photovoltaic modules",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered public stream card, got: %s", want, body)
		}
	}
	for _, mustNot := range []string{
		"public-stream-card-badge",
		">Stream<",
	} {
		if strings.Contains(body, mustNot) {
			t.Fatalf("public stream card must not contain %q, got: %s", mustNot, body)
		}
	}
}

func TestPublicStreamCardTemplateLinksWhenHrefSet(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	card := PublicStreamCardView{
		Name: "Linked Stream",
		Href: "/streams/linked",
	}
	if err := tmpl.ExecuteTemplate(&out, "public_stream_card", card); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	if !strings.Contains(body, `href="/streams/linked"`) {
		t.Fatalf("expected href, got: %s", body)
	}
	if !strings.Contains(body, `class="public-stream-card"`) {
		t.Fatalf("expected public-stream-card class, got: %s", body)
	}
	if strings.Contains(body, "<article") {
		t.Fatalf("linked card must not use article shell, got: %s", body)
	}
}

func TestPublicStreamCardTemplateStaysArticleWithoutHref(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	card := PublicStreamCardView{Name: "Static"}
	if err := tmpl.ExecuteTemplate(&out, "public_stream_card", card); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	if !strings.Contains(body, `<article class="public-stream-card"`) {
		t.Fatalf("expected article shell, got: %s", body)
	}
	if strings.Contains(body, `href=`) {
		t.Fatalf("empty Href must not link, got: %s", body)
	}
}

func TestPublicStreamCardTemplateRendersStepsAndRolesMetrics(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	card := PublicStreamCardView{Name: "PV", StepCount: 3, RoleCount: 4}
	if err := tmpl.ExecuteTemplate(&out, "public_stream_card", card); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`class="public-stream-card-metrics-row"`,
		testCatalogT(t, "public_marketing_metric_steps_other", "count", 3),
		testCatalogT(t, "public_marketing_metric_roles_other", "count", 4),
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q, got: %s", want, body)
		}
	}
	if strings.Contains(body, "public-stream-card-steps") {
		t.Fatalf("must not render steps list, got: %s", body)
	}
}

func TestPublicStreamCardTemplateRendersOrgInitialsWithAccessibleName(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	card := PublicStreamCardView{
		Name: "PV Module Tracing",
		Organizations: []PublicStreamCardOrgView{
			{Name: "Acme Corp", Initials: "AC"},
		},
		OrganizationCount: 1,
	}
	if err := tmpl.ExecuteTemplate(&out, "public_stream_card", card); err != nil {
		t.Fatalf("render public_stream_card template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="public-stream-card-avatar"`,
		`aria-label="Acme Corp"`,
		">AC<",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered public stream card, got: %s", want, body)
		}
	}
}

func TestPublicStreamCardTemplateRendersEmptyMetricsAsSingleLayersChip(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	card := PublicStreamCardView{
		Name:          "Empty Stream",
		InstanceCount: 0,
	}
	if err := tmpl.ExecuteTemplate(&out, "public_stream_card", card); err != nil {
		t.Fatalf("render public_stream_card template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="public-stream-card-metrics"`,
		`class="stream-metric"`,
		testCatalogT(t, "public_marketing_metric_no_runs_yet"),
		// icon-layers-2 path
		`M13 13.74a2 2 0 0 1-2 0L2.5 8.87`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in empty metrics layout, got: %s", want, body)
		}
	}
	if strings.Contains(body, testCatalogT(t, "public_marketing_metric_all_completed")) {
		t.Fatalf("empty metrics must not show all-completed chip, got: %s", body)
	}
	activeOne := testCatalogT(t, "public_marketing_metric_active_one")
	activeOther := testCatalogT(t, "public_marketing_metric_active_other", "count", 2)
	if strings.Contains(body, activeOne) || strings.Contains(body, activeOther) {
		t.Fatalf("empty metrics must not show active chip, got: %s", body)
	}
	if strings.Contains(body, `d="m9 12 2 2 4-4"`) {
		t.Fatalf("empty metrics must not render check-circle icon, got: %s", body)
	}
}

func TestPublicStreamCardTemplateRendersOneInstanceAllCompletedMetrics(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	card := PublicStreamCardView{
		Name:          "Settled Stream",
		InstanceCount: 1,
		AllCompleted:  true,
	}
	if err := tmpl.ExecuteTemplate(&out, "public_stream_card", card); err != nil {
		t.Fatalf("render public_stream_card template: %v", err)
	}
	body := out.String()

	runPlural := testCatalogT(t, "public_marketing_metric_runs_other", "count", 1)
	for _, want := range []string{
		`class="stream-metric"`,
		testCatalogT(t, "public_marketing_metric_run_one"),
		testCatalogT(t, "public_marketing_metric_all_completed"),
		`M13 13.74a2 2 0 0 1-2 0L2.5 8.87`,
		`d="m9 12 2 2 4-4"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in all-completed metrics layout, got: %s", want, body)
		}
	}
	if strings.Contains(body, runPlural) {
		t.Fatalf("singular count must not use plural label, got: %s", body)
	}
	if strings.Contains(body, testCatalogT(t, "public_marketing_metric_no_runs_yet")) {
		t.Fatalf("settled metrics must not show empty label, got: %s", body)
	}
	activeOne := testCatalogT(t, "public_marketing_metric_active_one")
	activeOther := testCatalogT(t, "public_marketing_metric_active_other", "count", 2)
	if strings.Contains(body, activeOne) || strings.Contains(body, activeOther) {
		t.Fatalf("all-completed metrics must not show active chip, got: %s", body)
	}
}

func TestPublicStreamCardTemplateRendersPluralInstancesAllCompletedMetrics(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	card := PublicStreamCardView{
		Name:          "Settled Stream",
		InstanceCount: 2,
		AllCompleted:  true,
	}
	if err := tmpl.ExecuteTemplate(&out, "public_stream_card", card); err != nil {
		t.Fatalf("render public_stream_card template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		testCatalogT(t, "public_marketing_metric_runs_other", "count", 2),
		testCatalogT(t, "public_marketing_metric_all_completed"),
		`M13 13.74a2 2 0 0 1-2 0L2.5 8.87`,
		`d="m9 12 2 2 4-4"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in plural all-completed metrics, got: %s", want, body)
		}
	}
	if strings.Contains(body, testCatalogT(t, "public_marketing_metric_run_one")) {
		t.Fatalf("plural count must use plural label, got: %s", body)
	}
}

func TestPublicStreamCardTemplateRendersOneActiveNowMetrics(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	card := PublicStreamCardView{
		Name:          "Active Stream",
		InstanceCount: 1,
		ActiveCount:   1,
	}
	if err := tmpl.ExecuteTemplate(&out, "public_stream_card", card); err != nil {
		t.Fatalf("render public_stream_card template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="stream-metric"`,
		`class="stream-metric stream-metric-active"`,
		testCatalogT(t, "public_marketing_metric_run_one"),
		testCatalogT(t, "public_marketing_metric_active_one"),
		`M13 13.74a2 2 0 0 1-2 0L2.5 8.87`,
		`M22 12h-2.48a2 2 0 0 0-1.93 1.46l-2.35 8.36`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in active-now metrics layout, got: %s", want, body)
		}
	}
	if strings.Contains(body, testCatalogT(t, "public_marketing_metric_all_completed")) {
		t.Fatalf("active-now metrics must not show all-completed chip, got: %s", body)
	}
	if strings.Contains(body, testCatalogT(t, "public_marketing_metric_runs_other", "count", 1)) {
		t.Fatalf("singular run count must not use plural label, got: %s", body)
	}
	// English renders "1 active now" either way; only locales that inflect can tell.
	if plural := testCatalogT(t, "public_marketing_metric_active_other", "count", 1); plural != testCatalogT(t, "public_marketing_metric_active_one") && strings.Contains(body, plural) {
		t.Fatalf("singular active count must not use plural label, got: %s", body)
	}
}

func TestPublicStreamCardTemplateRendersPluralActiveNowMetrics(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	card := PublicStreamCardView{
		Name:          "Active Stream",
		InstanceCount: 3,
		ActiveCount:   2,
	}
	if err := tmpl.ExecuteTemplate(&out, "public_stream_card", card); err != nil {
		t.Fatalf("render public_stream_card template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		testCatalogT(t, "public_marketing_metric_runs_other", "count", 3),
		testCatalogT(t, "public_marketing_metric_active_other", "count", 2),
		`M13 13.74a2 2 0 0 1-2 0L2.5 8.87`,
		`M22 12h-2.48a2 2 0 0 0-1.93 1.46l-2.35 8.36`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in plural active-now metrics, got: %s", want, body)
		}
	}
	if strings.Contains(body, testCatalogT(t, "public_marketing_metric_all_completed")) {
		t.Fatalf("active-now metrics must not show all-completed chip, got: %s", body)
	}
	if strings.Contains(body, testCatalogT(t, "public_marketing_metric_active_one")) {
		t.Fatalf("plural active count must not use singular label, got: %s", body)
	}
	if !strings.Contains(body, `class="stream-metric stream-metric-active"`) {
		t.Fatalf("expected active metric chip class, got: %s", body)
	}
}

func TestPublicStreamCardTemplateRendersOrganizationsFooterAndMetrics(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	card := PublicStreamCardView{
		Name:              "PV Module Tracing",
		InstanceCount:     28,
		AllCompleted:      true,
		OrganizationCount: 5,
		Organizations: []PublicStreamCardOrgView{
			{Name: "Acme Corp", Initials: "AC"},
		},
	}
	if err := tmpl.ExecuteTemplate(&out, "public_stream_card", card); err != nil {
		t.Fatalf("render public_stream_card template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="public-stream-card-metrics"`,
		testCatalogT(t, "public_marketing_metric_runs_other", "count", 28),
		testCatalogT(t, "public_marketing_metric_all_completed"),
		`M13 13.74a2 2 0 0 1-2 0L2.5 8.87`,
		`d="m9 12 2 2 4-4"`,
		"<strong>" + testCatalogT(t, "public_marketing_orgs_heading") + "</strong>",
		`class="public-stream-card-orgs-count"`,
		">5<",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered public stream card, got: %s", want, body)
		}
	}
	if strings.Contains(body, "Stream Instances") {
		t.Fatalf("footer must not say Stream Instances, got: %s", body)
	}
}

func TestOrganizationInitialsAreUppercase(t *testing.T) {
	if got := organizationInitials("Acme Corp"); got != "AC" {
		t.Fatalf("organizationInitials(Acme Corp) = %q, want AC", got)
	}
	if got := organizationInitials("b"); got != "B" {
		t.Fatalf("organizationInitials(b) = %q, want B", got)
	}
}
