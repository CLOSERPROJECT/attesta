package page

import (
	"html/template"
	"strconv"
	"strings"
)

// Breadcrumb is one link of templates/components/breadcrumbs.html. Current marks the page
// itself, which is still a link.
type Breadcrumb struct {
	Label   Message
	Href    string
	Current bool
}

// BackLink is templates/components/back_link.html.
type BackLink struct {
	Href     string
	LabelKey string
}

// Pagination is templates/components/pagination.html. Numbered fills in the pages.
type Pagination struct {
	AriaLabelKey string
	Inline       bool
	HxTarget     string // what the links swap, as a CSS selector; empty: plain links
	PushURL      bool   // a swap changes the address in the browser

	Links           []pageLink
	HasPreviousPage bool
	HasNextPage     bool
	PreviousURL     string
	NextURL         string
}

type pageLink struct {
	Page      int
	URL       string
	IsCurrent bool
}

// Numbered links every page from 1 to total, with href for the address of a page.
func (p Pagination) Numbered(current, total int, href func(number int) string) Pagination {
	total = max(total, 1)
	p.Links = make([]pageLink, 0, total)
	for number := 1; number <= total; number++ {
		p.Links = append(p.Links, pageLink{Page: number, URL: href(number), IsCurrent: number == current})
	}
	p.HasPreviousPage, p.PreviousURL = current > 1, href(max(current-1, 1))
	p.HasNextPage, p.NextURL = current < total, href(min(current+1, total))
	return p
}

// Number reads a page number out of a request; fallback stands in for what is none.
func Number(raw string, fallback int) int {
	number, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || number < 1 {
		return fallback
	}
	return number
}

type paginationLinkAttrsView struct {
	URL  string
	View Pagination
}

func paginationLinkAttrs(url string, view Pagination) paginationLinkAttrsView {
	return paginationLinkAttrsView{URL: url, View: view}
}

// Console is templates/components/admin_console.html: the menu of a console next to the
// template that MainTemplate names.
type Console struct {
	ID            string // default "admin-console" when empty
	NavLabelKey   string
	NavHeadingKey string // label above the menu
	NavItems      []ConsoleLink
	MainTemplate  string
	MainData      any
}

type ConsoleLink struct {
	Href         string
	TitleKey     string
	Icon         string // template name, e.g. "icon-building-grid"
	Active       bool
	HasAttention bool
}

type rolesPickerView struct {
	Options          []RoleOption
	RequireSelection bool
}

func rolesPicker(options []RoleOption, requireSelection bool) rolesPickerView {
	return rolesPickerView{Options: options, RequireSelection: requireSelection}
}

type rolePill struct {
	Label   string
	Palette string
}

type rolePillRow struct {
	Pills []rolePill
	Size  string // "" (default), "sm" or "lg"
}

func rolePills(options []RoleOption, size string) rolePillRow {
	row := rolePillRow{Size: size}
	for _, option := range options {
		label := strings.TrimSpace(option.Name)
		if label == "" {
			label = strings.TrimSpace(option.Slug)
		}
		if label != "" {
			row.Pills = append(row.Pills, rolePill{Label: label, Palette: strings.TrimSpace(option.Palette)})
		}
	}
	return row
}

func selectedRolePills(options []RoleOption, size string) rolePillRow {
	var selected []RoleOption
	for _, option := range options {
		if option.Selected {
			selected = append(selected, option)
		}
	}
	return rolePills(selected, size)
}

// PendingRow is templates/components/org_pending_row.html: a person who asked to join, or
// who is invited.
type PendingRow struct {
	Email        string
	Roles        []RoleOption
	DateLabelKey string
	Date         string
}

func pendingJoinRequest(row JoinRequestRow) PendingRow {
	return PendingRow{
		Email:        strings.TrimSpace(row.RequesterEmail),
		Roles:        row.Roles,
		DateLabelKey: "org_admin_requested_on",
		Date:         strings.TrimSpace(row.CreatedAt),
	}
}

// OrganizationMark is a logo, or initials, next to the name.
type OrganizationMark struct {
	Name    string
	LogoURL string
}

func (m OrganizationMark) Initials() string {
	runes := []rune(strings.TrimSpace(m.Name))
	return strings.ToUpper(string(runes[:min(len(runes), 2)]))
}

func dataAutoOpen(open bool) template.HTMLAttr {
	if !open {
		return ""
	}
	return "data-auto-open"
}
