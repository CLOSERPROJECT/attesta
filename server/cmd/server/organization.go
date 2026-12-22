package main

import (
	"html/template"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func organizationTemplateFuncs() template.FuncMap {
	return template.FuncMap{
		"orgAdminConsole":                        orgAdminConsole,
		"orgPendingRowFromInvite":                orgPendingRowFromInvite,
		"rolesPickerFromOrgAdminOptions":         rolesPickerFromOrgAdminOptions,
		"rolePillRowSelectedFromOrgAdminOptions": page.SelectedRolePills,
	}
}

func orgAdminConsole(view OrgAdminView) page.Console {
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

type OrgAdminView struct {
	page.Base
	Breadcrumbs         page.Breadcrumbs
	ActivePanel         string
	Organization        Organization
	OrganizationLogoURL string
	OrganizationError   string
	RoleError           string
	RoleDialogAction    string
	RoleDialogSlug      string
	RoleDialogName      string
	RoleDialogPalette   string
	InviteError         string
	UsersError          string
	Roles               []Role
	RoleRows            []OrgAdminRoleRow
	Users               []OrgAdminUserRow
	Invites             []OrgAdminInviteRow
	PendingJoinRequests []page.JoinRequestRow
	InviteLink          string
	Error               string
}

type OrgAdminErrors struct {
	Organization string
	Role         string
	RoleAction   string
	RoleSlug     string
	RoleName     string
	RolePalette  string
	Invite       string
	Users        string
}

type OrgAdminRoleRow struct {
	Slug         string
	Name         string
	Palette      string
	InUse        bool
	CanDelete    bool
	DeleteReason string
}

type OrgAdminUserRow struct {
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

type OrgAdminInviteRow struct {
	MembershipID   string
	Email          string
	RoleSlugs      []string
	Roles          []page.RoleOption
	CreatedAt      time.Time
	CreatedAtLabel string
	Status         string
}

func (v OrgAdminView) InviteRoleOptions() []page.RoleOption {
	return catalogRoleOptions(v.Roles)
}

// RoleDialogAutoOpen reports whether a role dialog should reopen after a failed POST.
func (v OrgAdminView) RoleDialogAutoOpen(action, slug string) bool {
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

// InviteDialogAutoOpen reports whether the add-user dialog should reopen.
func (v OrgAdminView) InviteDialogAutoOpen() bool {
	return strings.TrimSpace(v.InviteError) != "" || strings.TrimSpace(v.InviteLink) != ""
}

func rolesPickerFromOrgAdminOptions(options []page.RoleOption, requireSelection bool) page.RolesPicker {
	out := make([]page.RoleOption, 0, len(options))
	for _, option := range options {
		if isOrgAdminRoleSlug(option.Slug) {
			continue
		}
		out = append(out, page.RoleOption{
			Slug:     option.Slug,
			Name:     option.Name,
			Palette:  option.Palette,
			Selected: option.Selected,
		})
	}
	return page.RolesPicker{Options: out, RequireSelection: requireSelection}
}

func orgPendingRowFromInvite(row OrgAdminInviteRow) page.PendingRow {
	return page.PendingRow{
		Email:        strings.TrimSpace(row.Email),
		Roles:        page.RolePills(row.Roles, "sm"),
		DateLabelKey: "org_admin_invited_on",
		Date:         strings.TrimSpace(row.CreatedAtLabel),
	}
}

func buildOrgAdminBreadcrumbs(activePanel string) page.Breadcrumbs {
	section := strings.TrimSpace(activePanel)
	return page.Breadcrumbs{Items: []page.Breadcrumb{
		{Label: page.Say("chrome_dashboard"), Href: page.HomePath},
		{Label: page.Say("chrome_breadcrumb_org_admin"), Href: page.OrganizationPath("profile")},
		{Label: page.Say(orgAdminSectionLabelKey(section)), Href: orgAdminSectionHref(section), Current: true},
	}}
}

func orgAdminSectionLabelKey(activePanel string) string {
	switch strings.TrimSpace(activePanel) {
	case "roles":
		return "admin_console_nav_roles"
	case "members":
		return "admin_console_nav_members"
	default:
		return "admin_console_nav_profile"
	}
}

func orgAdminSectionRest(activePanel string) string {
	switch strings.TrimSpace(activePanel) {
	case "roles":
		return "roles"
	case "members":
		return "members"
	default:
		return "profile"
	}
}

func orgAdminSectionHref(activePanel string) string {
	return page.OrganizationPath(orgAdminSectionRest(activePanel))
}
