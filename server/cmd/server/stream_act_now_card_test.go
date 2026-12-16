package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestStreamActNowCardTemplateRendersActionableLink(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	card := StreamActNowCardView{
		InstanceID:  "261102-2",
		Label:       "Camion",
		MemberCount: 3,
		MemberNoun:  "lotti",
		DetailHref:  "/app/pv-recovery/i/261102-2",
		Items: []StreamActNowItemView{
			{Title: "Weight check", Kind: "todo", Href: "/app/pv-recovery/i/261102-2/intake/261102-2/weightCheck"},
		},
	}
	if err := tmpl.ExecuteTemplate(&out, "stream_act_now_card", card); err != nil {
		t.Fatalf("render stream_act_now_card: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`class="stream-act-now-card"`,
		`href="/app/pv-recovery/i/261102-2"`,
		`class="stream-act-now-card-item-link"`,
		`href="/app/pv-recovery/i/261102-2/intake/261102-2/weightCheck"`,
		"Weight check",
		"Camion",
		"3 lotti",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered card, got: %s", want, body)
		}
	}
	if strings.Contains(body, "stream-act-now-card-wait") || strings.Contains(body, "Waiting since") {
		t.Fatalf("WaitSince chrome must be gone, got: %s", body)
	}
}

func TestStreamActNowCardTemplateOmitsHrefForObserver(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	card := StreamActNowCardView{
		InstanceID: "261102-2",
		DetailHref: "/app/pv-recovery/i/261102-2",
		Items: []StreamActNowItemView{
			{Title: "Weight check", Kind: "todo", Href: ""},
		},
	}
	if err := tmpl.ExecuteTemplate(&out, "stream_act_now_card", card); err != nil {
		t.Fatalf("render stream_act_now_card: %v", err)
	}
	body := out.String()
	if strings.Contains(body, `stream-act-now-card-item-link`) {
		t.Fatalf("observer item must not render link class, got: %s", body)
	}
	if !strings.Contains(body, `stream-act-now-card-item-title`) || !strings.Contains(body, "Weight check") {
		t.Fatalf("observer item must render title span, got: %s", body)
	}
}
