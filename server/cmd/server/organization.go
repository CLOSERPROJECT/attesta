package main

import (
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

type organizationPages struct {
	site        *page.Site
	people      identity.Store
	affiliation *affiliation.Affiliation
	guards      access.Guards
	now         func() time.Time
}

func newOrganizationPages(site *page.Site, people identity.Store, affiliation *affiliation.Affiliation, guards access.Guards, now func() time.Time) organizationPages {
	return organizationPages{site: site, people: people, affiliation: affiliation, guards: guards, now: now}
}
