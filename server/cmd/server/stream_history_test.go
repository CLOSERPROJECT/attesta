package main

import (
	"bytes"
	"strings"
	"testing"
)

func renderHistoryTemplate(t *testing.T, name string, data any) string {
	t.Helper()
	var out bytes.Buffer
	if err := parseTestTemplates(t).ExecuteTemplate(&out, name, data); err != nil {
		t.Fatalf("render %s: %v", name, err)
	}
	return out.String()
}

func TestStreamHistoryRowsTemplateColumnsBarAndDPP(t *testing.T) {
	body := renderHistoryTemplate(t, "stream_history_rows", StreamHistoryView{
		IDHeading:   "lotto",
		SplitHeads:  []string{"Recuperato"},
		ScalarHeads: []string{"Netto", "Resa"},
		Legend:      []StreamMeasureSliceView{{Label: "Vetro", Palette: "cyan"}, {Label: "Alluminio", Palette: "fallback"}},
		Rows: []StreamHistoryRowView{{
			ID: "CO-261102-1", Href: "/app/pv-recovery/i/261102-1", Day: "2026-12-16", DPPHref: "https://example.test/dl/CO-261102-1",
			Split: []StreamMeasureView{{Key: "recuperato", Label: "Recuperato", Value: "0.8 t", Slices: []StreamMeasureSliceView{
				{Label: "Vetro", Palette: "cyan", Value: "0.6 t", Share: "75%", Width: 75},
				{Label: "Alluminio", Palette: "fallback", Value: "0.2 t", Share: "25%", Width: 25},
			}}},
			Scalar: []StreamMeasureView{{Key: "netto", Label: "Netto", Value: "1.0 t"}, {Key: "resa", Label: "Resa", Value: "80%"}},
		}},
	})
	for _, want := range []string{
		`<th scope="col">lotto</th>`,
		`<th scope="col">Recuperato</th>`,
		`<th scope="col">Netto</th>`,
		`data-label="Netto">1.0 t</td>`,
		`data-label="Resa">80%</td>`,
		`href="/app/pv-recovery/i/261102-1"`,
		`<time datetime="2026-12-16" title="2026-12-16">16 Dec</time>`,
		`data-role-palette="cyan"`,
		`style="--share: 75%"`,
		"0.6 t",
		"1.0 t",
		"80%",
		`class="stream-dpp-badge" href="https://example.test/dl/CO-261102-1"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rows, got: %s", want, body)
		}
	}
	// Split columns come before scalar ones, and the legend names what the bar's colors mean.
	if strings.Index(body, "Recuperato") > strings.Index(body, "Netto") {
		t.Fatalf("split measure must precede scalar measures: %s", body)
	}
	if !strings.Contains(body, "stream-measure-legend-item") || !strings.Contains(body, ">Vetro<") {
		t.Fatalf("legend missing: %s", body)
	}
}

func TestStreamHistoryRowsTemplateDashWithoutDigitalLink(t *testing.T) {
	body := renderHistoryTemplate(t, "stream_history_rows", StreamHistoryView{
		IDHeading: "lotto",
		Rows:      []StreamHistoryRowView{{ID: "CO-1", Day: "2026-01-05"}},
	})
	if strings.Contains(body, "stream-dpp-badge") || !strings.Contains(body, "—") {
		t.Fatalf("a row without a Digital Link shows a dash, got: %s", body)
	}
	if strings.Contains(body, "<a href") {
		t.Fatalf("a row without an instance has an unlinked id, got: %s", body)
	}
	if !strings.Contains(body, ">5 Jan<") {
		t.Fatalf("short day must drop the leading zero, got: %s", body)
	}
}

func TestStreamHistoryRowsLoadMoreKeepsTab(t *testing.T) {
	more := "/my/streams/pv-recovery/?rows=40&tab=history&view=rows"
	body := renderHistoryTemplate(t, "stream_history_rows", StreamHistoryView{
		Rows:     []StreamHistoryRowView{{ID: "L1"}},
		MoreHref: more,
	})
	for _, want := range []string{
		`hx-get="` + strings.ReplaceAll(more, "&", "&amp;") + `"`,
		`hx-target="#stream-dashboard-results"`,
		`hx-push-url="true"`,
		"Load more",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in load more, got: %s", want, body)
		}
	}
	if strings.Contains(renderHistoryTemplate(t, "stream_history_rows", StreamHistoryView{Rows: []StreamHistoryRowView{{ID: "L1"}}}), "stream-history-more") {
		t.Fatal("no load more link without MoreHref")
	}
}

func TestStreamHistoryTotalsTemplateKPIsAndBreakdown(t *testing.T) {
	body := renderHistoryTemplate(t, "stream_history_totals", StreamHistoryView{
		Totals: []StreamMeasureView{{Label: "Netto", Value: "12.0 t"}, {Label: "Resa", Value: "—"}},
		Breakdowns: []StreamMeasureView{{
			Label: "Recuperato", Noun: "materiale",
			Slices: []StreamMeasureSliceView{{Label: "Vetro", Palette: "cyan", Value: "0.6 t", Share: "75%", Width: 75}},
		}, {
			Label:  "Scarto",
			Slices: []StreamMeasureSliceView{{Label: "X", Palette: "fallback", Value: "1 kg", Share: "100%", Width: 100}},
		}},
	})
	for _, want := range []string{
		`class="stream-history-total-label">Netto<`,
		`class="stream-history-total-value">12.0 t<`,
		"Recuperato by materiale",
		`style="--share: 75%"`,
		`class="stream-history-breakdown-share">75%<`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in totals, got: %s", want, body)
		}
	}
	if !strings.Contains(body, "Scarto") || strings.Contains(body, "Scarto by") {
		t.Fatalf("a breakdown with no noun is headed with the measure label alone, got: %s", body)
	}
}
