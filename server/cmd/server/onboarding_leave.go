package main

import (
	"errors"
	"net/http"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func (s onboardingPages) Leave(w http.ResponseWriter, r *http.Request, visitor access.Verified) {
	person := access.ForAffiliation(visitor.User)
	err := s.affiliation.Leave(r.Context(), visitor.Session.Secret, person)
	switch {
	case err == nil, errors.Is(err, affiliation.ErrNotAffiliated):
		http.Redirect(w, r, page.OnboardingPath, http.StatusSeeOther)
	case errors.Is(err, affiliation.ErrSoleOrgAdmin):
		redirectHomeWithError(w, r, "home_leave_sole_admin")
	default:
		page.LogError(r, err, "failed to leave organization for user %s", person.ID)
		redirectHomeWithError(w, r, "home_leave_failed")
	}
}

func redirectHomeWithError(w http.ResponseWriter, r *http.Request, key string) {
	http.Redirect(w, r, page.HomePath+"?home_error="+key, http.StatusSeeOther)
}
