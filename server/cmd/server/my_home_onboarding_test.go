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
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestHandleHomeRedirectsUnaffiliatedToOnboarding(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-home-unaffiliated"
	user := access.User{
		IdentityUserID: "user-home",
		Email:          "home@example.com",
		Status:         "active",
	}
	server := &testServer{
		identity:   accesstest.People(now, map[string]access.User{sessionID: user}),
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, "/my", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d body=%q", rec.Code, http.StatusSeeOther, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != "/my/onboarding" {
		t.Fatalf("location = %q, want /my/onboarding", loc)
	}

	noticed := httptest.NewRequest(http.MethodGet, "/my?notice=home_notice_email_verified", nil)
	noticed.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	noticedRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(noticedRec, noticed)
	if noticedRec.Code != http.StatusSeeOther {
		t.Fatalf("noticed status = %d, want %d", noticedRec.Code, http.StatusSeeOther)
	}
	wantNoticed := page.WithNotice(page.OnboardingPath, "home_notice_email_verified")
	if loc := noticedRec.Header().Get("Location"); loc != wantNoticed {
		t.Fatalf("noticed location = %q, want %s", loc, wantNoticed)
	}
}

// Feedback loop for: invitee with only an unconfirmed Appwrite membership
// visits /my and must be sent to onboarding (not treated as affiliated).
func TestHandleHomePendingInviteRedirectsToOnboarding(t *testing.T) {
	// How the identity client reads an unconfirmed membership is tested there.
	pendingIdentity := identity.User{ID: "user-pending", Email: "pending@example.com", Status: "active"}

	server := &testServer{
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
