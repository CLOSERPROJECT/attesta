package main

import (
	"bytes"
	"strings"
	"testing"
)

func renderActNowCard(t *testing.T, card StreamActNowCardView) string {
	t.Helper()
	var out bytes.Buffer
	if err := parseTestTemplates(t).ExecuteTemplate(&out, "stream_act_now_card", card); err != nil {
		t.Fatalf("render stream_act_now_card: %v", err)
	}
	return out.String()
}

func TestStreamActNowCardIsOneTimelineLink(t *testing.T) {
	body := renderActNowCard(t, StreamActNowCardView{
		InstanceID: "261102-2", Noun: "Camion", MemberCount: 3, MemberNoun: "Lotti",
		Href:   "/app/pv-recovery/i/261102-2",
		Totals: []StreamMeasureView{{Label: "Netto", Value: "1.8 t"}},
	})
	for _, want := range []string{
		`<a class="stream-act-now-card"`, `href="/app/pv-recovery/i/261102-2"`,
		"Camion", "261102-2", `<span class="stream-act-now-card-total-label">Lotti</span><span class="stream-act-now-card-total-value">3</span>`, "Netto", "1.8 t",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in card, got: %s", want, body)
		}
	}
	if strings.Count(body, "<a ") != 1 {
		t.Fatalf("the card is the only link (no per-Task links), got: %s", body)
	}
	if strings.Contains(body, "Waiting since") || strings.Contains(body, "stream-act-now-card-wait") {
		t.Fatalf("wait time is gone, got: %s", body)
	}

	noLink := renderActNowCard(t, StreamActNowCardView{InstanceID: "T1"})
	if strings.Contains(noLink, "<a ") || !strings.Contains(noLink, `<div class="stream-act-now-card">`) {
		t.Fatalf("a viewer who cannot open the instance gets a plain card, got: %s", noLink)
	}
}

func TestStreamActNowCardChipsProgressForYouCount(t *testing.T) {
	body := renderActNowCard(t, StreamActNowCardView{
		InstanceID: "T1",
		Members: []StreamActNowMemberView{
			{ID: "L1", Status: "done"},
			{ID: "L2", Status: "todo", Progress: "3/4 bancali"},
			{ID: "L3", Status: "active"},
			{ID: "L4", Status: "upcoming"},
		},
		ForYou: []StreamActNowTaskView{{Title: "Pesa", Count: 3}, {Title: "Chiudi", Count: 1}},
	})
	for _, want := range []string{
		`data-member-status="done"`, `data-member-status="todo"`, `data-member-status="active"`, `data-member-status="upcoming"`,
		`aria-label="Done"`, `aria-label="To do"`, `aria-label="Active"`, `aria-label="Upcoming"`,
		">3/4 bancali<",
		"For you", "Pesa", "×3", "Chiudi",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in card, got: %s", want, body)
		}
	}
	if strings.Count(body, "stream-act-now-card-member-progress") != 1 {
		t.Fatalf("progress shows only where a member has it, got: %s", body)
	}
	if strings.Contains(body, "×1") {
		t.Fatalf("a count of one is not printed, got: %s", body)
	}
}

func TestStreamActNowCardLaterForYouMuted(t *testing.T) {
	now := renderActNowCard(t, StreamActNowCardView{InstanceID: "T1", ForYou: []StreamActNowTaskView{{Title: "Pesa", Count: 1}}})
	later := renderActNowCard(t, StreamActNowCardView{InstanceID: "T1", Later: true, ForYou: []StreamActNowTaskView{{Title: "Pesa", Count: 1}}})
	if strings.Contains(now, "foryou--later") || !strings.Contains(later, "stream-act-now-card-foryou--later") {
		t.Fatalf("only a coming-up card mutes For you:\nnow: %s\nlater: %s", now, later)
	}
}

func TestStreamActNowCardLaterIsCompactWithoutMembers(t *testing.T) {
	members := []StreamActNowMemberView{{ID: "L1", Status: "todo"}}
	now := renderActNowCard(t, StreamActNowCardView{InstanceID: "T1", Members: members})
	later := renderActNowCard(t, StreamActNowCardView{InstanceID: "T1", Later: true, Members: members})
	if !strings.Contains(now, "stream-act-now-card-members") || strings.Contains(now, "stream-act-now-card--later") {
		t.Fatalf("a now card renders member chips, got: %s", now)
	}
	if strings.Contains(later, "stream-act-now-card-members") || !strings.Contains(later, "stream-act-now-card--later") {
		t.Fatalf("a later card is compact: no member chips, got: %s", later)
	}
}

func TestStreamActNowCardObserverNoForYou(t *testing.T) {
	body := renderActNowCard(t, StreamActNowCardView{
		InstanceID: "T1", Href: "/admin/streams/org/feragame/pv-recovery/i/T1",
		Members: []StreamActNowMemberView{{ID: "L1", Status: "active"}},
	})
	if strings.Contains(body, "stream-act-now-card-foryou") || strings.Contains(body, "For you") {
		t.Fatalf("an observer card has no For you, got: %s", body)
	}
}
