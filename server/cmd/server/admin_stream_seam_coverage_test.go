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
