package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestHandleOnboardingJoinPageZeroClamps(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-page-zero"
	user := access.User{
		IdentityUserID: "user-page-zero",
		Email:          "zero@example.com",
		Status:         "active",
	}
	idp := accesstest.People(now, map[string]access.User{sessionID: user})
	var seenOffset int
	idp.ListOrganizationsPageFunc = func(_ context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
		seenOffset = opts.Offset
		return identity.OrgPage{Organizations: []identity.Org{{Slug: "acme", Name: "Acme"}}, Total: 1}, nil
	}
	server := &Server{
		identity:   idp,
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join?q=acme&page=0", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	if seenOffset != 0 {
		t.Fatalf("offset=%d, want 0 after clamp", seenOffset)
	}
}
