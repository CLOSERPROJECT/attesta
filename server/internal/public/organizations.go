package public

import (
	"cmp"
	"context"
	"log"
	"net/url"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
)

// Organizations knows the name and the logo of every Organization.
type Organizations struct {
	marks map[string]page.OrganizationMark
}

// loadOrganizations asks the identity store once, so a page should call it once.
// Without an answer the page still works, with slugs for names.
func LoadOrganizations(ctx context.Context, people identity.Store) Organizations {
	orgs, err := people.ListOrganizations(ctx)
	if err != nil {
		log.Printf("organization names: %v", err)
		return Organizations{}
	}
	marks := map[string]page.OrganizationMark{}
	for _, o := range orgs {
		slug := strings.TrimSpace(o.Slug)
		mark := page.OrganizationMark{Name: cmp.Or(strings.TrimSpace(o.Name), slug)}
		if strings.TrimSpace(o.LogoFileID) != "" {
			mark.LogoURL = "/organization/logo/" + url.PathEscape(slug)
		}
		marks[slug] = mark
	}
	return Organizations{marks: marks}
}

func (o Organizations) Mark(slug string) page.OrganizationMark {
	if mark, ok := o.marks[slug]; ok {
		return mark
	}
	return page.OrganizationMark{Name: slug}
}

// StageName tells apart stages that have the same title.
func (o Organizations) StageName(s streams.Stage) string {
	return s.Name() + " (" + o.Mark(s.Scope.Org).Name + ")"
}
