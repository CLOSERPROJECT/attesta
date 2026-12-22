package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestHandleOnboardingHubPendingOrgCreationAndWithdraw(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-org-pending"
	user := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-org-pending",
		Email:          "founder@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	store := taxonomy.NewMemoryStore()
	requests := affiliation.NewMemoryStore()
	server := &Server{
		identity:    testIdentityForSessions(now, map[string]AccountUser{sessionID: user}),
		store:       store,
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	server.affiliation = testAffiliation(server, requests)

	if _, err := requests.InsertOrganizationCreationRequest(context.Background(), affiliation.OrganizationCreationRequest{
		RequesterUserID: "user-org-pending",
		RequesterEmail:  "founder@example.com",
		ProposedName:    "Fresh Co",
		ProposedSlug:    "fresh-co",
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatalf("InsertOrganizationCreationRequest: %v", err)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/my/onboarding", nil)
	getReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	getRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%q", getRec.Code, getRec.Body.String())
	}
	body := getRec.Body.String()
	for _, want := range []string{
		testCatalogInHTML(t, "onboarding_pending_org_heading"),
		"Fresh Co",
		`id="undo-request-dialog"`,
		`name="intent" value="withdraw"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in pending org hub, got:\n%s", want, body)
		}
	}

	childReq := httptest.NewRequest(http.MethodGet, "/my/onboarding/request-organization", nil)
	childReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	childRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(childRec, childReq)
	if childRec.Code != http.StatusSeeOther || childRec.Header().Get("Location") != "/my/onboarding" {
		t.Fatalf("child redirect status=%d loc=%q", childRec.Code, childRec.Header().Get("Location"))
	}

	withdrawReq := httptest.NewRequest(http.MethodPost, "/my/onboarding", strings.NewReader("intent=withdraw"))
	withdrawReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	withdrawReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	withdrawRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(withdrawRec, withdrawReq)
	if withdrawRec.Code != http.StatusSeeOther {
		t.Fatalf("withdraw status=%d body=%q", withdrawRec.Code, withdrawRec.Body.String())
	}
	waiting, err := server.affiliation.Waiting(context.Background(), identity.User{ID: "user-org-pending"})
	if err != nil || waiting.Any() {
		t.Fatalf("expected withdrawn, waiting=%+v err=%v", waiting, err)
	}
}

func TestHandleOnboardingHubEdgePaths(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-edges"
	user := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-edges",
		Email:          "edges@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	server := &Server{
		identity:    testIdentityForSessions(now, map[string]AccountUser{sessionID: user}),
		store:       taxonomy.NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	t.Run("unknown route", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/my/onboarding/nope", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status=%d", rec.Code)
		}
	})

	t.Run("method not allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPut, "/my/onboarding", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status=%d", rec.Code)
		}
	})

	t.Run("unsupported intent", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/my/onboarding", strings.NewReader("intent=noop"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("withdraw with nothing pending redirects", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/my/onboarding", strings.NewReader("intent=withdraw"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/my/onboarding" {
			t.Fatalf("status=%d loc=%q", rec.Code, rec.Header().Get("Location"))
		}
	})

	t.Run("pending join without org name falls back to slug", func(t *testing.T) {
		store := taxonomy.NewMemoryStore()
		requests := affiliation.NewMemoryStore()
		idp := testIdentityForSessions(now, map[string]AccountUser{sessionID: user})
		idp.GetOrganizationBySlugFunc = func(_ context.Context, _ string) (*identity.Org, error) {
			return nil, identity.ErrNotFound
		}
		srv := &Server{
			identity:    idp,
			store:       store,
			tmpl:        parseTestTemplates(t),
			authorizer:  fakeAuthorizer{},
			enforceAuth: true,
			now:         func() time.Time { return now },
		}
		srv.affiliation = testAffiliation(srv, requests)
		if _, err := requests.InsertJoinRequest(context.Background(), affiliation.JoinRequest{
			RequesterUserID: "user-edges",
			RequesterEmail:  "edges@example.com",
			OrgSlug:         "ghost-org",
			RoleSlugs:       []string{"viewer"},
			CreatedAt:       now,
			UpdatedAt:       now,
		}); err != nil {
			t.Fatalf("InsertJoinRequest: %v", err)
		}
		req := httptest.NewRequest(http.MethodGet, "/my/onboarding", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(srv).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d", rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "ghost-org") {
			t.Fatalf("expected slug fallback, got:\n%s", rec.Body.String())
		}
	})
}

func TestHandleOnboardingJoinPOSTValidationErrors(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-join-post"
	user := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-join-post",
		Email:          "joiner@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	idp := testIdentityForSessions(now, map[string]AccountUser{sessionID: user})
	idp.GetOrganizationBySlugFunc = func(_ context.Context, slug string) (*identity.Org, error) {
		if strings.TrimSpace(slug) != "acme" {
			return nil, identity.ErrNotFound
		}
		return &identity.Org{
			ID:   "team-acme",
			Slug: "acme",
			Name: "Acme Org",
			Roles: []identity.Role{
				{Slug: "viewer", Name: "Viewer"},
				{Slug: "editor", Name: "Editor"},
			},
		}, nil
	}
	idp.ListOrganizationsPageFunc = func(_ context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
		return identity.OrgPage{
			Organizations: []identity.Org{{Slug: "acme", Name: "Acme Org"}},
			Total:         1,
		}, nil
	}
	server := &Server{
		identity:    idp,
		store:       taxonomy.NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	t.Run("invalid roles render form error", func(t *testing.T) {
		form := url.Values{
			"org_slug": {"acme"},
			"roles":    {"not-a-role"},
			"q":        {"acme"},
			"page":     {"1"},
		}
		req := httptest.NewRequest(http.MethodPost, "/my/onboarding/join", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if !strings.Contains(body, testCatalogInHTML(t, "onboarding_error_invalid_roles")) {
			t.Fatalf("expected invalid roles message, got:\n%s", body)
		}
	})

	t.Run("org not found render form error", func(t *testing.T) {
		form := url.Values{
			"org_slug": {"missing"},
			"roles":    {"viewer"},
		}
		req := httptest.NewRequest(http.MethodPost, "/my/onboarding/join", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), testCatalogInHTML(t, "onboarding_error_org_not_found")) {
			t.Fatalf("expected not found message, got:\n%s", rec.Body.String())
		}
	})

	t.Run("join method not allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, "/my/onboarding/join", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status=%d", rec.Code)
		}
	})
}

func TestHandleOnboardingJoinPaginationClamp(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-join-page"
	user := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-join-page",
		Email:          "pager@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	idp := testIdentityForSessions(now, map[string]AccountUser{sessionID: user})
	var offsets []int
	idp.ListOrganizationsPageFunc = func(_ context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
		offsets = append(offsets, opts.Offset)
		orgs := make([]identity.Org, 0)
		if opts.Offset < onboardingJoinSearchLimit {
			orgs = append(orgs, identity.Org{Slug: "acme", Name: "Acme"})
		}
		return identity.OrgPage{Organizations: orgs, Total: onboardingJoinSearchLimit + 3}, nil
	}
	server := &Server{
		identity:    idp,
		store:       taxonomy.NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join?q=acme&page=99", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
	if len(offsets) < 2 {
		t.Fatalf("expected clamp refetch, offsets=%v", offsets)
	}
	if offsets[0] != 98*onboardingJoinSearchLimit {
		t.Fatalf("first offset=%d", offsets[0])
	}
	if offsets[1] != onboardingJoinSearchLimit {
		t.Fatalf("clamped offset=%d, want %d", offsets[1], onboardingJoinSearchLimit)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "page=2") && !strings.Contains(body, ">2<") {
		// page numbers rendered; ensure we landed on last page content path
		if !strings.Contains(body, "Acme") && !strings.Contains(body, testCatalogInHTML(t, "onboarding_join_title")) {
			t.Fatalf("unexpected join page body:\n%s", body)
		}
	}
}

func TestHandleOnboardingJoinSelectedOrgNotFound(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-join-selected"
	user := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-join-selected",
		Email:          "selected@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	idp := testIdentityForSessions(now, map[string]AccountUser{sessionID: user})
	idp.GetOrganizationBySlugFunc = func(_ context.Context, _ string) (*identity.Org, error) {
		return nil, identity.ErrNotFound
	}
	server := &Server{
		identity:    idp,
		store:       taxonomy.NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join?org=missing", nil)
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-Target", "join-org-dialog-body")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), testCatalogInHTML(t, "onboarding_error_org_not_found")) {
		t.Fatalf("expected org not found form error, got:\n%s", rec.Body.String())
	}
}

func TestHandleOnboardingRequestOrganizationPOSTValidation(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-req-org"
	user := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-req-org",
		Email:          "req@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	server := &Server{
		identity:    testIdentityForSessions(now, map[string]AccountUser{sessionID: user}),
		store:       taxonomy.NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	t.Run("empty name form error", func(t *testing.T) {
		form := url.Values{"name": {"   "}}
		req := httptest.NewRequest(http.MethodPost, "/my/onboarding/request-organization", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), testCatalogInHTML(t, "onboarding_error_invalid_name")) {
			t.Fatalf("expected invalid name message, got:\n%s", rec.Body.String())
		}
	})

	t.Run("method not allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPatch, "/my/onboarding/request-organization", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status=%d", rec.Code)
		}
	})
}

func TestNormalizeOnboardingJoinPage(t *testing.T) {
	if got := normalizeOnboardingJoinPage(0, 25); got != 1 {
		t.Fatalf("raw<1 got=%d", got)
	}
	if got := normalizeOnboardingJoinPage(-3, 25); got != 1 {
		t.Fatalf("negative got=%d", got)
	}
	if got := normalizeOnboardingJoinPage(99, 25); got != 3 {
		t.Fatalf("clamp high got=%d want 3", got)
	}
	if got := normalizeOnboardingJoinPage(2, 0); got != 1 {
		t.Fatalf("empty total got=%d", got)
	}
	if got := normalizeOnboardingJoinPage(2, 25); got != 2 {
		t.Fatalf("in range got=%d", got)
	}
}

func TestIdentityUserForAffiliationNil(t *testing.T) {
	if got := identityUserForAffiliation(nil); got.ID != "" || got.Email != "" {
		t.Fatalf("nil user = %+v", got)
	}
}

func TestRedirectOnboardingIfPendingStoreError(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-pending-err"
	user := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-pending-err",
		Email:          "err@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	hook := failingAffiliationStore{Store: affiliation.NewMemoryStore(), findJoinErr: errors.New("store down")}
	server := &Server{
		identity:    testIdentityForSessions(now, map[string]AccountUser{sessionID: user}),
		store:       taxonomy.NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
		affiliation: affiliation.New(testIdentityForSessions(now, map[string]AccountUser{sessionID: user}), hook, &mail.Recorder{}, func() time.Time { return now }, nil),
	}

	req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
}

type errReadCloser struct{}

func (errReadCloser) Read([]byte) (int, error) { return 0, errors.New("boom body") }
func (errReadCloser) Close() error             { return nil }

func TestHandleOnboardingParseFormAndWithdrawErrors(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-form-err"
	user := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-form-err",
		Email:          "form@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	identity := testIdentityForSessions(now, map[string]AccountUser{sessionID: user})

	t.Run("hub parse form error", func(t *testing.T) {
		server := &Server{
			identity:    identity,
			store:       taxonomy.NewMemoryStore(),
			tmpl:        parseTestTemplates(t),
			authorizer:  fakeAuthorizer{},
			enforceAuth: true,
			now:         func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodPost, "/my/onboarding", errReadCloser{})
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("join parse form error", func(t *testing.T) {
		server := &Server{
			identity:    identity,
			store:       taxonomy.NewMemoryStore(),
			tmpl:        parseTestTemplates(t),
			authorizer:  fakeAuthorizer{},
			enforceAuth: true,
			now:         func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodPost, "/my/onboarding/join", errReadCloser{})
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d", rec.Code)
		}
	})

	t.Run("request org parse form error", func(t *testing.T) {
		server := &Server{
			identity:    identity,
			store:       taxonomy.NewMemoryStore(),
			tmpl:        parseTestTemplates(t),
			authorizer:  fakeAuthorizer{},
			enforceAuth: true,
			now:         func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodPost, "/my/onboarding/request-organization", errReadCloser{})
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d", rec.Code)
		}
	})

	t.Run("withdraw join load error", func(t *testing.T) {
		hook := failingAffiliationStore{Store: affiliation.NewMemoryStore(), findJoinErr: errors.New("join load failed")}
		server := &Server{
			identity:    identity,
			store:       taxonomy.NewMemoryStore(),
			tmpl:        parseTestTemplates(t),
			authorizer:  fakeAuthorizer{},
			enforceAuth: true,
			now:         func() time.Time { return now },
			affiliation: affiliation.New(identity, hook, &mail.Recorder{}, func() time.Time { return now }, nil),
		}
		req := httptest.NewRequest(http.MethodPost, "/my/onboarding", strings.NewReader("intent=withdraw"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("withdraw join fails renders form error", func(t *testing.T) {
		requests := affiliation.NewMemoryStore()
		if _, err := requests.InsertJoinRequest(t.Context(), affiliation.JoinRequest{RequesterUserID: "user-form-err"}); err != nil {
			t.Fatal(err)
		}
		hook := failingAffiliationStore{Store: requests, deleteJoinErr: errors.New("cannot delete")}
		server := &Server{
			identity:    identity,
			store:       taxonomy.NewMemoryStore(),
			tmpl:        parseTestTemplates(t),
			authorizer:  fakeAuthorizer{},
			enforceAuth: true,
			now:         func() time.Time { return now },
			affiliation: affiliation.New(identity, hook, &mail.Recorder{}, func() time.Time { return now }, nil),
		}
		req := httptest.NewRequest(http.MethodPost, "/my/onboarding", strings.NewReader("intent=withdraw"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), testCatalogInHTML(t, "onboarding_error_withdraw_default")) {
			t.Fatalf("expected withdraw form error, got:\n%s", rec.Body.String())
		}
	})

	t.Run("withdraw org load error", func(t *testing.T) {
		hook := failingAffiliationStore{Store: affiliation.NewMemoryStore(), findCreationErr: errors.New("org load failed")}
		server := &Server{
			identity:    identity,
			store:       taxonomy.NewMemoryStore(),
			tmpl:        parseTestTemplates(t),
			authorizer:  fakeAuthorizer{},
			enforceAuth: true,
			now:         func() time.Time { return now },
			affiliation: affiliation.New(identity, hook, &mail.Recorder{}, func() time.Time { return now }, nil),
		}
		req := httptest.NewRequest(http.MethodPost, "/my/onboarding", strings.NewReader("intent=withdraw"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status=%d", rec.Code)
		}
	})

	t.Run("withdraw org fails renders form error", func(t *testing.T) {
		requests := affiliation.NewMemoryStore()
		if _, err := requests.InsertOrganizationCreationRequest(t.Context(), affiliation.OrganizationCreationRequest{RequesterUserID: "user-form-err", ProposedName: "X", ProposedSlug: "x"}); err != nil {
			t.Fatal(err)
		}
		hook := failingAffiliationStore{Store: requests, deleteCreationErr: errors.New("cannot delete org")}
		server := &Server{
			identity:    identity,
			store:       taxonomy.NewMemoryStore(),
			tmpl:        parseTestTemplates(t),
			authorizer:  fakeAuthorizer{},
			enforceAuth: true,
			now:         func() time.Time { return now },
			affiliation: affiliation.New(identity, hook, &mail.Recorder{}, func() time.Time { return now }, nil),
		}
		req := httptest.NewRequest(http.MethodPost, "/my/onboarding", strings.NewReader("intent=withdraw"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), testCatalogInHTML(t, "onboarding_error_withdraw_default")) {
			t.Fatalf("expected withdraw form error, got:\n%s", rec.Body.String())
		}
	})

	t.Run("hub render join pending load error", func(t *testing.T) {
		hook := failingAffiliationStore{Store: affiliation.NewMemoryStore(), findJoinErr: errors.New("hub join failed")}
		server := &Server{
			identity:    identity,
			store:       taxonomy.NewMemoryStore(),
			tmpl:        parseTestTemplates(t),
			authorizer:  fakeAuthorizer{},
			enforceAuth: true,
			now:         func() time.Time { return now },
			affiliation: affiliation.New(identity, hook, &mail.Recorder{}, func() time.Time { return now }, nil),
		}
		req := httptest.NewRequest(http.MethodGet, "/my/onboarding", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status=%d", rec.Code)
		}
	})

	t.Run("hub render org pending load error", func(t *testing.T) {
		hook := failingAffiliationStore{Store: affiliation.NewMemoryStore(), findCreationErr: errors.New("hub org failed")}
		server := &Server{
			identity:    identity,
			store:       taxonomy.NewMemoryStore(),
			tmpl:        parseTestTemplates(t),
			authorizer:  fakeAuthorizer{},
			enforceAuth: true,
			now:         func() time.Time { return now },
			affiliation: affiliation.New(identity, hook, &mail.Recorder{}, func() time.Time { return now }, nil),
		}
		req := httptest.NewRequest(http.MethodGet, "/my/onboarding", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status=%d", rec.Code)
		}
	})
}

func TestHandleOnboardingJoinSearchAndOrgLoadErrors(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-search-err"
	user := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-search-err",
		Email:          "search@example.com",
		Status:         "active",
		CreatedAt:      now,
	}

	t.Run("search error", func(t *testing.T) {
		idp := testIdentityForSessions(now, map[string]AccountUser{sessionID: user})
		idp.ListOrganizationsPageFunc = func(_ context.Context, _ identity.OrgListOptions) (identity.OrgPage, error) {
			return identity.OrgPage{}, errors.New("search failed")
		}
		server := &Server{
			identity:    idp,
			store:       taxonomy.NewMemoryStore(),
			tmpl:        parseTestTemplates(t),
			authorizer:  fakeAuthorizer{},
			enforceAuth: true,
			now:         func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join?q=acme", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status=%d", rec.Code)
		}
	})

	t.Run("selected org load error", func(t *testing.T) {
		idp := testIdentityForSessions(now, map[string]AccountUser{sessionID: user})
		idp.GetOrganizationBySlugFunc = func(_ context.Context, _ string) (*identity.Org, error) {
			return nil, errors.New("org lookup failed")
		}
		server := &Server{
			identity:    idp,
			store:       taxonomy.NewMemoryStore(),
			tmpl:        parseTestTemplates(t),
			authorizer:  fakeAuthorizer{},
			enforceAuth: true,
			now:         func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join?org=acme", nil)
		req.Header.Set("HX-Request", "true")
		req.Header.Set("HX-Target", "join-org-dialog-body")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status=%d", rec.Code)
		}
	})

	t.Run("page clamp refetch error", func(t *testing.T) {
		idp := testIdentityForSessions(now, map[string]AccountUser{sessionID: user})
		calls := 0
		idp.ListOrganizationsPageFunc = func(_ context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
			calls++
			if calls == 1 {
				return identity.OrgPage{Total: onboardingJoinSearchLimit + 1}, nil
			}
			return identity.OrgPage{}, errors.New("refetch failed")
		}
		server := &Server{
			identity:    idp,
			store:       taxonomy.NewMemoryStore(),
			tmpl:        parseTestTemplates(t),
			authorizer:  fakeAuthorizer{},
			enforceAuth: true,
			now:         func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, "/my/onboarding/join?q=acme&page=99", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status=%d", rec.Code)
		}
	})

	t.Run("unauthenticated onboarding", func(t *testing.T) {
		server := &Server{
			identity:    testIdentityForSessions(now, map[string]AccountUser{}),
			store:       taxonomy.NewMemoryStore(),
			tmpl:        parseTestTemplates(t),
			authorizer:  fakeAuthorizer{},
			enforceAuth: true,
			now:         func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, "/my/onboarding", nil)
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther && rec.Code != http.StatusUnauthorized && rec.Code != http.StatusFound {
			t.Fatalf("status=%d", rec.Code)
		}
	})
}

func TestMapAffiliationFormErrorBranches(t *testing.T) {
	keys := affiliationFormErrorKeys{
		AlreadyAffiliated:      "a",
		PendingExists:          "p",
		NotFound:               "n",
		NotPending:             "np",
		InvalidRoles:           "ir",
		InvalidName:            "in",
		OrganizationSlugExists: "ose",
		Default:                "d",
	}
	if got := mapAffiliationFormErrorKey(nil, keys); got != "" {
		t.Fatalf("nil=%q", got)
	}
	cases := []struct {
		err  error
		want string
	}{
		{affiliation.ErrAlreadyAffiliated, "a"},
		{affiliation.ErrPendingExists, "p"},
		{affiliation.ErrNotFound, "n"},
		{affiliation.ErrNotPending, "np"},
		{affiliation.ErrInvalidRoles, "ir"},
		{affiliation.ErrInvalidName, "in"},
		{affiliation.ErrOrganizationSlugExists, "ose"},
		{errors.New("other"), "d"},
	}
	for _, tc := range cases {
		if got := mapAffiliationFormErrorKey(tc.err, keys); got != tc.want {
			t.Fatalf("err=%v got=%q want=%q", tc.err, got, tc.want)
		}
	}
	if got := affiliationWithdrawErrorKey(affiliation.ErrNotPending); got != "onboarding_error_withdraw_not_pending" {
		t.Fatalf("withdraw not pending=%q", got)
	}
	if got := affiliationInviteErrorKey(affiliation.ErrAlreadyAffiliated); got != "onboarding_error_already_affiliated" {
		t.Fatalf("invite already affiliated=%q", got)
	}
	if got := affiliationInviteErrorKey(affiliation.ErrNotFound); got != "onboarding_error_invite_not_found" {
		t.Fatalf("invite not found=%q", got)
	}
	if got := affiliationInviteErrorKey(errors.New("boom")); got != "onboarding_error_invite_default" {
		t.Fatalf("invite default=%q", got)
	}
}

func TestOnboardingHubInviteErrorsAndPendingLoadFailure(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-invite-errors"
	account := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-invitee",
		Email:          "invitee@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	idp := testIdentityForSessions(now, map[string]AccountUser{sessionID: account})
	idp.ListUserMembershipsFunc = func(ctx context.Context, userID string) ([]identity.Membership, error) {
		return nil, errors.New("invite list failed")
	}
	server := &Server{
		identity:    idp,
		store:       taxonomy.NewMemoryStore(),
		tmpl:        parseTestTemplates(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	req := httptest.NewRequest(http.MethodGet, onboardingPath(), nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("pending invite load status=%d body=%q", rec.Code, rec.Body.String())
	}

	idp.ListUserMembershipsFunc = func(ctx context.Context, userID string) ([]identity.Membership, error) {
		return nil, nil
	}
	server.tmpl = parseTestTemplates(t)

	acceptReq := httptest.NewRequest(http.MethodPost, onboardingPath(), strings.NewReader("intent=accept_invite&membership_id=missing"))
	acceptReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	acceptReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	acceptRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(acceptRec, acceptReq)
	if acceptRec.Code != http.StatusOK || !strings.Contains(acceptRec.Body.String(), testCatalogInHTML(t, "onboarding_error_invite_not_found")) {
		t.Fatalf("accept error status=%d body=%q", acceptRec.Code, acceptRec.Body.String())
	}

	rejectReq := httptest.NewRequest(http.MethodPost, onboardingPath(), strings.NewReader("intent=reject_invite&membership_id=missing"))
	rejectReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rejectReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rejectRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rejectRec, rejectReq)
	if rejectRec.Code != http.StatusOK || !strings.Contains(rejectRec.Body.String(), testCatalogInHTML(t, "onboarding_error_invite_not_found")) {
		t.Fatalf("reject error status=%d body=%q", rejectRec.Code, rejectRec.Body.String())
	}
}

func TestRoleLabelsForSlugsEdges(t *testing.T) {
	if got := roleLabelsForSlugs(nil, nil); got != "" {
		t.Fatalf("empty=%q", got)
	}
	got := roleLabelsForSlugs([]identity.Role{
		{Slug: "", Name: "ignored"},
		{Slug: "viewer", Name: ""},
		{Slug: "editor", Name: "Editor"},
	}, []string{"", "missing", "viewer", "editor"})
	if got != "missing, viewer, Editor" {
		t.Fatalf("labels=%q", got)
	}
}
