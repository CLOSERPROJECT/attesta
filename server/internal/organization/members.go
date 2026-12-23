package organization

import (
	"cmp"
	"context"
	"errors"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/slug"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func (s Pages) ChangeOrganization(w http.ResponseWriter, r *http.Request, visitor access.OrgAdmin) {
	form, err := ReadLogoForm(w, r)
	c := organizationChange{Pages: s, w: w, r: r, admin: visitor.User, sessionSecret: visitor.Session.Secret, form: form}
	switch {
	case errors.Is(err, ErrLogoTooLarge):
		c.refuse(consoleErrors{Organization: oaErrorLogoTooLarge})
		return
	case err != nil && form.Multipart:
		page.Fail(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse org-admin multipart form")
		return
	case err != nil:
		page.Fail(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse org-admin users form")
		return
	}

	switch cmp.Or(c.field("intent"), "invite") {
	case "invite":
		c.invite()
	case "update_org":
		c.changeNameAndLogo()
	case "set_roles":
		c.changeMemberRoles()
	case "delete_user":
		c.removeMember()
	case "delete_invite":
		c.cancelInvite()
	case "approve_join":
		c.approveJoin()
	case "reject_join":
		c.rejectJoin()
	default:
		c.refuse(consoleErrors{Users: oaErrorUsersUnsupported})
	}
}

// organizationChange is one posted form. Each of its intents answers the request itself.
type organizationChange struct {
	Pages
	w             http.ResponseWriter
	r             *http.Request
	admin         *access.User
	sessionSecret string
	form          LogoForm
}

func (c organizationChange) invite() {
	email := strings.ToLower(c.field("email"))
	if email == "" {
		c.refuse(consoleErrors{Invite: oaErrorEmailRequired})
		return
	}
	org, ok := c.organization("invite")
	if !ok {
		return
	}
	roles, isOrgAdmin, refusal := c.pickedRoles(org)
	if refusal != "" {
		c.refuse(consoleErrors{Invite: refusal})
		return
	}
	memberships, err := c.people.ListOrganizationMemberships(c.r.Context(), c.admin.OrgSlug)
	if err != nil {
		c.fail(consoleErrors{Invite: oaErrorInviteLoadUsersFailed}, err, "failed to list memberships for organization %s during invite", c.admin.OrgSlug)
		return
	}
	for _, membership := range memberships {
		if strings.EqualFold(strings.TrimSpace(membership.Email), email) {
			c.inviteAgain(membership, roles, isOrgAdmin)
			return
		}
	}

	account, err := c.people.GetUserByEmail(c.r.Context(), email)
	switch {
	case errors.Is(err, identity.ErrNotFound):
		c.sendInvite(email, roles, isOrgAdmin)
	case err != nil:
		c.fail(consoleErrors{Invite: oaErrorInviteLoadUserFailed}, err, "failed to look up existing user %s during invite", email)
	case strings.EqualFold(strings.TrimSpace(account.OrgSlug), strings.TrimSpace(c.admin.OrgSlug)):
		c.setInvitedRoles(account.ID, roles, isOrgAdmin, "failed to update labels for existing user %s in organization %s")
	case affiliation.IsAffiliated(account):
		c.refuse(consoleErrors{Invite: oaErrorEmailCrossOrg})
	default:
		c.sendInvite(email, roles, isOrgAdmin)
	}
}

// inviteAgain gives the roles to somebody who is a member already or has an invite.
func (c organizationChange) inviteAgain(membership identity.Membership, roles []string, isOrgAdmin bool) {
	if membership.Confirmed {
		c.setInvitedRoles(membership.UserID, roles, isOrgAdmin, "failed to update labels for invited member %s in organization %s")
		return
	}
	if !sameRoles(membership.RoleSlugs, roles) || membership.IsOrgAdmin != isOrgAdmin {
		if _, err := c.people.UpdateOrganizationMembership(c.r.Context(), c.sessionSecret, c.admin.OrgSlug, membership.ID, roles, isOrgAdmin); err != nil {
			c.fail(consoleErrors{Invite: oaErrorInviteFailed}, err, "failed to update membership %s in organization %s", membership.ID, c.admin.OrgSlug)
			return
		}
	}
	c.backToMembers()
}

func (c organizationChange) setInvitedRoles(userID string, roles []string, isOrgAdmin bool, failure string) {
	if _, err := c.people.SetUserRoles(c.r.Context(), identity.User{ID: userID}, roles, isOrgAdmin); err != nil {
		c.fail(consoleErrors{Invite: oaErrorInviteUpdateRolesFailed}, err, failure, userID, c.admin.OrgSlug)
		return
	}
	c.backToMembers()
}

func (c organizationChange) sendInvite(email string, roles []string, isOrgAdmin bool) {
	invitation := affiliation.Invitation{OrgSlug: c.admin.OrgSlug, Email: email, RoleSlugs: roles, IsOrgAdmin: isOrgAdmin}
	err := c.affiliation.Invite(c.r.Context(), c.sessionSecret, invitation, c.site.InviteURL(c.r))
	switch {
	case errors.Is(err, affiliation.ErrAlreadyAffiliated):
		c.refuse(consoleErrors{Invite: oaErrorEmailCrossOrg})
	case err != nil:
		c.fail(consoleErrors{Invite: oaErrorInviteFailed}, err, "failed to create invite for %s in organization %s", email, c.admin.OrgSlug)
	default:
		c.backToMembers()
	}
}

func (c organizationChange) changeNameAndLogo() {
	name := c.field("name")
	if name == "" {
		c.refuse(consoleErrors{Organization: oaErrorOrgNameRequired})
		return
	}
	org, ok := c.organization("update")
	if !ok {
		return
	}
	newSlug := slug.From(name)
	if c.takenByAnother(newSlug, org) {
		c.refuse(consoleErrors{Organization: oaErrorOrgSlugExists})
		return
	}
	if c.form.LogoError != "" {
		c.refuse(consoleErrors{Organization: c.form.LogoError})
		return
	}

	previousLogo := strings.TrimSpace(org.LogoFileID)
	logo := previousLogo
	if c.form.Logo != nil {
		stored, err := c.people.UploadOrganizationLogo(c.r.Context(), newSlug, *c.form.Logo)
		if err != nil {
			c.fail(consoleErrors{Organization: oaErrorLogoUploadFailed}, err, "failed to upload updated logo for organization %s", newSlug)
			return
		}
		logo = stored.ID
	}
	updated, err := c.people.UpdateOrganization(c.r.Context(), c.sessionSecret, c.admin.OrgSlug, name, logo, org.Roles)
	switch {
	case identity.IsDuplicateSlug(err):
		c.refuse(consoleErrors{Organization: oaErrorOrgSlugExists})
		return
	case err != nil:
		c.fail(consoleErrors{Organization: oaErrorOrgUpdateFailed}, err, "failed to update organization %s", c.admin.OrgSlug)
		return
	}
	if c.form.Logo != nil && previousLogo != "" && previousLogo != strings.TrimSpace(updated.LogoFileID) {
		c.deleteLogo(previousLogo)
	}
	http.Redirect(c.w, c.r, page.OrganizationPath("profile"), http.StatusSeeOther)
}

func (c organizationChange) deleteLogo(fileID string) {
	if err := c.people.DeleteOrganizationLogo(c.r.Context(), fileID); err != nil && !errors.Is(err, identity.ErrNotFound) {
		log.Printf("failed to delete previous organization logo %q: %v", fileID, err)
	}
}

func (c organizationChange) takenByAnother(newSlug string, org *identity.Org) bool {
	if newSlug == strings.TrimSpace(org.Slug) {
		return false
	}
	existing, err := c.people.GetOrganizationBySlug(c.r.Context(), newSlug)
	return err == nil && existing != nil && strings.TrimSpace(existing.ID) != strings.TrimSpace(org.ID)
}

func (c organizationChange) changeMemberRoles() {
	userID := c.field("userId")
	if userID == "" {
		c.refuse(consoleErrors{Users: oaErrorUserRequired})
		return
	}
	org, ok := c.organization("role update")
	if !ok {
		return
	}
	users, err := c.people.ListOrganizationUsers(c.r.Context(), c.admin.OrgSlug)
	if err != nil {
		c.fail(consoleErrors{Users: oaErrorUserNotFound}, err, "failed to list organization users for %s", c.admin.OrgSlug)
		return
	}
	at := slices.IndexFunc(users, func(user identity.User) bool { return memberKey(user.ID, user.Email) == userID })
	if at < 0 || identity.IsPlatformAdmin(users[at].Email) {
		c.refuse(consoleErrors{Users: oaErrorUserNotFound})
		return
	}
	target := users[at]
	roles, isOrgAdmin, refusal := c.pickedRoles(org)
	if refusal != "" {
		c.refuse(consoleErrors{Users: refusal})
		return
	}
	if target.IsOrgAdmin && !isOrgAdmin && !affiliation.CanLoseOrgAdmin(users) {
		c.refuse(consoleErrors{Users: policySoleOrgAdminDemote})
		return
	}
	if _, err := c.people.SetUserRoles(c.r.Context(), target, roles, isOrgAdmin); err != nil {
		c.fail(consoleErrors{Users: oaErrorUsersUpdateRolesFailed}, err, "failed to update labels for user %s in organization %s", target.ID, c.admin.OrgSlug)
		return
	}
	c.backToMembers()
}

func (c organizationChange) removeMember() {
	userID := c.field("userId")
	if userID == "" {
		c.refuse(consoleErrors{Users: oaErrorUserRequired})
		return
	}
	memberships, err := c.people.ListOrganizationMemberships(c.r.Context(), c.admin.OrgSlug)
	if err != nil {
		c.fail(consoleErrors{Users: oaErrorUserNotFound}, err, "failed to list memberships for organization %s during delete", c.admin.OrgSlug)
		return
	}
	at := slices.IndexFunc(memberships, func(m identity.Membership) bool { return memberKey(m.UserID, m.Email) == userID })
	if at < 0 || identity.IsPlatformAdmin(memberships[at].Email) {
		c.refuse(consoleErrors{Users: oaErrorUserNotFound})
		return
	}
	target := memberships[at]
	if decision := canDeleteMember(memberKey(c.admin.IdentityUserID, c.admin.Email), memberKey(target.UserID, target.Email)); !decision.Allowed {
		c.refuse(consoleErrors{Users: decision.Reason})
		return
	}
	if err := c.affiliation.RemoveMember(c.r.Context(), c.sessionSecret, c.admin.OrgSlug, target.ID, target.UserID); err != nil {
		c.fail(consoleErrors{Users: oaErrorUsersDeleteFailed}, err, "failed to delete membership %s in organization %s", target.ID, c.admin.OrgSlug)
		return
	}
	c.backToMembers()
}

func (c organizationChange) cancelInvite() {
	membershipID := c.field("membership_id")
	if membershipID == "" {
		c.refuse(consoleErrors{Users: oaErrorInviteRequired})
		return
	}
	err := c.affiliation.CancelInvitation(c.r.Context(), c.sessionSecret, c.admin.OrgSlug, membershipID)
	switch {
	case errors.Is(err, affiliation.ErrNotFound):
		c.refuse(consoleErrors{Users: oaErrorInviteNotFound})
	case err != nil:
		c.fail(consoleErrors{Users: oaErrorUsersDeleteInviteFailed}, err, "failed to delete invite membership %s in organization %s", membershipID, c.admin.OrgSlug)
	default:
		c.backToMembers()
	}
}

func (c organizationChange) approveJoin() {
	c.decideJoin(c.affiliation.ApproveJoin)
}

func (c organizationChange) rejectJoin() {
	c.decideJoin(func(ctx context.Context, requestID primitive.ObjectID, decidedBy identity.User) error {
		return c.affiliation.RejectJoin(ctx, requestID, decidedBy, c.field("reason"))
	})
}

func (c organizationChange) decideJoin(decide func(context.Context, primitive.ObjectID, identity.User) error) {
	requestID, err := primitive.ObjectIDFromHex(c.field("request_id"))
	if err != nil {
		c.refuse(consoleErrors{Users: oaErrorJoinRequestNotFound})
		return
	}
	if err := decide(c.r.Context(), requestID, access.ForAffiliation(c.admin)); err != nil {
		c.refuse(consoleErrors{Users: joinDecisionErrorKey(err)})
		return
	}
	http.Redirect(c.w, c.r, page.HomeOr(c.r, page.OrganizationPath("members")), http.StatusSeeOther)
}

func (c organizationChange) field(name string) string {
	return strings.TrimSpace(c.r.FormValue(name))
}

// organization has answered the request when it gives false.
func (c organizationChange) organization(purpose string) (*identity.Org, bool) {
	org, err := c.people.GetOrganizationBySlug(c.r.Context(), c.admin.OrgSlug)
	if err != nil || org == nil {
		page.LogError(c.r, err, "failed to load organization %s for %s", c.admin.OrgSlug, purpose)
		http.NotFound(c.w, c.r)
		return nil, false
	}
	return org, true
}

// pickedRoles gives a message key as refusal when a picked role is not in the catalog of org.
func (c organizationChange) pickedRoles(org *identity.Org) (roles []string, isOrgAdmin bool, refusal string) {
	roles = page.PickedRoles(c.r.Form)
	catalog := identity.PickableRoles(org.Roles)
	for _, picked := range roles {
		if identity.IsOrgAdminSlug(picked) {
			return nil, false, oaErrorInviteOrgAdminNotRole
		}
		inCatalog := func(role identity.Role) bool { return strings.TrimSpace(role.Slug) == strings.TrimSpace(picked) }
		if !slices.ContainsFunc(catalog, inCatalog) {
			return nil, false, oaErrorRoleNotFound
		}
	}
	return roles, formRequestsOrgAdmin(c.r.Form), ""
}

func (c organizationChange) refuse(errs consoleErrors) {
	c.render(c.w, c.r, c.admin, errs)
}

func (c organizationChange) fail(errs consoleErrors, err error, message string, args ...any) {
	c.renderFailure(c.w, c.r, c.admin, errs, err, message, args...)
}

func (c organizationChange) backToMembers() {
	http.Redirect(c.w, c.r, page.OrganizationPath("members"), http.StatusSeeOther)
}

func formRequestsOrgAdmin(form url.Values) bool {
	switch strings.ToLower(strings.TrimSpace(form.Get("is_org_admin"))) {
	case "1", "true", "on", "yes":
		return true
	default:
		return false
	}
}

func sameRoles(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(slug.Unique(a))), slices.Sorted(slices.Values(slug.Unique(b))))
}

// memberKey is how the forms and rows of the console name a person.
func memberKey(id, email string) string {
	return cmp.Or(strings.TrimSpace(id), strings.TrimSpace(email))
}

func memberRowsOf(rolePills []page.RoleOption, users []identity.User) []memberRow {
	eligible := make([]identity.User, 0, len(users))
	for _, orgUser := range users {
		if identity.IsPlatformAdmin(orgUser.Email) {
			continue
		}
		eligible = append(eligible, orgUser)
	}
	canLoseOrgAdmin := affiliation.CanLoseOrgAdmin(users)

	orgUsers := make([]memberRow, 0, len(eligible))
	for _, orgUser := range eligible {
		roleSlugs := orgUser.RoleSlugs
		roleOptions := make([]page.RoleOption, 0, len(rolePills))
		for _, role := range rolePills {
			roleOptions = append(roleOptions, page.RoleOption{
				Slug:     role.Slug,
				Name:     role.Name,
				Palette:  role.Palette,
				Selected: containsRole(roleSlugs, role.Slug),
			})
		}
		orgUsers = append(orgUsers, memberRow{
			UserID:                 memberKey(orgUser.ID, orgUser.Email),
			Email:                  orgUser.Email,
			Status:                 orgUser.Status,
			Activated:              !strings.EqualFold(strings.TrimSpace(orgUser.Status), "pending") && !strings.EqualFold(strings.TrimSpace(orgUser.Status), "invited"),
			IsOrgAdmin:             orgUser.IsOrgAdmin,
			OrgAdminStandingLocked: orgUser.IsOrgAdmin && !canLoseOrgAdmin,
			CanDelete:              true,
			RoleOptions:            roleOptions,
		})
	}
	return orgUsers
}

func markOwnRow(rows []memberRow, current *access.User) {
	if current == nil {
		return
	}
	selfKey := memberKey(current.IdentityUserID, current.Email)
	if selfKey == "" {
		return
	}
	for i := range rows {
		if strings.TrimSpace(rows[i].UserID) != selfKey {
			continue
		}
		rows[i].IsSelf = true
		decision := canDeleteMember(selfKey, strings.TrimSpace(rows[i].UserID))
		rows[i].CanDelete = decision.Allowed
		rows[i].DeleteReason = decision.Reason
	}
}

func inviteRowsOf(memberships []identity.Membership, roles []identity.Role, now time.Time) []inviteRow {
	orgInvites := make([]inviteRow, 0, len(memberships))
	for _, membership := range memberships {
		status := "accepted"
		if !membership.Confirmed {
			status = "pending"
			if !membership.InvitedAt.IsZero() && membership.InvitedAt.Add(7*24*time.Hour).Before(now) {
				status = "expired"
			}
		}
		roleSlugs := append([]string(nil), membership.RoleSlugs...)
		if membership.IsOrgAdmin {
			roleSlugs = slug.Unique(append(roleSlugs, "org-admin"))
		}
		orgInvites = append(orgInvites, inviteRow{
			MembershipID:   strings.TrimSpace(membership.ID),
			Email:          membership.Email,
			RoleSlugs:      roleSlugs,
			Roles:          page.RoleOptionsFor(roleSlugs, roles),
			CreatedAt:      membership.InvitedAt,
			CreatedAtLabel: page.Timestamp(membership.InvitedAt),
			Status:         status,
		})
	}
	return orgInvites
}

func onlyPending(invites []inviteRow) []inviteRow {
	pending := make([]inviteRow, 0, len(invites))
	for _, invite := range invites {
		if !strings.EqualFold(strings.TrimSpace(invite.Status), "pending") {
			continue
		}
		pending = append(pending, invite)
	}
	return pending
}
