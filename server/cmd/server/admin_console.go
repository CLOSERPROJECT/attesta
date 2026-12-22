package main

import (
	"html/template"
	"strings"
)

func adminTemplateFuncs() template.FuncMap {
	return template.FuncMap{"platformAdminConsole": platformAdminConsole}
}

func organizationTemplateFuncs() template.FuncMap {
	return template.FuncMap{
		"orgAdminConsole":                        orgAdminConsole,
		"orgPendingRowFromInvite":                orgPendingRowFromInvite,
		"rolesPickerFromOrgAdminOptions":         rolesPickerFromOrgAdminOptions,
		"rolePillRowSelectedFromOrgAdminOptions": rolePillRowSelectedFromOrgAdminOptions,
	}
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
