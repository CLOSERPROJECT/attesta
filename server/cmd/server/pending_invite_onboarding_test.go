package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

// Feedback loop for: invitee with only an unconfirmed Appwrite membership
// visits /my and must be sent to onboarding (not treated as affiliated).
func TestHandleHomePendingInviteRedirectsToOnboarding(t *testing.T) {
	// How the identity client reads an unconfirmed membership is tested there.
	pendingIdentity := identity.User{ID: "user-pending", Email: "pending@example.com", Status: "active"}

	server := &Server{
		store: taxonomy.NewMemoryStore(),
		site:  testSite(t),
		identity: &identitytest.Store{
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				return identity.Session{Secret: sessionSecret, ExpiresAt: time.Now().UTC().Add(time.Hour), UserID: "user-pending"}, nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return pendingIdentity, nil
			},
		},
		enforceAuth: true,
	}

	req := httptest.NewRequest(http.MethodGet, "/my", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-pending-invite"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status=%d body=%q OrgSlug=%q Status=%q IsOrgAdmin=%v (pending invite must not look affiliated)",
			rec.Code, rec.Body.String(), pendingIdentity.OrgSlug, pendingIdentity.Status, pendingIdentity.IsOrgAdmin)
	}
	if loc := rec.Header().Get("Location"); loc != page.OnboardingPath {
		t.Fatalf("location=%q, want %q (OrgSlug=%q Status=%q)", loc, page.OnboardingPath, pendingIdentity.OrgSlug, pendingIdentity.Status)
	}
}
