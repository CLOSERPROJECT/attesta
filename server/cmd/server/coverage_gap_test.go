package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
)

func TestAffiliationJoinDecideFormError(t *testing.T) {
	if got := affiliationJoinDecideErrorKey(ErrAffiliationAlreadyAffiliated); got != oaErrorJoinAlreadyAffiliated {
		t.Fatalf("got=%q", got)
	}
	if got := affiliationJoinDecideErrorKey(ErrAffiliationNotFound); got != oaErrorJoinNotFound {
		t.Fatalf("got=%q", got)
	}
	if got := affiliationJoinDecideErrorKey(ErrAffiliationNotPending); got != oaErrorJoinNotPending {
		t.Fatalf("got=%q", got)
	}
	if got := affiliationJoinDecideErrorKey(ErrAffiliationInvalidRoles); got != oaErrorJoinInvalidRoles {
		t.Fatalf("got=%q", got)
	}
	if got := affiliationJoinDecideErrorKey(errors.New("x")); got != oaErrorJoinDefault {
		t.Fatalf("got=%q", got)
	}
}

func TestAffiliationOrganizationCreationErrorKey(t *testing.T) {
	if got := affiliationOrganizationCreationErrorKey(nil); got != "" {
		t.Fatalf("nil = %q, want empty", got)
	}
	if got := affiliationOrganizationCreationErrorKey(ErrAffiliationInvalidName); got != "onboarding_error_invalid_name" {
		t.Fatalf("invalid name = %q", got)
	}
	if got := affiliationOrganizationCreationErrorKey(ErrAffiliationOrganizationSlugExists); got != "onboarding_error_slug_exists" {
		t.Fatalf("slug exists = %q", got)
	}
	if got := affiliationOrganizationCreationErrorKey(errors.New("x")); got != "onboarding_error_org_creation_default" {
		t.Fatalf("default = %q", got)
	}
}

func TestHandleOnboardingJoinPageZeroClamps(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-page-zero"
	user := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-page-zero",
		Email:          "zero@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	idp := testIdentityForSessions(now, map[string]AccountUser{sessionID: user})
	var seenOffset int
	idp.ListOrganizationsPageFunc = func(_ context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
		seenOffset = opts.Offset
		return identity.OrgPage{Organizations: []identity.Org{{Slug: "acme", Name: "Acme"}}, Total: 1}, nil
	}
	server := &Server{
		identity:    idp,
		store:       NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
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

func TestHandleLeaveOrganizationUnauthAndEmptySession(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	server := &Server{
		identity:    testIdentityForSessions(now, map[string]AccountUser{}),
		store:       NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodPost, leaveOrganizationPath(), nil)
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/login?next=") {
		t.Fatalf("unauth status=%d loc=%q", rec.Code, rec.Header().Get("Location"))
	}

	// enforceAuth off + no cookie → sessionSecretFromRequest fails
	open := &Server{
		identity:    &identitytest.Store{},
		store:       NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: false,
		now:         func() time.Time { return now },
	}
	openReq := httptest.NewRequest(http.MethodPost, leaveOrganizationPath(), nil)
	openRec := httptest.NewRecorder()
	testMux(open).ServeHTTP(openRec, openReq)
	if openRec.Code != http.StatusUnauthorized {
		t.Fatalf("empty session status=%d body=%q", openRec.Code, openRec.Body.String())
	}
}

func TestSMTPMailerSendCanceledAndAuth(t *testing.T) {
	mailer := &smtpMailer{host: "127.0.0.1", port: "9", from: "a@b.c", username: "u", password: "p"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := mailer.Send(ctx, MailMessage{To: []string{"x@y.z"}, Subject: "s", Body: "b"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled err=%v", err)
	}
}

func TestHandleOrganizationRootUnauthenticated(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	server := &Server{
		identity:    testIdentityForSessions(now, map[string]AccountUser{}),
		store:       NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodGet, organizationPath(""), nil)
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther && rec.Code != http.StatusUnauthorized && rec.Code != http.StatusFound {
		t.Fatalf("status=%d", rec.Code)
	}
}

func TestSMTPMailerSecureModesDialErrors(t *testing.T) {
	msg := MailMessage{To: []string{"user@example.com"}, Subject: "s", Body: "b"}
	for _, secure := range []smtpSecureMode{smtpSecureStartTLS, smtpSecureImplicitTLS, smtpSecurePlain} {
		mailer := &smtpMailer{
			host:     "127.0.0.1",
			port:     "1",
			from:     "attesta@localhost",
			username: "user",
			password: "pass",
			secure:   secure,
		}
		err := mailer.Send(context.Background(), msg)
		if err == nil {
			t.Fatalf("secure=%v expected dial error", secure)
		}
	}
}

func TestLeaveOrganizationEmptySessionUsesCookie(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	server := &Server{
		identity:    &identitytest.Store{},
		store:       NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: false,
		now:         func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodPost, leaveOrganizationPath(), nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "cookie-secret"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	// empty AccountUser is unaffiliated → redirect onboarding
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != onboardingPath() {
		t.Fatalf("status=%d loc=%q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestAdminCategoriesParseFormErrors(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	server := &Server{store: NewMemoryStore(), tmpl: parseTestTemplates(t), authorizer: fakeAuthorizer{}, enforceAuth: true}
	for _, address := range []string{"/admin/categories", "/admin/categories/acme/subcategories"} {
		req := httptest.NewRequest(http.MethodPost, address, errReadCloser{})
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status=%d", address, rec.Code)
		}
	}
}

func TestHandleOrganizationRootUnauth(t *testing.T) {
	server := &Server{
		identity:    &identitytest.Store{},
		store:       NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         time.Now,
	}
	req := httptest.NewRequest(http.MethodGet, organizationPath(""), nil)
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther && rec.Code != http.StatusUnauthorized && rec.Code != http.StatusFound {
		t.Fatalf("status=%d", rec.Code)
	}
}
