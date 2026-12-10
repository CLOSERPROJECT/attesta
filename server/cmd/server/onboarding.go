package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const onboardingJoinSearchLimit = 12

const (
	onboardingPendingKindJoin        = "join"
	onboardingPendingKindOrgCreation = "org_creation"
)

type OnboardingHubView struct {
	PageBase
	JoinHref           string
	RequestOrgHref     string
	Pending            bool
	PendingKind        string
	PendingOrgName     string
	PendingOrgSlug     string
	PendingRoles       string
	PendingName        string
	PendingSlug        string
	PendingCreated     string
	WithdrawActionHref string
	Invites            []OnboardingInviteView
	InviteActionHref   string
	ErrorKey           string
	Confirmation       string
}

type OnboardingInviteView struct {
	MembershipID string
	OrgName      string
	OrgSlug      string
	Roles        string
	InvitedAt    string
	DialogAccept string
	DialogReject string
}

type OnboardingRequestOrganizationView struct {
	PageBase
	BackLink  BackLinkView
	ErrorKey  string
	NameValue string
}

type OnboardingJoinOrgResult struct {
	Slug       string
	Name       string
	LogoURL    string
	DialogHref string
}

type OnboardingJoinView struct {
	PageBase
	BackLink         BackLinkView
	ErrorKey         string
	SearchQuery      string
	Results          []OnboardingJoinOrgResult
	HasSearched      bool
	SelectedOrgSlug  string
	SelectedOrgName  string
	SelectedOrgRoles []Role
	CurrentPage      int
	TotalPages       int
	Pagination       PaginationView
}

func (s *Server) handleOnboardingRoutes(w http.ResponseWriter, r *http.Request) {
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/onboarding"), "/")
	switch {
	case rest == "":
		s.handleOnboardingHub(w, r)
	case rest == "join":
		s.handleOnboardingJoin(w, r)
	case rest == "request-organization":
		s.handleOnboardingRequestOrganization(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) requireUnaffiliatedOnboarding(w http.ResponseWriter, r *http.Request) (*AccountUser, bool) {
	user, _, ok := s.requireVerifiedPage(w, r)
	if !ok {
		return nil, false
	}
	if s.affiliationService().IsAffiliated(identityUserForAffiliation(user)) {
		http.Redirect(w, r, appHomePath, http.StatusSeeOther)
		return nil, false
	}
	return user, true
}

func (s *Server) redirectOnboardingIfPending(w http.ResponseWriter, r *http.Request, user *AccountUser) bool {
	hasPending, err := s.affiliationService().HasPendingAffiliationIntent(r.Context(), identityUserForAffiliation(user).ID)
	if err != nil {
		logRequestError(r, err, "failed to check pending affiliation for %s", user.Email)
		http.Error(w, "failed to load onboarding status", http.StatusInternalServerError)
		return true
	}
	if hasPending {
		http.Redirect(w, r, onboardingPath(), http.StatusSeeOther)
		return true
	}
	return false
}

func (s *Server) handleOnboardingHub(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUnaffiliatedOnboarding(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.renderOnboardingHub(w, r, user, "")
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			logAndHTTPError(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse onboarding hub form")
			return
		}
		intent := strings.TrimSpace(r.FormValue("intent"))
		identityUser := identityUserForAffiliation(user)
		aff := s.affiliationService()
		switch intent {
		case "accept_invite":
			membershipID := strings.TrimSpace(r.FormValue("membership_id"))
			if _, err := aff.AcceptInvitation(r.Context(), InvitationAccept{
				User:         identityUser,
				MembershipID: membershipID,
				RedirectURL:  inviteRedirectURL(r),
			}); err != nil {
				s.renderOnboardingHub(w, r, user, affiliationInviteErrorKey(err))
				return
			}
			http.Redirect(w, r, appHomePath, http.StatusSeeOther)
			return
		case "reject_invite":
			membershipID := strings.TrimSpace(r.FormValue("membership_id"))
			if err := aff.RejectPendingInvite(r.Context(), identityUser, membershipID); err != nil {
				s.renderOnboardingHub(w, r, user, affiliationInviteErrorKey(err))
				return
			}
			http.Redirect(w, r, onboardingPath(), http.StatusSeeOther)
			return
		case "withdraw":
			joinPending, err := aff.PendingJoinRequestForUser(r.Context(), identityUser.ID)
			if err != nil {
				logAndHTTPError(w, r, http.StatusInternalServerError, "failed to withdraw", err, "failed to load pending join for withdraw %s", user.Email)
				return
			}
			if joinPending != nil {
				if err := aff.WithdrawPendingJoinRequest(r.Context(), identityUser); err != nil {
					s.renderOnboardingHub(w, r, user, affiliationWithdrawErrorKey(err))
					return
				}
				http.Redirect(w, r, onboardingPath(), http.StatusSeeOther)
				return
			}
			orgPending, err := aff.PendingOrganizationCreationRequestForUser(r.Context(), identityUser.ID)
			if err != nil {
				logAndHTTPError(w, r, http.StatusInternalServerError, "failed to withdraw", err, "failed to load pending org creation for withdraw %s", user.Email)
				return
			}
			if orgPending != nil {
				if err := aff.WithdrawPendingOrganizationCreationRequest(r.Context(), identityUser); err != nil {
					s.renderOnboardingHub(w, r, user, affiliationWithdrawErrorKey(err))
					return
				}
				http.Redirect(w, r, onboardingPath(), http.StatusSeeOther)
				return
			}
			http.Redirect(w, r, onboardingPath(), http.StatusSeeOther)
			return
		default:
			http.Error(w, "unsupported intent", http.StatusBadRequest)
			return
		}
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) renderOnboardingHub(w http.ResponseWriter, r *http.Request, user *AccountUser, errorKey string) {
	view := OnboardingHubView{
		PageBase:           s.pageBaseForUser(r, user, "onboarding_body", "", ""),
		JoinHref:           onboardingJoinPath(),
		RequestOrgHref:     onboardingRequestOrganizationPath(),
		WithdrawActionHref: onboardingPath(),
		InviteActionHref:   onboardingPath(),
		ErrorKey:           strings.TrimSpace(errorKey),
		Confirmation:       noticeCatalogKey(requestNotice(r)),
	}
	identityUser := identityUserForAffiliation(user)
	aff := s.affiliationService()

	if invites, err := aff.ListPendingInvitesForUser(r.Context(), identityUser.ID); err != nil {
		logRequestError(r, err, "failed to load pending invites for %s", user.Email)
		http.Error(w, "failed to load onboarding status", http.StatusInternalServerError)
		return
	} else if len(invites) > 0 {
		view.Invites = make([]OnboardingInviteView, 0, len(invites))
		for i, invite := range invites {
			var orgRoles []IdentityRole
			if s.identity != nil {
				if org, orgErr := s.identity.GetOrganizationBySlug(r.Context(), invite.OrgSlug); orgErr == nil && org != nil {
					orgRoles = org.Roles
				}
			}
			roles := roleLabelsForSlugs(orgRoles, invite.RoleSlugs)
			if invite.IsOrgAdmin {
				adminLabel := s.msg(r, "onboarding_role_org_admin")
				if roles != "" {
					roles = adminLabel + ", " + roles
				} else {
					roles = adminLabel
				}
			}
			view.Invites = append(view.Invites, OnboardingInviteView{
				MembershipID: invite.MembershipID,
				OrgName:      invite.OrgName,
				OrgSlug:      invite.OrgSlug,
				Roles:        roles,
				InvitedAt:    humanReadableTraceabilityTime(invite.InvitedAt),
				DialogAccept: fmt.Sprintf("accept-invite-dialog-%d", i),
				DialogReject: fmt.Sprintf("reject-invite-dialog-%d", i),
			})
		}
	}

	joinPending, err := aff.PendingJoinRequestForUser(r.Context(), identityUser.ID)
	if err != nil {
		logRequestError(r, err, "failed to load pending join request for %s", user.Email)
		http.Error(w, "failed to load onboarding status", http.StatusInternalServerError)
		return
	}
	if joinPending != nil {
		view.Pending = true
		view.PendingKind = onboardingPendingKindJoin
		view.PendingOrgSlug = joinPending.OrgSlug
		view.PendingCreated = humanReadableTraceabilityTime(joinPending.CreatedAt)
		var orgRoles []IdentityRole
		if s.identity != nil {
			if org, orgErr := s.identity.GetOrganizationBySlug(r.Context(), joinPending.OrgSlug); orgErr == nil && org != nil {
				view.PendingOrgName = strings.TrimSpace(org.Name)
				orgRoles = org.Roles
			}
		}
		if view.PendingOrgName == "" {
			view.PendingOrgName = joinPending.OrgSlug
		}
		view.PendingRoles = roleLabelsForSlugs(orgRoles, joinPending.RoleSlugs)
		if err := s.render(w, r, "onboarding.html", view); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}

	orgPending, err := aff.PendingOrganizationCreationRequestForUser(r.Context(), identityUser.ID)
	if err != nil {
		logRequestError(r, err, "failed to load pending organization creation request for %s", user.Email)
		http.Error(w, "failed to load onboarding status", http.StatusInternalServerError)
		return
	}
	if orgPending != nil {
		view.Pending = true
		view.PendingKind = onboardingPendingKindOrgCreation
		view.PendingName = orgPending.ProposedName
		view.PendingSlug = orgPending.ProposedSlug
		view.PendingCreated = humanReadableTraceabilityTime(orgPending.CreatedAt)
	}

	if err := s.render(w, r, "onboarding.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) handleOnboardingJoin(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUnaffiliatedOnboarding(w, r)
	if !ok {
		return
	}
	if s.redirectOnboardingIfPending(w, r, user) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		searchQuery := strings.TrimSpace(r.URL.Query().Get("q"))
		page := parsePositiveInt(r.URL.Query().Get("page"), 1)
		if isHTMXRequest(r) && htmxTargetID(r) == "join-org-dialog-body" {
			s.renderOnboardingJoinDialog(w, r, user, "", strings.TrimSpace(r.URL.Query().Get("org")), searchQuery, page)
			return
		}
		s.renderOnboardingJoin(w, r, user, "", searchQuery, "", page)
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			logAndHTTPError(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse join request form")
			return
		}
		orgSlug := strings.TrimSpace(r.FormValue("org_slug"))
		roles := requestedRoleSlugs(r.Form)
		searchQuery := strings.TrimSpace(r.FormValue("q"))
		page := parsePositiveInt(r.FormValue("page"), 1)
		_, err := s.affiliationService().SubmitJoinRequest(r.Context(), identityUserForAffiliation(user), orgSlug, roles)
		if err != nil {
			s.renderOnboardingJoin(w, r, user, affiliationJoinRequestErrorKey(err), searchQuery, orgSlug, page)
			return
		}
		http.Redirect(w, r, onboardingPath(), http.StatusSeeOther)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleOnboardingRequestOrganization(w http.ResponseWriter, r *http.Request) {
	user, ok := s.requireUnaffiliatedOnboarding(w, r)
	if !ok {
		return
	}
	if s.redirectOnboardingIfPending(w, r, user) {
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.renderOnboardingRequestOrganization(w, r, user, "", "")
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			logAndHTTPError(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse organization creation request form")
			return
		}
		name := strings.TrimSpace(r.FormValue("name"))
		_, err := s.affiliationService().SubmitOrganizationCreationRequest(r.Context(), identityUserForAffiliation(user), name)
		if err != nil {
			s.renderOnboardingRequestOrganization(w, r, user, affiliationOrganizationCreationErrorKey(err), name)
			return
		}
		http.Redirect(w, r, onboardingPath(), http.StatusSeeOther)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) renderOnboardingJoin(w http.ResponseWriter, r *http.Request, user *AccountUser, errorKey, searchQuery, selectedOrgSlug string, requestedPage int) {
	view, ok := s.buildOnboardingJoinView(w, r, user, errorKey, searchQuery, selectedOrgSlug, requestedPage)
	if !ok {
		return
	}
	templateName := "onboarding_join.html"
	if isHTMXRequest(r) && htmxTargetID(r) == "onboarding-join-results" {
		templateName = "onboarding_join_results"
	}
	if err := s.render(w, r, templateName, view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) renderOnboardingJoinDialog(w http.ResponseWriter, r *http.Request, user *AccountUser, errorKey, selectedOrgSlug, searchQuery string, page int) {
	view, ok := s.buildOnboardingJoinDialogView(w, r, user, errorKey, selectedOrgSlug, searchQuery, page)
	if !ok {
		return
	}
	if err := s.render(w, r, "onboarding_join_dialog", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) buildOnboardingJoinDialogView(w http.ResponseWriter, r *http.Request, user *AccountUser, errorKey, selectedOrgSlug, searchQuery string, page int) (OnboardingJoinView, bool) {
	view := OnboardingJoinView{
		ErrorKey:        strings.TrimSpace(errorKey),
		SearchQuery:     strings.TrimSpace(searchQuery),
		SelectedOrgSlug: strings.TrimSpace(selectedOrgSlug),
		CurrentPage:     page,
	}
	if view.CurrentPage < 1 {
		view.CurrentPage = 1
	}
	if view.SelectedOrgSlug == "" || s.identity == nil {
		if view.ErrorKey == "" {
			view.ErrorKey = "onboarding_error_org_not_found"
		}
		view.SelectedOrgSlug = ""
		return view, true
	}
	org, err := s.identity.GetOrganizationBySlug(r.Context(), view.SelectedOrgSlug)
	switch {
	case err == nil && org != nil:
		view.SelectedOrgSlug = strings.TrimSpace(org.Slug)
		view.SelectedOrgName = strings.TrimSpace(org.Name)
		view.SelectedOrgRoles = s.affiliationService().RequestableJoinRoles(*org)
	case errors.Is(err, ErrIdentityNotFound), err == nil && org == nil:
		if view.ErrorKey == "" {
			view.ErrorKey = "onboarding_error_org_not_found"
		}
		view.SelectedOrgSlug = ""
	default:
		logRequestError(r, err, "failed to load organization %s for join onboarding dialog", view.SelectedOrgSlug)
		http.Error(w, "failed to load organization", http.StatusInternalServerError)
		return OnboardingJoinView{}, false
	}
	return view, true
}

func (s *Server) buildOnboardingJoinView(w http.ResponseWriter, r *http.Request, user *AccountUser, errorKey, searchQuery, selectedOrgSlug string, requestedPage int) (OnboardingJoinView, bool) {
	view := OnboardingJoinView{
		PageBase:        s.pageBaseForUser(r, user, "onboarding_join_body", "", ""),
		BackLink:        BackLinkView{Href: onboardingPath(), LabelKey: "onboarding_title"},
		ErrorKey:        strings.TrimSpace(errorKey),
		SearchQuery:     strings.TrimSpace(searchQuery),
		SelectedOrgSlug: strings.TrimSpace(selectedOrgSlug),
		CurrentPage:     1,
		TotalPages:      1,
	}

	// Empty search browses the full catalog (paginated); non-empty q filters by name/slug.
	if s.identity != nil {
		view.HasSearched = true
		if requestedPage < 1 {
			requestedPage = 1
		}
		offset := (requestedPage - 1) * onboardingJoinSearchLimit
		orgPage, err := s.identity.ListOrganizationsPage(r.Context(), IdentityOrgListOptions{
			Search: view.SearchQuery,
			Limit:  onboardingJoinSearchLimit,
			Offset: offset,
		})
		if err != nil {
			logRequestError(r, err, "failed to search organizations for join onboarding")
			http.Error(w, "failed to search organizations", http.StatusInternalServerError)
			return OnboardingJoinView{}, false
		}

		currentPage := normalizeOnboardingJoinPage(requestedPage, orgPage.Total)
		if currentPage != requestedPage {
			offset = (currentPage - 1) * onboardingJoinSearchLimit
			orgPage, err = s.identity.ListOrganizationsPage(r.Context(), IdentityOrgListOptions{
				Search: view.SearchQuery,
				Limit:  onboardingJoinSearchLimit,
				Offset: offset,
			})
			if err != nil {
				logRequestError(r, err, "failed to search organizations for join onboarding")
				http.Error(w, "failed to search organizations", http.StatusInternalServerError)
				return OnboardingJoinView{}, false
			}
		}

		totalPages := 1
		if orgPage.Total > 0 {
			totalPages = (orgPage.Total + onboardingJoinSearchLimit - 1) / onboardingJoinSearchLimit
		}
		pageLinks := make([]PaginationLink, 0, totalPages)
		for page := 1; page <= totalPages; page++ {
			pageLinks = append(pageLinks, PaginationLink{
				Page:      page,
				URL:       onboardingJoinHref(view.SearchQuery, page),
				IsCurrent: page == currentPage,
			})
		}

		previousPage := max(currentPage-1, 1)
		nextPage := min(currentPage+1, totalPages)
		hasPreviousPage := currentPage > 1
		hasNextPage := currentPage < totalPages
		previousURL := onboardingJoinHref(view.SearchQuery, previousPage)
		nextURL := onboardingJoinHref(view.SearchQuery, nextPage)

		view.CurrentPage = currentPage
		view.TotalPages = totalPages
		view.Pagination = PaginationView{
			AriaLabelKey:    "onboarding_join_pagination_aria",
			Links:           pageLinks,
			HasPreviousPage: hasPreviousPage,
			HasNextPage:     hasNextPage,
			PreviousURL:     previousURL,
			NextURL:         nextURL,
			HxTarget:        "#onboarding-join-results",
			HxSelect:        "#onboarding-join-results",
			PushURL:         true,
		}
		view.Results = make([]OnboardingJoinOrgResult, 0, len(orgPage.Organizations))
		for _, org := range orgPage.Organizations {
			slug := strings.TrimSpace(org.Slug)
			result := OnboardingJoinOrgResult{
				Slug:       slug,
				Name:       strings.TrimSpace(org.Name),
				DialogHref: onboardingJoinDialogHref(view.SearchQuery, slug, currentPage),
			}
			if slug != "" && strings.TrimSpace(org.LogoFileID) != "" {
				result.LogoURL = "/organization/logo/" + url.PathEscape(slug)
			}
			view.Results = append(view.Results, result)
		}
	}

	if view.SelectedOrgSlug != "" && s.identity != nil {
		org, err := s.identity.GetOrganizationBySlug(r.Context(), view.SelectedOrgSlug)
		switch {
		case err == nil && org != nil:
			view.SelectedOrgSlug = strings.TrimSpace(org.Slug)
			view.SelectedOrgName = strings.TrimSpace(org.Name)
			view.SelectedOrgRoles = s.affiliationService().RequestableJoinRoles(*org)
		case errors.Is(err, ErrIdentityNotFound), err == nil && org == nil:
			if view.ErrorKey == "" {
				view.ErrorKey = "onboarding_error_org_not_found"
			}
			view.SelectedOrgSlug = ""
		default:
			logRequestError(r, err, "failed to load organization %s for join onboarding", view.SelectedOrgSlug)
			http.Error(w, "failed to load organization", http.StatusInternalServerError)
			return OnboardingJoinView{}, false
		}
	}

	return view, true
}

func normalizeOnboardingJoinPage(raw int, totalItems int) int {
	totalPages := 1
	if totalItems > 0 {
		totalPages = (totalItems + onboardingJoinSearchLimit - 1) / onboardingJoinSearchLimit
	}
	if raw < 1 {
		return 1
	}
	if raw > totalPages {
		return totalPages
	}
	return raw
}

func (s *Server) renderOnboardingRequestOrganization(w http.ResponseWriter, r *http.Request, user *AccountUser, errorKey, nameValue string) {
	view := OnboardingRequestOrganizationView{
		PageBase:  s.pageBaseForUser(r, user, "onboarding_request_organization_body", "", ""),
		BackLink:  BackLinkView{Href: onboardingPath(), LabelKey: "onboarding_title"},
		ErrorKey:  strings.TrimSpace(errorKey),
		NameValue: strings.TrimSpace(nameValue),
	}
	if err := s.render(w, r, "onboarding_request_organization.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func identityUserForAffiliation(user *AccountUser) IdentityUser {
	if user == nil {
		return IdentityUser{}
	}
	labels := make([]string, 0, len(user.RoleSlugs))
	for _, slug := range user.RoleSlugs {
		slug = strings.TrimSpace(slug)
		if slug == "" || slug == "org-admin" || slug == "org_admin" {
			continue
		}
		if encoded := encodeIdentityRoleLabel(slug); encoded != "" {
			labels = append(labels, encoded)
		}
	}
	return IdentityUser{
		ID:              firstNonEmpty(strings.TrimSpace(user.IdentityUserID), strings.TrimSpace(user.Email)),
		Email:           strings.TrimSpace(user.Email),
		OrgSlug:         strings.TrimSpace(user.OrgSlug),
		Labels:          labels,
		IsOrgAdmin:      userIsOrgAdmin(user),
		IsPlatformAdmin: user.IsPlatformAdmin,
		Status:          strings.TrimSpace(user.Status),
	}
}

func onboardingJoinHref(searchQuery string, page int) string {
	values := url.Values{}
	if q := strings.TrimSpace(searchQuery); q != "" {
		values.Set("q", q)
	}
	if page > 1 {
		values.Set("page", strconv.Itoa(page))
	}
	href := onboardingJoinPath()
	if encoded := values.Encode(); encoded != "" {
		href += "?" + encoded
	}
	return href
}

func onboardingJoinDialogHref(searchQuery, orgSlug string, page int) string {
	values := url.Values{}
	if slug := strings.TrimSpace(orgSlug); slug != "" {
		values.Set("org", slug)
	}
	if q := strings.TrimSpace(searchQuery); q != "" {
		values.Set("q", q)
	}
	if page > 1 {
		values.Set("page", strconv.Itoa(page))
	}
	href := onboardingJoinPath()
	if encoded := values.Encode(); encoded != "" {
		href += "?" + encoded
	}
	return href
}

type affiliationFormErrorMessages struct {
	AlreadyAffiliated      string
	PendingExists          string
	NotFound               string
	NotPending             string
	InvalidRoles           string
	InvalidName            string
	OrganizationSlugExists string
	Default                string
}

func mapAffiliationFormError(err error, messages affiliationFormErrorMessages) string {
	switch {
	case err == nil:
		return ""
	case messages.AlreadyAffiliated != "" && errors.Is(err, ErrAffiliationAlreadyAffiliated):
		return messages.AlreadyAffiliated
	case messages.PendingExists != "" && errors.Is(err, ErrAffiliationPendingExists):
		return messages.PendingExists
	case messages.NotFound != "" && errors.Is(err, ErrAffiliationNotFound):
		return messages.NotFound
	case messages.NotPending != "" && errors.Is(err, ErrAffiliationNotPending):
		return messages.NotPending
	case messages.InvalidRoles != "" && errors.Is(err, ErrAffiliationInvalidRoles):
		return messages.InvalidRoles
	case messages.InvalidName != "" && errors.Is(err, ErrAffiliationInvalidName):
		return messages.InvalidName
	case messages.OrganizationSlugExists != "" && errors.Is(err, ErrAffiliationOrganizationSlugExists):
		return messages.OrganizationSlugExists
	default:
		return messages.Default
	}
}

func affiliationJoinRequestFormError(err error) string {
	return mapAffiliationFormError(err, affiliationFormErrorMessages{
		AlreadyAffiliated: "you already belong to an organization",
		PendingExists:     "you already have a pending affiliation request",
		NotFound:          "organization not found",
		NotPending:        "join request is not pending",
		InvalidRoles:      "select one or more organization roles",
		Default:           "failed to process join request",
	})
}

func affiliationOrganizationCreationFormError(err error) string {
	return mapAffiliationFormError(err, affiliationFormErrorMessages{
		AlreadyAffiliated:      "you already belong to an organization",
		PendingExists:          "you already have a pending affiliation request",
		NotFound:               "organization creation request not found",
		NotPending:             "organization creation request is not pending",
		InvalidName:            "organization name is required",
		OrganizationSlugExists: "organization slug already exists",
		Default:                "failed to process organization creation request",
	})
}

func affiliationWithdrawFormError(err error) string {
	return mapAffiliationFormError(err, affiliationFormErrorMessages{
		NotFound:   "no pending request to undo",
		NotPending: "request is not pending",
		Default:    "failed to undo request",
	})
}

func affiliationInviteFormError(err error) string {
	return mapAffiliationFormError(err, affiliationFormErrorMessages{
		AlreadyAffiliated: "you already belong to an organization",
		NotFound:          "invite not found or already handled",
		Default:           "failed to process invite",
	})
}

type affiliationFormErrorKeys struct {
	AlreadyAffiliated      string
	PendingExists          string
	NotFound               string
	NotPending             string
	InvalidRoles           string
	InvalidName            string
	OrganizationSlugExists string
	Default                string
}

func mapAffiliationFormErrorKey(err error, keys affiliationFormErrorKeys) string {
	switch {
	case err == nil:
		return ""
	case keys.AlreadyAffiliated != "" && errors.Is(err, ErrAffiliationAlreadyAffiliated):
		return keys.AlreadyAffiliated
	case keys.PendingExists != "" && errors.Is(err, ErrAffiliationPendingExists):
		return keys.PendingExists
	case keys.NotFound != "" && errors.Is(err, ErrAffiliationNotFound):
		return keys.NotFound
	case keys.NotPending != "" && errors.Is(err, ErrAffiliationNotPending):
		return keys.NotPending
	case keys.InvalidRoles != "" && errors.Is(err, ErrAffiliationInvalidRoles):
		return keys.InvalidRoles
	case keys.InvalidName != "" && errors.Is(err, ErrAffiliationInvalidName):
		return keys.InvalidName
	case keys.OrganizationSlugExists != "" && errors.Is(err, ErrAffiliationOrganizationSlugExists):
		return keys.OrganizationSlugExists
	default:
		return keys.Default
	}
}

func affiliationJoinRequestErrorKey(err error) string {
	return mapAffiliationFormErrorKey(err, affiliationFormErrorKeys{
		AlreadyAffiliated: "onboarding_error_already_affiliated",
		PendingExists:     "onboarding_error_pending_exists",
		NotFound:          "onboarding_error_org_not_found",
		NotPending:        "onboarding_error_not_pending",
		InvalidRoles:      "onboarding_error_invalid_roles",
		Default:           "onboarding_error_join_default",
	})
}

func affiliationOrganizationCreationErrorKey(err error) string {
	return mapAffiliationFormErrorKey(err, affiliationFormErrorKeys{
		AlreadyAffiliated:      "onboarding_error_already_affiliated",
		PendingExists:          "onboarding_error_pending_exists",
		NotFound:               "onboarding_error_org_creation_not_found",
		NotPending:             "onboarding_error_org_creation_not_pending",
		InvalidName:            "onboarding_error_invalid_name",
		OrganizationSlugExists: "onboarding_error_slug_exists",
		Default:                "onboarding_error_org_creation_default",
	})
}

func affiliationWithdrawErrorKey(err error) string {
	return mapAffiliationFormErrorKey(err, affiliationFormErrorKeys{
		NotFound:   "onboarding_error_withdraw_not_found",
		NotPending: "onboarding_error_withdraw_not_pending",
		Default:    "onboarding_error_withdraw_default",
	})
}

func affiliationInviteErrorKey(err error) string {
	return mapAffiliationFormErrorKey(err, affiliationFormErrorKeys{
		AlreadyAffiliated: "onboarding_error_already_affiliated",
		NotFound:          "onboarding_error_invite_not_found",
		Default:           "onboarding_error_invite_default",
	})
}

func affiliationJoinDecideFormError(err error) string {
	return mapAffiliationFormError(err, affiliationFormErrorMessages{
		AlreadyAffiliated: "requester already belongs to an organization",
		NotFound:          "join request not found",
		NotPending:        "join request is not pending",
		InvalidRoles:      "requested roles are no longer valid",
		Default:           "failed to process join request",
	})
}

func roleLabelsForSlugs(roles []IdentityRole, slugs []string) string {
	bySlug := make(map[string]string, len(roles))
	for _, role := range roles {
		slug := strings.TrimSpace(role.Slug)
		if slug == "" {
			continue
		}
		name := strings.TrimSpace(role.Name)
		if name == "" {
			name = slug
		}
		bySlug[slug] = name
	}
	labels := make([]string, 0, len(slugs))
	for _, slug := range slugs {
		slug = strings.TrimSpace(slug)
		if slug == "" {
			continue
		}
		if label, ok := bySlug[slug]; ok {
			labels = append(labels, label)
		} else {
			labels = append(labels, slug)
		}
	}
	return strings.Join(labels, ", ")
}

func isAppHomePath(path string) bool {
	path = strings.TrimSpace(path)
	return path == appHomePath || path == appHomePath+"/"
}
