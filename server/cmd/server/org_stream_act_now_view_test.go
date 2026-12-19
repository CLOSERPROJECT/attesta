package main

import (
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

func TestMapOrgActNowViewGroupHeadingsAndEmptyKeys(t *testing.T) {
	paths := appOrgStreamPageMode("pv-recovery", "/my/streams/pv-recovery").Paths
	actNow := org.ActNow{Groups: []org.ActNowGroup{
		{Kind: org.ActNowGroupNow, Cards: []org.ActNowCard{{InstanceID: "T1", Noun: "Camion"}}},
		{Kind: org.ActNowGroupLater, Cards: []org.ActNowCard{{InstanceID: "T2"}}},
	}}
	view := mapOrgActNowView(actNow, paths, false, "en")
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

	open := mapOrgActNowView(org.ActNow{Groups: []org.ActNowGroup{{Kind: org.ActNowGroupOpen, Cards: []org.ActNowCard{{InstanceID: "T1"}}}}},
		adminOrgStreamPageMode("feragame", "pv-recovery", "/admin/streams/org/feragame/pv-recovery").Paths, true, "en")
	if open.Groups[0].HeadingKey != "" || open.Groups[0].Later || open.EmptyKey != "stream_act_now_empty_observer" {
		t.Fatalf("observer view = %#v", open)
	}
	if want := adminOrgStreamInstancePath("feragame", "pv-recovery", "T1"); open.Groups[0].Cards[0].Href != want {
		t.Fatalf("admin card href = %q, want %q", open.Groups[0].Cards[0].Href, want)
	}
}

func TestMapOrgActNowViewNilDetailHrefOmitsLink(t *testing.T) {
	act := mapOrgActNowView(org.ActNow{Groups: []org.ActNowGroup{
		{Kind: org.ActNowGroupNow, Cards: []org.ActNowCard{{InstanceID: "inst-1", Noun: "Truck"}}},
	}}, orgStreamPagePaths{}, false, "en")
	if got := act.Groups[0].Cards[0].Href; got != "" {
		t.Fatalf("nil DetailHref must omit the card link, got %q", got)
	}
}

func TestMapOrgActNowCardMeasuresChipsAndForYou(t *testing.T) {
	card := mapOrgActNowCard(org.ActNowCard{
		InstanceID: "T1", Noun: "Camion", MemberCount: 2, MemberNoun: "lotti",
		Totals: []org.MeasureValue{{Key: "netto", Label: "Netto", Unit: org.MeasureUnitKg, Value: 1750, Defined: true}},
		Members: []org.ActNowMember{
			{ID: "L1", Status: "done"},
			{ID: "L2", Status: "todo", Progress: &org.MeasureProgress{Done: 3, Total: 4, Label: "bancali"}},
		},
		ForYou: []org.ActNowTask{{Title: "Pesa", Count: 2}},
	}, false, orgStreamPagePaths{}, "it")
	if card.MemberNoun != "Lotti" || card.Totals[0].Value != "1,8 t" || card.Members[0].Progress != "" || card.Members[1].Progress != "3/4 bancali" || card.Members[1].Status != "todo" {
		t.Fatalf("card = %#v", card)
	}
	if len(card.ForYou) != 1 || card.ForYou[0].Count != 2 {
		t.Fatalf("for you = %#v", card.ForYou)
	}
}
