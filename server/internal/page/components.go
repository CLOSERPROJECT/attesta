package page

import (
	"strings"
)

// BreadcrumbItem is one crumb in templates/components/breadcrumbs.html.
type Breadcrumb struct {
	Label   Message
	Href    string
	Current bool // true => last crumb; still a link, with aria-current="page"
}

// BreadcrumbsView is the view model for templates/components/breadcrumbs.html.
type Breadcrumbs struct {
	Items []Breadcrumb
}

// PaginationLink is one page number control in templates/components/pagination.html.
type PaginationLink struct {
	Page      int
	URL       string
	IsCurrent bool
}

// PaginationView is the view model for templates/components/pagination.html.
// Empty HxTarget means plain links (no HTMX attributes). PushURL emits hx-push-url when HTMX is active.
type Pagination struct {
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
	View Pagination
}

func paginationLinkAttrs(url string, view Pagination) paginationLinkAttrsView {
	return paginationLinkAttrsView{URL: url, View: view}
}

// RolePillView is one palette-colored pill in templates/components/role_pill_row.html.
type RolePill struct {
	Label   string
	Palette string
}

type RolePillRow struct {
	Pills []RolePill
	Size  string // "" (default), "sm" or "lg"
}

// OrgPendingRowView is the view model for templates/components/org_pending_row.html.
// Shared main content for pending join requests and pending invites (list-row-main stack).
type PendingRow struct {
	Email        string
	Roles        RolePillRow
	DateLabelKey string
	Date         string
}

// AdminConsoleNavItem is one soft-nav link in templates/components/admin_console.html.
type ConsoleLink struct {
	Href         string
	TitleKey     string
	Icon         string // template name, e.g. "icon-building-grid"
	Active       bool
	HasAttention bool
}

// AdminConsoleView is the view model for templates/components/admin_console.html.
// MainTemplate is executed via the render func with MainData as the dot.
type Console struct {
	ID            string // default "admin-console" when empty
	NavLabelKey   string
	NavHeadingKey string // label above the soft-nav
	NavItems      []ConsoleLink
	MainTemplate  string
	MainData      any
}

// RolesPickerOption is one selectable role in templates/components/roles_picker.html.
type RoleOption struct {
	Slug     string
	Name     string
	Palette  string
	Selected bool
}

// RolesPickerView is the view model for templates/components/roles_picker.html.
type RolesPicker struct {
	Options          []RoleOption
	RequireSelection bool
}

func rolesPicker(options []RoleOption, requireSelection bool) RolesPicker {
	return RolesPicker{Options: options, RequireSelection: requireSelection}
}

type OrganizationRequestRow struct {
	ID             string
	RequesterEmail string
	ProposedName   string
	ProposedSlug   string
	CreatedAt      string
	CreatedAtISO   string
}

type JoinRequestRow struct {
	ID             string
	RequesterEmail string
	Roles          []RoleOption
	CreatedAt      string
}

func Initials(name string) string {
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
type OrganizationMark struct {
	Name     string
	LogoURL  string
	Initials string
}
