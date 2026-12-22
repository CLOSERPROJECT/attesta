package main

import (
	"strings"
)

// StreamTaxonomyOptionView is one option in a taxonomy filter select.
type StreamTaxonomyOptionView struct {
	Value    string
	Label    string
	IconURL  string
	Selected bool
}

// BackLinkView is the view model for templates/components/back_link.html.
type BackLinkView struct {
	Href     string
	LabelKey string
}

// BreadcrumbItem is one crumb in templates/components/breadcrumbs.html.
type BreadcrumbItem struct {
	Label   Message
	Href    string
	Current bool // true => last crumb; still a link, with aria-current="page"
}

// BreadcrumbsView is the view model for templates/components/breadcrumbs.html.
type BreadcrumbsView struct {
	Items []BreadcrumbItem
}

// PaginationLink is one page number control in templates/components/pagination.html.
type PaginationLink struct {
	Page      int
	URL       string
	IsCurrent bool
}

// PaginationView is the view model for templates/components/pagination.html.
// Empty HxTarget means plain links (no HTMX attributes). PushURL emits hx-push-url when HTMX is active.
type PaginationView struct {
	AriaLabelKey    string
	Inline          bool
	Links           []PaginationLink
	HasPreviousPage bool
	HasNextPage     bool
	PreviousURL     string
	NextURL         string
	HxTarget        string
	HxSelect        string
	PushURL         bool
}

// paginationLinkAttrsView is the data for templates/components/pagination.html
// define "pagination_link_attrs" (URL + parent PaginationView).
type paginationLinkAttrsView struct {
	URL  string
	View PaginationView
}

func paginationLinkAttrs(url string, view PaginationView) paginationLinkAttrsView {
	return paginationLinkAttrsView{URL: url, View: view}
}

// RolePillView is one palette-colored pill in templates/components/role_pill_row.html.
type RolePillView struct {
	Label   string
	Palette string
}

type RolePillRowView struct {
	Pills []RolePillView
	Size  string // "" (default), "sm" or "lg"
}

// OrgPendingRowView is the view model for templates/components/org_pending_row.html.
// Shared main content for pending join requests and pending invites (list-row-main stack).
type OrgPendingRowView struct {
	Email        string
	Roles        RolePillRowView
	DateLabelKey string
	Date         string
}

// AdminConsoleNavItem is one soft-nav link in templates/components/admin_console.html.
type AdminConsoleNavItem struct {
	Href         string
	TitleKey     string
	Icon         string // template name, e.g. "icon-building-grid"
	Active       bool
	HasAttention bool
}

// AdminConsoleView is the view model for templates/components/admin_console.html.
// MainTemplate is executed via the render func with MainData as the dot.
type AdminConsoleView struct {
	ID            string // default "admin-console" when empty
	NavLabelKey   string
	NavHeadingKey string // label above the soft-nav
	NavItems      []AdminConsoleNavItem
	MainTemplate  string
	MainData      any
}

// RolesPickerOption is one selectable role in templates/components/roles_picker.html.
type RolesPickerOption struct {
	Slug     string
	Name     string
	Palette  string
	Selected bool
}

// RolesPickerView is the view model for templates/components/roles_picker.html.
type RolesPickerView struct {
	Options          []RolesPickerOption
	RequireSelection bool
}

func rolesPicker(options []RolesPickerOption, requireSelection bool) RolesPickerView {
	return RolesPickerView{Options: options, RequireSelection: requireSelection}
}

type PlatformAdminOrgCreationRequestRow struct {
	ID             string
	RequesterEmail string
	ProposedName   string
	ProposedSlug   string
	CreatedAt      string
	CreatedAtISO   string
}

type OrgAdminJoinRequestRow struct {
	ID             string
	RequesterEmail string
	Roles          []RolesPickerOption
	CreatedAt      string
}

func organizationInitials(name string) string {
	runes := []rune(strings.TrimSpace(name))
	if len(runes) == 0 {
		return ""
	}
	if len(runes) == 1 {
		return strings.ToUpper(string(runes))
	}
	return strings.ToUpper(string(runes[:2]))
}

// OrganizationMarkView is a logo, or initials, next to the name.
type OrganizationMarkView struct {
	Name     string
	LogoURL  string
	Initials string
}
