package main

import (
	"errors"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
)

func TestAffiliationOrganizationCreationErrorKey(t *testing.T) {
	if got := affiliationOrganizationCreationErrorKey(nil); got != "" {
		t.Fatalf("nil = %q, want empty", got)
	}
	if got := affiliationOrganizationCreationErrorKey(affiliation.ErrInvalidName); got != "onboarding_error_invalid_name" {
		t.Fatalf("invalid name = %q", got)
	}
	if got := affiliationOrganizationCreationErrorKey(affiliation.ErrOrganizationSlugExists); got != "onboarding_error_slug_exists" {
		t.Fatalf("slug exists = %q", got)
	}
	if got := affiliationOrganizationCreationErrorKey(errors.New("x")); got != "onboarding_error_org_creation_default" {
		t.Fatalf("default = %q", got)
	}
}
