package main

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

type onboardingPages struct {
	site        *page.Site
	people      identity.Store
	affiliation *affiliation.Affiliation
}

func newOnboardingPages(site *page.Site, people identity.Store, affiliation *affiliation.Affiliation) onboardingPages {
	return onboardingPages{site: site, people: people, affiliation: affiliation}
}

// organization answers nil when there is none with this slug.
func (s onboardingPages) organization(ctx context.Context, slug string) (*identity.Org, error) {
	org, err := s.people.GetOrganizationBySlug(ctx, slug)
	if errors.Is(err, identity.ErrNotFound) {
		return nil, nil
	}
	return org, err
}
