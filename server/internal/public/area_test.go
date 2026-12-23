package public

import (
	"context"
	"net/http"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/router"
	"github.com/CLOSERPROJECT/attesta/server/internal/signing"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

// testArea is the public pages behind the real guards. A test sets what it needs.
type testArea struct {
	identity   identity.Store
	authorizer access.Authorizer
	site       *page.Site
	now        func() time.Time
	store      taxonomy.Store
	orgConfigs org.ConfigStore
	orgDPPs    org.DPPStore
	orgFiles   org.FileStore
	streams    *streams.Catalog
	keys       *signing.Keys
}

func (a *testArea) ensureOrgStores() {
	if a.orgConfigs == nil {
		a.orgConfigs = org.NewMemoryConfigStore()
	}
	if a.orgDPPs == nil {
		a.orgDPPs = org.NewMemoryDPPStore()
	}
	if a.orgFiles == nil {
		a.orgFiles = org.NewMemoryFileStore()
	}
	if a.keys == nil {
		a.keys = new(signing.Keys)
	}
	if a.streams == nil {
		a.streams = streams.NewCatalog(a.orgConfigs, streams.NewMemoryRecords())
	}
}

func (a *testArea) nowUTC() time.Time {
	if a.now == nil {
		return time.Now().UTC()
	}
	return a.now().UTC()
}

// ServeHTTP repeats the public rows of cmd/server, which judges them in its route tests.
func (a *testArea) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.ensureOrgStores()
	members := affiliation.New(a.identity, affiliation.NewMemoryStore(), &mail.Recorder{}, a.nowUTC, nil)
	is := access.New(a.identity, members, a.authorizer, a.nowUTC)
	// No pages of this area change the taxonomy, so nobody asks which categories are in use.
	categories := taxonomy.New(a.store, page.Languages, nil)
	on := New(a.site, a.streams, a.orgDPPs, a.orgFiles, categories, a.identity, a.keys, is)
	a.site.Greet(plainMembers{}, plainMembers{})
	nothingThere := func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }
	router.New(
		is.Anyone("/{$}", on.Home),
		is.Anyone("GET /streams/public", on.StreamList),
		is.Anyone("GET /streams/{key}", on.Stream),
		is.Anyone("GET /streams/{key}/{$}", on.Stream),
		is.Anyone("GET /streams/", nothingThere),
		is.ChecksItself("anyone; what the product went into: only members of the Organization that issued the Passport, and the Platform Admin",
			"/01/", on.Passport),
		is.Anyone("GET,HEAD /01/{gtin}/10/{lot}/21/{serial}/file/{sha256}", on.PassportFile),
		is.Anyone("GET,HEAD /.well-known/did.json", on.DIDDocument),
	).ServeHTTP(w, r)
}

// plainMembers draws the account menu and marks nothing: whose links and marks the menu
// has is not for the public pages to say.
type plainMembers struct{}

func (plainMembers) AccountMenu(identity.User) page.AccountMenu {
	return page.AccountMenu{ShowLogout: true}
}

func (plainMembers) Attention(context.Context, identity.User) (page.Attention, error) {
	return page.Attention{}, nil
}

func (plainMembers) HasWork(context.Context, identity.User) (bool, error) { return false, nil }
