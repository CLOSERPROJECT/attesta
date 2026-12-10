package main

import (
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
	body := rec.Body.String()
	wantHref := `href="/admin/streams/` + key + `/instance/` + processID.Hex() + `"`
	if !strings.Contains(body, wantHref) {
		t.Fatalf("card DetailHref must be admin instance path %q, got:\n%s", wantHref, body)
	}
	wantFilter := `hx-get="/admin/streams/` + key + `/`
	if !strings.Contains(body, wantFilter) {
		t.Fatalf("filter chrome must use admin WorkflowPath, want %q, got:\n%s", wantFilter, body)
	}
	if strings.Contains(body, `/my/streams/`+key) {
		t.Fatalf("admin list must not link into /my/streams/…, got:\n%s", body)
	}
	if !strings.Contains(body, `data-stream-list-live="1"`) {
		t.Fatalf("admin Formata list must enable LiveUpdates, got:\n%s", body)
	}
	wantPath := `data-workflow-path="/admin/streams/` + key + `"`
	if !strings.Contains(body, wantPath) {
		t.Fatalf("admin Formata list must stamp admin workflow path for SSE, want %q, got:\n%s", wantPath, body)
	}
	for _, want := range []string{
		">Platform admin<",
		`href="/admin/streams"`,
		">Streams<",
		"Stream: Admin Formata Stream",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("admin breadcrumbs missing %q, got:\n%s", want, body)
		}
	}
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
	body := rec.Body.String()
	wantStreamHref := `href="/admin/streams/` + key + `"`
	if !strings.Contains(body, wantStreamHref) {
		t.Fatalf("instance breadcrumbs must link admin stream %q, got:\n%s", wantStreamHref, body)
	}
	if strings.Contains(body, `/my/streams/`+key) {
		t.Fatalf("admin detail must not link into /my/streams/…, got:\n%s", body)
	}
	for _, want := range []string{
		">Platform admin<",
		">Streams<",
		"Stream: Admin Formata Stream",
		"Instance: Pilot batch",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("admin instance breadcrumbs missing %q, got:\n%s", want, body)
		}
	}
	if !strings.Contains(body, `data-live-updates="1"`) {
		t.Fatalf("admin Formata detail must enable LiveUpdates, got:\n%s", body)
	}
	wantPath := `data-workflow-path="/admin/streams/` + key + `"`
	if !strings.Contains(body, wantPath) {
		t.Fatalf("admin Formata detail must stamp admin workflow path for SSE, want %q, got:\n%s", wantPath, body)
	}
}

func TestHandleMyFormataStreamListKeepsMyPathBase(t *testing.T) {
	server, saved, processID := newAdminFormataStreamServer(t)
	key := saved.ID.Hex()
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	member := AccountUser{
		ID: primitive.NewObjectID(), Email: "member@example.com", OrgSlug: "org1",
		RoleSlugs: []string{"dep1"}, Status: "active", CreatedAt: now,
	}
	server.identity = workflowDeleteIdentity(now, "member-session", member)
	server.enforceAuth = true

	req := httptest.NewRequest(http.MethodGet, "/my/streams/"+key+"/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "member-session"})
	rec := httptest.NewRecorder()
	server.handleMyRoutes(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	wantHref := `href="/my/streams/` + key + `/instance/` + processID.Hex() + `"`
	if !strings.Contains(body, wantHref) {
		t.Fatalf("/my list DetailHref must stay under /my, want %q, got:\n%s", wantHref, body)
	}
	wantPath := `data-workflow-path="/my/streams/` + key + `"`
	if !strings.Contains(body, wantPath) {
		t.Fatalf("/my Formata list must stamp /my workflow path for SSE, want %q, got:\n%s", wantPath, body)
	}
	if strings.Contains(body, `/admin/streams/`+key) {
		t.Fatalf("/my list must not use admin stream paths, got:\n%s", body)
	}
	if strings.Contains(body, ">Platform admin<") {
		t.Fatalf("/my list must not use platform admin breadcrumbs, got:\n%s", body)
	}
}

func TestHandleMyFormataStreamInstanceKeepsMyPathBase(t *testing.T) {
	server, saved, processID := newAdminFormataStreamServer(t)
	key := saved.ID.Hex()
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	member := AccountUser{
		ID: primitive.NewObjectID(), Email: "member@example.com", OrgSlug: "org1",
		RoleSlugs: []string{"dep1"}, Status: "active", CreatedAt: now,
	}
	server.identity = workflowDeleteIdentity(now, "member-session", member)
	server.enforceAuth = true

	req := httptest.NewRequest(http.MethodGet, "/my/streams/"+key+"/instance/"+processID.Hex(), nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "member-session"})
	rec := httptest.NewRecorder()
	server.handleMyRoutes(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `data-live-updates="1"`) {
		t.Fatalf("/my Formata detail must enable LiveUpdates, got:\n%s", body)
	}
	wantPath := `data-workflow-path="/my/streams/` + key + `"`
	if !strings.Contains(body, wantPath) {
		t.Fatalf("/my Formata detail must stamp /my workflow path for SSE, want %q, got:\n%s", wantPath, body)
	}
	if strings.Contains(body, `/admin/streams/`+key) {
		t.Fatalf("/my detail must not use admin stream paths, got:\n%s", body)
	}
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
		body := rec.Body.String()
		wantHref := `href="` + instancePath + `"`
		if !strings.Contains(body, wantHref) {
			t.Fatalf("list must link admin instance %q, got:\n%s", wantHref, body)
		}
		if strings.Contains(body, `/my/streams/`+key) {
			t.Fatalf("list must not link into /my/streams/…, got:\n%s", body)
		}
		for _, want := range []string{">Platform admin<", `href="/admin/streams"`, ">Streams<"} {
			if !strings.Contains(body, want) {
				t.Fatalf("list breadcrumbs missing %q, got:\n%s", want, body)
			}
		}
	})

	t.Run("instance", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, instancePath, nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
		body := rec.Body.String()
		wantStreamHref := `href="` + strings.TrimSuffix(listPath, "/") + `"`
		if !strings.Contains(body, wantStreamHref) {
			t.Fatalf("instance breadcrumbs must link admin stream %q, got:\n%s", wantStreamHref, body)
		}
		if strings.Contains(body, `/my/streams/`+key) {
			t.Fatalf("instance must not link into /my/streams/…, got:\n%s", body)
		}
		for _, want := range []string{">Platform admin<", ">Streams<", "Instance: Pilot batch"} {
			if !strings.Contains(body, want) {
				t.Fatalf("instance breadcrumbs missing %q, got:\n%s", want, body)
			}
		}
	})
}
