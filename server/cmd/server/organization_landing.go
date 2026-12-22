package main

import (
	"net/http"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

func (s organizationPages) Landing(w http.ResponseWriter, r *http.Request, visitor access.Verified) {
	user := visitor.User
	if !affiliation.IsAffiliated(access.ForAffiliation(user)) {
		http.Redirect(w, r, page.OnboardingPath, http.StatusSeeOther)
		return
	}
	if allowed, authErr := s.guards().MayOpenOrgConsole(r.Context(), user); authErr != nil {
		logCapabilityCheckError(authErr, "cerbos check failed for organization root redirect")
	} else if allowed {
		http.Redirect(w, r, page.OrganizationPath("profile"), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, page.HomePath, http.StatusSeeOther)
}
