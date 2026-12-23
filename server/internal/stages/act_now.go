package stages

import (
	"unicode"
	"unicode/utf8"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

type actNowView struct {
	Groups   []actNowGroupView
	EmptyKey string
}

// actNowGroupView is the instances that share a standing for the viewer. HeadingKey
// is empty for the one list a viewer with no roles sees.
type actNowGroupView struct {
	HeadingKey string
	Later      bool
	Cards      []actNowCardView
}

// actNowCardView is one open instance card on Act now; the whole card links to the
// instance timeline.
type actNowCardView struct {
	InstanceID  string
	Noun        string
	MemberCount int
	MemberNoun  string
	Totals      []measureView
	Members     []actNowMemberView
	ForYou      []actNowTaskView
	Later       bool
	Href        string
}

// actNowMemberView is one chip: Status is done | todo | upcoming | active, Progress is
// formatted for the viewer and empty when the member has none.
type actNowMemberView struct {
	ID       string
	Status   string
	Progress string
}

type actNowTaskView struct {
	Title string
	Count int
}

func mapActNow(actNow org.ActNow, paths stagePaths, observer bool, locale string) *actNowView {
	out := &actNowView{EmptyKey: "stream_act_now_empty"}
	if observer {
		out.EmptyKey = "stream_act_now_empty_observer"
	}
	for _, group := range actNow.Groups {
		view := actNowGroupView{Later: group.Kind == org.ActNowGroupLater}
		switch group.Kind {
		case org.ActNowGroupNow:
			view.HeadingKey = "stream_act_now_group_now"
		case org.ActNowGroupLater:
			view.HeadingKey = "stream_act_now_group_later"
		}
		for _, card := range group.Cards {
			view.Cards = append(view.Cards, mapActNowCard(card, view.Later, paths, locale))
		}
		out.Groups = append(out.Groups, view)
	}
	return out
}

func mapActNowCard(card org.ActNowCard, later bool, paths stagePaths, locale string) actNowCardView {
	view := actNowCardView{
		InstanceID:  card.InstanceID,
		Noun:        card.Noun,
		MemberCount: card.MemberCount,
		MemberNoun:  upperFirst(card.MemberNoun),
		Totals:      mapMeasureValues(card.Totals, locale),
		Later:       later,
		Href:        paths.Instance(card.InstanceID),
	}
	for _, m := range card.Members {
		member := actNowMemberView{ID: m.ID, Status: string(m.Status)}
		if m.Progress != nil {
			member.Progress = formatProgress(*m.Progress, locale)
		}
		view.Members = append(view.Members, member)
	}
	for _, task := range card.ForYou {
		view.ForYou = append(view.ForYou, actNowTaskView{Title: task.Title, Count: task.Count})
	}
	return view
}

// upperFirst capitalizes the head label; Org Config nouns are lowercase for mid-sentence use.
func upperFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}
