package admin

import (
	"errors"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
)

func TestOrganizationRequestErrorKey(t *testing.T) {
	for err, want := range map[error]string{
		affiliation.ErrAlreadyAffiliated:      "onboarding_error_already_affiliated",
		affiliation.ErrNotFound:               "onboarding_error_org_creation_not_found",
		affiliation.ErrNotPending:             "onboarding_error_org_creation_not_pending",
		affiliation.ErrOrganizationSlugExists: "onboarding_error_slug_exists",
		errors.New("other"):                   "onboarding_error_org_creation_default",
	} {
		if got := organizationRequestErrorKey(err); got != want {
			t.Errorf("%v: %q, want %q", err, got, want)
		}
	}
}
