package onboarding

import (
	"errors"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
)

func TestErrorKeys(t *testing.T) {
	other := errors.New("other")
	for name, form := range map[string]struct {
		key  func(error) string
		want map[error]string
	}{
		"join": {joinErrorKey, map[error]string{
			affiliation.ErrAlreadyAffiliated: "onboarding_error_already_affiliated",
			affiliation.ErrPendingExists:     "onboarding_error_pending_exists",
			affiliation.ErrNotFound:          "onboarding_error_org_not_found",
			affiliation.ErrInvalidRoles:      "onboarding_error_invalid_roles",
			other:                            "onboarding_error_join_default",
		}},
		"request": {requestErrorKey, map[error]string{
			affiliation.ErrAlreadyAffiliated:      "onboarding_error_already_affiliated",
			affiliation.ErrPendingExists:          "onboarding_error_pending_exists",
			affiliation.ErrInvalidName:            "onboarding_error_invalid_name",
			affiliation.ErrOrganizationSlugExists: "onboarding_error_slug_exists",
			other:                                 "onboarding_error_org_creation_default",
		}},
		"invitation": {invitationErrorKey, map[error]string{
			affiliation.ErrAlreadyAffiliated: "onboarding_error_already_affiliated",
			affiliation.ErrNotFound:          "onboarding_error_invite_not_found",
			other:                            "onboarding_error_invite_default",
		}},
	} {
		t.Run(name, func(t *testing.T) {
			for err, want := range form.want {
				if got := form.key(err); got != want {
					t.Errorf("%v: %q, want %q", err, got, want)
				}
			}
		})
	}
}
