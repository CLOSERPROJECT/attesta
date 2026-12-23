package main

import (
	"html/template"
	"net/http"

	"github.com/CLOSERPROJECT/attesta/server/internal/router"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"

	"github.com/CLOSERPROJECT/attesta/server/internal/account"

	"github.com/CLOSERPROJECT/attesta/server/internal/stages"

	"github.com/CLOSERPROJECT/attesta/server/internal/onboarding"
	"github.com/CLOSERPROJECT/attesta/server/internal/organization"
	"github.com/CLOSERPROJECT/attesta/server/internal/public"
)

// pages is what the route table calls, by area. An area reaches into Server until it
// has a package of its own.
type pages struct {
	site         *page.Site
	public       public.Pages
	account      account.Pages
	stages       stages.Pages
	organization organization.Pages
	onboarding   onboarding.Pages
	admin        adminPages
	app          func(http.ResponseWriter, *http.Request, access.Verified)
	orgAPI       http.Handler
}

type adminPages struct{ *Server }

func (s *Server) newMux() http.Handler {
	return router.New(s.routes()...)
}

func (s *Server) routes() []router.Route {
	return routeTable(s.guards(), pages{
		site: s.site, public: s.publicPages(), account: s.accountPages(), stages: s.stagePages(),
		organization: s.organizationPages(), onboarding: s.onboardingPages(), admin: adminPages{s}, app: s.appSPA, orgAPI: s.orgAPI(),
	})
}

func (s *Server) accountPages() account.Pages {
	return account.New(s.site, s.identity, s.affiliation, s.guards(), s.turnstile, s.nowUTC)
}

func (s *Server) organizationPages() organization.Pages {
	return organization.New(s.site, s.identity, s.affiliation, s.guards(), s.nowUTC)
}

func (s *Server) onboardingPages() onboarding.Pages {
	return onboarding.New(s.site, s.identity, s.affiliation)
}

func (s *Server) publicPages() public.Pages {
	s.ensureOrgStores()
	return public.New(s.site, s.streams, s.orgDPPs, s.categories(), s.identity, s.guards())
}

func (s *Server) stagePages() stages.Pages {
	s.ensureOrgStores()
	records := stages.Records{Configs: s.orgConfigs, Domains: s.orgDomains, Passports: s.orgDPPs}
	return stages.New(s.site, records, s.categories(), s.identity, s.affiliation, s.guards(), s.nowUTC)
}

func (s *Server) guards() access.Guards {
	return access.New(s.identity, s.affiliation, s.authorizer, s.nowUTC)
}

// greeting is who the site asks about a visitor.
func (s *Server) greeting() (page.Members, page.Worklist) {
	return s.accountPages(), s.stagePages()
}

func areaTemplateFuncs() []template.FuncMap {
	return []template.FuncMap{stages.TemplateFuncs(), organization.TemplateFuncs(), adminTemplateFuncs()}
}
