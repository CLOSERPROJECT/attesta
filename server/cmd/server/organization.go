package main

import (
	"html/template"
	"strings"
	"time"
)

func organizationTemplateFuncs() template.FuncMap {
	return template.FuncMap{
		"orgAdminConsole":                        orgAdminConsole,
		"orgPendingRowFromInvite":                orgPendingRowFromInvite,
		"rolesPickerFromOrgAdminOptions":         rolesPickerFromOrgAdminOptions,
		"rolePillRowSelectedFromOrgAdminOptions": rolePillRowSelectedFromOrgAdminOptions,
	}
}

func orgAdminConsole(view OrgAdminView) AdminConsoleView {
	active := strings.TrimSpace(view.ActivePanel)
	if active == "" {
		active = "profile"
	}
	return AdminConsoleView{
		ID:            "admin-console",
		NavLabelKey:   "admin_console_nav_aria_org",
		NavHeadingKey: "admin_console_nav_heading_org",
		NavItems: []AdminConsoleNavItem{
			{
				Href:     organizationPath("profile"),
				TitleKey: "admin_console_nav_profile",
				Icon:     "icon-building-grid",
				Active:   active == "profile",
			},
			{
				Href:     organizationPath("roles"),
				TitleKey: "admin_console_nav_roles",
				Icon:     "icon-settings",
				Active:   active == "roles",
			},
			{
				Href:         organizationPath("members"),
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
	PageBase
	Breadcrumbs         BreadcrumbsView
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
	PendingJoinRequests []OrgAdminJoinRequestRow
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
	RoleOptions            []RolesPickerOption
}

type OrgAdminInviteRow struct {
	MembershipID   string
	Email          string
	RoleSlugs      []string
	Roles          []RolesPickerOption
	CreatedAt      time.Time
	CreatedAtLabel string
	Status         string
}

func (v OrgAdminView) InviteRoleOptions() []RolesPickerOption {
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

func rolesPickerFromOrgAdminOptions(options []RolesPickerOption, requireSelection bool) RolesPickerView {
	out := make([]RolesPickerOption, 0, len(options))
	for _, option := range options {
		if isOrgAdminRoleSlug(option.Slug) {
			continue
		}
		out = append(out, RolesPickerOption{
			Slug:     option.Slug,
			Name:     option.Name,
			Palette:  option.Palette,
			Selected: option.Selected,
		})
	}
	return RolesPickerView{Options: out, RequireSelection: requireSelection}
}

func orgPendingRowFromInvite(row OrgAdminInviteRow) OrgPendingRowView {
	return OrgPendingRowView{
		Email:        strings.TrimSpace(row.Email),
		Roles:        rolePillRowFromOrgAdminOptions(row.Roles, "sm"),
		DateLabelKey: "org_admin_invited_on",
		Date:         strings.TrimSpace(row.CreatedAtLabel),
	}
}

func buildOrgAdminBreadcrumbs(activePanel string) BreadcrumbsView {
	section := strings.TrimSpace(activePanel)
	return BreadcrumbsView{Items: []BreadcrumbItem{
		{Label: catalogMessage("chrome_dashboard"), Href: appHomePath},
		{Label: catalogMessage("chrome_breadcrumb_org_admin"), Href: organizationPath("profile")},
		{Label: catalogMessage(orgAdminSectionLabelKey(section)), Href: orgAdminSectionHref(section), Current: true},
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
	return organizationPath(orgAdminSectionRest(activePanel))
}
