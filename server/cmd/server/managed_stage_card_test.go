package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestManagedStageCardRendersShellAndMyHref(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	view := ManagedStageCardView{
		Key: "wf-a",
		Card: StageCardView{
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
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	view := ManagedStageCardView{
		Key:         "wf-a",
		Startable:   true,
		StartAction: "/my/streams/wf-a/instance/start",
		Card: StageCardView{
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
		testCatalogT(t, "stream_chrome_start"),
		`action="/my/streams/wf-a/instance/start"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in %s", want, body)
		}
	}
}

func TestManagedStageCardOmitsStartWhenNotStartable(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	view := ManagedStageCardView{
		Key: "wf-a",
		Card: StageCardView{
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
