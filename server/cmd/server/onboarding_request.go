package main

import (
	"errors"
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

type requestView struct {
	page.Base
	BackLink  page.BackLink
	ErrorKey  string
	NameValue string
}

func (s onboardingPages) RequestForm(w http.ResponseWriter, r *http.Request, visitor access.Verified) {
	s.renderRequest(w, r, visitor.User, "", "")
}

func (s onboardingPages) Request(w http.ResponseWriter, r *http.Request, visitor access.Verified) {
	if err := r.ParseForm(); err != nil {
		page.Fail(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse organization creation request form")
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if err := s.affiliation.RequestOrganization(r.Context(), access.ForAffiliation(visitor.User), name); err != nil {
		s.renderRequest(w, r, visitor.User, requestErrorKey(err), name)
		return
	}
	http.Redirect(w, r, page.OnboardingPath, http.StatusSeeOther)
}

func requestErrorKey(err error) string {
	switch {
	case errors.Is(err, affiliation.ErrAlreadyAffiliated):
		return "onboarding_error_already_affiliated"
	case errors.Is(err, affiliation.ErrPendingExists):
		return "onboarding_error_pending_exists"
	case errors.Is(err, affiliation.ErrInvalidName):
		return "onboarding_error_invalid_name"
	case errors.Is(err, affiliation.ErrOrganizationSlugExists):
		return "onboarding_error_slug_exists"
	default:
		return "onboarding_error_org_creation_default"
	}
}

func (s onboardingPages) renderRequest(w http.ResponseWriter, r *http.Request, user *access.User, errorKey, name string) {
	view := requestView{
		Base:      s.site.BaseFor(r, user.Person(), "onboarding_request_organization_body"),
		BackLink:  backToStart,
		ErrorKey:  errorKey,
		NameValue: name,
	}
	if err := s.site.Render(w, r, "onboarding_request_organization.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
