package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

func TestStageIsClosedToPeopleOutsideItsOrganization(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	server := newMyOrgServer(t)
	truck := arriveIntakeTruck(t, server, myOrgAdminSession)
	now := server.now()
	// Both hold the role that starts the stage: only the Organization is missing.
	server.identity = accesstest.People(now, map[string]access.User{
		"other-org": {
			Email: "x@other.test", OrgSlug: "other-org",
			RoleSlugs: []string{"administration"}, Status: "active",
		},
		"unaffiliated": {
			Email:     "new@attesta.test",
			RoleSlugs: []string{"administration"}, Status: "active",
		},
	})
	mux := testMux(server)
	before, err := server.orgDomains.GetOpen(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}

	serve := func(session, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if session != "" {
			req.AddCookie(&http.Cookie{Name: "attesta_session", Value: session})
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	stage := "/my/streams/pv-recovery"
	for name, session := range map[string]string{
		"other org": "other-org", "unaffiliated": "unaffiliated", "platform admin": accesstest.PlatformAdminSession(),
	} {
		for _, tc := range []struct{ method, path string }{
			{http.MethodGet, stage + "/"},
			{http.MethodGet, stage + "/instance/" + truck},
			{http.MethodPost, stage + "/instance/start"},
		} {
			if rec := serve(session, tc.method, tc.path, ""); rec.Code != http.StatusNotFound {
				t.Errorf("%s: %s %s = %d, want 404", name, tc.method, tc.path, rec.Code)
			}
		}
		rec := serve(session, http.MethodPost, "/api/org/commit?stream=pv-recovery",
			`{"taskPath":"intake/truckArrive","jobInstanceId":"","mint":{"kind":"startingNew"},"value":{"truckWeight":1000}}`)
		if rec.Code < 400 || rec.Code >= 500 {
			t.Errorf("%s: commit = %d, want a refusal; body=%s", name, rec.Code, rec.Body.String())
		}
	}
	for _, path := range []string{stage + "/", stage + "/instance/" + truck} {
		rec := serve("", http.MethodGet, path, "")
		if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/login?next=") {
			t.Errorf("visitor: GET %s = %d %q, want the login page", path, rec.Code, rec.Header().Get("Location"))
		}
	}

	after, err := server.orgDomains.GetOpen(t.Context(), org.FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if len(after.JobInstances) != len(before.JobInstances) || len(after.Submissions) != len(before.Submissions) {
		t.Fatalf("a refused person changed the stage: %d instances, was %d", len(after.JobInstances), len(before.JobInstances))
	}
}
