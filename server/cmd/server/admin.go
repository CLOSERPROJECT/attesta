package main

import (
	"html/template"
	"net/http"
	"strings"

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

type consoleView struct {
	page.Base
	ActivePanel                string
	CategoriesEditor           categoriesView
	StreamCatalog              stages.CatalogView
	Streams                    streamListView
	Stream                     *streamView
	StreamVanished             *vanishedStreamView
	Breadcrumbs                []page.Breadcrumb
	SearchQuery                string
	CurrentPage                int
	TotalPages                 int
	Pagination                 page.Pagination
	Organizations              []organizationRow
	PendingOrgCreationRequests []page.OrganizationRequestRow
	Confirmation               string
	OrganizationError          string
	OrganizationDialogAction   string
	OrganizationDialogSlug     string
	OrganizationDialogName     string
	InviteError                string
	InviteDialogEmail          string
	Error                      string
}

func (s adminPages) renderConsole(w http.ResponseWriter, r *http.Request, status int, view consoleView) {
	name, data := "platform_admin.html", any(view)
	if page.SwapsConsole(r) {
		name, data = "admin_console", consoleFrame(view)
	}
	if err := s.site.RenderStatus(w, r, status, name, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func adminTemplateFuncs() template.FuncMap {
	return template.FuncMap{"platformAdminConsole": consoleFrame}
}

func consoleFrame(view consoleView) page.Console {
	active := strings.TrimSpace(view.ActivePanel)
	return page.Console{
		ID:            "admin-console",
		NavLabelKey:   "admin_console_nav_aria_platform",
		NavHeadingKey: "admin_console_nav_heading_platform",
		NavItems: []page.ConsoleLink{
			{
				Href:         page.AdminPath("organizations"),
				TitleKey:     "admin_console_nav_organizations",
				Icon:         "icon-building-grid",
				Active:       active == "organizations" || active == "",
				HasAttention: view.HasOrgCreationAttention,
			},
			{
				Href:     page.AdminPath("streams"),
				TitleKey: "admin_console_nav_streams",
				Icon:     "icon-layers-2",
				Active:   active == "streams",
			},
			{
				Href:     page.AdminPath("stages"),
				TitleKey: "admin_console_nav_stages",
				Icon:     "icon-list",
				Active:   active == "stages",
			},
			{
				Href:     page.AdminPath("categories"),
				TitleKey: "admin_console_nav_categories",
				Icon:     "icon-layout-grid",
				Active:   active == "categories",
			},
		},
		MainTemplate: "platform_admin_main",
		MainData:     view,
	}
}

func consoleBreadcrumbs(activePanel string) []page.Breadcrumb {
	section := strings.TrimSpace(activePanel)
	return []page.Breadcrumb{
		{Label: page.Say("chrome_dashboard"), Href: page.HomePath},
		{Label: page.Say("chrome_breadcrumb_platform_admin"), Href: page.AdminPath("")},
		{Label: page.Say(sectionLabelKey(section)), Href: sectionPath(section), Current: true},
	}
}

func sectionLabelKey(activePanel string) string {
	switch strings.TrimSpace(activePanel) {
	case "streams":
		return "admin_console_nav_streams"
	case "stages":
		return "admin_console_nav_stages"
	case "categories":
		return "admin_console_nav_categories"
	default:
		return "admin_console_nav_organizations"
	}
}

func sectionPath(activePanel string) string {
	switch strings.TrimSpace(activePanel) {
	case "streams":
		return page.AdminPath("streams")
	case "stages":
		return page.AdminPath("stages")
	case "categories":
		return page.AdminPath("categories")
	default:
		return page.AdminPath("organizations")
	}
}
