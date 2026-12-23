package main

import (
	"cmp"
	"context"
	"log"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

const organizationsPerPage = 12

func organizationPageCount(organizations int) int {
	return max((organizations+organizationsPerPage-1)/organizationsPerPage, 1)
}

func searchAndPage(r *http.Request) (string, int) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	shownPage := page.Number(r.URL.Query().Get("page"), 1)
	if r.Method == http.MethodPost {
		if value := strings.TrimSpace(r.FormValue("q")); value != "" || query == "" {
			query = value
		}
		shownPage = page.Number(r.FormValue("page"), shownPage)
	}
	return query, shownPage
}

func organizationsPath(query string, shownPage int) string {
	values := url.Values{}
	if trimmedQuery := strings.TrimSpace(query); trimmedQuery != "" {
		values.Set("q", trimmedQuery)
	}
	if shownPage > 1 {
		values.Set("page", strconv.Itoa(shownPage))
	}
	base := page.AdminPath("organizations")
	if encoded := values.Encode(); encoded != "" {
		return base + "?" + encoded
	}
	return base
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

func (s adminPages) renderOrganizations(w http.ResponseWriter, r *http.Request, user *access.User, confirmation string, state organizationsState) {
	s.renderConsole(w, r, http.StatusOK, s.organizationsView(r, user, confirmation, state))
}

func (s adminPages) renderOrganizationResults(w http.ResponseWriter, r *http.Request, user *access.User, confirmation string, state organizationsState) {
	view := s.organizationsView(r, user, confirmation, state)
	if err := s.site.Render(w, r, "platform_admin_results", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s adminPages) organizationsView(r *http.Request, user *access.User, confirmation string, state organizationsState) consoleView {
	state.OrganizationError = strings.TrimSpace(state.OrganizationError)
	state.InviteError = strings.TrimSpace(state.InviteError)
	state.DialogAction = strings.TrimSpace(state.DialogAction)
	state.OrgSlug = strings.TrimSpace(state.OrgSlug)
	state.OrgName = strings.TrimSpace(state.OrgName)
	state.InviteEmail = strings.TrimSpace(state.InviteEmail)
	state.SearchQuery = strings.TrimSpace(state.SearchQuery)

	list := func(number int) identity.OrgPage {
		found, err := s.people.ListOrganizationsPage(context.Background(), identity.OrgListOptions{
			Search: state.SearchQuery,
			Limit:  organizationsPerPage,
			Offset: (number - 1) * organizationsPerPage,
		})
		if err != nil {
			log.Printf("failed to list platform organizations page: %v", err)
			return identity.OrgPage{}
		}
		return found
	}
	requestedPage := max(state.Page, 1)
	orgPage := list(requestedPage)
	currentPage := min(requestedPage, organizationPageCount(orgPage.Total))
	if currentPage != requestedPage {
		orgPage = list(currentPage)
	}
	totalPages := organizationPageCount(orgPage.Total)
	rows := organizationRows(context.Background(), orgPage.Organizations, s.people)
	requests, err := s.affiliation.OrganizationCreationRequests(context.Background())
	if err != nil {
		log.Printf("failed to list pending organization creation requests: %v", err)
		requests = nil // a cursor that breaks gives the ones before it
	}
	return consoleView{
		Base:        s.site.BaseFor(r, user.Person(), "platform_admin_body"),
		ActivePanel: "organizations",
		Breadcrumbs: consoleBreadcrumbs("organizations"),
		SearchQuery: state.SearchQuery,
		CurrentPage: currentPage,
		TotalPages:  totalPages,
		Pagination: page.Pagination{
			AriaLabelKey: "platform_admin_pagination_aria", HxTarget: "#platform-admin-results", PushURL: true,
		}.Numbered(currentPage, totalPages, func(number int) string { return organizationsPath(state.SearchQuery, number) }),
		Organizations:              rows,
		PendingOrgCreationRequests: page.OrganizationRequestRows(requests),
		Confirmation:               s.confirmation(r, confirmation),
		OrganizationError:          state.OrganizationError,
		OrganizationDialogAction:   state.DialogAction,
		OrganizationDialogSlug:     state.OrgSlug,
		OrganizationDialogName:     state.OrgName,
		InviteError:                state.InviteError,
		InviteDialogEmail:          state.InviteEmail,
		Error:                      cmp.Or(state.OrganizationError, state.InviteError),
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

type organizationRow struct {
	Name                    string
	Slug                    string
	LogoAttachmentID        string
	OrgAdminEmails          []string
	PendingOrgAdminEmails   []string
	OrgAdminStatus          string
	OrgAdminStatusClassName string
}

func organizationRows(ctx context.Context, organizations []identity.Org, idp identity.Store) []organizationRow {
	rows := make([]organizationRow, len(organizations))
	var wg sync.WaitGroup
	for i, organization := range organizations {
		wg.Add(1)
		go func(i int, organization identity.Org) {
			defer wg.Done()
			row := organizationRow{
				Name:             organization.Name,
				Slug:             organization.Slug,
				LogoAttachmentID: strings.TrimSpace(organization.LogoFileID),
			}
			if strings.TrimSpace(organization.ID) != "" || strings.TrimSpace(organization.Slug) != "" {
				memberships, err := idp.ListOrganizationMembershipsLite(ctx, organization)
				if err != nil {
					log.Printf("failed to list organization memberships for %s: %v", organization.Slug, err)
				} else {
					row.OrgAdminEmails, row.PendingOrgAdminEmails = orgAdminEmails(memberships)
				}
			}
			row.OrgAdminStatus, row.OrgAdminStatusClassName = orgAdminStatus(row.OrgAdminEmails, row.PendingOrgAdminEmails)
			rows[i] = row
		}(i, organization)
	}
	wg.Wait()
	return rows
}

func orgAdminEmails(memberships []identity.Membership) ([]string, []string) {
	accepted := map[string]struct{}{}
	pending := map[string]struct{}{}
	for _, membership := range memberships {
		if !membership.IsOrgAdmin || identity.IsPlatformAdmin(membership.Email) {
			continue
		}
		email := strings.TrimSpace(membership.Email)
		if email == "" {
			continue
		}
		if membership.Confirmed {
			accepted[email] = struct{}{}
			continue
		}
		pending[email] = struct{}{}
	}
	return slices.Sorted(maps.Keys(accepted)), slices.Sorted(maps.Keys(pending))
}

func orgAdminStatus(accepted []string, pending []string) (string, string) {
	switch {
	case len(accepted) > 0:
		return "pa_status_org_admin_accepted", "accepted"
	case len(pending) > 0:
		return "pa_status_org_admin_pending", "pending"
	default:
		return "pa_status_org_admin_missing", "missing"
	}
}
