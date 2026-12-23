package organization

import (
	"errors"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
)

func TestAffiliationJoinDecideFormError(t *testing.T) {
	if got := joinDecisionErrorKey(affiliation.ErrAlreadyAffiliated); got != oaErrorJoinAlreadyAffiliated {
		t.Fatalf("got=%q", got)
	}
	if got := joinDecisionErrorKey(affiliation.ErrNotFound); got != oaErrorJoinNotFound {
		t.Fatalf("got=%q", got)
	}
	if got := joinDecisionErrorKey(affiliation.ErrNotPending); got != oaErrorJoinNotPending {
		t.Fatalf("got=%q", got)
	}
	if got := joinDecisionErrorKey(affiliation.ErrInvalidRoles); got != oaErrorJoinInvalidRoles {
		t.Fatalf("got=%q", got)
	}
	if got := joinDecisionErrorKey(errors.New("x")); got != oaErrorJoinDefault {
		t.Fatalf("got=%q", got)
	}
}
