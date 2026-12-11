package main

import (
	"bytes"
	"html"
	"strings"
	"testing"
)

func testHomeFilterOptions(items ...StreamInstanceCard) []ProcessStatusGroup {
	return buildHomeFilterOptions(items)
}

func testHomeActiveProcessGroups(items []StreamInstanceCard, statusFilter, sortKey string, page int) []ProcessStatusGroup {
	if sortKey == "" {
		sortKey = "time_desc"
	}
	if statusFilter == "" {
		statusFilter = "all"
	}
	return []ProcessStatusGroup{buildHomeActiveProcessGroup("/my/streams/workflow", items, statusFilter, sortKey, page)}
}

func testHomeActiveGroup(statusFilter string, items ...StreamInstanceCard) []ProcessStatusGroup {
	return testHomeActiveProcessGroups(items, statusFilter, "time_desc", 1)
}

func TestHomeTemplateRendersSidebarAndReadOnlyPreview(t *testing.T) {
	tmpl := parseTestTemplates(t)

	process := StreamInstanceCard{ID: "process-1", Name: "Pilot batch", Status: "active", DetailHref: "/my/streams/workflow/instance/process-1", Percent: 25, DoneSubsteps: 1, TotalSubsteps: 4, CreatedAt: "2026-03-01 10:00 UTC"}
	view := HomeView{
		PageBase: PageBase{
			WorkflowKey:  "workflow",
			WorkflowPath: "/my/streams/workflow",
			WorkflowName: "Demo workflow",
		},
		WorkflowDescription: "Previewable workflow",
		ShowPreview:         true,
		Start: &StartStreamInstanceView{
			DialogID:    "new-instance-dialog",
			StartAction: "/my/streams/workflow/instance/start",
			ReturnPath:  "/my/streams/workflow/",
		},
		Sort:          "time_desc",
		StatusFilter:  "all",
		FilterOptions: testHomeFilterOptions(process),
		ProcessGroups: testHomeActiveGroup("all", process),
		Preview: StreamInstanceDetailView{
			HideStatus: true,
			Timeline: []TimelineStep{
				{
					Summary: StepSummaryView{
						StepID: "1",
						Title:  "Collect",
					},
					Substeps: []TimelineSubstep{
						{
							SubstepID: "1.1",
							Title:     "Record input",
							Status:    "available",
							Body: &SubstepBodyView{
								WorkflowKey:   "workflow",
								SubstepID:     "1.1",
								Title:         "Record input",
								Status:        "available",
								FormSchema:    `{"type":"object","properties":{"value":{"type":"string"}}}`,
								ReadOnly:      true,
								ReasonKey:     "stream_chrome_preview_readonly_reason",
								MatchingRoles: []SubstepRoleOption{{Slug: "dep1", Label: "Department 1"}},
							},
						},
					},
				},
			},
		},
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "home_body", view); err != nil {
		t.Fatalf("render home template: %v", err)
	}
	body := out.String()
	compactBody := strings.Join(strings.Fields(body), " ")

	for _, marker := range []string{
		`id="stream-dashboard-results"`,
		`hx-target="#stream-dashboard-results"`,
		`hx-push-url="true"`,
		`id="stream-preview-dialog"`,
		`class="dialog-card"`,
		`class="stream-preview-body"`,
		`id="new-instance-dialog"`,
		`name="name"`,
		`Pilot batch`,
		`data-formata-disabled="true"`,
		html.EscapeString(testCatalogT(t, "stream_chrome_preview_readonly_reason")),
	} {
		if !strings.Contains(body, marker) {
			t.Fatalf("expected marker %q in output, got: %s", marker, body)
		}
	}
	if !strings.Contains(compactBody, `aria-labelledby="stream-status-filter-label"`) ||
		!strings.Contains(compactBody, `class="stream-status-filter-select"`) ||
		!strings.Contains(compactBody, testCatalogT(t, "stream_chrome_filter_by_status")) {
		t.Fatalf("expected stream status filter label, got: %s", body)
	}
	for _, status := range []string{"all", "available", "active", "done", "terminated"} {
		if !strings.Contains(compactBody, `aria-controls="stream-section-`+status+`"`) {
			t.Fatalf("expected filter option for %q, got: %s", status, body)
		}
	}
	if !strings.Contains(compactBody, `id="stream-section-all"`) {
		t.Fatalf("expected active all section, got: %s", body)
	}
	for _, status := range []string{"available", "active", "done", "terminated"} {
		if strings.Contains(compactBody, `id="stream-section-`+status+`"`) {
			t.Fatalf("did not expect inactive section %q in HTMX results, got: %s", status, body)
		}
	}
	for _, marker := range []string{
		`data-home-root`,
		`data-home-nav=`,
		`panels.forEach((panel)`,
		`panel.hidden = currentName !== panelName`,
		`url.searchParams.set("filter", panelName)`,
	} {
		if strings.Contains(body, marker) {
			t.Fatalf("did not expect legacy client panel marker %q, got: %s", marker, body)
		}
	}
	if strings.Contains(body, `scrollIntoView`) {
		t.Fatalf("did not expect stream status nav to scroll between panels, got: %s", body)
	}

	if strings.Contains(body, `/process//substep/1.1/complete`) {
		t.Fatalf("did not expect preview to render a submit form action, got: %s", body)
	}
	if strings.Contains(body, `<span class="status">available</span>`) {
		t.Fatalf("did not expect preview to render substep status, got: %s", body)
	}
	if strings.Contains(body, `class="substep substep-available"`) {
		t.Fatalf("did not expect preview to render status-colored substep class, got: %s", body)
	}
	if strings.Contains(body, "<iframe") {
		t.Fatalf("Formata preview must keep stream_timeline HTML (no iframe), got: %s", body)
	}
}

func TestHomeTemplateGatesStartControl(t *testing.T) {
	tmpl := parseTestTemplates(t)
	base := HomeView{
		PageBase: PageBase{
			WorkflowKey:  "workflow",
			WorkflowPath: "/my/streams/workflow",
			WorkflowName: "Demo workflow",
		},
		Sort:          "time_desc",
		StatusFilter:  "all",
		FilterOptions: testHomeFilterOptions(),
		ProcessGroups: testHomeActiveGroup("all"),
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "home_body", base); err != nil {
		t.Fatalf("render without start: %v", err)
	}
	if body := out.String(); strings.Contains(body, `id="new-instance-dialog"`) || strings.Contains(body, `action="/my/streams/workflow/instance/start"`) {
		t.Fatalf("non-startable stream must not render Start controls, got: %s", body)
	}

	base.Start = &StartStreamInstanceView{
		DialogID:    "new-instance-dialog",
		StartAction: "/my/streams/workflow/instance/start",
		ReturnPath:  "/my/streams/workflow/",
	}
	out.Reset()
	if err := tmpl.ExecuteTemplate(&out, "home_body", base); err != nil {
		t.Fatalf("render with start: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`id="new-instance-dialog"`,
		`action="/my/streams/workflow/instance/start"`,
		`name="next"`,
		`value="/my/streams/workflow/"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("startable stream missing %q, got: %s", want, body)
		}
	}
}

func TestHomeTemplateRendersEmptyStatusSections(t *testing.T) {
	tmpl := parseTestTemplates(t)

	view := HomeView{
		PageBase: PageBase{
			WorkflowKey:  "workflow",
			WorkflowPath: "/my/streams/workflow",
			WorkflowName: "Demo workflow",
		},
		WorkflowDescription: "Previewable workflow",
		Sort:                "time_desc",
		StatusFilter:        "all",
		FilterOptions:       testHomeFilterOptions(),
		ProcessGroups:       testHomeActiveGroup("all"),
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "home_body", view); err != nil {
		t.Fatalf("render home template: %v", err)
	}
	body := out.String()
	compactBody := strings.Join(strings.Fields(body), " ")

	chrome := loadTestCatalogs(t)[defaultLocale]
	if !strings.Contains(compactBody, chrome.T("home_process_empty_all")) {
		t.Fatalf("expected empty all-status marker, got: %s", body)
	}
	for _, marker := range []string{
		chrome.T("home_process_empty_available"),
		chrome.T("home_process_empty_active"),
		chrome.T("home_process_empty_done"),
		chrome.T("home_process_empty_terminated"),
	} {
		if strings.Contains(compactBody, marker) {
			t.Fatalf("did not expect inactive empty marker %q, got: %s", marker, body)
		}
	}
}

func TestHomeTemplateRendersStatusPagination(t *testing.T) {
	tmpl := parseTestTemplates(t)

	view := HomeView{
		PageBase: PageBase{
			WorkflowKey:  "workflow",
			WorkflowPath: "/my/streams/workflow",
			WorkflowName: "Demo workflow",
		},
		Sort:          "status",
		StatusFilter:  "active",
		FilterOptions: testHomeFilterOptions(),
		ProcessGroups: []ProcessStatusGroup{
			{
				Status:          "active",
				NavAriaLabelKey: "home_process_nav_aria_active",
				NavTitleKey:     "home_process_nav_title_active",
				HeadingKey:      "home_process_heading_active",
				EmptyMessageKey: "home_process_empty_active",
				PanelID:         "stream-section-active",
				TotalCount:      11,
				Sort:            "status",
				SortFields:      []QueryInput{{Name: "filter", Value: "active"}},
				CurrentPage:     2,
				TotalPages:      3,
				Pagination: PaginationView{
					AriaLabelKey:    "home_process_pagination_aria_active",
					Inline:          true,
					Links:           []PaginationLink{{Page: 1, URL: "/my/streams/workflow/?filter=active&sort=status"}, {Page: 2, URL: "/my/streams/workflow/?filter=active&page=2&sort=status", IsCurrent: true}, {Page: 3, URL: "/my/streams/workflow/?filter=active&page=3&sort=status"}},
					HasPreviousPage: true,
					HasNextPage:     true,
					PreviousURL:     "/my/streams/workflow/?filter=active&sort=status",
					NextURL:         "/my/streams/workflow/?filter=active&page=3&sort=status",
					HxTarget:        "#stream-dashboard-results",
					HxSelect:        "#stream-dashboard-results",
					PushURL:         true,
				},
				Processes: []StreamInstanceCard{{ID: "process-13", Status: "active", DetailHref: "/my/streams/workflow/instance/process-13", Percent: 25, DoneSubsteps: 1, TotalSubsteps: 4, CreatedAt: "2026-03-01 10:00 UTC"}},
			},
		},
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "home_body", view); err != nil {
		t.Fatalf("render home template: %v", err)
	}
	body := out.String()
	compactBody := strings.Join(strings.Fields(body), " ")

	activePagination := loadTestCatalogs(t)[defaultLocale].T("home_process_pagination_aria_active")
	if !strings.Contains(compactBody, activePagination) {
		t.Fatalf("expected active stream instances pagination nav, got: %s", body)
	}
	if !strings.Contains(compactBody, `/my/streams/workflow/?filter=active&amp;page=3&amp;sort=status`) {
		t.Fatalf("expected pagination to preserve filter, sort and page, got: %s", body)
	}
	if !strings.Contains(compactBody, `hx-get="/my/streams/workflow/?filter=active&amp;page=3&amp;sort=status"`) {
		t.Fatalf("expected pagination hx-get, got: %s", body)
	}
	if !strings.Contains(compactBody, `name="sort"`) {
		t.Fatalf("expected global sort select, got: %s", body)
	}
	if !strings.Contains(compactBody, `name="filter" value="active"`) {
		t.Fatalf("expected sort form to preserve filter, got: %s", body)
	}
	if !strings.Contains(compactBody, `class="stream-status-sort-control"`) ||
		!strings.Contains(compactBody, `stream-status-rail-label`) ||
		!strings.Contains(compactBody, testCatalogT(t, "stream_chrome_sort_by")) {
		t.Fatalf("expected stream-status-sort-control with sort label, got: %s", body)
	}
	stickyStart := strings.Index(compactBody, `class="panel panel-sticky"`)
	stickyEnd := strings.Index(compactBody, `class="rail-layout-main home-workflow-panel-main"`)
	if stickyStart == -1 || stickyEnd == -1 || stickyStart >= stickyEnd {
		t.Fatal("expected sticky sidebar before rail-layout-main")
	}
	stickyBlock := compactBody[stickyStart:stickyEnd]
	navIdx := strings.Index(stickyBlock, `aria-labelledby="stream-status-filter-label"`)
	sortIdx := strings.Index(stickyBlock, `name="sort"`)
	if navIdx == -1 || sortIdx == -1 || !(navIdx < sortIdx) {
		t.Fatalf("expected status sort control below stream-status-filter-nav inside sticky panel, got:\n%s", stickyBlock)
	}
	sectionStart := strings.Index(compactBody, `id="stream-section-active"`)
	sectionEnd := strings.Index(compactBody, activePagination)
	if sectionStart == -1 || sectionEnd == -1 || sectionStart >= sectionEnd {
		t.Fatal("expected active status section")
	}
	if strings.Contains(compactBody[sectionStart:sectionEnd], `select name="sort"`) {
		t.Fatalf("status sort must not remain in stream status section, got:\n%s", compactBody[sectionStart:sectionEnd])
	}
	if strings.Contains(compactBody, `#stream-section-`) {
		t.Fatalf("did not expect hash anchors on pagination links, got: %s", body)
	}
}

func TestHomeTemplateHighlightsProcessWhenItIsUsersTurn(t *testing.T) {
	tmpl := parseTestTemplates(t)

	item := StreamInstanceCard{
		ID:            "process-1",
		Status:        "available",
		DetailHref:    "/my/streams/workflow/instance/process-1",
		Percent:       25,
		DoneSubsteps:  1,
		TotalSubsteps: 4,
		CreatedAt:     "2026-03-01 10:00 UTC",
	}
	view := HomeView{
		PageBase: PageBase{
			WorkflowKey:  "workflow",
			WorkflowPath: "/my/streams/workflow",
			WorkflowName: "Demo workflow",
		},
		Sort:          "time_desc",
		StatusFilter:  "all",
		FilterOptions: testHomeFilterOptions(item),
		ProcessGroups: testHomeActiveGroup("all", item),
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "home_body", view); err != nil {
		t.Fatalf("render home template: %v", err)
	}
	body := out.String()
	compactBody := strings.Join(strings.Fields(body), " ")

	if !strings.Contains(body, `class="stream-instance-card stream-instance-card-available"`) {
		t.Fatalf("expected available process class, got: %s", body)
	}
	if !strings.Contains(compactBody, `class="status-tag status-tag-compact" data-stream-status="available"`) ||
		!strings.Contains(compactBody, `available`) {
		t.Fatalf("expected available status tag, got: %s", body)
	}
}
