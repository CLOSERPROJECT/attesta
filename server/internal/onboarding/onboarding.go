// Package onboarding is for who belongs to no Organization yet: they answer an invitation,
// ask to join an Organization or ask for a new one. Leaving an Organization leads back here.
package onboarding

import (
	"context"
	"errors"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

const (
	joinPath    = page.OnboardingPath + "/join"
	requestPath = page.OnboardingPath + "/request-organization"
)

var backToStart = page.BackLink{Href: page.OnboardingPath, LabelKey: "onboarding_title"}

type Pages struct {
	site        *page.Site
	people      identity.Store
	affiliation *affiliation.Affiliation
}

func New(site *page.Site, people identity.Store, affiliation *affiliation.Affiliation) Pages {
	return Pages{site: site, people: people, affiliation: affiliation}
}

// organization answers nil when there is none with this slug.
func (s Pages) organization(ctx context.Context, slug string) (*identity.Org, error) {
	org, err := s.people.GetOrganizationBySlug(ctx, slug)
	if errors.Is(err, identity.ErrNotFound) {
		return nil, nil
	}
	return org, err
}
