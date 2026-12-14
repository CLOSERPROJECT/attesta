package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type adminSeamErrDomainStore struct {
	org.DomainStore
	err error
}

func (s adminSeamErrDomainStore) GetOpen(ctx context.Context, scope org.Scope) (org.Domain, error) {
	if s.err != nil {
		return org.Domain{}, s.err
	}
	return s.DomainStore.GetOpen(ctx, scope)
}

// Memory/Mongo Put always stamps Stream.Key from scope; this wrapper forces a blank
// key on read so handleAdminOrgStreamList's empty OrgStreamKey guard stays reachable.
type adminSeamBlankKeyConfigStore struct {
	org.ConfigStore
}

func (s adminSeamBlankKeyConfigStore) Get(ctx context.Context, scope org.Scope, version string) (org.OrgConfig, error) {
	cfg, err := s.ConfigStore.Get(ctx, scope, version)
	if err != nil {
		return org.OrgConfig{}, err
	}
	if cfg.Stream != nil {
		stream := *cfg.Stream
		stream.Key = "   "
		cfg.Stream = &stream
	}
	return cfg, nil
}

func TestHandleAdminStreamRoutesEmptyRestNotFound(t *testing.T) {
	server := newAdminOrgStreamServer(t)
	req := httptest.NewRequest(http.MethodGet, "/admin/streams/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()
	server.handleAdminStreamRoutes(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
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

		req = httptest.NewRequest(http.MethodGet, "/admin/streams/"+key+"/?"+homeErrorQueryKey+"=home_stream_deleted", nil)
		req.AddCookie(adminCookie)
		rec = httptest.NewRecorder()
		server.handleAdminStreamRoutes(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("flash status = %d body=%s", rec.Code, rec.Body.String())
		}
		body = rec.Body.String()
		deletedMsg := loadTestCatalogs(t)[defaultLocale].T("home_stream_deleted")
		if !strings.Contains(body, deletedMsg) {
			t.Fatalf("flash error must win over soft ref validation message, want %q, got:\n%s", deletedMsg, body)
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

func TestHandleAdminOrgStreamRoutesEdgeGuards(t *testing.T) {
	server := newAdminOrgStreamServer(t)
	adminCookie := &http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()}
	_, admin, ok := server.platformAdminSession()
	if !ok {
		t.Fatal("expected platform admin session")
	}

	t.Run("requires platform admin", func(t *testing.T) {
		now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
		server.identity = testIdentityForSessions(now, map[string]AccountUser{
			"member-session": {
				ID: primitive.NewObjectID(), Email: "member@example.com", OrgSlug: "feragame",
				RoleSlugs: []string{"administration"}, Status: "active", CreatedAt: now,
			},
		})
		req := httptest.NewRequest(http.MethodGet, "/admin/streams/org/feragame/pv-recovery/", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "member-session"})
		rec := httptest.NewRecorder()
		server.handleAdminStreamRoutes(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})

	t.Run("short and empty segments", func(t *testing.T) {
		for _, parts := range [][]string{
			{"feragame"},
			{"", "pv-recovery"},
			{"feragame", ""},
			{"feragame", "pv-recovery", "  "},
		} {
			req := httptest.NewRequest(http.MethodGet, "/admin/streams/org/", nil)
			req.AddCookie(adminCookie)
			rec := httptest.NewRecorder()
			server.handleAdminOrgStreamRoutes(rec, req, admin, parts)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("parts=%v status = %d, want 404", parts, rec.Code)
			}
		}
	})

	t.Run("list and instance method not allowed", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/admin/streams/org/feragame/pv-recovery/", nil)
		req.AddCookie(adminCookie)
		rec := httptest.NewRecorder()
		server.handleAdminStreamRoutes(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("list status = %d, want 405", rec.Code)
		}

		path := "/admin/streams/org/feragame/pv-recovery/" + org.SeedTruckID + "/"
		req = httptest.NewRequest(http.MethodPost, path, nil)
		req.AddCookie(adminCookie)
		rec = httptest.NewRecorder()
		server.handleAdminStreamRoutes(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("instance status = %d, want 405", rec.Code)
		}
	})

	t.Run("htmx list partial", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin/streams/org/feragame/pv-recovery/", nil)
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
		if !strings.Contains(body, org.SeedTruckID) {
			t.Fatalf("HTMX list missing seeded truck, got:\n%s", body)
		}
	})

	t.Run("closed instance reads by address", func(t *testing.T) {
		closed := newAdminOrgStreamServer(t)
		if _, _, err := closed.orgDomains.Update(t.Context(), org.FeragameScope(), func(d org.Domain) (org.Domain, error) {
			for i, inst := range d.JobInstances {
				if inst.ID == org.SeedTruckID {
					d.JobInstances[i].Closing = org.Closing{Instance: org.SeedTruckID, At: time.Date(2026, 11, 19, 11, 0, 0, 0, time.UTC)}
				}
			}
			return d, nil
		}); err != nil {
			t.Fatal(err)
		}
		open, err := closed.orgDomains.GetOpen(t.Context(), org.FeragameScope())
		if err != nil {
			t.Fatal(err)
		}
		for _, inst := range open.JobInstances {
			if inst.ID == org.SeedTruckID {
				t.Fatal("seed truck must have left the Open Domain")
			}
		}
		req := httptest.NewRequest(http.MethodGet, "/admin/streams/org/feragame/pv-recovery/"+org.SeedTruckID+"/", nil)
		req.AddCookie(adminCookie)
		rec := httptest.NewRecorder()
		closed.handleAdminStreamRoutes(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("closed instance page = %d, want 200", rec.Code)
		}
	})

	t.Run("domain store hard error", func(t *testing.T) {
		server.orgDomains = adminSeamErrDomainStore{
			DomainStore: server.orgDomains,
			err:         errors.New("domain unavailable"),
		}
		path := "/admin/streams/org/feragame/pv-recovery/" + org.SeedTruckID + "/"
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(adminCookie)
		rec := httptest.NewRecorder()
		server.handleAdminStreamRoutes(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})

	t.Run("config missing for instance", func(t *testing.T) {
		fresh := newAdminOrgStreamServer(t)
		req := httptest.NewRequest(http.MethodGet, "/admin/streams/org/missing/pv-recovery/"+org.SeedTruckID+"/", nil)
		req.AddCookie(adminCookie)
		rec := httptest.NewRecorder()
		fresh.handleAdminStreamRoutes(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})
}

func TestHandleAdminOrgStreamListEmptyOrgStreamKey(t *testing.T) {
	server := newAdminOrgStreamServer(t)
	server.orgConfigs = adminSeamBlankKeyConfigStore{ConfigStore: server.orgConfigs}

	req := httptest.NewRequest(http.MethodGet, "/admin/streams/org/feragame/pv-recovery/", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()
	server.handleAdminStreamRoutes(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestBuildAdminOrgInstancePageViewDefaults(t *testing.T) {
	server := newAdminOrgStreamServer(t)
	scope := org.FeragameScope()
	orgCfg, err := server.loadOrgActiveConfig(t.Context(), scope)
	if err != nil {
		t.Fatalf("loadOrgActiveConfig: %v", err)
	}
	domain := org.EmptyDomain()
	cfg := runtimeConfigFromOrgStream(orgCfg, scope.Org)
	admin := &AccountUser{Email: "admin@example.com", RoleSlugs: []string{"platform-admin"}}

	view := server.buildAdminOrgInstancePageView(httptest.NewRequest(http.MethodGet, "/", nil), admin, scope.Org, scope.Stream, "   ", orgCfg, domain, cfg)
	if view.Status != processStatusActive {
		t.Fatalf("status = %q, want %q", view.Status, processStatusActive)
	}
	if view.LiveUpdates {
		t.Fatal("admin Org instance LiveUpdates must stay false")
	}
	wantPath := strings.TrimSuffix(adminOrgStreamPath(scope.Org, scope.Stream), "/")
	if view.Detail.WorkflowPath != wantPath {
		t.Fatalf("WorkflowPath = %q, want %q", view.Detail.WorkflowPath, wantPath)
	}
}
