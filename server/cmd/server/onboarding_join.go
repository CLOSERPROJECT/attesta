package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

const joinPageSize = 12

type joinView struct {
	page.Base
	BackLink         page.BackLink
	ErrorKey         string
	SearchQuery      string
	Results          []joinResult
	HasSearched      bool
	SelectedOrgSlug  string
	SelectedOrgName  string
	SelectedOrgRoles []page.RoleOption
	CurrentPage      int
	TotalPages       int
	Pagination       page.Pagination
}

type joinResult struct {
	Slug       string
	Name       string
	LogoURL    string
	DialogHref string
}

func (s onboardingPages) JoinForm(w http.ResponseWriter, r *http.Request, visitor access.Verified) {
	query := r.URL.Query()
	search, number := strings.TrimSpace(query.Get("q")), page.Number(query.Get("page"), 1)
	if page.Swaps(r, "join-org-dialog-body") {
		s.renderJoinDialog(w, r, strings.TrimSpace(query.Get("org")), search, number)
		return
	}
	s.renderJoin(w, r, visitor.User, "", "", search, number)
}

func (s onboardingPages) Join(w http.ResponseWriter, r *http.Request, visitor access.Verified) {
	if err := r.ParseForm(); err != nil {
		page.Fail(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse join request form")
		return
	}
	orgSlug := strings.TrimSpace(r.FormValue("org_slug"))
	err := s.affiliation.RequestToJoin(r.Context(), access.ForAffiliation(visitor.User), orgSlug, page.PickedRoles(r.Form))
	if err != nil {
		s.renderJoin(w, r, visitor.User, joinErrorKey(err), orgSlug, strings.TrimSpace(r.FormValue("q")), page.Number(r.FormValue("page"), 1))
		return
	}
	http.Redirect(w, r, page.OnboardingPath, http.StatusSeeOther)
}

func joinErrorKey(err error) string {
	switch {
	case errors.Is(err, affiliation.ErrAlreadyAffiliated):
		return "onboarding_error_already_affiliated"
	case errors.Is(err, affiliation.ErrPendingExists):
		return "onboarding_error_pending_exists"
	case errors.Is(err, affiliation.ErrNotFound):
		return "onboarding_error_org_not_found"
	case errors.Is(err, affiliation.ErrInvalidRoles):
		return "onboarding_error_invalid_roles"
	default:
		return "onboarding_error_join_default"
	}
}

func (s onboardingPages) renderJoin(w http.ResponseWriter, r *http.Request, user *access.User, errorKey, orgSlug, search string, number int) {
	found, number, err := s.searchOrganizations(r.Context(), search, number)
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to search organizations", err, "failed to search organizations for join onboarding")
		return
	}
	total := joinPageCount(found.Total)
	view := joinView{
		Base:        s.site.BaseFor(r, user.Person(), "onboarding_join_body"),
		BackLink:    backToStart,
		ErrorKey:    errorKey,
		SearchQuery: search,
		HasSearched: true,
		CurrentPage: number,
		TotalPages:  total,
		Pagination: page.Pagination{
			AriaLabelKey: "onboarding_join_pagination_aria", HxTarget: "#onboarding-join-results", PushURL: true,
		}.Numbered(number, total, func(number int) string { return joinHref("", search, number) }),
	}
	for _, org := range found.Organizations {
		view.Results = append(view.Results, newJoinResult(org, search, number))
	}
	if orgSlug != "" {
		if err := s.choose(r.Context(), &view, orgSlug); err != nil {
			page.Fail(w, r, http.StatusInternalServerError, "failed to load organization", err, "failed to load organization %s for join onboarding", orgSlug)
			return
		}
	}

	template := "onboarding_join.html"
	if page.Swaps(r, "onboarding-join-results") {
		template = "onboarding_join_results"
	}
	if err := s.site.Render(w, r, template, view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s onboardingPages) renderJoinDialog(w http.ResponseWriter, r *http.Request, orgSlug, search string, number int) {
	view := joinView{SearchQuery: search, CurrentPage: number}
	if err := s.choose(r.Context(), &view, orgSlug); err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load organization", err, "failed to load organization %s for join onboarding dialog", orgSlug)
		return
	}
	if err := s.site.Render(w, r, "onboarding_join_dialog", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// choose offers the roles of one Organization. An error the view has already matters more
// than that the Organization is not there.
func (s onboardingPages) choose(ctx context.Context, view *joinView, orgSlug string) error {
	var org *identity.Org
	if orgSlug != "" {
		var err error
		if org, err = s.organization(ctx, orgSlug); err != nil {
			return err
		}
	}
	if org == nil {
		if view.ErrorKey == "" {
			view.ErrorKey = "onboarding_error_org_not_found"
		}
		return nil
	}
	view.SelectedOrgSlug, view.SelectedOrgName = strings.TrimSpace(org.Slug), strings.TrimSpace(org.Name)
	view.SelectedOrgRoles = page.RoleOptions(org.Roles)
	return nil
}

// searchOrganizations finds all of them when search is empty. It answers with the last
// page, and its number, when there are fewer than asked for.
func (s onboardingPages) searchOrganizations(ctx context.Context, search string, number int) (identity.OrgPage, int, error) {
	options := identity.OrgListOptions{Search: search, Limit: joinPageSize, Offset: (number - 1) * joinPageSize}
	found, err := s.people.ListOrganizationsPage(ctx, options)
	if last := joinPageCount(found.Total); err == nil && number > last {
		number, options.Offset = last, (last-1)*joinPageSize
		found, err = s.people.ListOrganizationsPage(ctx, options)
	}
	return found, number, err
}

func joinPageCount(organizations int) int {
	return max((organizations+joinPageSize-1)/joinPageSize, 1)
}

func newJoinResult(org identity.Org, search string, number int) joinResult {
	slug := strings.TrimSpace(org.Slug)
	result := joinResult{Slug: slug, Name: strings.TrimSpace(org.Name), DialogHref: joinHref(slug, search, number)}
	if slug != "" && strings.TrimSpace(org.LogoFileID) != "" {
		result.LogoURL = "/organization/logo/" + url.PathEscape(slug)
	}
	return result
}

func joinHref(orgSlug, search string, number int) string {
	query := url.Values{}
	if orgSlug != "" {
		query.Set("org", orgSlug)
	}
	if search != "" {
		query.Set("q", search)
	}
	if number > 1 {
		query.Set("page", strconv.Itoa(number))
	}
	if len(query) == 0 {
		return joinPath
	}
	return joinPath + "?" + query.Encode()
}
