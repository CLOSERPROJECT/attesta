// Package organization is the console where the Org admins look after their Organization:
// its profile, its roles and its members. It also serves the logo of any Organization.
package organization

import (
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

type Pages struct {
	site        *page.Site
	people      identity.Store
	affiliation *affiliation.Affiliation
	guards      access.Guards
	now         func() time.Time
}

func New(site *page.Site, people identity.Store, affiliation *affiliation.Affiliation, guards access.Guards, now func() time.Time) Pages {
	return Pages{site: site, people: people, affiliation: affiliation, guards: guards, now: now}
}
