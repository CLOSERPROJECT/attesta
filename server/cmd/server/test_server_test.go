package main

import (
	"net/http"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/router"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

// testServer names the parts a test cares about. The others are made up when the server is
// assembled, and its settings are read from the environment then.
type testServer struct {
	store         taxonomy.Store
	identity      identity.Store
	affiliation   *affiliation.Affiliation
	site          *page.Site
	authorizer    access.Authorizer
	now           func() time.Time
	appDevServer  string
	orgDomains    org.DomainStore
	orgConfigs    org.ConfigStore
	orgLinks      org.LinkStore
	orgDPPs       org.DPPStore
	orgFiles      org.FileStore
	orgChanges    *org.DomainChangeHub
	orgAuthorizer org.Authorizer
	orgHttpPort   org.HttpPort
	streams       *streams.Catalog
}

func testMux(server *testServer) http.Handler {
	return router.New(server.routes()...)
}

func (s *testServer) routes() []router.Route {
	return assemble(s.parts())
}

// parts keeps what it makes up, so that a server assembled twice has the same records.
func (s *testServer) parts() parts {
	s.ensureOrgStores()
	if s.site == nil {
		s.site = pagetest.SiteOf("")
	}
	if s.affiliation == nil {
		s.affiliation = testAffiliation(s, affiliation.NewMemoryStore())
	}
	set := settingsFromEnv()
	set.appDevServer = s.appDevServer
	made := parts{
		settings:   set,
		site:       s.site,
		people:     s.identity,
		members:    s.affiliation,
		categories: taxonomy.New(s.store, page.Languages, s.streams.UsedSubCategories),
		records: orgRecords{
			configs: s.orgConfigs, domains: s.orgDomains, links: s.orgLinks,
			passports: s.orgDPPs, files: s.orgFiles, changes: s.orgChanges,
		},
		streams:  s.streams,
		consoles: s.authorizer,
		tasks:    s.orgAuthorizer,
		effects:  s.orgHttpPort,
		now:      now,
	}
	if made.tasks == nil {
		made.tasks = org.NewCerbosAuthorizer(set.cerbos, http.DefaultClient, now)
	}
	if made.effects == nil {
		made.effects = taskEffects(set.orgHTTP)
	}
	if s.now != nil {
		made.now = func() time.Time { return s.now().UTC() }
	}
	return made
}

func (s *testServer) ensureOrgStores() {
	if s.orgDomains == nil {
		s.orgDomains = org.NewMemoryDomainStore()
	}
	if s.orgConfigs == nil {
		s.orgConfigs = org.NewMemoryConfigStore()
	}
	if s.orgLinks == nil {
		s.orgLinks = org.NewMemoryLinkStore()
	}
	if s.orgDPPs == nil {
		s.orgDPPs = org.NewMemoryDPPStore()
	}
	if s.orgFiles == nil {
		s.orgFiles = org.NewMemoryFileStore()
	}
	if s.orgChanges == nil {
		s.orgChanges = org.NewDomainChangeHub()
	}
	if s.streams == nil {
		s.streams = streams.NewCatalog(s.orgConfigs, streams.NewMemoryRecords())
	}
}

// testAffiliation leaves the clock out when the test has none, as nothing asks for it then.
func testAffiliation(server *testServer, store affiliation.Store) *affiliation.Affiliation {
	return affiliation.New(server.identity, store, &mail.Recorder{}, server.now, platformAdminEmails())
}

// orgAPI lets nobody in: it is for looking at what the API was given.
func (s *testServer) orgAPI() *org.API {
	made := s.parts()
	return orgAPI(made.records, access.Guards{}, made.tasks, made.effects, made.settings)
}
