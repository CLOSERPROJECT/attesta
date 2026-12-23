package stages

import (
	"bytes"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestStageCardTemplateRendersCoreFields(t *testing.T) {
	tmpl := stageVisitor(t, "en")

	var out bytes.Buffer
	card := stageCardView{
		Name:        "PV Module Tracing",
		Description: "End-to-end tracing of photovoltaic modules",
	}
	if err := tmpl.ExecuteTemplate(&out, "stage_card", card); err != nil {
		t.Fatalf("render stage_card template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="stage-card"`,
		"PV Module Tracing",
		"End-to-end tracing of photovoltaic modules",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered stage card, got: %s", want, body)
		}
	}
	for _, mustNot := range []string{
		"stage-card-badge",
		">Stream<",
	} {
		if strings.Contains(body, mustNot) {
			t.Fatalf("stage card must not contain %q, got: %s", mustNot, body)
		}
	}
}

func TestStageCardTemplateLinksWhenHrefSet(t *testing.T) {
	tmpl := stageVisitor(t, "en")
	var out bytes.Buffer
	card := stageCardView{
		Name: "Linked Stream",
		Href: "/streams/linked",
	}
	if err := tmpl.ExecuteTemplate(&out, "stage_card", card); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	if !strings.Contains(body, `href="/streams/linked"`) {
		t.Fatalf("expected href, got: %s", body)
	}
	if !strings.Contains(body, `class="stage-card"`) {
		t.Fatalf("expected stage-card class, got: %s", body)
	}
	if strings.Contains(body, "<article") {
		t.Fatalf("linked card must not use article shell, got: %s", body)
	}
}

func TestStageCardTemplateStaysArticleWithoutHref(t *testing.T) {
	tmpl := stageVisitor(t, "en")
	var out bytes.Buffer
	card := stageCardView{Name: "Static"}
	if err := tmpl.ExecuteTemplate(&out, "stage_card", card); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	if !strings.Contains(body, `<article class="stage-card"`) {
		t.Fatalf("expected article shell, got: %s", body)
	}
	if strings.Contains(body, `href=`) {
		t.Fatalf("empty Href must not link, got: %s", body)
	}
}

func TestStageCardTemplateRendersStepsAndRolesMetrics(t *testing.T) {
	tmpl := stageVisitor(t, "en")
	var out bytes.Buffer
	card := stageCardView{Name: "PV", StepCount: 3, RoleCount: 4}
	if err := tmpl.ExecuteTemplate(&out, "stage_card", card); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`class="stage-card-metrics-row"`,
		stageText(t, "public_marketing_metric_steps_other", "count", 3),
		stageText(t, "public_marketing_metric_roles_other", "count", 4),
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q, got: %s", want, body)
		}
	}
	if strings.Contains(body, "stage-card-steps") {
		t.Fatalf("must not render steps list, got: %s", body)
	}
}

func TestStageCardTemplateRendersOrgInitialsWithAccessibleName(t *testing.T) {
	tmpl := stageVisitor(t, "en")

	var out bytes.Buffer
	card := stageCardView{
		Name: "PV Module Tracing",
		Organizations: []page.OrganizationMark{
			{Name: "Acme Corp"},
		},
		OrganizationCount: 1,
	}
	if err := tmpl.ExecuteTemplate(&out, "stage_card", card); err != nil {
		t.Fatalf("render stage_card template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="stage-card-avatar"`,
		`aria-label="Acme Corp"`,
		">AC<",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered stage card, got: %s", want, body)
		}
	}
}

func TestStageCardTemplateRendersEmptyMetricsAsSingleLayersChip(t *testing.T) {
	tmpl := stageVisitor(t, "en")

	var out bytes.Buffer
	card := stageCardView{
		Name:          "Empty Stream",
		InstanceCount: 0,
	}
	if err := tmpl.ExecuteTemplate(&out, "stage_card", card); err != nil {
		t.Fatalf("render stage_card template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="stage-card-metrics"`,
		`class="stream-metric"`,
		stageText(t, "public_marketing_metric_no_runs_yet"),
		// icon-layers-2 path
		`M13 13.74a2 2 0 0 1-2 0L2.5 8.87`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in empty metrics layout, got: %s", want, body)
		}
	}
	if strings.Contains(body, stageText(t, "public_marketing_metric_all_closed")) {
		t.Fatalf("empty metrics must not show all-completed chip, got: %s", body)
	}
	activeOne := stageText(t, "public_marketing_metric_active_one")
	activeOther := stageText(t, "public_marketing_metric_active_other", "count", 2)
	if strings.Contains(body, activeOne) || strings.Contains(body, activeOther) {
		t.Fatalf("empty metrics must not show active chip, got: %s", body)
	}
	if strings.Contains(body, `d="m9 12 2 2 4-4"`) {
		t.Fatalf("empty metrics must not render check-circle icon, got: %s", body)
	}
}

func TestStageCardTemplateSaysAllClosedWhenOneEndedEarly(t *testing.T) {
	var out bytes.Buffer
	card := stageCardView{Name: "Settled Stream", InstanceCount: 2, AllCompleted: true, AnyEndedEarly: true}
	if err := stageVisitor(t, "en").ExecuteTemplate(&out, "stage_card", card); err != nil {
		t.Fatalf("render stage_card template: %v", err)
	}
	body := out.String()
	if !strings.Contains(body, stageText(t, "public_marketing_metric_all_closed")) ||
		strings.Contains(body, stageText(t, "public_marketing_metric_all_completed")) {
		t.Fatalf("one ended early must read as all closed, got: %s", body)
	}
}

func TestStageCardTemplateRendersOneInstanceAllCompletedMetrics(t *testing.T) {
	tmpl := stageVisitor(t, "en")

	var out bytes.Buffer
	card := stageCardView{
		Name:          "Settled Stream",
		InstanceCount: 1,
		AllCompleted:  true,
	}
	if err := tmpl.ExecuteTemplate(&out, "stage_card", card); err != nil {
		t.Fatalf("render stage_card template: %v", err)
	}
	body := out.String()

	runPlural := stageText(t, "public_marketing_metric_runs_other", "count", 1)
	for _, want := range []string{
		`class="stream-metric"`,
		stageText(t, "public_marketing_metric_run_one"),
		stageText(t, "public_marketing_metric_all_completed"),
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
	if strings.Contains(body, stageText(t, "public_marketing_metric_no_runs_yet")) {
		t.Fatalf("settled metrics must not show empty label, got: %s", body)
	}
	activeOne := stageText(t, "public_marketing_metric_active_one")
	activeOther := stageText(t, "public_marketing_metric_active_other", "count", 2)
	if strings.Contains(body, activeOne) || strings.Contains(body, activeOther) {
		t.Fatalf("all-completed metrics must not show active chip, got: %s", body)
	}
}

func TestStageCardTemplateRendersPluralInstancesAllCompletedMetrics(t *testing.T) {
	tmpl := stageVisitor(t, "en")

	var out bytes.Buffer
	card := stageCardView{
		Name:          "Settled Stream",
		InstanceCount: 2,
		AllCompleted:  true,
	}
	if err := tmpl.ExecuteTemplate(&out, "stage_card", card); err != nil {
		t.Fatalf("render stage_card template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		stageText(t, "public_marketing_metric_runs_other", "count", 2),
		stageText(t, "public_marketing_metric_all_completed"),
		`M13 13.74a2 2 0 0 1-2 0L2.5 8.87`,
		`d="m9 12 2 2 4-4"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in plural all-completed metrics, got: %s", want, body)
		}
	}
	if strings.Contains(body, stageText(t, "public_marketing_metric_run_one")) {
		t.Fatalf("plural count must use plural label, got: %s", body)
	}
}

func TestStageCardTemplateRendersOneActiveNowMetrics(t *testing.T) {
	tmpl := stageVisitor(t, "en")

	var out bytes.Buffer
	card := stageCardView{
		Name:          "Active Stream",
		InstanceCount: 1,
		ActiveCount:   1,
	}
	if err := tmpl.ExecuteTemplate(&out, "stage_card", card); err != nil {
		t.Fatalf("render stage_card template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="stream-metric"`,
		`class="stream-metric stream-metric-active"`,
		stageText(t, "public_marketing_metric_run_one"),
		stageText(t, "public_marketing_metric_active_one"),
		`M13 13.74a2 2 0 0 1-2 0L2.5 8.87`,
		`M22 12h-2.48a2 2 0 0 0-1.93 1.46l-2.35 8.36`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in active-now metrics layout, got: %s", want, body)
		}
	}
	if strings.Contains(body, stageText(t, "public_marketing_metric_all_closed")) {
		t.Fatalf("active-now metrics must not show all-completed chip, got: %s", body)
	}
	if strings.Contains(body, stageText(t, "public_marketing_metric_runs_other", "count", 1)) {
		t.Fatalf("singular run count must not use plural label, got: %s", body)
	}
	// English renders "1 active now" either way; only locales that inflect can tell.
	if plural := stageText(t, "public_marketing_metric_active_other", "count", 1); plural != stageText(t, "public_marketing_metric_active_one") && strings.Contains(body, plural) {
		t.Fatalf("singular active count must not use plural label, got: %s", body)
	}
}

func TestStageCardTemplateRendersPluralActiveNowMetrics(t *testing.T) {
	tmpl := stageVisitor(t, "en")

	var out bytes.Buffer
	card := stageCardView{
		Name:          "Active Stream",
		InstanceCount: 3,
		ActiveCount:   2,
	}
	if err := tmpl.ExecuteTemplate(&out, "stage_card", card); err != nil {
		t.Fatalf("render stage_card template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		stageText(t, "public_marketing_metric_runs_other", "count", 3),
		stageText(t, "public_marketing_metric_active_other", "count", 2),
		`M13 13.74a2 2 0 0 1-2 0L2.5 8.87`,
		`M22 12h-2.48a2 2 0 0 0-1.93 1.46l-2.35 8.36`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in plural active-now metrics, got: %s", want, body)
		}
	}
	if strings.Contains(body, stageText(t, "public_marketing_metric_all_closed")) {
		t.Fatalf("active-now metrics must not show all-completed chip, got: %s", body)
	}
	if strings.Contains(body, stageText(t, "public_marketing_metric_active_one")) {
		t.Fatalf("plural active count must not use singular label, got: %s", body)
	}
	if !strings.Contains(body, `class="stream-metric stream-metric-active"`) {
		t.Fatalf("expected active metric chip class, got: %s", body)
	}
}

func TestStageCardTemplateRendersOrganizationsFooterAndMetrics(t *testing.T) {
	tmpl := stageVisitor(t, "en")

	var out bytes.Buffer
	card := stageCardView{
		Name:              "PV Module Tracing",
		InstanceCount:     28,
		AllCompleted:      true,
		OrganizationCount: 5,
		Organizations: []page.OrganizationMark{
			{Name: "Acme Corp"},
		},
	}
	if err := tmpl.ExecuteTemplate(&out, "stage_card", card); err != nil {
		t.Fatalf("render stage_card template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="stage-card-metrics"`,
		stageText(t, "public_marketing_metric_runs_other", "count", 28),
		stageText(t, "public_marketing_metric_all_completed"),
		`M13 13.74a2 2 0 0 1-2 0L2.5 8.87`,
		`d="m9 12 2 2 4-4"`,
		"<strong>" + stageText(t, "public_marketing_orgs_heading") + "</strong>",
		`class="stage-card-orgs-count"`,
		">5<",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered stage card, got: %s", want, body)
		}
	}
	if strings.Contains(body, "Stream Instances") {
		t.Fatalf("footer must not say Stream Instances, got: %s", body)
	}
}

func TestManagedStageCardRendersShellAndMyHref(t *testing.T) {
	tmpl := stageVisitor(t, "en")
	var out bytes.Buffer
	view := managedStageCardView{
		Card: stageCardView{
			Name: "Alpha",
			Href: "/my/streams/wf-a/",
		},
	}
	if err := tmpl.ExecuteTemplate(&out, "managed_stage_card", view); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`href="/my/streams/wf-a/"`,
		`class="stage-card-shell"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in %s", want, body)
		}
	}
	if strings.Contains(body, "stage-card-start") {
		t.Fatalf("Start must be absent without Startable, got %s", body)
	}
}

func TestManagedStageCardRendersStartWhenStartable(t *testing.T) {
	tmpl := stageVisitor(t, "en")
	var out bytes.Buffer
	view := managedStageCardView{
		Startable:   true,
		StartAction: "/my/streams/wf-a/instance/start",
		Card: stageCardView{
			Name: "Alpha",
			Href: "/my/streams/wf-a/",
		},
	}
	if err := tmpl.ExecuteTemplate(&out, "managed_stage_card", view); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		"stage-card-start",
		stageText(t, "stream_chrome_start"),
		`action="/my/streams/wf-a/instance/start"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in %s", want, body)
		}
	}
}

func TestManagedStageCardOmitsStartWhenNotStartable(t *testing.T) {
	tmpl := stageVisitor(t, "en")
	var out bytes.Buffer
	view := managedStageCardView{
		Card: stageCardView{
			Name: "Alpha",
			Href: "/my/streams/wf-a/",
		},
	}
	if err := tmpl.ExecuteTemplate(&out, "managed_stage_card", view); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	for _, gone := range []string{
		"stage-card-start",
		`id="start-instance-`,
		`instance/start`,
	} {
		if strings.Contains(body, gone) {
			t.Fatalf("did not expect %q in %s", gone, body)
		}
	}
}
