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

func (s adminPages) platformAdminView(r *http.Request, user *access.User, confirmation string, errs PlatformAdminErrors) PlatformAdminView {
	errs.Organization = strings.TrimSpace(errs.Organization)
	errs.Invite = strings.TrimSpace(errs.Invite)
	errs.DialogAction = strings.TrimSpace(errs.DialogAction)
	errs.OrgSlug = strings.TrimSpace(errs.OrgSlug)
	errs.OrgName = strings.TrimSpace(errs.OrgName)
	errs.InviteEmail = strings.TrimSpace(errs.InviteEmail)
	errs.SearchQuery = strings.TrimSpace(errs.SearchQuery)

	limit := platformAdminOrganizationsPerPage
	requestedPage := errs.Page
	if requestedPage < 1 {
		requestedPage = 1
	}
	offset := (requestedPage - 1) * limit

	orgPage, err := s.people.ListOrganizationsPage(context.Background(), identity.OrgListOptions{
		Search: errs.SearchQuery,
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		log.Printf("failed to list platform organizations page: %v", err)
		orgPage = identity.OrgPage{}
	}

	currentPage := normalizePlatformAdminPage(requestedPage, orgPage.Total)
	if currentPage != requestedPage {
		offset = (currentPage - 1) * limit
		orgPage, err = s.people.ListOrganizationsPage(context.Background(), identity.OrgListOptions{
			Search: errs.SearchQuery,
			Limit:  limit,
			Offset: offset,
		})
		if err != nil {
			log.Printf("failed to list platform organizations page: %v", err)
			orgPage = identity.OrgPage{}
		}
	}

	totalPages := 1
	if orgPage.Total > 0 {
		totalPages = (orgPage.Total + limit - 1) / limit
	}
	rows := platformAdminOrganizationRows(context.Background(), orgPage.Organizations, s.people)
	requests, err := s.affiliation.OrganizationCreationRequests(context.Background())
	if err != nil {
		log.Printf("failed to list pending organization creation requests: %v", err)
		requests = nil // a cursor that breaks gives the ones before it
	}
	return PlatformAdminView{
		Base:        s.site.BaseFor(r, user.Person(), "platform_admin_body"),
		ActivePanel: "organizations",
		Breadcrumbs: buildPlatformAdminBreadcrumbs("organizations"),
		SearchQuery: errs.SearchQuery,
		CurrentPage: currentPage,
		TotalPages:  totalPages,
		Pagination: page.Pagination{
			AriaLabelKey: "platform_admin_pagination_aria", HxTarget: "#platform-admin-results", PushURL: true,
		}.Numbered(currentPage, totalPages, func(number int) string { return platformAdminPath(errs.SearchQuery, number) }),
		Organizations:              rows,
		PendingOrgCreationRequests: page.OrganizationRequestRows(requests),
		Confirmation:               s.platformAdminConfirmation(r, confirmation),
		OrganizationError:          errs.Organization,
		OrganizationDialogAction:   errs.DialogAction,
		OrganizationDialogSlug:     errs.OrgSlug,
		OrganizationDialogName:     errs.OrgName,
		InviteError:                errs.Invite,
		InviteDialogEmail:          errs.InviteEmail,
		Error:                      cmp.Or(errs.Organization, errs.Invite),
	}
}

func (s adminPages) renderPlatformAdmin(w http.ResponseWriter, r *http.Request, user *access.User, confirmation string, errs PlatformAdminErrors) {
	s.renderAdminConsole(w, r, http.StatusOK, s.platformAdminView(r, user, confirmation, errs))
}

func (s adminPages) renderPlatformAdminResults(w http.ResponseWriter, r *http.Request, user *access.User, confirmation string, errs PlatformAdminErrors) {
	view := s.platformAdminView(r, user, confirmation, errs)
	if err := s.site.Render(w, r, "platform_admin_results", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s adminPages) Organizations(w http.ResponseWriter, r *http.Request, visitor access.PlatformAdmin) {
	admin := visitor.User
	searchQuery, shownPage := platformAdminListStateFromRequest(r)
	confirmation := s.site.FlashCode(r, "confirmation")
	if page.Swaps(r, "platform-admin-results") {
		s.renderPlatformAdminResults(w, r, admin, confirmation, PlatformAdminErrors{SearchQuery: searchQuery, Page: shownPage})
		return
	}
	s.renderPlatformAdmin(w, r, admin, confirmation, PlatformAdminErrors{SearchQuery: searchQuery, Page: shownPage})
}

func (s adminPages) ChangeOrganizations(w http.ResponseWriter, r *http.Request, visitor access.PlatformAdmin) {
	admin := visitor.User
	form, err := organization.ReadLogoForm(w, r)
	switch {
	case errors.Is(err, organization.ErrLogoTooLarge):
		s.renderPlatformAdmin(w, r, admin, "", PlatformAdminErrors{Organization: paErrorLogoTooLarge})
		return
	case err != nil && form.Multipart:
		page.Fail(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse platform admin multipart form")
		return
	case err != nil:
		page.Fail(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse platform admin form")
		return
	}
	searchQuery, shownPage := platformAdminListStateFromRequest(r)
	show := func(confirmation string, errs PlatformAdminErrors) {
		errs.SearchQuery, errs.Page = searchQuery, shownPage
		s.renderPlatformAdmin(w, r, admin, confirmation, errs)
	}
	refuse := func(errs PlatformAdminErrors) { show("", errs) }
	fail := func(errs PlatformAdminErrors, err error, message string, args ...any) {
		page.LogError(r, err, message, args...)
		refuse(errs)
	}
	intent := strings.TrimSpace(r.FormValue("intent"))
	if intent == "" {
		intent = "create_org"
	}
	if intent == "invite_org_admin" {
		orgSlug := strings.TrimSpace(r.FormValue("org_slug"))
		email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
		if email == "" {
			refuse(PlatformAdminErrors{Invite: paErrorEmailRequired, DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email})
			return
		}
		if orgSlug == "" {
			refuse(PlatformAdminErrors{Invite: paErrorOrganizationRequired, DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email})
			return
		}
		redirectURL := s.site.InviteURL(r)
		org, err := s.people.GetOrganizationBySlug(r.Context(), orgSlug)
		if err != nil || org == nil {
			if err != nil {
				page.LogError(r, err, "failed to load organization %s for platform admin invite", orgSlug)
			}
			refuse(PlatformAdminErrors{Invite: paErrorOrganizationNotFound, DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email})
			return
		}
		platformSession, err := identity.JoinPlatformAdmin(r.Context(), s.people, org.Slug, redirectURL)
		if err != nil {
			fail(PlatformAdminErrors{Invite: paErrorInviteFailed, DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email}, err, "failed to ensure platform admin owns organization %s for invite %s", org.Slug, email)
			return
		}
		defer func() {
			_ = s.people.DeleteSession(r.Context(), platformSession.Secret)
		}()
		message, err := s.inviteOrganizationAdminWithSession(r.Context(), platformSession.Secret, *org, email, redirectURL)
		if errors.Is(err, errPlatformAdminInviteCrossOrg) {
			refuse(PlatformAdminErrors{Invite: paErrorEmailCrossOrg, DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email})
			return
		}
		if err != nil {
			fail(PlatformAdminErrors{Invite: paErrorInviteFailed, DialogAction: "invite", OrgSlug: orgSlug, InviteEmail: email}, err, "failed to create org admin invite for %s in %s", email, org.Slug)
			return
		}
		show(message, PlatformAdminErrors{})
		return
	}
	switch intent {
	case "approve_org_creation":
		requestIDHex := strings.TrimSpace(r.FormValue("request_id"))
		requestID, err := primitive.ObjectIDFromHex(requestIDHex)
		if err != nil {
			refuse(PlatformAdminErrors{Organization: paErrorOrgCreationNotFound})
			return
		}
		err = s.affiliation.ApproveOrganization(r.Context(), requestID, access.ForAffiliation(admin))
		if err != nil {
			refuse(PlatformAdminErrors{Organization: organizationRequestErrorKey(err)})
			return
		}
		if next := page.HomeOr(r, ""); next != "" {
			http.Redirect(w, r, next, http.StatusSeeOther)
			return
		}
		redirectPlatformAdminWithMessage(w, r, searchQuery, shownPage, "pa_confirmation_org_creation_approved")
		return
	case "reject_org_creation":
		requestIDHex := strings.TrimSpace(r.FormValue("request_id"))
		requestID, err := primitive.ObjectIDFromHex(requestIDHex)
		if err != nil {
			refuse(PlatformAdminErrors{Organization: paErrorOrgCreationNotFound})
			return
		}
		reason := strings.TrimSpace(r.FormValue("reason"))
		err = s.affiliation.RejectOrganization(r.Context(), requestID, access.ForAffiliation(admin), reason)
		if err != nil {
			refuse(PlatformAdminErrors{Organization: organizationRequestErrorKey(err)})
			return
		}
		if next := page.HomeOr(r, ""); next != "" {
			http.Redirect(w, r, next, http.StatusSeeOther)
			return
		}
		redirectPlatformAdminWithMessage(w, r, searchQuery, shownPage, "pa_confirmation_org_creation_rejected")
		return
	case "create_org":
		name := strings.TrimSpace(r.FormValue("name"))
		inviteEmail := strings.ToLower(strings.TrimSpace(r.FormValue("invite_email")))
		if name == "" {
			refuse(PlatformAdminErrors{Organization: paErrorOrgNameRequired, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail})
			return
		}
		orgSlug := slug.From(name)
		if existing, err := s.people.GetOrganizationBySlug(r.Context(), orgSlug); err == nil && existing != nil {
			refuse(PlatformAdminErrors{Organization: paErrorOrgSlugExists, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail})
			return
		}
		if form.LogoError != "" {
			refuse(PlatformAdminErrors{Organization: form.LogoError, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail})
			return
		}
		platformSession, err := identity.SignInPlatformAdmin(r.Context(), s.people)
		if err != nil {
			fail(PlatformAdminErrors{Organization: paErrorOrgCreateFailed, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail}, err, "failed to create platform admin session for organization creation")
			return
		}
		defer func() {
			_ = s.people.DeleteSession(r.Context(), platformSession.Secret)
		}()
		createdOrg, err := s.people.CreateOrganization(r.Context(), platformSession.Secret, name)
		if err != nil {
			if identity.IsDuplicateSlug(err) {
				refuse(PlatformAdminErrors{Organization: paErrorOrgSlugExists, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail})
				return
			}
			fail(PlatformAdminErrors{Organization: paErrorOrgCreateFailed, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail}, err, "failed to create organization %s", name)
			return
		}
		if form.Logo != nil {
			logoFile, err := s.people.UploadOrganizationLogo(r.Context(), createdOrg.Slug, *form.Logo)
			if err != nil {
				fail(PlatformAdminErrors{Organization: paErrorLogoUploadFailed, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail}, err, "failed to upload logo for organization %s", createdOrg.Slug)
				return
			}
			if _, err := s.people.UpdateOrganizationAsAdmin(r.Context(), createdOrg.Slug, createdOrg.Name, logoFile.ID, createdOrg.Roles); err != nil {
				fail(PlatformAdminErrors{Organization: paErrorOrgUpdateFailed, DialogAction: "create", OrgName: name, InviteEmail: inviteEmail}, err, "failed to attach logo to organization %s", createdOrg.Slug)
				return
			}
		}
		if inviteEmail != "" {
			message, err := s.inviteOrganizationAdminWithSession(r.Context(), platformSession.Secret, createdOrg, inviteEmail, s.site.InviteURL(r))
			if errors.Is(err, errPlatformAdminInviteCrossOrg) {
				show(paConfirmationOrganizationCreated, PlatformAdminErrors{Invite: paErrorEmailCrossOrg, DialogAction: "invite", OrgSlug: createdOrg.Slug, InviteEmail: inviteEmail})
				return
			}
			if err != nil {
				page.LogError(r, err, "failed to create org admin invite for new organization %s", createdOrg.Slug)
				show(paConfirmationOrganizationCreated, PlatformAdminErrors{Invite: paErrorInviteFailed, DialogAction: "invite", OrgSlug: createdOrg.Slug, InviteEmail: inviteEmail})
				return
			}
			redirectPlatformAdminWithMessage(w, r, searchQuery, shownPage, paConfirmationOrganizationCreatedNamed, "detail", message)
			return
		}
		redirectPlatformAdminWithMessage(w, r, searchQuery, shownPage, paConfirmationOrganizationCreated)
		return
	case "set_org":
		currentSlug := strings.TrimSpace(r.FormValue("org_slug"))
		name := strings.TrimSpace(r.FormValue("name"))
		if currentSlug == "" {
			refuse(PlatformAdminErrors{Organization: paErrorOrganizationNotFound, DialogAction: "edit"})
			return
		}
		if name == "" {
			refuse(PlatformAdminErrors{Organization: paErrorOrgNameRequired, DialogAction: "edit", OrgSlug: currentSlug, OrgName: name})
			return
		}
		org, err := s.people.GetOrganizationBySlug(r.Context(), currentSlug)
		if err != nil || org == nil {
			if err != nil {
				page.LogError(r, err, "failed to load organization %s for platform admin update", currentSlug)
			}
			refuse(PlatformAdminErrors{Organization: paErrorOrganizationNotFound, DialogAction: "edit", OrgSlug: currentSlug, OrgName: name})
			return
		}
		targetOrgSlug := slug.From(name)
		if targetOrgSlug != strings.TrimSpace(org.Slug) {
			if existing, err := s.people.GetOrganizationBySlug(r.Context(), targetOrgSlug); err == nil && existing != nil && strings.TrimSpace(existing.ID) != strings.TrimSpace(org.ID) {
				refuse(PlatformAdminErrors{Organization: paErrorOrgSlugExists, DialogAction: "edit", OrgSlug: currentSlug, OrgName: name})
				return
			}
		}
		if form.LogoError != "" {
			refuse(PlatformAdminErrors{Organization: form.LogoError, DialogAction: "edit", OrgSlug: currentSlug, OrgName: name})
			return
		}
		previousLogoFileID := strings.TrimSpace(org.LogoFileID)
		logoFileID := previousLogoFileID
		if form.Logo != nil {
			logoFile, err := s.people.UploadOrganizationLogo(r.Context(), targetOrgSlug, *form.Logo)
			if err != nil {
				fail(PlatformAdminErrors{Organization: paErrorLogoUploadFailed, DialogAction: "edit", OrgSlug: currentSlug, OrgName: name}, err, "failed to upload updated logo for organization %s", targetOrgSlug)
				return
			}
			logoFileID = logoFile.ID
		}
		updatedOrg, err := s.people.UpdateOrganizationAsAdmin(r.Context(), currentSlug, name, logoFileID, append([]identity.Role(nil), org.Roles...))
		if err != nil {
			if identity.IsDuplicateSlug(err) {
				refuse(PlatformAdminErrors{Organization: paErrorOrgSlugExists, DialogAction: "edit", OrgSlug: currentSlug, OrgName: name})
				return
			}
			fail(PlatformAdminErrors{Organization: paErrorOrgUpdateFailed, DialogAction: "edit", OrgSlug: currentSlug, OrgName: name}, err, "failed to update organization %s", currentSlug)
			return
		}
		if form.Logo != nil && previousLogoFileID != "" && previousLogoFileID != strings.TrimSpace(updatedOrg.LogoFileID) {
			if err := s.people.DeleteOrganizationLogo(r.Context(), previousLogoFileID); err != nil && !errors.Is(err, identity.ErrNotFound) {
				log.Printf("failed to delete previous organization logo %q: %v", previousLogoFileID, err)
			}
		}
		show(paConfirmationOrganizationUpdated, PlatformAdminErrors{})
		return
	case "delete_org":
		currentSlug := strings.TrimSpace(r.FormValue("org_slug"))
		if currentSlug == "" {
			refuse(PlatformAdminErrors{Organization: paErrorOrganizationNotFound, DialogAction: "delete"})
			return
		}
		org, err := s.people.GetOrganizationBySlug(r.Context(), currentSlug)
		if err != nil || org == nil {
			if err != nil {
				page.LogError(r, err, "failed to load organization %s for platform admin deletion", currentSlug)
			}
			refuse(PlatformAdminErrors{Organization: paErrorOrganizationNotFound, DialogAction: "delete", OrgSlug: currentSlug})
			return
		}
		previousLogoFileID := strings.TrimSpace(org.LogoFileID)
		if err := s.affiliation.DeleteOrganization(r.Context(), currentSlug); err != nil {
			fail(PlatformAdminErrors{Organization: paErrorOrgDeleteFailed, DialogAction: "delete", OrgSlug: currentSlug, OrgName: org.Name}, err, "failed to delete organization %s", currentSlug)
			return
		}
		if previousLogoFileID != "" {
			if err := s.people.DeleteOrganizationLogo(r.Context(), previousLogoFileID); err != nil && !errors.Is(err, identity.ErrNotFound) {
				log.Printf("failed to delete organization logo %q after deleting org %s: %v", previousLogoFileID, currentSlug, err)
			}
		}
		show(paConfirmationOrganizationDeleted, PlatformAdminErrors{})
		return
	default:
		refuse(PlatformAdminErrors{Organization: paErrorUnsupportedAction})
		return
	}
}

func (s adminPages) inviteOrganizationAdminWithSession(ctx context.Context, sessionSecret string, org identity.Org, email, redirectURL string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return "", nil
	}
	memberships, err := s.people.ListOrganizationMemberships(ctx, org.Slug)
	if err != nil {
		return "", err
	}
	for _, membership := range memberships {
		if !strings.EqualFold(strings.TrimSpace(membership.Email), email) {
			continue
		}
		if membership.IsOrgAdmin {
			return paConfirmationOrgAdminAccessAssigned, nil
		}
		if _, err := s.people.UpdateOrganizationMembershipAsAdmin(ctx, org.Slug, membership.ID, nil, true); err != nil {
			return "", err
		}
		return paConfirmationOrgAdminAccessUpdated, nil
	}
	invitation := affiliation.Invitation{OrgSlug: org.Slug, Email: email, IsOrgAdmin: true}
	if err := s.affiliation.Invite(ctx, sessionSecret, invitation, redirectURL); err != nil {
		if errors.Is(err, affiliation.ErrAlreadyAffiliated) {
			return "", errPlatformAdminInviteCrossOrg
		}
		return "", err
	}
	return paConfirmationInviteSent, nil
}

var errPlatformAdminInviteCrossOrg = errors.New("platform admin invite email belongs to another organization")
