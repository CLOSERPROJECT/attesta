package main

import (
	"errors"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
)

func TestAffiliationJoinDecideFormError(t *testing.T) {
	if got := affiliationJoinDecideErrorKey(affiliation.ErrAlreadyAffiliated); got != oaErrorJoinAlreadyAffiliated {
		t.Fatalf("got=%q", got)
	}
	if got := affiliationJoinDecideErrorKey(affiliation.ErrNotFound); got != oaErrorJoinNotFound {
		t.Fatalf("got=%q", got)
	}
	if got := affiliationJoinDecideErrorKey(affiliation.ErrNotPending); got != oaErrorJoinNotPending {
		t.Fatalf("got=%q", got)
	}
	if got := affiliationJoinDecideErrorKey(affiliation.ErrInvalidRoles); got != oaErrorJoinInvalidRoles {
		t.Fatalf("got=%q", got)
	}
	if got := affiliationJoinDecideErrorKey(errors.New("x")); got != oaErrorJoinDefault {
		t.Fatalf("got=%q", got)
	}
}
