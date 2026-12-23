package public

import (
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
)

type streamCardView struct {
	Href string
	// SubCategory is empty where the page already says it.
	SubCategory   string
	Name          string
	Description   string
	Facts         streamFactsView
	Organizations []page.OrganizationMark
	// MoreOrganizations is how many logos do not fit; OrganizationNames has every name.
	MoreOrganizations int
	OrganizationNames string
}

// streamFactsView is what the card and the page of a Stream both say about it.
type streamFactsView struct {
	Stages          page.Message
	Organizations   page.Message
	IssuesPassports bool
}

// cardLogos fits one line of the narrowest card.
const cardLogos = 6

func streamCard(p streams.PublicStream, organizations Organizations, locale string) streamCardView {
	marks := organizationMarks(p, organizations)
	var names []string
	for _, mark := range marks {
		names = append(names, mark.Name)
	}
	card := streamCardView{
		Href:              streamPath(p.Slug),
		Name:              p.Names.In(locale),
		Description:       p.Descriptions.In(locale),
		Facts:             streamFacts(p),
		Organizations:     marks,
		OrganizationNames: strings.Join(names, ", "),
	}
	if len(marks) > cardLogos {
		shown := cardLogos - 1
		card.Organizations, card.MoreOrganizations = marks[:shown], len(marks)-shown
	}
	return card
}

func organizationMarks(p streams.PublicStream, organizations Organizations) []page.OrganizationMark {
	var marks []page.OrganizationMark
	for _, slug := range streams.OrganizationsOf(p.Stages) {
		marks = append(marks, organizations.Mark(slug))
	}
	return marks
}

func streamFacts(p streams.PublicStream) streamFactsView {
	return streamFactsView{
		Stages:          page.Count("stream_stages", len(p.Stages)),
		Organizations:   page.Count("stream_organizations", len(streams.OrganizationsOf(p.Stages))),
		IssuesPassports: len(productSources(p)) > 0,
	}
}
