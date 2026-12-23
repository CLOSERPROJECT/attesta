// Package public is what anybody may read without signing in: the home with the
// published Streams, the page of one Stream, and the Passports at their Digital Links.
package public

import (
	"net/http"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/signing"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

type Pages struct {
	site       *page.Site
	streams    *streams.Catalog
	passports  org.DPPStore
	files      org.PassportFiles
	categories *taxonomy.Taxonomy
	people     identity.Store
	keys       *signing.Keys
	guards     access.Guards
}

func New(site *page.Site, streams *streams.Catalog, passports org.DPPStore, files org.FileStore, categories *taxonomy.Taxonomy, people identity.Store, keys *signing.Keys, guards access.Guards) Pages {
	return Pages{
		site: site, streams: streams, passports: passports,
		files:      org.PassportFiles{Files: files, Passports: passports},
		categories: categories, people: people, keys: keys, guards: guards,
	}
}

func (s Pages) base(r *http.Request, body string) page.Base {
	visitor, err := s.guards.Visitor(r)
	if err != nil {
		return s.site.Base(r, body)
	}
	return s.site.BaseFor(r, visitor.User.Person(), body)
}
