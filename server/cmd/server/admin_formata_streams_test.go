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
)

func newAdminFormataStreamServer(t *testing.T) (*Server, FormataBuilderStream, primitive.ObjectID) {
	t.Helper()
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	saved, err := store.SaveFormataBuilderStream(t.Context(), FormataBuilderStream{
		Stream:    workflowStreamYAML("Admin Formata Stream"),
		UpdatedAt: now,
	})
	if err != nil {
		t.Fatalf("SaveFormataBuilderStream: %v", err)
	}
	processID := primitive.NewObjectID()
	store.SeedProcess(Process{
		ID:          processID,
		WorkflowKey: saved.ID.Hex(),
		Name:        "Pilot batch",
		CreatedAt:   now,
		Status:      "active",
		Progress: map[string]ProcessStep{
			"1_1": {State: "pending"},
		},
	})

	server := &Server{
		authorizer:  fakeAuthorizer{},
		store:       store,
		tmpl:        parseTestTemplates(t),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	if _, err := server.workflowByKey(saved.ID.Hex()); err != nil {
		t.Fatalf("workflowByKey: %v", err)
	}
	return server, saved, processID
}

// assertAdminFormataPathChrome checks admin PathBase, optional LiveUpdates marker, Platform Admin crumbs,
// and any list/detail-specific substrings (DetailHref, hx-get, stream title, instance label, …).
func assertAdminFormataPathChrome(t *testing.T, body, workflowKey, liveMarker string, mustContain ...string) {
	t.Helper()
	wantPath := `data-workflow-path="/admin/streams/` + workflowKey + `"`
	if !strings.Contains(body, wantPath) {
		t.Fatalf("admin Formata must stamp admin workflow path for SSE, want %q, got:\n%s", wantPath, body)
	}
	if strings.Contains(body, `/my/streams/`+workflowKey) {
		t.Fatalf("admin Formata must not link into /my/streams/…, got:\n%s", body)
	}
	if liveMarker != "" && !strings.Contains(body, liveMarker) {
		t.Fatalf("admin Formata LiveUpdates missing %q, got:\n%s", liveMarker, body)
	}
	for _, want := range append([]string{">Platform admin<", ">Stages<"}, mustContain...) {
		if !strings.Contains(body, want) {
			t.Fatalf("admin Formata PathBase chrome missing %q, got:\n%s", want, body)
		}
	}
}

// assertMyFormataPathChrome checks /my PathBase, no admin paths, no Platform Admin crumb,
// optional LiveUpdates marker, and any list/detail-specific substrings.
func assertMyFormataPathChrome(t *testing.T, body, workflowKey, liveMarker string, mustContain ...string) {
	t.Helper()
	wantPath := `data-workflow-path="/my/streams/` + workflowKey + `"`
	if !strings.Contains(body, wantPath) {
		t.Fatalf("/my Formata must stamp /my workflow path for SSE, want %q, got:\n%s", wantPath, body)
	}
	if strings.Contains(body, `/admin/streams/`+workflowKey) {
		t.Fatalf("/my Formata must not use admin stream paths, got:\n%s", body)
	}
	if strings.Contains(body, ">Platform admin<") {
		t.Fatalf("/my Formata must not use platform admin breadcrumbs, got:\n%s", body)
	}
	if liveMarker != "" && !strings.Contains(body, liveMarker) {
		t.Fatalf("/my Formata LiveUpdates missing %q, got:\n%s", liveMarker, body)
	}
	for _, want := range mustContain {
		if !strings.Contains(body, want) {
			t.Fatalf("/my Formata PathBase chrome missing %q, got:\n%s", want, body)
		}
	}
}

func TestHandleAdminFormataStreamListUsesAdminPathBase(t *testing.T) {
	server, saved, processID := newAdminFormataStreamServer(t)
	key := saved.ID.Hex()

	req := httptest.NewRequest(http.MethodGet, "/admin/streams/"+key+"/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()
	server.handleAdminStreamRoutes(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	assertAdminFormataPathChrome(t, rec.Body.String(), key, `data-stream-list-live="1"`,
		`href="/admin/streams/`+key+`/instance/`+processID.Hex()+`"`,
		`hx-get="/admin/streams/`+key+`/`,
		`href="/admin/stages"`,
		"Stage: Admin Formata Stream",
	)
}

func TestHandleAdminFormataStreamInstanceUsesAdminPathBase(t *testing.T) {
	server, saved, processID := newAdminFormataStreamServer(t)
	key := saved.ID.Hex()
	path := "/admin/streams/" + key + "/instance/" + processID.Hex()

	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()
	server.handleAdminStreamRoutes(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	assertAdminFormataPathChrome(t, rec.Body.String(), key, `data-live-updates="1"`,
		`href="/admin/streams/`+key+`"`,
		"Stage: Admin Formata Stream",
		"Instance: Pilot batch",
	)
}

func TestHandleMyFormataStreamListKeepsMyPathBase(t *testing.T) {
	server, saved, processID := newAdminFormataStreamServer(t)
	key := saved.ID.Hex()
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	member := AccountUser{
		ID: primitive.NewObjectID(), Email: "member@example.com", OrgSlug: "org1",
		RoleSlugs: []string{"dep1"}, Status: "active", CreatedAt: now,
	}
	server.identity = org1SessionIdentity(now, "member-session", member)
	server.enforceAuth = true

	req := httptest.NewRequest(http.MethodGet, "/my/streams/"+key+"/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "member-session"})
	rec := httptest.NewRecorder()
	server.handleMyRoutes(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	assertMyFormataPathChrome(t, rec.Body.String(), key, "",
		`href="/my/streams/`+key+`/instance/`+processID.Hex()+`"`,
	)
}

func TestHandleMyFormataStreamInstanceKeepsMyPathBase(t *testing.T) {
	server, saved, processID := newAdminFormataStreamServer(t)
	key := saved.ID.Hex()
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	member := AccountUser{
		ID: primitive.NewObjectID(), Email: "member@example.com", OrgSlug: "org1",
		RoleSlugs: []string{"dep1"}, Status: "active", CreatedAt: now,
	}
	server.identity = org1SessionIdentity(now, "member-session", member)
	server.enforceAuth = true

	req := httptest.NewRequest(http.MethodGet, "/my/streams/"+key+"/instance/"+processID.Hex(), nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "member-session"})
	rec := httptest.NewRecorder()
	server.handleMyRoutes(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	assertMyFormataPathChrome(t, rec.Body.String(), key, `data-live-updates="1"`)
}

func TestHandleAdminFormataStreamListRequiresPlatformAdmin(t *testing.T) {
	server, saved, _ := newAdminFormataStreamServer(t)
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	server.identity = testIdentityForSessions(now, map[string]AccountUser{
		"member-session": {
			ID: primitive.NewObjectID(), Email: "member@example.com", OrgSlug: "org1",
			RoleSlugs: []string{"dep1"}, Status: "active", CreatedAt: now,
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/admin/streams/"+saved.ID.Hex()+"/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "member-session"})
	rec := httptest.NewRecorder()
	server.handleAdminStreamRoutes(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func TestAdminFormataStreamMuxDeepLinks(t *testing.T) {
	// Cold-open UAT: resolve ADR-0017 Formata admin URLs via the real mux (no catalog click).
	server, saved, processID := newAdminFormataStreamServer(t)
	key := saved.ID.Hex()
	mux := server.newMux()
	listPath := adminFormataStreamPath(key)
	instancePath := adminFormataStreamInstancePath(key, processID.Hex())

	t.Run("list", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, listPath, nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		assertAdminFormataPathChrome(t, rec.Body.String(), key, `data-stream-list-live="1"`,
			`href="`+instancePath+`"`,
			`href="/admin/stages"`,
		)
	})

	t.Run("instance", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, instancePath, nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		assertAdminFormataPathChrome(t, rec.Body.String(), key, `data-live-updates="1"`,
			`href="`+strings.TrimSuffix(listPath, "/")+`"`,
			"Instance: Pilot batch",
		)
	})
}

func TestHandleAdminFormataStreamRoutesEdgeGuards(t *testing.T) {
	server, saved, processID := newAdminFormataStreamServer(t)
	key := saved.ID.Hex()
	adminCookie := &http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()}
	_, admin, ok := server.platformAdminSession()
	if !ok {
		t.Fatal("expected platform admin session")
	}

	t.Run("requires platform admin", func(t *testing.T) {
		now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
		server.identity = testIdentityForSessions(now, map[string]AccountUser{
			"member-session": {
				ID: primitive.NewObjectID(), Email: "member@example.com", OrgSlug: "org1",
				RoleSlugs: []string{"dep1"}, Status: "active", CreatedAt: now,
			},
		})
		req := httptest.NewRequest(http.MethodGet, "/admin/streams/"+key+"/", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "member-session"})
		rec := httptest.NewRecorder()
		server.handleAdminStreamRoutes(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})

	t.Run("empty parts and stream key", func(t *testing.T) {
		for _, parts := range [][]string{nil, {}, {""}, {"  "}} {
			req := httptest.NewRequest(http.MethodGet, "/admin/streams/x/", nil)
			req.AddCookie(adminCookie)
			rec := httptest.NewRecorder()
			server.handleAdminFormataStreamRoutes(rec, req, admin, parts)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("parts=%v status = %d, want 404", parts, rec.Code)
			}
		}
	})

	t.Run("list method not allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/admin/streams/"+key+"/", nil)
		req.AddCookie(adminCookie)
		rec := httptest.NewRecorder()
		server.handleAdminStreamRoutes(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want 405", rec.Code)
		}
	})

	t.Run("instance method not allowed", func(t *testing.T) {
		path := "/admin/streams/" + key + "/instance/" + processID.Hex()
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.AddCookie(adminCookie)
		rec := httptest.NewRecorder()
		server.handleAdminStreamRoutes(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want 405", rec.Code)
		}
	})

	t.Run("unknown workflow list", func(t *testing.T) {
		missing := primitive.NewObjectID().Hex()
		req := httptest.NewRequest(http.MethodGet, "/admin/streams/"+missing+"/", nil)
		req.AddCookie(adminCookie)
		rec := httptest.NewRecorder()
		server.handleAdminStreamRoutes(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})

	t.Run("htmx list partial", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin/streams/"+key+"/", nil)
		req.Header.Set("HX-Request", "true")
		req.AddCookie(adminCookie)
		rec := httptest.NewRecorder()
		server.handleAdminStreamRoutes(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if strings.Contains(body, "<!doctype html>") {
			t.Fatalf("HTMX list must render results partial, got full document:\n%s", body)
		}
		wantHref := `href="/admin/streams/` + key + `/instance/` + processID.Hex() + `"`
		if !strings.Contains(body, wantHref) {
			t.Fatalf("HTMX list missing admin DetailHref %q, got:\n%s", wantHref, body)
		}
	})

	t.Run("process missing and wrong workflow", func(t *testing.T) {
		missingProc := primitive.NewObjectID().Hex()
		req := httptest.NewRequest(http.MethodGet, "/admin/streams/"+key+"/instance/"+missingProc, nil)
		req.AddCookie(adminCookie)
		rec := httptest.NewRecorder()
		server.handleAdminStreamRoutes(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("missing process status = %d, want 404", rec.Code)
		}

		other := primitive.NewObjectID()
		mem, ok := server.store.(*MemoryStore)
		if !ok {
			t.Fatalf("store = %T, want *MemoryStore", server.store)
		}
		mem.SeedProcess(Process{
			ID: other, WorkflowKey: "other-workflow", Name: "Other", Status: "active",
			CreatedAt: time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC),
			Progress:  map[string]ProcessStep{"1_1": {State: "pending"}},
		})
		req = httptest.NewRequest(http.MethodGet, "/admin/streams/"+key+"/instance/"+other.Hex(), nil)
		req.AddCookie(adminCookie)
		rec = httptest.NewRecorder()
		server.handleAdminStreamRoutes(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("wrong workflow status = %d, want 404", rec.Code)
		}
	})

	t.Run("unknown workflow instance", func(t *testing.T) {
		missing := primitive.NewObjectID().Hex()
		req := httptest.NewRequest(http.MethodGet, "/admin/streams/"+missing+"/instance/"+processID.Hex(), nil)
		req.AddCookie(adminCookie)
		rec := httptest.NewRecorder()
		server.handleAdminStreamRoutes(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})

	t.Run("mutating tail reuses stream routes", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin/streams/"+key+"/events", nil)
		req.AddCookie(adminCookie)
		rec := httptest.NewRecorder()
		server.handleAdminStreamRoutes(rec, req)
		// Fallthrough must leave admin Formata handlers (clone path into /streams/…).
		if rec.Code == http.StatusNotFound && strings.TrimSpace(rec.Body.String()) == "404 page not found" {
			t.Fatalf("events fallthrough must reach stream routes, got bare 404")
		}
	})
}

func TestHandleAdminFormataStreamListValidationPaths(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	adminCookie := &http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()}

	t.Run("workflow ref validation soft error", func(t *testing.T) {
		store := NewMemoryStore()
		saved, err := store.SaveFormataBuilderStream(t.Context(), FormataBuilderStream{
			Stream:    workflowStreamYAML("Broken Refs"),
			UpdatedAt: now,
		})
		if err != nil {
			t.Fatalf("SaveFormataBuilderStream: %v", err)
		}
		cats := loadTestCatalogs(t)
		server := &Server{
			authorizer:  fakeAuthorizer{},
			store:       store,
			tmpl:        parseTestTemplatesWith(t, cats),
			catalogs:    cats,
			enforceAuth: true,
			now:         func() time.Time { return now },
			identity: &fakeIdentityStore{listOrganizationsFunc: func(ctx context.Context) ([]IdentityOrg, error) {
				return nil, nil
			}},
		}
		key := saved.ID.Hex()
		req := httptest.NewRequest(http.MethodGet, "/admin/streams/"+key+"/", nil)
		req.AddCookie(adminCookie)
		rec := httptest.NewRecorder()
		server.handleAdminStreamRoutes(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		if !strings.Contains(body, `href="/admin/streams/`+key+`"`) {
			t.Fatalf("expected admin stream chrome after soft ref validation, got:\n%s", body)
		}
		refsMsg := loadTestCatalogs(t)[defaultLocale].T("home_workflow_refs_invalid")
		if !strings.Contains(body, refsMsg) {
			t.Fatalf("soft ref validation message missing, want %q, got:\n%s", refsMsg, body)
		}

		req = httptest.NewRequest(http.MethodGet, "/admin/streams/"+key+"/?"+homeErrorQueryKey+"=stream_action_error_step_locked", nil)
		req.AddCookie(adminCookie)
		rec = httptest.NewRecorder()
		server.handleAdminStreamRoutes(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("flash status = %d body=%s", rec.Code, rec.Body.String())
		}
		body = rec.Body.String()
		flashMsg := loadTestCatalogs(t)[defaultLocale].T("stream_action_error_step_locked")
		if !strings.Contains(body, flashMsg) {
			t.Fatalf("flash error must win over soft ref validation message, want %q, got:\n%s", flashMsg, body)
		}
		if strings.Contains(body, refsMsg) {
			t.Fatalf("flash error must suppress soft ref message, got:\n%s", body)
		}
	})

	t.Run("non-ref validation hard error", func(t *testing.T) {
		store := NewMemoryStore()
		saved, err := store.SaveFormataBuilderStream(t.Context(), FormataBuilderStream{
			Stream:    workflowStreamYAML("Hard Fail"),
			UpdatedAt: now,
		})
		if err != nil {
			t.Fatalf("SaveFormataBuilderStream: %v", err)
		}
		server := &Server{
			authorizer:  fakeAuthorizer{},
			store:       store,
			tmpl:        parseTestTemplates(t),
			enforceAuth: true,
			now:         func() time.Time { return now },
			identity: &fakeIdentityStore{listOrganizationsFunc: func(ctx context.Context) ([]IdentityOrg, error) {
				return nil, errors.New("boom")
			}},
		}
		req := httptest.NewRequest(http.MethodGet, "/admin/streams/"+saved.ID.Hex()+"/", nil)
		req.AddCookie(adminCookie)
		rec := httptest.NewRecorder()
		server.handleAdminStreamRoutes(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rec.Code)
		}
	})
}

func TestHandleAdminFormataStreamInstanceRoleFallback(t *testing.T) {
	server, saved, processID := newAdminFormataStreamServer(t)
	server.enforceAuth = false
	key := saved.ID.Hex()
	admin := &AccountUser{Email: "admin@example.com", IsPlatformAdmin: true, Status: "active"}
	req := httptest.NewRequest(http.MethodGet, "/admin/streams/"+key+"/instance/"+processID.Hex(), nil)
	rec := httptest.NewRecorder()
	server.handleAdminFormataStreamInstance(rec, req, admin, key, processID.Hex())
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	assertAdminFormataPathChrome(t, rec.Body.String(), key, `data-live-updates="1"`)
}
