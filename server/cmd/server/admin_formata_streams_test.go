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
	for _, want := range append([]string{">Platform admin<", ">Streams<"}, mustContain...) {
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
		`href="/admin/streams"`,
		"Stream: Admin Formata Stream",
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
		"Stream: Admin Formata Stream",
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
	server.identity = workflowDeleteIdentity(now, "member-session", member)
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
	server.identity = workflowDeleteIdentity(now, "member-session", member)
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
			`href="/admin/streams"`,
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
