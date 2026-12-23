package stages

import (
	"bytes"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

func renderActNowCard(t *testing.T, card actNowCardView) string {
	t.Helper()
	var out bytes.Buffer
	if err := stageVisitor(t, "en").ExecuteTemplate(&out, "stream_act_now_card", card); err != nil {
		t.Fatalf("render stream_act_now_card: %v", err)
	}
	return out.String()
}

func TestStreamActNowCardIsOneTimelineLink(t *testing.T) {
	body := renderActNowCard(t, actNowCardView{
		InstanceID: "261102-2", Noun: "Camion", MemberCount: 3, MemberNoun: "Lotti",
		Href:   "/app/pv-recovery/i/261102-2",
		Totals: []measureView{{Label: "Netto", Value: "1.8 t"}},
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

	noLink := renderActNowCard(t, actNowCardView{InstanceID: "T1"})
	if strings.Contains(noLink, "<a ") || !strings.Contains(noLink, `<div class="stream-act-now-card">`) {
		t.Fatalf("a viewer who cannot open the instance gets a plain card, got: %s", noLink)
	}
}

func TestStreamActNowCardChipsProgressForYouCount(t *testing.T) {
	body := renderActNowCard(t, actNowCardView{
		InstanceID: "T1",
		Members: []actNowMemberView{
			{ID: "L1", Status: "done"},
			{ID: "L2", Status: "todo", Progress: "3/4 bancali"},
			{ID: "L3", Status: "active"},
			{ID: "L4", Status: "upcoming"},
		},
		ForYou: []actNowTaskView{{Title: "Pesa", Count: 3}, {Title: "Chiudi", Count: 1}},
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
	now := renderActNowCard(t, actNowCardView{InstanceID: "T1", ForYou: []actNowTaskView{{Title: "Pesa", Count: 1}}})
	later := renderActNowCard(t, actNowCardView{InstanceID: "T1", Later: true, ForYou: []actNowTaskView{{Title: "Pesa", Count: 1}}})
	if strings.Contains(now, "foryou--later") || !strings.Contains(later, "stream-act-now-card-foryou--later") {
		t.Fatalf("only a coming-up card mutes For you:\nnow: %s\nlater: %s", now, later)
	}
}

func TestStreamActNowCardLaterIsCompactWithoutMembers(t *testing.T) {
	members := []actNowMemberView{{ID: "L1", Status: "todo"}}
	now := renderActNowCard(t, actNowCardView{InstanceID: "T1", Members: members})
	later := renderActNowCard(t, actNowCardView{InstanceID: "T1", Later: true, Members: members})
	if !strings.Contains(now, "stream-act-now-card-members") || strings.Contains(now, "stream-act-now-card--later") {
		t.Fatalf("a now card renders member chips, got: %s", now)
	}
	if strings.Contains(later, "stream-act-now-card-members") || !strings.Contains(later, "stream-act-now-card--later") {
		t.Fatalf("a later card is compact: no member chips, got: %s", later)
	}
}

func TestStreamActNowCardObserverNoForYou(t *testing.T) {
	body := renderActNowCard(t, actNowCardView{
		InstanceID: "T1", Href: "/admin/streams/org/feragame/pv-recovery/i/T1",
		Members: []actNowMemberView{{ID: "L1", Status: "active"}},
	})
	if strings.Contains(body, "stream-act-now-card-foryou") || strings.Contains(body, "For you") {
		t.Fatalf("an observer card has no For you, got: %s", body)
	}
}

func TestMapOrgActNowViewGroupHeadingsAndEmptyKeys(t *testing.T) {
	paths := memberMode(org.FeragameScope()).Paths
	actNow := org.ActNow{Groups: []org.ActNowGroup{
		{Kind: org.ActNowGroupNow, Cards: []org.ActNowCard{{InstanceID: "T1", Noun: "Camion"}}},
		{Kind: org.ActNowGroupLater, Cards: []org.ActNowCard{{InstanceID: "T2"}}},
	}}
	view := mapActNow(actNow, paths, false, "en")
	if len(view.Groups) != 2 || view.Groups[0].HeadingKey != "stream_act_now_group_now" || view.Groups[0].Later ||
		view.Groups[1].HeadingKey != "stream_act_now_group_later" || !view.Groups[1].Later || !view.Groups[1].Cards[0].Later {
		t.Fatalf("groups = %#v", view.Groups)
	}
	if view.EmptyKey != "stream_act_now_empty" {
		t.Fatalf("empty key = %q", view.EmptyKey)
	}
	if want := org.AppOrgInstancePath("pv-recovery", "T1"); view.Groups[0].Cards[0].Href != want {
		t.Fatalf("card href = %q, want the instance timeline %q", view.Groups[0].Cards[0].Href, want)
	}

	open := mapActNow(org.ActNow{Groups: []org.ActNowGroup{{Kind: org.ActNowGroupOpen, Cards: []org.ActNowCard{{InstanceID: "T1"}}}}},
		readOnlyMode(org.FeragameScope()).Paths, true, "en")
	if open.Groups[0].HeadingKey != "" || open.Groups[0].Later || open.EmptyKey != "stream_act_now_empty_observer" {
		t.Fatalf("observer view = %#v", open)
	}
	if want := readOnlyInstancePath(org.FeragameScope(), "T1"); open.Groups[0].Cards[0].Href != want {
		t.Fatalf("admin card href = %q, want %q", open.Groups[0].Cards[0].Href, want)
	}
}

func TestMapOrgActNowCardMeasuresChipsAndForYou(t *testing.T) {
	card := mapActNowCard(org.ActNowCard{
		InstanceID: "T1", Noun: "Camion", MemberCount: 2, MemberNoun: "lotti",
		Totals: []org.MeasureValue{{Key: "netto", Label: "Netto", Unit: org.MeasureUnitKg, Value: 1750, Defined: true}},
		Members: []org.ActNowMember{
			{ID: "L1", Status: "done"},
			{ID: "L2", Status: "todo", Progress: &org.MeasureProgress{Done: 3, Total: 4, Label: "bancali"}},
		},
		ForYou: []org.ActNowTask{{Title: "Pesa", Count: 2}},
	}, false, memberMode(org.FeragameScope()).Paths, "it")
	if card.MemberNoun != "Lotti" || card.Totals[0].Value != "1,8 t" || card.Members[0].Progress != "" || card.Members[1].Progress != "3/4 bancali" || card.Members[1].Status != "todo" {
		t.Fatalf("card = %#v", card)
	}
	if len(card.ForYou) != 1 || card.ForYou[0].Count != 2 {
		t.Fatalf("for you = %#v", card.ForYou)
	}
}
