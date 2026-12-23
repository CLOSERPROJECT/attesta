package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestHandleOnboardingHubPendingAndWithdraw(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-pending"
	user := access.User{
		IdentityUserID: "user-pending",
		Email:          "pending@example.com",
		Status:         "active",
	}
	store := taxonomy.NewMemoryStore()
	requests := affiliation.NewMemoryStore()
	idp := accesstest.People(now, map[string]access.User{sessionID: user})
	idp.GetOrganizationBySlugFunc = func(ctx context.Context, slug string) (*identity.Org, error) {
		if strings.TrimSpace(slug) != "acme" {
			return nil, identity.ErrNotFound
		}
		return &identity.Org{
			ID:   "team-1",
			Slug: "acme",
			Name: "Acme Org",
			Roles: []identity.Role{
				{Slug: "viewer", Name: "Viewer"},
			},
		}, nil
	}
	server := &Server{
		identity:   idp,
		store:      store,
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}
	server.affiliation = testAffiliation(server, requests)

	if _, err := requests.InsertJoinRequest(context.Background(), affiliation.JoinRequest{
		RequesterUserID: "user-pending",
		RequesterEmail:  "pending@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"viewer"},
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatalf("InsertJoinRequest: %v", err)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/my/onboarding", nil)
	getReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	getRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(getRec, getReq)

	if getRec.Code != http.StatusOK {
		t.Fatalf("pending hub status = %d, want %d body=%q", getRec.Code, http.StatusOK, getRec.Body.String())
	}
	body := getRec.Body.String()
	for _, want := range []string{
		testCatalogInHTML(t, "onboarding_pending_join_heading"),
		"Acme Org",
		"Viewer",
		`id="undo-request-dialog"`,
		`onclick="document.getElementById('undo-request-dialog').showModal()"`,
		`name="intent" value="withdraw"`,
		testCatalogInHTML(t, "onboarding_undo_request"),
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in pending hub, got:\n%s", want, body)
		}
	}
	for _, gone := range []string{
		`href="/my/onboarding/join"`,
		`href="/my/onboarding/request-organization"`,
		"Back to streams",
	} {
		if strings.Contains(body, gone) {
			t.Fatalf("pending hub must not contain %q, got:\n%s", gone, body)
		}
	}

	childReq := httptest.NewRequest(http.MethodGet, "/my/onboarding/join", nil)
	childReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	childRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(childRec, childReq)
	if childRec.Code != http.StatusSeeOther {
		t.Fatalf("child status = %d, want %d", childRec.Code, http.StatusSeeOther)
	}
	if loc := childRec.Header().Get("Location"); loc != "/my/onboarding" {
		t.Fatalf("child location = %q, want /my/onboarding", loc)
	}

	withdrawReq := httptest.NewRequest(http.MethodPost, "/my/onboarding", strings.NewReader("intent=withdraw"))
	withdrawReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	withdrawReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	withdrawRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(withdrawRec, withdrawReq)

	if withdrawRec.Code != http.StatusSeeOther {
		t.Fatalf("withdraw status = %d, want %d body=%q", withdrawRec.Code, http.StatusSeeOther, withdrawRec.Body.String())
	}
	if loc := withdrawRec.Header().Get("Location"); loc != "/my/onboarding" {
		t.Fatalf("withdraw location = %q, want /my/onboarding", loc)
	}
	waiting, err := server.affiliation.Waiting(context.Background(), identity.User{ID: "user-pending"})
	if err != nil {
		t.Fatalf("Waiting: %v", err)
	}
	if waiting.Any() {
		t.Fatalf("expected join request withdrawn, got %+v", waiting)
	}

	afterReq := httptest.NewRequest(http.MethodGet, "/my/onboarding", nil)
	afterReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	afterRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(afterRec, afterReq)
	if afterRec.Code != http.StatusOK {
		t.Fatalf("after withdraw status = %d body=%q", afterRec.Code, afterRec.Body.String())
	}
	afterBody := afterRec.Body.String()
	if !strings.Contains(afterBody, `href="/my/onboarding/join"`) {
		t.Fatalf("expected join CTA after withdraw, got:\n%s", afterBody)
	}
	if strings.Contains(afterBody, testCatalogInHTML(t, "onboarding_pending_join_heading")) {
		t.Fatalf("expected no pending panel after withdraw, got:\n%s", afterBody)
	}
}

func TestHandleOnboardingHubPendingOrgCreationAndWithdraw(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-org-pending"
	user := access.User{
		IdentityUserID: "user-org-pending",
		Email:          "founder@example.com",
		Status:         "active",
	}
	store := taxonomy.NewMemoryStore()
	requests := affiliation.NewMemoryStore()
	server := &Server{
		identity:   accesstest.People(now, map[string]access.User{sessionID: user}),
		store:      store,
		site:       testSite(t),
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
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

type errReadCloser struct{}

func (errReadCloser) Read([]byte) (int, error) { return 0, errors.New("boom body") }

func (errReadCloser) Close() error { return nil }

func TestHandleOnboardingParseFormAndWithdrawErrors(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-onboarding-form-err"
	user := access.User{
		IdentityUserID: "user-form-err",
		Email:          "form@example.com",
		Status:         "active",
	}
	identity := accesstest.People(now, map[string]access.User{sessionID: user})

	t.Run("hub parse form error", func(t *testing.T) {
		server := &Server{
			identity:   identity,
			store:      taxonomy.NewMemoryStore(),
			site:       testSite(t),
			authorizer: accesstest.Cerbos{},
			now:        func() time.Time { return now },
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
			identity:   identity,
			store:      taxonomy.NewMemoryStore(),
			site:       testSite(t),
			authorizer: accesstest.Cerbos{},
			now:        func() time.Time { return now },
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
			identity:   identity,
			store:      taxonomy.NewMemoryStore(),
			site:       testSite(t),
			authorizer: accesstest.Cerbos{},
			now:        func() time.Time { return now },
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
			site:        testSite(t),
			authorizer:  accesstest.Cerbos{},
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
			site:        testSite(t),
			authorizer:  accesstest.Cerbos{},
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
			site:        testSite(t),
			authorizer:  accesstest.Cerbos{},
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
			site:        testSite(t),
			authorizer:  accesstest.Cerbos{},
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
			site:        testSite(t),
			authorizer:  accesstest.Cerbos{},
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
			site:        testSite(t),
			authorizer:  accesstest.Cerbos{},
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
