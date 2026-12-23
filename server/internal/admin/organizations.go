package admin

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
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

func (s Pages) Organizations(w http.ResponseWriter, r *http.Request, visitor access.PlatformAdmin) {
	admin := visitor.User
	searchQuery, shownPage := searchAndPage(r)
	confirmation := s.site.FlashCode(r, "confirmation")
	if page.Swaps(r, "platform-admin-results") {
		s.renderOrganizationResults(w, r, admin, confirmation, organizationsState{searchQuery: searchQuery, page: shownPage})
		return
	}
	s.renderOrganizations(w, r, admin, confirmation, organizationsState{searchQuery: searchQuery, page: shownPage})
}

func (s Pages) ChangeOrganizations(w http.ResponseWriter, r *http.Request, visitor access.PlatformAdmin) {
	form, err := organization.ReadLogoForm(w, r)
	switch {
	case errors.Is(err, organization.ErrLogoTooLarge):
		s.renderOrganizations(w, r, visitor.User, "", organizationsState{organizationError: "pa_error_logo_too_large"})
		return
	case err != nil && form.Multipart:
		page.Fail(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse platform admin multipart form")
		return
	case err != nil:
		page.Fail(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse platform admin form")
		return
	}

	c := organizationsChange{Pages: s, w: w, r: r, admin: visitor.User, form: form}
	c.searchQuery, c.shownPage = searchAndPage(r)
	switch cmp.Or(c.field("intent"), "create_org") {
	case "create_org":
		c.create()
	case "set_org":
		c.changeNameAndLogo()
	case "delete_org":
		c.delete()
	case "invite_org_admin":
		c.invite()
	case "approve_org_creation":
		c.approveRequest()
	case "reject_org_creation":
		c.rejectRequest()
	default:
		c.refuse(organizationsState{}, "pa_error_unsupported_action")
	}
}

// organizationsChange is one posted form. Each of its intents answers the request itself,
// and shows the part of the list that the form was sent from.
type organizationsChange struct {
	Pages
	w           http.ResponseWriter
	r           *http.Request
	admin       *access.User
	form        organization.LogoForm
	searchQuery string
	shownPage   int
}

func (c organizationsChange) create() {
	name, inviteEmail := c.field("name"), strings.ToLower(c.field("invite_email"))
	dialog := organizationsState{dialogAction: "create", orgName: name, inviteEmail: inviteEmail}
	if name == "" {
		c.refuse(dialog, organizationNameRequiredKey)
		return
	}
	if existing, err := c.people.GetOrganizationBySlug(c.r.Context(), slug.From(name)); err == nil && existing != nil {
		c.refuse(dialog, organizationSlugExistsKey)
		return
	}
	if c.form.LogoError != "" {
		c.refuse(dialog, c.form.LogoError)
		return
	}
	session, err := identity.SignInPlatformAdmin(c.r.Context(), c.people)
	if err != nil {
		c.fail(dialog, organizationCreateFailedKey, err, "failed to create platform admin session for organization creation")
		return
	}
	defer c.signOut(session)

	created, err := c.people.CreateOrganization(c.r.Context(), session.Secret, name)
	switch {
	case identity.IsDuplicateSlug(err):
		c.refuse(dialog, organizationSlugExistsKey)
		return
	case err != nil:
		c.fail(dialog, organizationCreateFailedKey, err, "failed to create organization %s", name)
		return
	}
	if c.form.Logo != nil && !c.attachFirstLogo(created, dialog) {
		return
	}
	if inviteEmail != "" {
		c.inviteFirstOrgAdmin(session, created, inviteEmail)
		return
	}
	c.backToList(organizationCreatedKey)
}

// attachFirstLogo has answered the request when it gives false. The Organization stays.
func (c organizationsChange) attachFirstLogo(created identity.Org, dialog organizationsState) bool {
	logo, err := c.people.UploadOrganizationLogo(c.r.Context(), created.Slug, *c.form.Logo)
	if err != nil {
		c.fail(dialog, logoUploadFailedKey, err, "failed to upload logo for organization %s", created.Slug)
		return false
	}
	if _, err := c.people.UpdateOrganizationAsAdmin(c.r.Context(), created.Slug, created.Name, logo.ID, created.Roles); err != nil {
		c.fail(dialog, organizationUpdateFailedKey, err, "failed to attach logo to organization %s", created.Slug)
		return false
	}
	return true
}

func (c organizationsChange) inviteFirstOrgAdmin(session *identity.Session, created identity.Org, email string) {
	dialog := organizationsState{dialogAction: "invite", orgSlug: created.Slug, inviteEmail: email}
	message, err := c.inviteOrgAdmin(c.r.Context(), session.Secret, created, email, c.site.InviteURL(c.r))
	switch {
	case errors.Is(err, errEmailInOtherOrg):
		dialog.inviteError = emailInOtherOrgKey
		c.show(organizationCreatedKey, dialog)
	case err != nil:
		page.LogError(c.r, err, "failed to create org admin invite for new organization %s", created.Slug)
		dialog.inviteError = inviteFailedKey
		c.show(organizationCreatedKey, dialog)
	default:
		c.backToList("pa_confirmation_organization_created_named", "detail", message)
	}
}

func (c organizationsChange) changeNameAndLogo() {
	orgSlug, name := c.field("org_slug"), c.field("name")
	if orgSlug == "" {
		c.refuse(organizationsState{dialogAction: "edit"}, organizationNotFoundKey)
		return
	}
	dialog := organizationsState{dialogAction: "edit", orgSlug: orgSlug, orgName: name}
	if name == "" {
		c.refuse(dialog, organizationNameRequiredKey)
		return
	}
	org := c.organization(orgSlug, "update")
	if org == nil {
		c.refuse(dialog, organizationNotFoundKey)
		return
	}
	newSlug := slug.From(name)
	if c.takenByAnother(newSlug, org) {
		c.refuse(dialog, organizationSlugExistsKey)
		return
	}
	if c.form.LogoError != "" {
		c.refuse(dialog, c.form.LogoError)
		return
	}

	previousLogo := strings.TrimSpace(org.LogoFileID)
	logo := previousLogo
	if c.form.Logo != nil {
		stored, err := c.people.UploadOrganizationLogo(c.r.Context(), newSlug, *c.form.Logo)
		if err != nil {
			c.fail(dialog, logoUploadFailedKey, err, "failed to upload updated logo for organization %s", newSlug)
			return
		}
		logo = stored.ID
	}
	updated, err := c.people.UpdateOrganizationAsAdmin(c.r.Context(), orgSlug, name, logo, org.Roles)
	switch {
	case identity.IsDuplicateSlug(err):
		c.refuse(dialog, organizationSlugExistsKey)
		return
	case err != nil:
		c.fail(dialog, organizationUpdateFailedKey, err, "failed to update organization %s", orgSlug)
		return
	}
	if c.form.Logo != nil && previousLogo != "" && previousLogo != strings.TrimSpace(updated.LogoFileID) {
		if err := c.deleteLogo(previousLogo); err != nil {
			log.Printf("failed to delete previous organization logo %q: %v", previousLogo, err)
		}
	}
	c.show("pa_confirmation_organization_updated", organizationsState{})
}

func (c organizationsChange) takenByAnother(newSlug string, org *identity.Org) bool {
	if newSlug == strings.TrimSpace(org.Slug) {
		return false
	}
	existing, err := c.people.GetOrganizationBySlug(c.r.Context(), newSlug)
	return err == nil && existing != nil && strings.TrimSpace(existing.ID) != strings.TrimSpace(org.ID)
}

func (c organizationsChange) delete() {
	orgSlug := c.field("org_slug")
	dialog := organizationsState{dialogAction: "delete", orgSlug: orgSlug}
	if orgSlug == "" {
		c.refuse(dialog, organizationNotFoundKey)
		return
	}
	org := c.organization(orgSlug, "deletion")
	if org == nil {
		c.refuse(dialog, organizationNotFoundKey)
		return
	}
	dialog.orgName = org.Name
	if err := c.affiliation.DeleteOrganization(c.r.Context(), orgSlug); err != nil {
		c.fail(dialog, "pa_error_org_delete_failed", err, "failed to delete organization %s", orgSlug)
		return
	}
	if logo := strings.TrimSpace(org.LogoFileID); logo != "" {
		if err := c.deleteLogo(logo); err != nil {
			log.Printf("failed to delete organization logo %q after deleting org %s: %v", logo, orgSlug, err)
		}
	}
	c.show("pa_confirmation_organization_deleted", organizationsState{})
}

func (c organizationsChange) invite() {
	orgSlug, email := c.field("org_slug"), strings.ToLower(c.field("email"))
	dialog := organizationsState{dialogAction: "invite", orgSlug: orgSlug, inviteEmail: email}
	if email == "" {
		c.refuseInvite(dialog, "pa_error_email_required")
		return
	}
	if orgSlug == "" {
		c.refuseInvite(dialog, "pa_error_organization_required")
		return
	}
	org := c.organization(orgSlug, "invite")
	if org == nil {
		c.refuseInvite(dialog, organizationNotFoundKey)
		return
	}
	acceptURL := c.site.InviteURL(c.r)
	session, err := identity.JoinPlatformAdmin(c.r.Context(), c.people, org.Slug, acceptURL)
	if err != nil {
		page.LogError(c.r, err, "failed to ensure platform admin owns organization %s for invite %s", org.Slug, email)
		c.refuseInvite(dialog, inviteFailedKey)
		return
	}
	defer c.signOut(session)

	message, err := c.inviteOrgAdmin(c.r.Context(), session.Secret, *org, email, acceptURL)
	switch {
	case errors.Is(err, errEmailInOtherOrg):
		c.refuseInvite(dialog, emailInOtherOrgKey)
	case err != nil:
		page.LogError(c.r, err, "failed to create org admin invite for %s in %s", email, org.Slug)
		c.refuseInvite(dialog, inviteFailedKey)
	default:
		c.show(message, organizationsState{})
	}
}

func (c organizationsChange) approveRequest() {
	c.decideRequest(c.affiliation.ApproveOrganization, "pa_confirmation_org_creation_approved")
}

func (c organizationsChange) rejectRequest() {
	c.decideRequest(func(ctx context.Context, requestID primitive.ObjectID, decidedBy identity.User) error {
		return c.affiliation.RejectOrganization(ctx, requestID, decidedBy, c.field("reason"))
	}, "pa_confirmation_org_creation_rejected")
}

func (c organizationsChange) decideRequest(decide func(context.Context, primitive.ObjectID, identity.User) error, confirmation string) {
	requestID, err := primitive.ObjectIDFromHex(c.field("request_id"))
	if err != nil {
		c.refuse(organizationsState{}, requestNotFoundKey)
		return
	}
	if err := decide(c.r.Context(), requestID, access.ForAffiliation(c.admin)); err != nil {
		c.refuse(organizationsState{}, organizationRequestErrorKey(err))
		return
	}
	if next := page.HomeOr(c.r, ""); next != "" {
		http.Redirect(c.w, c.r, next, http.StatusSeeOther)
		return
	}
	c.backToList(confirmation)
}

func (c organizationsChange) field(name string) string {
	return strings.TrimSpace(c.r.FormValue(name))
}

// organization is nil when there is none or it cannot be read.
func (c organizationsChange) organization(orgSlug, purpose string) *identity.Org {
	org, err := c.people.GetOrganizationBySlug(c.r.Context(), orgSlug)
	if err != nil {
		page.LogError(c.r, err, "failed to load organization %s for platform admin %s", orgSlug, purpose)
		return nil
	}
	return org
}

func (c organizationsChange) deleteLogo(fileID string) error {
	err := c.people.DeleteOrganizationLogo(c.r.Context(), fileID)
	if errors.Is(err, identity.ErrNotFound) {
		return nil
	}
	return err
}

func (c organizationsChange) signOut(session *identity.Session) {
	_ = c.people.DeleteSession(c.r.Context(), session.Secret)
}

func (c organizationsChange) show(confirmation string, state organizationsState) {
	state.searchQuery, state.page = c.searchQuery, c.shownPage
	c.renderOrganizations(c.w, c.r, c.admin, confirmation, state)
}

func (c organizationsChange) refuse(dialog organizationsState, key string) {
	dialog.organizationError = key
	c.show("", dialog)
}

func (c organizationsChange) refuseInvite(dialog organizationsState, key string) {
	dialog.inviteError = key
	c.show("", dialog)
}

func (c organizationsChange) fail(dialog organizationsState, key string, err error, message string, args ...any) {
	page.LogError(c.r, err, message, args...)
	c.refuse(dialog, key)
}

func (c organizationsChange) backToList(confirmation string, args ...any) {
	redirectToOrganizations(c.w, c.r, c.searchQuery, c.shownPage, confirmation, args...)
}

func organizationRequestErrorKey(err error) string {
	switch {
	case errors.Is(err, affiliation.ErrAlreadyAffiliated):
		return "onboarding_error_already_affiliated"
	case errors.Is(err, affiliation.ErrNotFound):
		return "onboarding_error_org_creation_not_found"
	case errors.Is(err, affiliation.ErrNotPending):
		return "onboarding_error_org_creation_not_pending"
	case errors.Is(err, affiliation.ErrOrganizationSlugExists):
		return "onboarding_error_slug_exists"
	default:
		return "onboarding_error_org_creation_default"
	}
}

var errEmailInOtherOrg = errors.New("platform admin invite email belongs to another organization")

func (s Pages) inviteOrgAdmin(ctx context.Context, sessionSecret string, org identity.Org, email, redirectURL string) (string, error) {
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

func redirectToOrganizations(w http.ResponseWriter, r *http.Request, query string, page int, catalogCode string, msgArgs ...any) {
	target := organizationsPath(query, page)
	trimmed := strings.TrimSpace(catalogCode)
	if trimmed == "" {
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}
	values := url.Values{}
	if parsed, err := url.Parse(target); err == nil {
		values = parsed.Query()
		target = parsed.Path
	}
	values.Set("confirmation", trimmed)
	for i := 0; i+1 < len(msgArgs); i += 2 {
		key := strings.TrimSpace(fmt.Sprint(msgArgs[i]))
		if key == "" {
			continue
		}
		values.Set("flash_"+key, strings.TrimSpace(fmt.Sprint(msgArgs[i+1])))
	}
	http.Redirect(w, r, target+"?"+values.Encode(), http.StatusSeeOther)
}

// confirmation puts in the detail that redirectToOrganizations added.
func (s Pages) confirmation(r *http.Request, key string) string {
	key = strings.TrimSpace(key)
	detail := s.site.FlashCode(r, "flash_detail")
	if key == "" || detail == "" {
		return key
	}
	return s.site.Text(r, key, "detail", s.site.Text(r, detail))
}
