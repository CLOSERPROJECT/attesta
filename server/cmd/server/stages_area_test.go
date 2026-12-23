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
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

// stagesTestArea is the stage pages behind the real guards. A test sets what it needs.
type stagesTestArea struct {
	identity    identity.Store
	affiliation *affiliation.Affiliation // nil: one that knows of no request and no invite
	authorizer  access.Authorizer
	site        *page.Site
	now         func() time.Time
	store       taxonomy.Store
	orgConfigs  org.ConfigStore
	orgDomains  org.DomainStore
	orgDPPs     org.DPPStore
	orgFiles    org.FileStore
}

func (a *stagesTestArea) ensureOrgStores() {
	if a.orgConfigs == nil {
		a.orgConfigs = org.NewMemoryConfigStore()
	}
	if a.orgDomains == nil {
		a.orgDomains = org.NewMemoryDomainStore()
	}
	if a.orgDPPs == nil {
		a.orgDPPs = org.NewMemoryDPPStore()
	}
	if a.orgFiles == nil {
		a.orgFiles = org.NewMemoryFileStore()
	}
}

func (a *stagesTestArea) nowUTC() time.Time {
	if a.now == nil {
		return time.Now().UTC()
	}
	return a.now().UTC()
}

func (a *stagesTestArea) guards() access.Guards {
	return access.New(a.identity, a.affiliation, a.authorizer, a.nowUTC)
}

func (a *stagesTestArea) pages() stagePages {
	a.ensureOrgStores()
	records := stageRecords{Configs: a.orgConfigs, Domains: a.orgDomains, Passports: a.orgDPPs}
	// No pages of this area change the taxonomy, so nobody asks which categories are in use.
	categories := taxonomy.New(a.store, page.Languages, nil)
	return newStagePages(a.site, records, categories, a.identity, a.affiliation, a.guards(), a.nowUTC)
}

// ServeHTTP repeats the stage rows of cmd/server, which judges them in its route tests.
func (a *stagesTestArea) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if a.affiliation == nil {
		a.affiliation = affiliation.New(a.identity, affiliation.NewMemoryStore(), &mail.Recorder{}, a.now, nil)
	}
	is, on := a.guards(), a.pages()
	if a.site != nil {
		a.site.Greet(quietMembers{}, on)
	}
	ownStage := access.With(is, "members of the Stage's Organization", on.Own)
	rows := router.WithSlash(
		is.Verified("/my", on.Home),
		is.Verified("GET /my/home/your-turn", on.YourTurn),
		is.Verified("GET /my/home/upcoming", on.Upcoming),
		is.Verified("GET /my/home/join-requests", on.JoinRequests),
		router.Only("signed in, email verified; only the Platform Admin gets the requests",
			is.Verified("GET /my/home/org-creation", on.OrgCreationRequests)),

		ownStage("/my/streams/{stage}", on.Stage),
		router.Only("members of the Stage's Organization with a role that starts this work",
			ownStage("POST /my/streams/{stage}/instance/start", on.Start)),
		router.MethodLast(ownStage("GET /my/streams/{stage}/instance/{instance}", on.OpenInstance)),

		is.PlatformAdmin("GET /admin/streams/org/{org}/{stage}", on.ReadOnlyStage),
		is.PlatformAdmin("GET /admin/streams/org/{org}/{stage}/{instance}", on.ReadOnlyInstance),
	)
	rows = append(rows,
		ownStage("/my/streams/{stage}/", func(w http.ResponseWriter, r *http.Request, _ access.Verified, _ Stage) {
			http.NotFound(w, r)
		}),
		is.Verified("/my/", func(w http.ResponseWriter, r *http.Request, _ access.Verified) { http.NotFound(w, r) }),
		is.PlatformAdmin("/admin/streams/", func(w http.ResponseWriter, r *http.Request, _ access.PlatformAdmin) {
			http.NotFound(w, r)
		}),
	)
	router.New(rows...).ServeHTTP(w, r)
}

// quietMembers draws the account menu, where the attention dot sits, and marks nothing:
// the only mark on a page of this area is the one for work in a Stage.
type quietMembers struct{}

func (quietMembers) AccountMenu(identity.User) page.AccountMenu {
	return page.AccountMenu{ShowLogout: true}
}

func (quietMembers) Attention(context.Context, identity.User) (page.Attention, error) {
	return page.Attention{}, nil
}
