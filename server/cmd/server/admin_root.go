package main

import (
	"net/http"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/stages"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

type adminPages struct {
	site        *page.Site
	people      identity.Store
	affiliation *affiliation.Affiliation
	categories  *taxonomy.Taxonomy
	streams     *streams.Catalog
	stages      stages.Pages
}

func newAdminPages(site *page.Site, people identity.Store, affiliation *affiliation.Affiliation, categories *taxonomy.Taxonomy, streams *streams.Catalog, stages stages.Pages) adminPages {
	return adminPages{site: site, people: people, affiliation: affiliation, categories: categories, streams: streams, stages: stages}
}

func (s adminPages) Landing(w http.ResponseWriter, r *http.Request, _ access.PlatformAdmin) {
	http.Redirect(w, r, page.AdminPath("organizations"), http.StatusSeeOther)
}
