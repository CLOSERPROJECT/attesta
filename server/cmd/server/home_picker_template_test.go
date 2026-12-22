package main

import (
	"bytes"
	"html"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestHomePickerBodyRendersDiscoveryStreams(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	view := HomeWorkflowPickerView{
		Base: page.Base{Body: "home_picker_body"},
		DiscoveryCatalog: &StreamTaxonomyCatalogView{
			ID: homeDiscoveryCatalogTargetID,
			Results: StreamTaxonomyResultsView{Streams: []ManagedStageCardView{
				{
					Key:         "wf-start",
					Startable:   true,
					StartAction: "/my/streams/wf-start/instance/start",
					Card:        StageCardView{Name: "Startable Stream", Href: "/my/streams/wf-start/"},
				},
				{
					Key:  "wf-watch",
					Card: StageCardView{Name: "Watch Stream", Href: "/my/streams/wf-watch/"},
				},
			}},
		},
	}
	if err := tmpl.ExecuteTemplate(&out, "home_picker_body", view); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`class="my-home-discovery stream-taxonomy-catalog"`,
		`aria-label="` + html.EscapeString(loadTestCatalogs(t)[page.DefaultLocale].T("my_home_streams_aria")) + `"`,
		`class="public-home-stream-grid"`,
		"Startable Stream",
		"Watch Stream",
		"stage-card-start",
		`action="/my/streams/wf-start/instance/start"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in %s", want, body)
		}
	}
	if strings.Contains(body, `action="/my/streams/wf-watch/instance/start"`) {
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
		Base: page.Base{Body: "home_picker_body"},
	}
	if err := tmpl.ExecuteTemplate(&out, "home_picker_body", view); err != nil {
		t.Fatalf("render home_picker_body template: %v", err)
	}
	body := out.String()

	chrome := loadTestCatalogs(t)[page.DefaultLocale]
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

func TestHomePickerBodyResolvesErrorCatalogKey(t *testing.T) {
	tmpl := parseTestTemplates(t)
	const key = "pa_error_invite_failed"
	want := testCatalogT(t, key)

	var out bytes.Buffer
	view := HomeWorkflowPickerView{
		Base:  page.Base{Body: "home_picker_body"},
		Error: key,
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
