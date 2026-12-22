package main

import (
	"context"
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
)

func (s *Server) populateAccountSettings(base *PageBase, user *AccountUser) {
	if base == nil || user == nil {
		return
	}
	orgSlug := strings.TrimSpace(user.OrgSlug)
	if orgSlug == "" {
		return
	}
	base.ShowAccountSettings = true
	base.LeavePath = leaveOrganizationPath()
	base.CanLeave = s.affiliation.CanLeave(context.Background(), identityUserForAffiliation(user))
	if !base.CanLeave {
		base.LeaveReason = adminPolicySoleOrgAdminLeave
	}
	base.AccountOrgName = orgSlug
	if s.identity == nil {
		return
	}
	org, err := s.identity.GetOrganizationBySlug(context.Background(), orgSlug)
	if err != nil || org == nil {
		return
	}
	if name := strings.TrimSpace(org.Name); name != "" {
		base.AccountOrgName = name
	}
}

func (s organizationPages) Landing(w http.ResponseWriter, r *http.Request, visitor Verified) {
	user := visitor.User
	if !affiliation.IsAffiliated(identityUserForAffiliation(user)) {
		http.Redirect(w, r, onboardingPath(), http.StatusSeeOther)
		return
	}
	if allowed, authErr := s.canAccessOrgAdminConsole(r.Context(), user); authErr != nil {
		logCapabilityCheckError(authErr, "cerbos check failed for organization root redirect")
	} else if allowed {
		http.Redirect(w, r, organizationPath("profile"), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, appHomePath, http.StatusSeeOther)
}
