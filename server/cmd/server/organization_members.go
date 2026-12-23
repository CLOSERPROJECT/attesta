package main

import (
	"errors"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/slug"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func (s organizationPages) ChangeMembers(w http.ResponseWriter, r *http.Request, visitor access.OrgAdmin) {
	admin, sessionSecret := visitor.User, visitor.Session.Secret
	if s.identity == nil {
		http.Error(w, "identity unavailable", http.StatusServiceUnavailable)
		return
	}
	contentType := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(contentType, "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, organizationLogoMaxBytes())
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			if isRequestTooLarge(err) {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Organization: oaErrorLogoTooLarge})
				return
			}
			page.Fail(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse org-admin multipart form")
			return
		}
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
	} else if err := r.ParseForm(); err != nil {
		page.Fail(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse org-admin users form")
		return
	}
	intent := strings.TrimSpace(r.FormValue("intent"))
	if intent == "" {
		intent = "invite"
	}

	switch intent {
	case "invite":
		email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
		if email == "" {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorEmailRequired})
			return
		}
		org, err := s.identity.GetOrganizationBySlug(r.Context(), admin.OrgSlug)
		if err != nil || org == nil {
			if err != nil {
				page.LogError(r, err, "failed to load organization %s for invite", admin.OrgSlug)
			}
			http.NotFound(w, r)
			return
		}
		selectedRoles := requestedRoleSlugs(r.Form)
		isOrgAdmin := formRequestsOrgAdmin(r.Form)
		allowedRoles := identity.PickableRoles(org.Roles)
		allowed := make(map[string]struct{}, len(allowedRoles))
		for _, role := range allowedRoles {
			allowed[strings.TrimSpace(role.Slug)] = struct{}{}
		}
		for _, roleSlug := range selectedRoles {
			if identity.IsOrgAdminSlug(roleSlug) {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorInviteOrgAdminNotRole})
				return
			}
			if _, ok := allowed[strings.TrimSpace(roleSlug)]; !ok {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorRoleNotFound})
				return
			}
		}
		businessRoles := append([]string(nil), selectedRoles...)
		memberships, err := s.identity.ListOrganizationMemberships(r.Context(), admin.OrgSlug)
		if err != nil {
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorInviteLoadUsersFailed}, err, "failed to list memberships for organization %s during invite", admin.OrgSlug)
			return
		}
		for _, membership := range memberships {
			if !strings.EqualFold(strings.TrimSpace(membership.Email), email) {
				continue
			}
			if membership.Confirmed {
				if _, err := s.identity.SetUserRoles(r.Context(), identity.User{ID: membership.UserID}, businessRoles, isOrgAdmin); err != nil {
					s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorInviteUpdateRolesFailed}, err, "failed to update labels for invited member %s in organization %s", membership.UserID, admin.OrgSlug)
					return
				}
				http.Redirect(w, r, page.OrganizationPath("members"), http.StatusSeeOther)
				return
			}
			if roleSlugsKey(membership.RoleSlugs) == roleSlugsKey(businessRoles) && membership.IsOrgAdmin == isOrgAdmin {
				http.Redirect(w, r, page.OrganizationPath("members"), http.StatusSeeOther)
				return
			}
			if _, err := s.identity.UpdateOrganizationMembership(r.Context(), sessionSecret, admin.OrgSlug, membership.ID, businessRoles, isOrgAdmin); err != nil {
				s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorInviteFailed}, err, "failed to update membership %s in organization %s", membership.ID, admin.OrgSlug)
				return
			}
			http.Redirect(w, r, page.OrganizationPath("members"), http.StatusSeeOther)
			return
		}
		existingUser, err := s.identity.GetUserByEmail(r.Context(), email)
		switch {
		case err == nil:
			if strings.EqualFold(strings.TrimSpace(existingUser.OrgSlug), strings.TrimSpace(admin.OrgSlug)) {
				if _, err := s.identity.SetUserRoles(r.Context(), identity.User{ID: existingUser.ID}, businessRoles, isOrgAdmin); err != nil {
					s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorInviteUpdateRolesFailed}, err, "failed to update labels for existing user %s in organization %s", existingUser.ID, admin.OrgSlug)
					return
				}
				http.Redirect(w, r, page.OrganizationPath("members"), http.StatusSeeOther)
				return
			}
			if affiliation.IsAffiliated(existingUser) {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorEmailCrossOrg})
				return
			}
		case err != nil && !errors.Is(err, identity.ErrNotFound):
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorInviteLoadUserFailed}, err, "failed to look up existing user %s during invite", email)
			return
		}
		invitation := affiliation.Invitation{OrgSlug: admin.OrgSlug, Email: email, RoleSlugs: businessRoles, IsOrgAdmin: isOrgAdmin}
		if err := s.affiliation.Invite(r.Context(), sessionSecret, invitation, s.site.InviteURL(r)); err != nil {
			if errors.Is(err, affiliation.ErrAlreadyAffiliated) {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorEmailCrossOrg})
				return
			}
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Invite: oaErrorInviteFailed}, err, "failed to create invite for %s in organization %s", email, admin.OrgSlug)
			return
		}
		http.Redirect(w, r, page.OrganizationPath("members"), http.StatusSeeOther)
	case "update_org":
		name := strings.TrimSpace(r.FormValue("name"))
		if name == "" {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Organization: oaErrorOrgNameRequired})
			return
		}
		org, err := s.identity.GetOrganizationBySlug(r.Context(), admin.OrgSlug)
		if err != nil || org == nil {
			if err != nil {
				page.LogError(r, err, "failed to load organization %s for update", admin.OrgSlug)
			}
			http.NotFound(w, r)
			return
		}
		targetOrgSlug := canonifySlug(name)
		if targetOrgSlug != strings.TrimSpace(org.Slug) {
			if existing, err := s.identity.GetOrganizationBySlug(r.Context(), targetOrgSlug); err == nil && existing != nil && strings.TrimSpace(existing.ID) != strings.TrimSpace(org.ID) {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Organization: oaErrorOrgSlugExists})
				return
			}
		}
		logoUpload, logoErrMsg := s.readOrganizationLogoUpload(r)
		if logoErrMsg != "" {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Organization: logoErrMsg})
			return
		}
		previousLogoFileID := strings.TrimSpace(org.LogoFileID)
		logoFileID := previousLogoFileID
		if logoUpload != nil {
			logoFile, err := s.identity.UploadOrganizationLogo(r.Context(), targetOrgSlug, identity.File{
				Filename:    logoUpload.Filename,
				ContentType: logoUpload.ContentType,
				Data:        logoUpload.Data,
			})
			if err != nil {
				s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Organization: oaErrorLogoUploadFailed}, err, "failed to upload updated logo for organization %s", targetOrgSlug)
				return
			}
			logoFileID = logoFile.ID
		}
		updatedOrg, err := s.identity.UpdateOrganization(r.Context(), sessionSecret, admin.OrgSlug, name, logoFileID, append([]identity.Role(nil), org.Roles...))
		if err != nil {
			if isDuplicateSlugError(err) {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Organization: oaErrorOrgSlugExists})
				return
			}
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Organization: oaErrorOrgUpdateFailed}, err, "failed to update organization %s", admin.OrgSlug)
			return
		}
		if logoUpload != nil && previousLogoFileID != "" && previousLogoFileID != strings.TrimSpace(updatedOrg.LogoFileID) {
			if err := s.identity.DeleteOrganizationLogo(r.Context(), previousLogoFileID); err != nil && !errors.Is(err, identity.ErrNotFound) {
				log.Printf("failed to delete previous organization logo %q: %v", previousLogoFileID, err)
			}
		}
		http.Redirect(w, r, page.OrganizationPath("profile"), http.StatusSeeOther)
	case "set_roles":
		userID := strings.TrimSpace(r.FormValue("userId"))
		if userID == "" {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUserRequired})
			return
		}
		org, err := s.identity.GetOrganizationBySlug(r.Context(), admin.OrgSlug)
		if err != nil || org == nil {
			if err != nil {
				page.LogError(r, err, "failed to load organization %s for role update", admin.OrgSlug)
			}
			http.NotFound(w, r)
			return
		}
		targetUsers, err := s.identity.ListOrganizationUsers(r.Context(), admin.OrgSlug)
		if err != nil {
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUserNotFound}, err, "failed to list organization users for %s", admin.OrgSlug)
			return
		}
		var target *identity.User
		for idx := range targetUsers {
			targetKey := firstNonEmpty(targetUsers[idx].ID, targetUsers[idx].Email)
			if strings.TrimSpace(targetKey) == userID {
				target = &targetUsers[idx]
				break
			}
		}
		if target == nil {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUserNotFound})
			return
		}
		if identity.IsPlatformAdmin(target.Email) {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUserNotFound})
			return
		}
		selectedRoles := requestedRoleSlugs(r.Form)
		isOrgAdmin := formRequestsOrgAdmin(r.Form)
		allowedRoles := identity.PickableRoles(org.Roles)
		allowed := make(map[string]struct{}, len(allowedRoles))
		for _, role := range allowedRoles {
			allowed[strings.TrimSpace(role.Slug)] = struct{}{}
		}
		for _, roleSlug := range selectedRoles {
			if identity.IsOrgAdminSlug(roleSlug) {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorInviteOrgAdminNotRole})
				return
			}
			if _, ok := allowed[strings.TrimSpace(roleSlug)]; !ok {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorRoleNotFound})
				return
			}
		}
		if target.IsOrgAdmin && !isOrgAdmin && !affiliation.CanLoseOrgAdmin(targetUsers) {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: adminPolicySoleOrgAdminDemote})
			return
		}
		if _, err := s.identity.SetUserRoles(r.Context(), *target, selectedRoles, isOrgAdmin); err != nil {
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUsersUpdateRolesFailed}, err, "failed to update labels for user %s in organization %s", target.ID, admin.OrgSlug)
			return
		}
		http.Redirect(w, r, page.OrganizationPath("members"), http.StatusSeeOther)
	case "delete_user":
		userID := strings.TrimSpace(r.FormValue("userId"))
		if userID == "" {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUserRequired})
			return
		}
		memberships, err := s.identity.ListOrganizationMemberships(r.Context(), admin.OrgSlug)
		if err != nil {
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUserNotFound}, err, "failed to list memberships for organization %s during delete", admin.OrgSlug)
			return
		}
		var target *identity.Membership
		for idx := range memberships {
			targetKey := firstNonEmpty(memberships[idx].UserID, memberships[idx].Email)
			if strings.TrimSpace(targetKey) == userID {
				target = &memberships[idx]
				break
			}
		}
		if target == nil {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUserNotFound})
			return
		}
		if identity.IsPlatformAdmin(target.Email) {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUserNotFound})
			return
		}
		if decision := CanDeleteMember(firstNonEmpty(admin.IdentityUserID, admin.Email), firstNonEmpty(target.UserID, target.Email)); !decision.Allowed {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: decision.Reason})
			return
		}
		if err := s.affiliation.RemoveMember(r.Context(), sessionSecret, admin.OrgSlug, target.ID, target.UserID); err != nil {
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUsersDeleteFailed}, err, "failed to delete membership %s in organization %s", target.ID, admin.OrgSlug)
			return
		}
		http.Redirect(w, r, page.OrganizationPath("members"), http.StatusSeeOther)
	case "delete_invite":
		membershipID := strings.TrimSpace(r.FormValue("membership_id"))
		if membershipID == "" {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorInviteRequired})
			return
		}
		if err := s.affiliation.CancelInvitation(r.Context(), sessionSecret, admin.OrgSlug, membershipID); err != nil {
			if errors.Is(err, affiliation.ErrNotFound) {
				s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorInviteNotFound})
				return
			}
			s.logAndRenderOrgAdminError(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUsersDeleteInviteFailed}, err, "failed to delete invite membership %s in organization %s", membershipID, admin.OrgSlug)
			return
		}
		http.Redirect(w, r, page.OrganizationPath("members"), http.StatusSeeOther)
	case "approve_join":
		requestIDHex := strings.TrimSpace(r.FormValue("request_id"))
		requestID, err := primitive.ObjectIDFromHex(requestIDHex)
		if err != nil {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorJoinRequestNotFound})
			return
		}
		if err := s.affiliation.ApproveJoin(r.Context(), requestID, access.ForAffiliation(admin)); err != nil {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: affiliationJoinDecideErrorKey(err)})
			return
		}
		http.Redirect(w, r, orgAdminPostRedirect(r, page.OrganizationPath("members")), http.StatusSeeOther)
	case "reject_join":
		requestIDHex := strings.TrimSpace(r.FormValue("request_id"))
		requestID, err := primitive.ObjectIDFromHex(requestIDHex)
		if err != nil {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorJoinRequestNotFound})
			return
		}
		reason := strings.TrimSpace(r.FormValue("reason"))
		if err := s.affiliation.RejectJoin(r.Context(), requestID, access.ForAffiliation(admin), reason); err != nil {
			s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: affiliationJoinDecideErrorKey(err)})
			return
		}
		http.Redirect(w, r, orgAdminPostRedirect(r, page.OrganizationPath("members")), http.StatusSeeOther)
	default:
		s.renderOrgAdminWithErrors(w, r, admin, admin.OrgSlug, "", OrgAdminErrors{Users: oaErrorUsersUnsupported})
	}
}

// formRequestsOrgAdmin reports whether the form grants Org admin standing
// (separate from Organization roles in "roles").
func formRequestsOrgAdmin(form url.Values) bool {
	if form == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(form.Get("is_org_admin"))) {
	case "1", "true", "on", "yes":
		return true
	default:
		return false
	}
}

func roleSlugsKey(roleSlugs []string) string {
	canon := slug.Unique(roleSlugs)
	sorted := append([]string(nil), canon...)
	sort.Strings(sorted)
	return strings.Join(sorted, ",")
}

func buildOrgAdminUserRowsFromIdentity(rolePills []page.RoleOption, users []identity.User) []OrgAdminUserRow {
	eligible := make([]identity.User, 0, len(users))
	for _, orgUser := range users {
		if identity.IsPlatformAdmin(orgUser.Email) {
			continue
		}
		eligible = append(eligible, orgUser)
	}
	canLoseOrgAdmin := affiliation.CanLoseOrgAdmin(users)

	orgUsers := make([]OrgAdminUserRow, 0, len(eligible))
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
		userID := strings.TrimSpace(orgUser.ID)
		if userID == "" {
			userID = strings.TrimSpace(orgUser.Email)
		}
		orgUsers = append(orgUsers, OrgAdminUserRow{
			UserID:                 userID,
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

// annotateOrgAdminUserRows marks the current admin's row and disables self-delete.
func annotateOrgAdminUserRows(rows []OrgAdminUserRow, current *access.User) {
	if current == nil {
		return
	}
	selfKey := firstNonEmpty(strings.TrimSpace(current.IdentityUserID), strings.TrimSpace(current.Email))
	if selfKey == "" {
		return
	}
	for i := range rows {
		if strings.TrimSpace(rows[i].UserID) != selfKey {
			continue
		}
		rows[i].IsSelf = true
		decision := CanDeleteMember(selfKey, strings.TrimSpace(rows[i].UserID))
		rows[i].CanDelete = decision.Allowed
		rows[i].DeleteReason = decision.Reason
	}
}

func buildOrgAdminInviteRowsFromMemberships(memberships []identity.Membership, roles []identity.Role, now time.Time) []OrgAdminInviteRow {
	orgInvites := make([]OrgAdminInviteRow, 0, len(memberships))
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
		orgInvites = append(orgInvites, OrgAdminInviteRow{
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

func pendingOrgAdminInviteRows(invites []OrgAdminInviteRow) []OrgAdminInviteRow {
	pending := make([]OrgAdminInviteRow, 0, len(invites))
	for _, invite := range invites {
		if !strings.EqualFold(strings.TrimSpace(invite.Status), "pending") {
			continue
		}
		pending = append(pending, invite)
	}
	return pending
}
