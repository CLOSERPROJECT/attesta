package main

import (
	"net/http"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

type publicPages struct {
	site       *page.Site
	streams    *streams.Catalog
	passports  org.DPPStore
	categories *taxonomy.Taxonomy
	people     identity.Store
	guards     access.Guards
}

func newPublicPages(site *page.Site, streams *streams.Catalog, passports org.DPPStore, categories *taxonomy.Taxonomy, people identity.Store, guards access.Guards) publicPages {
	return publicPages{site: site, streams: streams, passports: passports, categories: categories, people: people, guards: guards}
}

func (s publicPages) base(r *http.Request, body string) page.Base {
	visitor, err := s.guards.Visitor(r)
	if err != nil {
		return s.site.Base(r, body)
	}
	return s.site.BaseFor(r, visitor.User.Person(), body)
}
