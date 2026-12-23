package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

func TestStageIsClosedToPeopleOutsideItsOrganization(t *testing.T) {
	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)
	// Both hold the role that starts the stage: only the Organization is missing.
	server := newTestServer(t, now, accesstest.People(now, map[string]access.User{
		"other-org":    {Email: "x@other.test", OrgSlug: "other-org", RoleSlugs: []string{"operator"}},
		"unaffiliated": {Email: "new@attesta.test", RoleSlugs: []string{"operator"}},
	}))
	at := org.Scope{Org: "acme", Stream: "weighing"}
	putStage(t, server, at, testStage{Title: "Weighing"})
	putItems(t, server, at, "I-1")
	before, err := server.records.domains.GetOpen(t.Context(), at)
	if err != nil {
		t.Fatal(err)
	}

	serve := func(session, method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if session != "" {
			req.AddCookie(&http.Cookie{Name: "attesta_session", Value: session})
		}
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		return rec
	}
	stage := "/my/streams/weighing"
	for name, session := range map[string]string{
		"other org": "other-org", "unaffiliated": "unaffiliated", "platform admin": accesstest.PlatformAdminSession(),
	} {
		for _, tc := range []struct{ method, path string }{
			{http.MethodGet, stage + "/"},
			{http.MethodGet, stage + "/instance/I-1"},
			{http.MethodPost, stage + "/instance/start"},
		} {
			if rec := serve(session, tc.method, tc.path, ""); rec.Code != http.StatusNotFound {
				t.Errorf("%s: %s %s = %d, want 404", name, tc.method, tc.path, rec.Code)
			}
		}
		rec := serve(session, http.MethodPost, "/api/org/commit?stream=weighing",
			`{"taskPath":"work/start","mint":{"kind":"startingNew"},"value":{"id":"I-2"}}`)
		if rec.Code < 400 || rec.Code >= 500 {
			t.Errorf("%s: commit = %d, want a refusal; body=%s", name, rec.Code, rec.Body.String())
		}
	}
	for _, path := range []string{stage + "/", stage + "/instance/I-1"} {
		rec := serve("", http.MethodGet, path, "")
		if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/login?next=") {
			t.Errorf("visitor: GET %s = %d %q, want the login page", path, rec.Code, rec.Header().Get("Location"))
		}
	}

	after, err := server.records.domains.GetOpen(t.Context(), at)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.JobInstances) != len(before.JobInstances) || len(after.Submissions) != len(before.Submissions) {
		t.Fatalf("a refused person changed the stage: %d instances, was %d", len(after.JobInstances), len(before.JobInstances))
	}
}
