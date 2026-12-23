package main

import (
	"cmp"
	"context"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/organization"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/slug"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

const (
	organizationCreatedKey      = "pa_confirmation_organization_created"
	organizationNotFoundKey     = "pa_error_organization_not_found"
	inviteFailedKey             = "pa_error_invite_failed"
	emailInOtherOrgKey          = "pa_error_email_cross_org"
	requestNotFoundKey          = "pa_error_org_creation_not_found"
	organizationNameRequiredKey = "pa_error_org_name_required"
	organizationSlugExistsKey   = "pa_error_org_slug_exists"
	organizationCreateFailedKey = "pa_error_org_create_failed"
	logoUploadFailedKey         = "pa_error_logo_upload_failed"
	organizationUpdateFailedKey = "pa_error_org_update_failed"
)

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

func (s adminPages) renderOrganizations(w http.ResponseWriter, r *http.Request, user *access.User, confirmation string, state organizationsState) {
	s.renderConsole(w, r, http.StatusOK, s.organizationsView(r, user, confirmation, state))
}

func (s adminPages) renderOrganizationResults(w http.ResponseWriter, r *http.Request, user *access.User, confirmation string, state organizationsState) {
	view := s.organizationsView(r, user, confirmation, state)
	if err := s.site.Render(w, r, "platform_admin_results", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s adminPages) Organizations(w http.ResponseWriter, r *http.Request, visitor access.PlatformAdmin) {
	admin := visitor.User
	searchQuery, shownPage := searchAndPage(r)
	confirmation := s.site.FlashCode(r, "confirmation")
	if page.Swaps(r, "platform-admin-results") {
		s.renderOrganizationResults(w, r, admin, confirmation, organizationsState{SearchQuery: searchQuery, Page: shownPage})
		return
	}
	s.renderOrganizations(w, r, admin, confirmation, organizationsState{SearchQuery: searchQuery, Page: shownPage})
}

func (s adminPages) ChangeOrganizations(w http.ResponseWriter, r *http.Request, visitor access.PlatformAdmin) {
	admin := visitor.User
	form, err := organization.ReadLogoForm(w, r)
	switch {
	case errors.Is(err, organization.ErrLogoTooLarge):
		s.renderOrganizations(w, r, admin, "", organizationsState{OrganizationError: "pa_error_logo_too_large"})
		return
	case err != nil && form.Multipart:
		page.Fail(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse platform admin multipart form")
		return
	case err != nil:
		page.Fail(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse platform admin form")
		return
	}
	searchQuery, shownPage := searchAndPage(r)
	show := func(confirmation string, state organizationsState) {
		state.SearchQuery, state.Page = searchQuery, shownPage
		s.renderOrganizations(w, r, admin, confirmation, state)
	}
	refuse := func(state organizationsState) { show("", state) }
	fail := func(state organizationsState, err error, message string, args ...any) {
		page.LogError(r, err, message, args...)
		refuse(state)
	}
	intent := strings.TrimSpace(r.FormValue("intent"))
	if intent == "" {
		intent = "create_org"
	}
	if intent == "invite_org_admin" {
		orgSlug := strings.TrimSpace(r.FormValue("org_slug"))
		email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
		if email == "" {
			refuse(organizationsState{InviteError: "pa_error_email_required", DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email})
			return
		}
		if orgSlug == "" {
			refuse(organizationsState{InviteError: "pa_error_organization_required", DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email})
			return
		}
		redirectURL := s.site.InviteURL(r)
		org, err := s.people.GetOrganizationBySlug(r.Context(), orgSlug)
		if err != nil || org == nil {
			if err != nil {
				page.LogError(r, err, "failed to load organization %s for platform admin invite", orgSlug)
			}
			refuse(organizationsState{InviteError: organizationNotFoundKey, DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email})
			return
		}
		platformSession, err := identity.JoinPlatformAdmin(r.Context(), s.people, org.Slug, redirectURL)
		if err != nil {
			fail(organizationsState{InviteError: inviteFailedKey, DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email}, err, "failed to ensure platform admin owns organization %s for invite %s", org.Slug, email)
			return
		}
		defer func() {
			_ = s.people.DeleteSession(r.Context(), platformSession.Secret)
		}()
		message, err := s.inviteOrgAdmin(r.Context(), platformSession.Secret, *org, email, redirectURL)
		if errors.Is(err, errEmailInOtherOrg) {
			refuse(organizationsState{InviteError: emailInOtherOrgKey, DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email})
			return
		}
		if err != nil {
			fail(organizationsState{InviteError: inviteFailedKey, DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email}, err, "failed to create org admin invite for %s in %s", email, org.Slug)
			return
		}
		show(message, organizationsState{})
		return
	}
	switch intent {
	case "approve_org_creation":
		requestIDHex := strings.TrimSpace(r.FormValue("request_id"))
		requestID, err := primitive.ObjectIDFromHex(requestIDHex)
		if err != nil {
			refuse(organizationsState{OrganizationError: requestNotFoundKey})
			return
		}
		err = s.affiliation.ApproveOrganization(r.Context(), requestID, access.ForAffiliation(admin))
		if err != nil {
			refuse(organizationsState{OrganizationError: organizationRequestErrorKey(err)})
			return
		}
		if next := page.HomeOr(r, ""); next != "" {
			http.Redirect(w, r, next, http.StatusSeeOther)
			return
		}
		redirectToOrganizations(w, r, searchQuery, shownPage, "pa_confirmation_org_creation_approved")
		return
	case "reject_org_creation":
		requestIDHex := strings.TrimSpace(r.FormValue("request_id"))
		requestID, err := primitive.ObjectIDFromHex(requestIDHex)
		if err != nil {
			refuse(organizationsState{OrganizationError: requestNotFoundKey})
			return
		}
		reason := strings.TrimSpace(r.FormValue("reason"))
		err = s.affiliation.RejectOrganization(r.Context(), requestID, access.ForAffiliation(admin), reason)
		if err != nil {
			refuse(organizationsState{OrganizationError: organizationRequestErrorKey(err)})
			return
		}
		if next := page.HomeOr(r, ""); next != "" {
			http.Redirect(w, r, next, http.StatusSeeOther)
			return
		}
		redirectToOrganizations(w, r, searchQuery, shownPage, "pa_confirmation_org_creation_rejected")
		return
	case "create_org":
		name := strings.TrimSpace(r.FormValue("name"))
		inviteEmail := strings.ToLower(strings.TrimSpace(r.FormValue("invite_email")))
		if name == "" {
			refuse(organizationsState{OrganizationError: organizationNameRequiredKey, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail})
			return
		}
		orgSlug := slug.From(name)
		if existing, err := s.people.GetOrganizationBySlug(r.Context(), orgSlug); err == nil && existing != nil {
			refuse(organizationsState{OrganizationError: organizationSlugExistsKey, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail})
			return
		}
		if form.LogoError != "" {
			refuse(organizationsState{OrganizationError: form.LogoError, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail})
			return
		}
		platformSession, err := identity.SignInPlatformAdmin(r.Context(), s.people)
		if err != nil {
			fail(organizationsState{OrganizationError: organizationCreateFailedKey, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail}, err, "failed to create platform admin session for organization creation")
			return
		}
		defer func() {
			_ = s.people.DeleteSession(r.Context(), platformSession.Secret)
		}()
		createdOrg, err := s.people.CreateOrganization(r.Context(), platformSession.Secret, name)
		if err != nil {
			if identity.IsDuplicateSlug(err) {
				refuse(organizationsState{OrganizationError: organizationSlugExistsKey, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail})
				return
			}
			fail(organizationsState{OrganizationError: organizationCreateFailedKey, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail}, err, "failed to create organization %s", name)
			return
		}
		if form.Logo != nil {
			logoFile, err := s.people.UploadOrganizationLogo(r.Context(), createdOrg.Slug, *form.Logo)
			if err != nil {
				fail(organizationsState{OrganizationError: logoUploadFailedKey, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail}, err, "failed to upload logo for organization %s", createdOrg.Slug)
				return
			}
			if _, err := s.people.UpdateOrganizationAsAdmin(r.Context(), createdOrg.Slug, createdOrg.Name, logoFile.ID, createdOrg.Roles); err != nil {
				fail(organizationsState{OrganizationError: organizationUpdateFailedKey, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail}, err, "failed to attach logo to organization %s", createdOrg.Slug)
				return
			}
		}
		if inviteEmail != "" {
			message, err := s.inviteOrgAdmin(r.Context(), platformSession.Secret, createdOrg, inviteEmail, s.site.InviteURL(r))
			if errors.Is(err, errEmailInOtherOrg) {
				show(organizationCreatedKey, organizationsState{InviteError: emailInOtherOrgKey, DialogAction: "invite", OrgSlug: createdOrg.Slug, InviteEmail: inviteEmail})
				return
			}
			if err != nil {
				page.LogError(r, err, "failed to create org admin invite for new organization %s", createdOrg.Slug)
				show(organizationCreatedKey, organizationsState{InviteError: inviteFailedKey, DialogAction: "invite", OrgSlug: createdOrg.Slug, InviteEmail: inviteEmail})
				return
			}
			redirectToOrganizations(w, r, searchQuery, shownPage, "pa_confirmation_organization_created_named", "detail", message)
			return
		}
		redirectToOrganizations(w, r, searchQuery, shownPage, organizationCreatedKey)
		return
	case "set_org":
		currentSlug := strings.TrimSpace(r.FormValue("org_slug"))
		name := strings.TrimSpace(r.FormValue("name"))
		if currentSlug == "" {
			refuse(organizationsState{OrganizationError: organizationNotFoundKey, DialogAction: "edit"})
			return
		}
		if name == "" {
			refuse(organizationsState{OrganizationError: organizationNameRequiredKey, DialogAction: "edit", OrgSlug: currentSlug, OrgName: name})
			return
		}
		org, err := s.people.GetOrganizationBySlug(r.Context(), currentSlug)
		if err != nil || org == nil {
			if err != nil {
				page.LogError(r, err, "failed to load organization %s for platform admin update", currentSlug)
			}
			refuse(organizationsState{OrganizationError: organizationNotFoundKey, DialogAction: "edit", OrgSlug: currentSlug, OrgName: name})
			return
		}
		targetOrgSlug := slug.From(name)
		if targetOrgSlug != strings.TrimSpace(org.Slug) {
			if existing, err := s.people.GetOrganizationBySlug(r.Context(), targetOrgSlug); err == nil && existing != nil && strings.TrimSpace(existing.ID) != strings.TrimSpace(org.ID) {
				refuse(organizationsState{OrganizationError: organizationSlugExistsKey, DialogAction: "edit", OrgSlug: currentSlug, OrgName: name})
				return
			}
		}
		if form.LogoError != "" {
			refuse(organizationsState{OrganizationError: form.LogoError, DialogAction: "edit", OrgSlug: currentSlug, OrgName: name})
			return
		}
		previousLogoFileID := strings.TrimSpace(org.LogoFileID)
		logoFileID := previousLogoFileID
		if form.Logo != nil {
			logoFile, err := s.people.UploadOrganizationLogo(r.Context(), targetOrgSlug, *form.Logo)
			if err != nil {
				fail(organizationsState{OrganizationError: logoUploadFailedKey, DialogAction: "edit", OrgSlug: currentSlug, OrgName: name}, err, "failed to upload updated logo for organization %s", targetOrgSlug)
				return
			}
			logoFileID = logoFile.ID
		}
		updatedOrg, err := s.people.UpdateOrganizationAsAdmin(r.Context(), currentSlug, name, logoFileID, append([]identity.Role(nil), org.Roles...))
		if err != nil {
			if identity.IsDuplicateSlug(err) {
				refuse(organizationsState{OrganizationError: organizationSlugExistsKey, DialogAction: "edit", OrgSlug: currentSlug, OrgName: name})
				return
			}
			fail(organizationsState{OrganizationError: organizationUpdateFailedKey, DialogAction: "edit", OrgSlug: currentSlug, OrgName: name}, err, "failed to update organization %s", currentSlug)
			return
		}
		if form.Logo != nil && previousLogoFileID != "" && previousLogoFileID != strings.TrimSpace(updatedOrg.LogoFileID) {
			if err := s.people.DeleteOrganizationLogo(r.Context(), previousLogoFileID); err != nil && !errors.Is(err, identity.ErrNotFound) {
				log.Printf("failed to delete previous organization logo %q: %v", previousLogoFileID, err)
			}
		}
		show("pa_confirmation_organization_updated", organizationsState{})
		return
	case "delete_org":
		currentSlug := strings.TrimSpace(r.FormValue("org_slug"))
		if currentSlug == "" {
			refuse(organizationsState{OrganizationError: organizationNotFoundKey, DialogAction: "delete"})
			return
		}
		org, err := s.people.GetOrganizationBySlug(r.Context(), currentSlug)
		if err != nil || org == nil {
			if err != nil {
				page.LogError(r, err, "failed to load organization %s for platform admin deletion", currentSlug)
			}
			refuse(organizationsState{OrganizationError: organizationNotFoundKey, DialogAction: "delete", OrgSlug: currentSlug})
			return
		}
		previousLogoFileID := strings.TrimSpace(org.LogoFileID)
		if err := s.affiliation.DeleteOrganization(r.Context(), currentSlug); err != nil {
			fail(organizationsState{OrganizationError: "pa_error_org_delete_failed", DialogAction: "delete", OrgSlug: currentSlug, OrgName: org.Name}, err, "failed to delete organization %s", currentSlug)
			return
		}
		if previousLogoFileID != "" {
			if err := s.people.DeleteOrganizationLogo(r.Context(), previousLogoFileID); err != nil && !errors.Is(err, identity.ErrNotFound) {
				log.Printf("failed to delete organization logo %q after deleting org %s: %v", previousLogoFileID, currentSlug, err)
			}
		}
		show("pa_confirmation_organization_deleted", organizationsState{})
		return
	default:
		refuse(organizationsState{OrganizationError: "pa_error_unsupported_action"})
		return
	}
}

func (s adminPages) inviteOrgAdmin(ctx context.Context, sessionSecret string, org identity.Org, email, redirectURL string) (string, error) {
	memberships, err := s.people.ListOrganizationMemberships(ctx, org.Slug)
	if err != nil {
		return "", err
	}
	for _, membership := range memberships {
		if !strings.EqualFold(strings.TrimSpace(membership.Email), email) {
			continue
		}
		if membership.IsOrgAdmin {
			return "pa_confirmation_org_admin_access_assigned", nil
		}
		if _, err := s.people.UpdateOrganizationMembershipAsAdmin(ctx, org.Slug, membership.ID, nil, true); err != nil {
			return "", err
		}
		return "pa_confirmation_org_admin_access_updated", nil
	}
	invitation := affiliation.Invitation{OrgSlug: org.Slug, Email: email, IsOrgAdmin: true}
	if err := s.affiliation.Invite(ctx, sessionSecret, invitation, redirectURL); err != nil {
		if errors.Is(err, affiliation.ErrAlreadyAffiliated) {
			return "", errEmailInOtherOrg
		}
		return "", err
	}
	return "pa_confirmation_invite_sent", nil
}

var errEmailInOtherOrg = errors.New("platform admin invite email belongs to another organization")
