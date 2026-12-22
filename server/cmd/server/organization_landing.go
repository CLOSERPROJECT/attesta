package main

import (
	"net/http"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
)

func (s organizationPages) Landing(w http.ResponseWriter, r *http.Request, visitor Verified) {
	user := visitor.User
	if !affiliation.IsAffiliated(identityUserForAffiliation(user)) {
		http.Redirect(w, r, onboardingPath(), http.StatusSeeOther)
		return
	}
	if allowed, authErr := canAccessOrgAdminConsole(r.Context(), s.authorizer, user); authErr != nil {
		logCapabilityCheckError(authErr, "cerbos check failed for organization root redirect")
	} else if allowed {
		http.Redirect(w, r, organizationPath("profile"), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, appHomePath, http.StatusSeeOther)
}
