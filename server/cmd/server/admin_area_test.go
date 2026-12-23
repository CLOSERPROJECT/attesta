package main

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
	"github.com/CLOSERPROJECT/attesta/server/internal/stages"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

// adminTestArea is the Platform Admin console behind the real guards. A test sets what it
// needs.
type adminTestArea struct {
	identity    identity.Store
	affiliation *affiliation.Affiliation // nil: one that knows of no request and no invite
	authorizer  access.Authorizer
	site        *page.Site
	now         func() time.Time
	store       taxonomy.Store
	streams     *streams.Catalog
	orgConfigs  org.ConfigStore
	orgDomains  org.DomainStore
	orgDPPs     org.DPPStore
}

func (a *adminTestArea) ensureOrgStores() {
	if a.orgConfigs == nil {
		a.orgConfigs = org.NewMemoryConfigStore()
	}
	if a.orgDomains == nil {
		a.orgDomains = org.NewMemoryDomainStore()
	}
	if a.orgDPPs == nil {
		a.orgDPPs = org.NewMemoryDPPStore()
	}
	if a.streams == nil {
		a.streams = streams.NewCatalog(a.orgConfigs, streams.NewMemoryRecords())
	}
}

func (a *adminTestArea) nowUTC() time.Time {
	if a.now == nil {
		return time.Now().UTC()
	}
	return a.now().UTC()
}

func (a *adminTestArea) members() *affiliation.Affiliation {
	if a.affiliation == nil {
		a.affiliation = consoleAffiliation(a, affiliation.NewMemoryStore())
	}
	return a.affiliation
}

func consoleAffiliation(a *adminTestArea, requests affiliation.Store) *affiliation.Affiliation {
	var platformAdmins []string
	if email, _, ok := identity.PlatformAdmin(); ok {
		platformAdmins = []string{email}
	}
	return affiliation.New(a.identity, requests, &mail.Recorder{}, a.now, platformAdmins)
}

func (a *adminTestArea) guards() access.Guards {
	return access.New(a.identity, a.members(), a.authorizer, a.nowUTC)
}

func (a *adminTestArea) categories() *taxonomy.Taxonomy {
	return taxonomy.New(a.store, page.Languages, func(ctx context.Context) (map[streams.SubCategory]streams.Use, error) {
		a.ensureOrgStores()
		return a.streams.UsedSubCategories(ctx)
	})
}

func (a *adminTestArea) pages() adminPages {
	a.ensureOrgStores()
	records := stages.Records{Configs: a.orgConfigs, Domains: a.orgDomains, Passports: a.orgDPPs}
	stagePages := stages.New(a.site, records, a.categories(), a.identity, a.members(), a.guards(), a.nowUTC)
	return newAdminPages(a.site, a.identity, a.members(), a.categories(), a.streams, stagePages)
}

// ServeHTTP repeats the console's rows of cmd/server, which judges them in its route tests.
func (a *adminTestArea) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	is, on := a.guards(), a.pages()
	if a.site != nil {
		a.site.Greet(unmarkedMembers{}, unmarkedMembers{})
	}
	nothingToRun := func(w http.ResponseWriter, r *http.Request, _ access.PlatformAdmin) { http.NotFound(w, r) }
	rows := router.WithSlash(
		is.PlatformAdmin("GET /admin", on.Landing),
		is.PlatformAdmin("GET /admin/organizations", on.Organizations),
		is.PlatformAdmin("POST /admin/organizations", on.ChangeOrganizations),
		is.PlatformAdmin("GET /admin/streams/calculated/{stream}", on.Stream),
		is.PlatformAdmin("POST /admin/streams/calculated/{stream}", on.ChangeStream),
		is.PlatformAdmin("POST /admin/categories/{category}/subcategories", on.ChangeSubcategories),
	)
	rows = append(rows,
		is.PlatformAdmin("GET /admin/stages", on.Stages),
		is.PlatformAdmin("GET /admin/streams", on.Streams),
		is.PlatformAdmin("GET /admin/categories", on.Categories),
		is.PlatformAdmin("POST /admin/categories", on.ChangeCategories),

		is.PlatformAdmin("/admin/organizations/", nothingToRun),
		is.PlatformAdmin("/admin/organizations/logo", nothingToRun),
		is.PlatformAdmin("/admin/streams/", nothingToRun),
		is.PlatformAdmin("/admin/categories/", nothingToRun),
	)
	router.New(rows...).ServeHTTP(w, r)
}

// unmarkedMembers draws the account menu and marks nothing: whose links and marks the menu
// has is not for the console to say.
type unmarkedMembers struct{}

func (unmarkedMembers) AccountMenu(identity.User) page.AccountMenu {
	return page.AccountMenu{ShowLogout: true}
}

func (unmarkedMembers) Attention(context.Context, identity.User) (page.Attention, error) {
	return page.Attention{}, nil
}

func (unmarkedMembers) HasWork(context.Context, identity.User) (bool, error) { return false, nil }
