package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestStreamHistoryCardTemplateRendersDrillSwap(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	card := StreamHistoryCardView{
		Key:      "2026-11-02",
		Title:    "2026-11-02",
		Day:      "2026-11-02",
		Href:     "/my/streams/org-pv-recovery/?zoom=truck&from=2026-11-02&to=2026-11-02",
		LiveSwap: true,
		Measures: []StreamHistoryMeasureView{{Label: "Netto", Unit: "kg", Value: 12}},
	}
	if err := tmpl.ExecuteTemplate(&out, "stream_history_card", card); err != nil {
		t.Fatalf("render stream_history_card: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`class="stream-history-card"`,
		`hx-target="#stream-dashboard-results"`,
		`hx-push-url="true"`,
		`href="/my/streams/org-pv-recovery/?zoom=truck&amp;from=2026-11-02&amp;to=2026-11-02"`,
		"Netto",
		"12.00 kg",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rendered card, got: %s", want, body)
		}
	}
}

func TestStreamHistoryCardTemplatePrefersDigitalLinkWithoutSwap(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	card := StreamHistoryCardView{
		Key:      "CO-261102-1",
		Title:    "Lotto CO-261102-1",
		Href:     "https://example.test/dl/CO-261102-1",
		LiveSwap: false,
	}
	if err := tmpl.ExecuteTemplate(&out, "stream_history_card", card); err != nil {
		t.Fatalf("render stream_history_card: %v", err)
	}
	body := out.String()
	if !strings.Contains(body, `href="https://example.test/dl/CO-261102-1"`) {
		t.Fatalf("lot card must link Digital Link, got: %s", body)
	}
	if strings.Contains(body, `hx-get=`) {
		t.Fatalf("outbound Digital Link must not use htmx swap, got: %s", body)
	}
}

func TestStreamHistoryCardTemplateTimelineFallback(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	card := StreamHistoryCardView{
		Key:      "CO-261102-1",
		Title:    "Lotto CO-261102-1",
		Href:     "/app/pv-recovery/i/261102-1",
		LiveSwap: false,
	}
	if err := tmpl.ExecuteTemplate(&out, "stream_history_card", card); err != nil {
		t.Fatalf("render stream_history_card: %v", err)
	}
	body := out.String()
	if !strings.Contains(body, `href="/app/pv-recovery/i/261102-1"`) {
		t.Fatalf("lot card must fall back to timeline href, got: %s", body)
	}
	if strings.Contains(body, `hx-get=`) {
		t.Fatalf("timeline fallback must not use htmx swap, got: %s", body)
	}
}
