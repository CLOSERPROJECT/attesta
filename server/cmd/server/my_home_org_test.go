package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

const (
	myOrgAdminSession = "my-org-admin"
	myOrgLineSession  = "my-org-line"
)

func newMyOrgServer(t *testing.T) *testServer {
	t.Helper()
	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	server := &testServer{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		now:        func() time.Time { return now },

		orgAuthorizer: org.AllowAllAuthorizer{},
	}
	seedOrgDemo(t, server)
	user := func(email string, roles ...string) access.User {
		return access.User{
			IdentityUserID: email, Email: email, OrgSlug: "feragame",
			RoleSlugs: roles, Status: "active",
		}
	}
	server.identity = accesstest.People(now, map[string]access.User{
		myOrgAdminSession: user("admin@feragame.test", "administration"),
		myOrgLineSession:  user("line@feragame.test", "line"),
	})
	return server
}

func getMy(t *testing.T, server *testServer, session, target string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.Header.Set("HX-Request", "true")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: session})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d body=%s", target, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

type failingStreamConfigStore struct {
	org.ConfigStore
	stream string
}

func (s failingStreamConfigStore) ActiveVersion(ctx context.Context, scope org.Scope) (string, error) {
	if scope.Stream == s.stream {
		return "", errors.New("config store down")
	}
	return s.ConfigStore.ActiveVersion(ctx, scope)
}

type failingStreamDomainStore struct {
	org.DomainStore
	stream string
}

func (s failingStreamDomainStore) GetOpen(ctx context.Context, scope org.Scope) (org.Domain, error) {
	if scope.Stream == s.stream {
		return org.Domain{}, errors.New("domain store down")
	}
	return s.DomainStore.GetOpen(ctx, scope)
}
