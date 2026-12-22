package main

import (
	"html/template"
	"strings"
)

func adminTemplateFuncs() template.FuncMap {
	return template.FuncMap{"platformAdminConsole": platformAdminConsole}
}

func platformAdminConsole(view PlatformAdminView) AdminConsoleView {
	active := strings.TrimSpace(view.ActivePanel)
	return AdminConsoleView{
		ID:            "admin-console",
		NavLabelKey:   "admin_console_nav_aria_platform",
		NavHeadingKey: "admin_console_nav_heading_platform",
		NavItems: []AdminConsoleNavItem{
			{
				Href:         adminPath("organizations"),
				TitleKey:     "admin_console_nav_organizations",
				Icon:         "icon-building-grid",
				Active:       active == "organizations" || active == "",
				HasAttention: view.HasOrgCreationAttention,
			},
			{
				Href:     adminPath("streams"),
				TitleKey: "admin_console_nav_streams",
				Icon:     "icon-layers-2",
				Active:   active == "streams",
			},
			{
				Href:     adminPath("stages"),
				TitleKey: "admin_console_nav_stages",
				Icon:     "icon-list",
				Active:   active == "stages",
			},
			{
				Href:     adminPath("categories"),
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
func (v PlatformAdminView) OrganizationDialogAutoOpen(action, slug string) bool {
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

type PlatformAdminView struct {
	PageBase
	ActivePanel                string
	CategoriesEditor           CategoriesEditorView
	StreamCatalog              StreamTaxonomyCatalogView
	Streams                    AdminStreamsView
	Stream                     *AdminStreamView
	StreamVanished             *AdminStreamVanishedView
	Breadcrumbs                BreadcrumbsView
	Console                    AdminConsoleView
	SearchQuery                string
	CurrentPage                int
	TotalPages                 int
	Pagination                 PaginationView
	Organizations              []PlatformAdminOrganizationRow
	PendingOrgCreationRequests []PlatformAdminOrgCreationRequestRow
	Confirmation               string
	OrganizationError          string
	OrganizationDialogAction   string
	OrganizationDialogSlug     string
	OrganizationDialogName     string
	InviteError                string
	InviteDialogEmail          string
	Error                      string
}

type PlatformAdminOrganizationRow struct {
	Name                    string
	Slug                    string
	LogoAttachmentID        string
	OrgAdminEmails          []string
	PendingOrgAdminEmails   []string
	OrgAdminStatus          string
	OrgAdminStatusClassName string
}

type PlatformAdminErrors struct {
	Organization string
	Invite       string
	DialogAction string
	OrgSlug      string
	OrgName      string
	InviteEmail  string
	SearchQuery  string
	Page         int
}

func buildPlatformAdminBreadcrumbs(activePanel string) BreadcrumbsView {
	section := strings.TrimSpace(activePanel)
	return BreadcrumbsView{Items: []BreadcrumbItem{
		{Label: catalogMessage("chrome_dashboard"), Href: appHomePath},
		{Label: catalogMessage("chrome_breadcrumb_platform_admin"), Href: adminPath("")},
		{Label: catalogMessage(platformAdminSectionLabelKey(section)), Href: platformAdminSectionHref(section), Current: true},
	}}
}

func buildAdminStreamBreadcrumbs(ref, name string) BreadcrumbsView {
	trail := buildPlatformAdminBreadcrumbs("streams")
	trail.Items[len(trail.Items)-1].Current = false
	trail.Items = append(trail.Items, BreadcrumbItem{Label: literalMessage(name), Href: adminStreamPath(ref), Current: true})
	return trail
}

func platformAdminSectionLabelKey(activePanel string) string {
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

func platformAdminSectionHref(activePanel string) string {
	switch strings.TrimSpace(activePanel) {
	case "streams":
		return adminPath("streams")
	case "stages":
		return adminPath("stages")
	case "categories":
		return adminPath("categories")
	default:
		return adminPath("organizations")
	}
}
