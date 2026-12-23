package public

import (
	"context"
	"errors"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestOrganizationDirectoryFallsBackToTheSlug(t *testing.T) {
	calls := 0
	idp := &identitytest.Store{ListOrganizationsFunc: func(context.Context) ([]identity.Org, error) {
		calls++
		return []identity.Org{{Slug: "acme", Name: "Acme Glass", LogoFileID: "f1"}, {Slug: "bare"}}, nil
	}}
	directory := LoadOrganizations(t.Context(), idp)
	for slug, want := range map[string]page.OrganizationMark{
		"acme":    {Name: "Acme Glass", LogoURL: "/organization/logo/acme"},
		"bare":    {Name: "bare"},
		"unknown": {Name: "unknown"},
	} {
		if got := directory.Mark(slug); got != want {
			t.Errorf("Mark(%q) = %+v, want %+v", slug, got, want)
		}
	}
	if calls != 1 {
		t.Errorf("asked the identity store %d times, want once", calls)
	}

	idp.ListOrganizationsFunc = func(context.Context) ([]identity.Org, error) { return nil, errors.New("down") }
	if got := LoadOrganizations(t.Context(), idp).Mark("acme").Name; got != "acme" {
		t.Errorf("name = %q while the store is down, want the slug", got)
	}
}
