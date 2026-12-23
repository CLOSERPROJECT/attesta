package main

import (
	"html/template"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"

	"github.com/CLOSERPROJECT/attesta/server/internal/stages"
)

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

// OrganizationDialogAutoOpen reports whether an org dialog should reopen after a failed POST.
func (v consoleView) OrganizationDialogAutoOpen(action, slug string) bool {
	if strings.TrimSpace(v.OrganizationDialogAction) != action {
		return false
	}
	switch action {
	case "create":
		return strings.TrimSpace(v.OrganizationError) != ""
	case "invite":
		return strings.TrimSpace(v.InviteError) != "" &&
			slug != "" &&
			strings.TrimSpace(v.OrganizationDialogSlug) == slug
	case "edit", "delete":
		return strings.TrimSpace(v.OrganizationError) != "" &&
			slug != "" &&
			strings.TrimSpace(v.OrganizationDialogSlug) == slug
	default:
		return false
	}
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

type organizationRow struct {
	Name                    string
	Slug                    string
	LogoAttachmentID        string
	OrgAdminEmails          []string
	PendingOrgAdminEmails   []string
	OrgAdminStatus          string
	OrgAdminStatusClassName string
}

// organizationsState is where in the list the admin is, and after a refusal what was
// refused and what was typed.
type organizationsState struct {
	OrganizationError string
	InviteError       string
	DialogAction      string
	OrgSlug           string
	OrgName           string
	InviteEmail       string
	SearchQuery       string
	Page              int
}

func consoleBreadcrumbs(activePanel string) []page.Breadcrumb {
	section := strings.TrimSpace(activePanel)
	return []page.Breadcrumb{
		{Label: page.Say("chrome_dashboard"), Href: page.HomePath},
		{Label: page.Say("chrome_breadcrumb_platform_admin"), Href: page.AdminPath("")},
		{Label: page.Say(sectionLabelKey(section)), Href: sectionPath(section), Current: true},
	}
}

func streamBreadcrumbs(ref, name string) []page.Breadcrumb {
	trail := consoleBreadcrumbs("streams")
	trail[len(trail)-1].Current = false
	return append(trail, page.Breadcrumb{Label: page.Literal(name), Href: streamPath(ref), Current: true})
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
