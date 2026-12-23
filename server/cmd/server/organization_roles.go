package main

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func (s organizationPages) ChangeRoles(w http.ResponseWriter, r *http.Request, admin access.OrgAdmin) {
	user, sessionSecret := admin.User, admin.Session.Secret
	if err := r.ParseForm(); err != nil {
		page.Fail(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse org-admin roles form")
		return
	}
	intent := strings.TrimSpace(r.FormValue("intent"))
	if intent == "" {
		intent = "create_role"
	}
	org, err := s.identity.GetOrganizationBySlug(r.Context(), user.OrgSlug)
	if err != nil || org == nil {
		if err != nil {
			page.LogError(r, err, "failed to load organization %s for role creation", user.OrgSlug)
		}
		http.NotFound(w, r)
		return
	}
	orgUsers, listUsersErr := s.identity.ListOrganizationUsers(r.Context(), user.OrgSlug)
	if listUsersErr != nil {
		s.logAndRenderOrgAdminError(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleLoadUsersFailed}, listUsersErr, "failed to list organization users for role action in %s", user.OrgSlug)
		return
	}
	memberships, membershipsErr := s.identity.ListOrganizationMemberships(r.Context(), user.OrgSlug)
	if membershipsErr != nil {
		s.logAndRenderOrgAdminError(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleLoadUsersFailed}, membershipsErr, "failed to list organization memberships for role action in %s", user.OrgSlug)
		return
	}
	roleRows := buildOrgAdminRoleRows(org.Roles, buildOrgAdminUserRowsFromIdentity(page.RoleOptions(org.Roles), orgUsers), buildOrgAdminInviteRowsFromMemberships(memberships, org.Roles, s.nowUTC()))

	findRoleRow := func(roleSlug string) *OrgAdminRoleRow {
		for idx := range roleRows {
			if containsRole([]string{roleRows[idx].Slug}, roleSlug) {
				return &roleRows[idx]
			}
		}
		return nil
	}

	switch intent {
	case "create_role":
		name := strings.TrimSpace(r.FormValue("name"))
		palette := strings.TrimSpace(r.FormValue("palette"))
		if name == "" {
			s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleNameRequired, RoleAction: "create", RolePalette: palette})
			return
		}
		roleSlug := canonifyIdentityRoleSlug(name)
		if roleSlug == "" {
			s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleNameInvalid, RoleAction: "create", RoleName: name, RolePalette: palette})
			return
		}
		if palette == "" {
			palette = identity.DefaultPalette(name)
		}
		for _, existingRole := range ensureOrgAdminRoleOption(org.Roles) {
			if strings.EqualFold(canonifyIdentityRoleSlug(existingRole.Slug), roleSlug) {
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleSlugExists, RoleAction: "create", RoleName: name, RolePalette: palette})
				return
			}
		}
		updatedRoles := append(append([]identity.Role(nil), org.Roles...), identity.Role{
			Slug:    roleSlug,
			Name:    name,
			Palette: canonifySlug(palette),
		})
		if _, err := s.identity.UpdateOrganization(r.Context(), sessionSecret, user.OrgSlug, org.Name, org.LogoFileID, updatedRoles); err != nil {
			if isDuplicateSlugError(err) {
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleSlugExists, RoleAction: "create", RoleName: name, RolePalette: palette})
				return
			}
			s.logAndRenderOrgAdminError(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleCreateFailed, RoleAction: "create", RoleName: name, RolePalette: palette}, err, "failed to update organization %s with new role %s", user.OrgSlug, roleSlug)
			return
		}
	case "set_role":
		currentSlug := strings.TrimSpace(r.FormValue("role_slug"))
		name := strings.TrimSpace(r.FormValue("name"))
		palette := strings.TrimSpace(r.FormValue("palette"))
		if currentSlug == "" {
			s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleNotFound, RoleAction: "edit"})
			return
		}
		if name == "" {
			s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleNameRequired, RoleAction: "edit", RoleSlug: currentSlug, RolePalette: palette})
			return
		}
		targetRow := findRoleRow(currentSlug)
		if targetRow == nil {
			s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleNotFound, RoleAction: "edit", RoleSlug: currentSlug, RoleName: name, RolePalette: palette})
			return
		}
		if targetRow.InUse {
			decision := CanEditCatalogRole(true)
			s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: decision.Reason, RoleAction: "edit", RoleSlug: currentSlug, RoleName: targetRow.Name, RolePalette: targetRow.Palette})
			return
		}
		roleSlug := canonifyIdentityRoleSlug(name)
		if roleSlug == "" {
			s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleNameInvalid, RoleAction: "edit", RoleSlug: currentSlug, RoleName: name, RolePalette: palette})
			return
		}
		if palette == "" {
			palette = identity.DefaultPalette(name)
		}
		updatedRoles := append([]identity.Role(nil), org.Roles...)
		found := false
		for idx := range updatedRoles {
			if !containsRole([]string{updatedRoles[idx].Slug}, currentSlug) {
				if strings.EqualFold(canonifyIdentityRoleSlug(updatedRoles[idx].Slug), roleSlug) {
					s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleSlugExists, RoleAction: "edit", RoleSlug: currentSlug, RoleName: name, RolePalette: palette})
					return
				}
				continue
			}
			found = true
			updatedRoles[idx].Slug = roleSlug
			updatedRoles[idx].Name = name
			updatedRoles[idx].Palette = canonifySlug(palette)
			updatedRoles[idx].Color = ""
			updatedRoles[idx].Border = ""
		}
		if !found {
			s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleNotFound, RoleAction: "edit", RoleSlug: currentSlug, RoleName: name, RolePalette: palette})
			return
		}
		if _, err := s.identity.UpdateOrganization(r.Context(), sessionSecret, user.OrgSlug, org.Name, org.LogoFileID, updatedRoles); err != nil {
			if isDuplicateSlugError(err) {
				s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleSlugExists, RoleAction: "edit", RoleSlug: currentSlug, RoleName: name, RolePalette: palette})
				return
			}
			s.logAndRenderOrgAdminError(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleUpdateFailed, RoleAction: "edit", RoleSlug: currentSlug, RoleName: name, RolePalette: palette}, err, "failed to update role %s in organization %s", currentSlug, user.OrgSlug)
			return
		}
	case "delete_role":
		currentSlug := strings.TrimSpace(r.FormValue("role_slug"))
		if currentSlug == "" {
			s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleNotFound, RoleAction: "delete"})
			return
		}
		targetRow := findRoleRow(currentSlug)
		if targetRow == nil {
			s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleNotFound, RoleAction: "delete", RoleSlug: currentSlug})
			return
		}
		if decision := CanDeleteCatalogRole(len(org.Roles), targetRow.InUse); !decision.Allowed {
			s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: decision.Reason, RoleAction: "delete", RoleSlug: currentSlug, RoleName: targetRow.Name})
			return
		}
		updatedRoles := make([]identity.Role, 0, len(org.Roles))
		found := false
		for _, role := range org.Roles {
			if containsRole([]string{role.Slug}, currentSlug) {
				found = true
				continue
			}
			updatedRoles = append(updatedRoles, role)
		}
		if !found {
			s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleNotFound, RoleAction: "delete", RoleSlug: currentSlug})
			return
		}
		if _, err := s.identity.UpdateOrganization(r.Context(), sessionSecret, user.OrgSlug, org.Name, org.LogoFileID, updatedRoles); err != nil {
			s.logAndRenderOrgAdminError(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleDeleteFailed, RoleAction: "delete", RoleSlug: currentSlug, RoleName: targetRow.Name}, err, "failed to delete role %s from organization %s", currentSlug, user.OrgSlug)
			return
		}
	default:
		s.renderOrgAdminWithErrors(w, r, user, user.OrgSlug, "", OrgAdminErrors{Role: oaErrorRoleUnsupported})
		return
	}
	http.Redirect(w, r, page.OrganizationPath("roles"), http.StatusSeeOther)
}

const maxIdentityRoleNameLen = 35

var nonIdentityRoleSlugPattern = regexp.MustCompile(`[^a-z0-9]+`)

func canonifyIdentityRoleSlug(input string) string {
	normalized := strings.ToLower(strings.TrimSpace(input))
	normalized = nonIdentityRoleSlugPattern.ReplaceAllString(normalized, "")
	if len(normalized) > maxIdentityRoleNameLen {
		normalized = normalized[:maxIdentityRoleNameLen]
	}
	return normalized
}

// ensureOrgAdminRoleOption reserves the Org admin slug when checking role-name collisions.
func ensureOrgAdminRoleOption(roles []identity.Role) []identity.Role {
	for _, role := range roles {
		if identity.IsOrgAdminSlug(role.Slug) {
			return roles
		}
	}
	return append([]identity.Role{{Slug: "org-admin", Name: "Org Admin"}}, roles...)
}

func organizationRoleInUse(roleSlug string, users []OrgAdminUserRow, invites []OrgAdminInviteRow) bool {
	trimmedRoleSlug := strings.TrimSpace(roleSlug)
	if trimmedRoleSlug == "" {
		return false
	}
	for _, user := range users {
		for _, role := range user.RoleOptions {
			if role.Selected && containsRole([]string{role.Slug}, trimmedRoleSlug) {
				return true
			}
		}
	}
	for _, invite := range invites {
		if containsRole(invite.RoleSlugs, trimmedRoleSlug) {
			return true
		}
	}
	return false
}

func buildOrgAdminRoleRows(roles []identity.Role, users []OrgAdminUserRow, invites []OrgAdminInviteRow) []OrgAdminRoleRow {
	catalog := identity.PickableRoles(roles)
	rows := make([]OrgAdminRoleRow, 0, len(catalog))
	for _, role := range catalog {
		inUse := organizationRoleInUse(role.Slug, users, invites)
		decision := CanDeleteCatalogRole(len(catalog), inUse)
		rows = append(rows, OrgAdminRoleRow{
			Slug:         strings.TrimSpace(role.Slug),
			Name:         strings.TrimSpace(role.Name),
			Palette:      role.PaletteKey(),
			InUse:        inUse,
			CanDelete:    decision.Allowed,
			DeleteReason: decision.Reason,
		})
	}
	return rows
}

func containsRole(roles []string, role string) bool {
	target := strings.TrimSpace(role)
	for _, item := range roles {
		if strings.TrimSpace(item) == target {
			return true
		}
	}
	return false
}
