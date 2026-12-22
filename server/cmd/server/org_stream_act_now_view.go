package main

import (
	"unicode"
	"unicode/utf8"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

func mapOrgActNowView(actNow org.ActNow, paths orgStreamPagePaths, observer bool, locale string) *StreamActNowView {
	out := &StreamActNowView{EmptyKey: "stream_act_now_empty"}
	if observer {
		out.EmptyKey = "stream_act_now_empty_observer"
	}
	for _, group := range actNow.Groups {
		view := StreamActNowGroupView{Later: group.Kind == org.ActNowGroupLater}
		switch group.Kind {
		case org.ActNowGroupNow:
			view.HeadingKey = "stream_act_now_group_now"
		case org.ActNowGroupLater:
			view.HeadingKey = "stream_act_now_group_later"
		}
		for _, card := range group.Cards {
			view.Cards = append(view.Cards, mapOrgActNowCard(card, view.Later, paths, locale))
		}
		out.Groups = append(out.Groups, view)
	}
	return out
}

// upperFirst capitalizes the head label; Org Config nouns are lowercase for mid-sentence use.
func upperFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

func mapOrgActNowCard(card org.ActNowCard, later bool, paths orgStreamPagePaths, locale string) StreamActNowCardView {
	view := StreamActNowCardView{
		InstanceID:  card.InstanceID,
		Noun:        card.Noun,
		MemberCount: card.MemberCount,
		MemberNoun:  upperFirst(card.MemberNoun),
		Totals:      mapMeasureValues(card.Totals, locale),
		Later:       later,
	}
	if paths.DetailHref != nil {
		view.Href = paths.DetailHref(card.InstanceID)
	}
	for _, m := range card.Members {
		member := StreamActNowMemberView{ID: m.ID, Status: string(m.Status)}
		if m.Progress != nil {
			member.Progress = formatProgress(*m.Progress, locale)
		}
		view.Members = append(view.Members, member)
	}
	for _, task := range card.ForYou {
		view.ForYou = append(view.ForYou, StreamActNowTaskView{Title: task.Title, Count: task.Count})
	}
	return view
}

// StreamActNowView is the Org present-board Act now section on the stream home page.
type StreamActNowView struct {
	Groups   []StreamActNowGroupView
	EmptyKey string
}

// StreamActNowGroupView is the instances that share a standing for the viewer. HeadingKey
// is empty for the one list a viewer with no roles sees.
type StreamActNowGroupView struct {
	HeadingKey string
	Later      bool
	Cards      []StreamActNowCardView
}

// StreamActNowCardView is one open instance card on Act now; the whole card links to the
// instance timeline when Href is set.
type StreamActNowCardView struct {
	InstanceID  string
	Noun        string
	MemberCount int
	MemberNoun  string
	Totals      []StreamMeasureView
	Members     []StreamActNowMemberView
	ForYou      []StreamActNowTaskView
	Later       bool
	Href        string
}

// StreamActNowMemberView is one chip: Status is done | todo | upcoming | active, Progress is
// formatted for the viewer and empty when the member has none.
type StreamActNowMemberView struct {
	ID       string
	Status   string
	Progress string
}

// StreamActNowTaskView is one For you pill; Count shows only above 1.
type StreamActNowTaskView struct {
	Title string
	Count int
}
