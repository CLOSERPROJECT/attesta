package main

import (
	"html/template"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func organizationTemplateFuncs() template.FuncMap {
	return template.FuncMap{
		"orgAdminConsole":         consoleFrame,
		"orgPendingRowFromInvite": orgPendingRowFromInvite,
	}
}

func consoleFrame(view consoleView) page.Console {
	active := strings.TrimSpace(view.ActivePanel)
	if active == "" {
		active = "profile"
	}
	return page.Console{
		ID:            "admin-console",
		NavLabelKey:   "admin_console_nav_aria_org",
		NavHeadingKey: "admin_console_nav_heading_org",
		NavItems: []page.ConsoleLink{
			{
				Href:     page.OrganizationPath("profile"),
				TitleKey: "admin_console_nav_profile",
				Icon:     "icon-building-grid",
				Active:   active == "profile",
			},
			{
				Href:     page.OrganizationPath("roles"),
				TitleKey: "admin_console_nav_roles",
				Icon:     "icon-settings",
				Active:   active == "roles",
			},
			{
				Href:         page.OrganizationPath("members"),
				TitleKey:     "admin_console_nav_members",
				Icon:         "icon-users-group",
				Active:       active == "members",
				HasAttention: view.HasJoinRequestAttention,
			},
		},
		MainTemplate: "org_admin_main",
		MainData:     view,
	}
}

type consoleView struct {
	page.Base
	Breadcrumbs         []page.Breadcrumb
	ActivePanel         string
	Organization        identity.Org
	OrganizationLogoURL string
	OrganizationError   string
	RoleError           string
	RoleDialogAction    string
	RoleDialogSlug      string
	RoleDialogName      string
	RoleDialogPalette   string
	InviteError         string
	UsersError          string
	Roles               []identity.Role
	RoleRows            []roleRow
	Users               []memberRow
	Invites             []inviteRow
	PendingJoinRequests []page.JoinRequestRow
	Error               string
}

type consoleErrors struct {
	Organization string
	Role         string
	RoleAction   string
	RoleSlug     string
	RoleName     string
	RolePalette  string
	Invite       string
	Users        string
}

type roleRow struct {
	Slug         string
	Name         string
	Palette      string
	InUse        bool
	CanDelete    bool
	DeleteReason string
}

type memberRow struct {
	UserID                 string
	Email                  string
	Status                 string
	Activated              bool
	IsOrgAdmin             bool
	IsSelf                 bool
	OrgAdminStandingLocked bool
	CanDelete              bool
	DeleteReason           string
	RoleOptions            []page.RoleOption
}

type inviteRow struct {
	MembershipID   string
	Email          string
	RoleSlugs      []string
	Roles          []page.RoleOption
	CreatedAt      time.Time
	CreatedAtLabel string
	Status         string
}

func (v consoleView) InviteRoleOptions() []page.RoleOption {
	return page.RoleOptions(v.Roles)
}

func (v consoleView) RoleDialogAutoOpen(action, slug string) bool {
	if strings.TrimSpace(v.RoleError) == "" {
		return false
	}
	if strings.TrimSpace(v.RoleDialogAction) != action {
		return false
	}
	if action == "create" {
		return true
	}
	return slug != "" && strings.TrimSpace(v.RoleDialogSlug) == slug
}

func (v consoleView) InviteDialogAutoOpen() bool {
	return strings.TrimSpace(v.InviteError) != ""
}

func orgPendingRowFromInvite(row inviteRow) page.PendingRow {
	return page.PendingRow{
		Email:        strings.TrimSpace(row.Email),
		Roles:        row.Roles,
		DateLabelKey: "org_admin_invited_on",
		Date:         strings.TrimSpace(row.CreatedAtLabel),
	}
}

func consoleBreadcrumbs(activePanel string) []page.Breadcrumb {
	section := strings.TrimSpace(activePanel)
	return []page.Breadcrumb{
		{Label: page.Say("chrome_dashboard"), Href: page.HomePath},
		{Label: page.Say("chrome_breadcrumb_org_admin"), Href: page.OrganizationPath("profile")},
		{Label: page.Say(sectionLabelKey(section)), Href: sectionPath(section), Current: true},
	}
}

func sectionLabelKey(activePanel string) string {
	switch strings.TrimSpace(activePanel) {
	case "roles":
		return "admin_console_nav_roles"
	case "members":
		return "admin_console_nav_members"
	default:
		return "admin_console_nav_profile"
	}
}

func sectionPath(activePanel string) string {
	switch panel := strings.TrimSpace(activePanel); panel {
	case "roles", "members":
		return page.OrganizationPath(panel)
	default:
		return page.OrganizationPath("profile")
	}
}
