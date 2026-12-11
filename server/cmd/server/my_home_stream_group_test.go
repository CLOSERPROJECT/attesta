package main

import (
	"bytes"
	"html"
	"strings"
	"testing"
)

func TestMyHomeStreamGroupTemplateRendersCategoryHeaders(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	group := MyHomeStreamGroupView{
		CategoryName:           "Supply Chain",
		CategoryIconURL:        "/static/taxonomy/batch-traceability.svg",
		SubCategoryName:        "Procurement",
		SubCategoryIconURL:     "/static/taxonomy/procurement-workflow.svg",
		SubCategoryDescription: "PO management",
		ShowCategoryHeader:     true,
		AnchorID:               "cat-supply-chain--procurement",
		Streams: []ManagedPublicStreamCardView{
			{Card: PublicStreamCardView{Name: "Example Stream"}},
		},
	}
	if err := tmpl.ExecuteTemplate(&out, "my_home_stream_group", group); err != nil {
		t.Fatalf("render my_home_stream_group template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`id="cat-supply-chain--procurement"`,
		`class="public-home-results-category-header"`,
		`class="public-home-results-category-name">Supply Chain<`,
		`class="public-home-results-subcategory-header"`,
		`class="public-home-results-subcategory-name"`,
		"Procurement",
		"PO management",
		`class="public-home-stream-grid"`,
		"Example Stream",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered group, got: %s", want, body)
		}
	}
}

func TestMyHomeStreamGroupTemplateUncategorizedOmitsSubcategoryHeader(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	group := MyHomeStreamGroupView{
		CategoryName:       "Uncategorized",
		Uncategorized:      true,
		ShowCategoryHeader: true,
		AnchorID:           "cat-uncategorized",
		Streams: []ManagedPublicStreamCardView{
			{Card: PublicStreamCardView{Name: "Loose Stream"}},
		},
	}
	if err := tmpl.ExecuteTemplate(&out, "my_home_stream_group", group); err != nil {
		t.Fatalf("render my_home_stream_group template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="public-home-results-category-name">` + testCatalogInHTML(t, "stream_taxonomy_uncategorized") + `<`,
		`class="public-home-stream-grid"`,
		"Loose Stream",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered uncategorized group, got: %s", want, body)
		}
	}
	if strings.Contains(body, `class="public-home-results-subcategory-header"`) {
		t.Fatalf("uncategorized group must not render subcategory header, got: %s", body)
	}
}

func TestMyHomeStreamGroupTemplateOmitsCategoryHeaderWhenEmpty(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	group := MyHomeStreamGroupView{
		CategoryName:       "Supply Chain",
		SubCategoryName:    "Order Fulfillment",
		ShowCategoryHeader: false,
		AnchorID:           "cat-supply-chain--order-fulfillment",
		Streams: []ManagedPublicStreamCardView{
			{Card: PublicStreamCardView{Name: "Follow-on Stream"}},
		},
	}
	if err := tmpl.ExecuteTemplate(&out, "my_home_stream_group", group); err != nil {
		t.Fatalf("render my_home_stream_group template: %v", err)
	}
	body := out.String()
	if strings.Contains(body, `class="public-home-results-category-header"`) {
		t.Fatalf("ShowCategoryHeader false must omit category header, got: %s", body)
	}
	if !strings.Contains(body, `class="public-home-results-subcategory-name"`) || !strings.Contains(body, "Order Fulfillment") {
		t.Fatalf("expected subcategory header, got: %s", body)
	}
}

func TestHomePickerBodyRendersSidebarAndDrawerTrigger(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	view := HomeWorkflowPickerView{
		PageBase: PageBase{Body: "home_picker_body"},
		Groups: []MyHomeStreamGroupView{{
			CategoryName: "Supply Chain", SubCategoryName: "Procurement",
			AnchorID: "cat-supply-chain--procurement", ShowCategoryHeader: true,
			Streams: []ManagedPublicStreamCardView{{Card: PublicStreamCardView{Name: "A"}}},
		}},
		Sidebar: CategorySidebarView{
			TitleKey:      "my_home_categories_title",
			CloseTargetID: "my-home-category-sidebar",
			Categories: []CategorySidebarCategoryView{{
				Name: literalMessage("Supply Chain"), Expanded: true,
				SubCategories: []CategorySidebarLeafView{{Name: literalMessage("Procurement"), Href: "#cat-supply-chain--procurement"}},
			}},
		},
	}
	if err := tmpl.ExecuteTemplate(&out, "home_picker_body", view); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`class="my-home-category-menu"`,
		`nav-drawer-trigger`,
		`popovertarget="my-home-category-sidebar"`,
		`popovertargetaction="hide"`,
		`category-sidebar-close`,
		`id="my-home-category-sidebar"`,
		`class="category-sidebar"`,
		`href="#cat-supply-chain--procurement"`,
		`id="cat-supply-chain--procurement"`,
		`class="my-home-catalog"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in %s", want, body)
		}
	}
	if strings.Contains(body, `class="my-home-category-bar"`) {
		t.Fatalf("mobile category bar must be removed, got: %s", body)
	}
	if strings.Contains(body, `class="my-home-discovery"`) {
		t.Fatalf("PA catalog path must not render discovery band, got: %s", body)
	}
	headerIdx := strings.Index(body, `my-home-catalog-heading`)
	menuIdx := strings.Index(body, `class="my-home-category-menu"`)
	if headerIdx < 0 || menuIdx < 0 || menuIdx < headerIdx {
		t.Fatalf("category menu must render below catalog heading; header=%d menu=%d body=%s", headerIdx, menuIdx, body)
	}
}

func TestHomePickerBodyRendersDiscoveryStreams(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	view := HomeWorkflowPickerView{
		PageBase: PageBase{Body: "home_picker_body"},
		DiscoveryStreams: []ManagedPublicStreamCardView{
			{
				Key:         "wf-start",
				Startable:   true,
				StartAction: "/my/streams/wf-start/instance/start",
				Card:        PublicStreamCardView{Name: "Startable Stream", Href: "/my/streams/wf-start/"},
			},
			{
				Key:  "wf-watch",
				Card: PublicStreamCardView{Name: "Watch Stream", Href: "/my/streams/wf-watch/"},
			},
		},
	}
	if err := tmpl.ExecuteTemplate(&out, "home_picker_body", view); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`class="my-home-discovery"`,
		`aria-label="` + html.EscapeString(loadTestCatalogs(t)[defaultLocale].T("my_home_streams_aria")) + `"`,
		`class="public-home-stream-grid"`,
		"Startable Stream",
		"Watch Stream",
		"public-stream-card-start",
		`id="start-instance-wf-start"`,
		`action="/my/streams/wf-start/instance/start"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in %s", want, body)
		}
	}
	if strings.Contains(body, `id="start-instance-wf-watch"`) {
		t.Fatalf("non-startable card must not expose Start, got: %s", body)
	}
	for _, gone := range []string{
		`class="my-home-catalog"`,
		`id="my-home-category-sidebar"`,
		`nav-drawer-trigger`,
		`class="category-sidebar"`,
		`my_home_stream_group`,
		"<h2>Streams</h2>",
		"Streams your organization participates in",
	} {
		if strings.Contains(body, gone) {
			t.Fatalf("discovery must not render %q, got: %s", gone, body)
		}
	}
}

func TestHomePickerBodyTemplateRendersEmptyState(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	view := HomeWorkflowPickerView{
		PageBase: PageBase{Body: "home_picker_body"},
	}
	if err := tmpl.ExecuteTemplate(&out, "home_picker_body", view); err != nil {
		t.Fatalf("render home_picker_body template: %v", err)
	}
	body := out.String()

	chrome := loadTestCatalogs(t)[defaultLocale]
	for _, want := range []string{
		`my-home"`,
		chrome.T("my_home_choose_stream_heading"),
		`class="empty-state"`,
		`class="empty-state-title">` + html.EscapeString(chrome.T("my_home_empty_title")) + `<`,
		chrome.T("my_home_empty_affiliated_hint"),
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in empty home picker, got: %s", want, body)
		}
	}
	if strings.Contains(body, `class="my-home-catalog"`) {
		t.Fatalf("empty home picker must not render catalog, got: %s", body)
	}
	for _, gone := range []string{
		`nav-drawer-trigger`,
		`category-sidebar`,
		`href="/my/onboarding/join"`,
	} {
		if strings.Contains(body, gone) {
			t.Fatalf("empty home picker must not render %q, got: %s", gone, body)
		}
	}
}

func TestHomePickerBodyTemplateRendersUnaffiliatedEmptyState(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	view := HomeWorkflowPickerView{
		PageBase:     PageBase{Body: "home_picker_body"},
		Unaffiliated: true,
	}
	if err := tmpl.ExecuteTemplate(&out, "home_picker_body", view); err != nil {
		t.Fatalf("render home_picker_body template: %v", err)
	}
	body := out.String()

	chrome := loadTestCatalogs(t)[defaultLocale]
	for _, want := range []string{
		`class="empty-state"`,
		chrome.T("my_home_empty_title"),
		html.EscapeString(chrome.T("my_home_empty_unaffiliated_hint")),
		`href="/my/onboarding/join"`,
		`href="/my/onboarding/request-organization"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in unaffiliated empty home picker, got: %s", want, body)
		}
	}
	if strings.Contains(body, chrome.T("my_home_empty_affiliated_hint")) {
		t.Fatalf("unaffiliated empty state must not imply org membership, got: %s", body)
	}
}

func TestHomePickerBodyTemplateRendersCreateStreamAction(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	view := HomeWorkflowPickerView{
		PageBase:         PageBase{Body: "home_picker_body"},
		ShowCreateStream: true,
	}
	if err := tmpl.ExecuteTemplate(&out, "home_picker_body", view); err != nil {
		t.Fatalf("render home_picker_body template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="panel-head-actions my-home-catalog-heading"`,
		`class="panel-actions"`,
		`href="/my/organization/formata-builder?new=true"`,
		loadTestCatalogs(t)[defaultLocale].T("my_home_create_stream"),
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in home picker with create CTA, got: %s", want, body)
		}
	}
}

func TestHomePickerBodyResolvesErrorCatalogKey(t *testing.T) {
	tmpl := parseTestTemplates(t)
	const key = "home_stream_not_found"
	want := testCatalogT(t, key)

	var out bytes.Buffer
	view := HomeWorkflowPickerView{
		PageBase: PageBase{Body: "home_picker_body"},
		Error:    key,
	}
	if err := tmpl.ExecuteTemplate(&out, "home_picker_body", view); err != nil {
		t.Fatalf("render home_picker_body template: %v", err)
	}
	body := out.String()

	if !strings.Contains(body, `class="error"`) || !strings.Contains(body, want) {
		t.Fatalf("expected error banner with catalog text for %q, got:\n%s", key, body)
	}
	if strings.Contains(body, key) {
		t.Fatalf("error banner must resolve catalog key via t, found raw key in:\n%s", body)
	}
}
