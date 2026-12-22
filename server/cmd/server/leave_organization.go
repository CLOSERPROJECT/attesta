package main

import (
	"errors"
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

func (s onboardingPages) Leave(w http.ResponseWriter, r *http.Request, visitor access.Verified) {
	user, session := visitor.User, visitor.Session
	sessionSecret := ""
	if session != nil {
		sessionSecret = strings.TrimSpace(session.Secret)
	}
	if sessionSecret == "" {
		var err error
		sessionSecret, err = access.SessionSecret(r)
		if err != nil {
			page.Fail(w, r, http.StatusUnauthorized, "unauthorized", err, "failed to read session secret for leave organization")
			return
		}
	}

	err := s.affiliation.Leave(r.Context(), sessionSecret, access.ForAffiliation(user))
	switch {
	case err == nil:
		http.Redirect(w, r, page.OnboardingPath, http.StatusSeeOther)
	case errors.Is(err, affiliation.ErrSoleOrgAdmin):
		redirectHomeWithError(w, r, "home_leave_sole_admin")
	case errors.Is(err, affiliation.ErrNotAffiliated):
		http.Redirect(w, r, page.OnboardingPath, http.StatusSeeOther)
	default:
		page.LogError(r, err, "failed to leave organization for user %s", access.ForAffiliation(user).ID)
		redirectHomeWithError(w, r, "home_leave_failed")
	}
}

func redirectHomeWithError(w http.ResponseWriter, r *http.Request, key string) {
	http.Redirect(w, r, page.HomePath+"?home_error="+key, http.StatusSeeOther)
}
