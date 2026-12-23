package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

func TestRemovedRoutesAnswerNotFound(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	server := newMyOrgServer(t)
	truck := arriveIntakeTruck(t, server, myOrgAdminSession)
	passport := org.DPPRecord{
		Org: "synth", Stream: "synth", SubjectID: "W-9", GTIN: "09506000134352", Lot: "LOT-9", Serial: "W-9",
		DigitalLink: untp.URL("09506000134352", "LOT-9", "W-9"),
	}
	if err := server.orgDPPs.Create(t.Context(), passport); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	user := func(email, orgSlug string, roles ...string) access.User {
		return access.User{
			Email: email, OrgSlug: orgSlug, RoleSlugs: roles,
			Status: "active",
		}
	}
	server.identity = accesstest.People(now, map[string]access.User{
		"org-admin":    user("admin@feragame.test", "feragame", "org-admin", "administration"),
		"member":       user("line@feragame.test", "feragame", "line"),
		"other-org":    user("member@other.test", "other", "administration"),
		"unaffiliated": user("new@attesta.test", ""),
	})
	sessions := map[string]string{
		"platform admin": accesstest.PlatformAdminSession(),
		"org admin":      "org-admin",
		"member":         "member",
		"other org":      "other-org",
		"unaffiliated":   "unaffiliated",
		"visitor":        "",
	}
	mux := testMux(server)
	serve := func(session, method, path string) int {
		req := httptest.NewRequest(method, path, nil)
		if session != "" {
			req.AddCookie(&http.Cookie{Name: "attesta_session", Value: session})
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code
	}

	stage, adminStage := "/my/streams/pv-recovery", "/admin/streams/org/feragame/pv-recovery"
	// What the removed addresses hang from must answer, or their 404 proves nothing.
	for path, session := range map[string]string{
		stage + "/":              "org-admin",
		adminStage + "/" + truck: sessions["platform admin"],
		passport.DigitalLink:     "",
		"/admin/stages":          sessions["platform admin"],
		"/my":                    "org-admin",
	} {
		if code := serve(session, http.MethodGet, path); code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", path, code)
		}
	}

	const oldStream, oldInstance = "6b2a1ee5587fc3336b13f1f1", "6b2a1ee5587fc3336b13f21b"
	var everybody, signedIn, platformAdmin []string
	belowInstance := func(instance string) []string {
		return []string{
			instance + "/content",
			instance + "/downloads",
			instance + "/files.zip",
			instance + "/notarized.json",
			instance + "/merkle.json",
			instance + "/attachment/000000000000000000000000/file",
			instance + "/substep/1.1/override",
			instance + "/substep/1.1/complete",
			instance + "/terminate",
		}
	}
	everybody = []string{
		"/events",
		"/events?workflow=" + oldStream + "&list=1",
		"/events?stream=pv-recovery",
		"/formata-arch",
		"/formata-arch/",
		"/formata-arch/assets/index.js",
		"/api/catalog",
		passport.DigitalLink + "/events",
		passport.DigitalLink + "/attachments/000000000000000000000000",
		passport.DigitalLink + "/attachment/000000000000000000000000/file",
		"/01/09506000134352/10/SEED-LOT-001/21/" + oldInstance,
		"/01/09506000134352/10/SEED-LOT-001/21/" + oldInstance + "/events",
	}
	signedIn = []string{
		"/my/organization/formata-builder",
		"/my/organization/formata-builder/",
		"/my/organization/formata-builder?new=true",
		"/my/organization/formata-builder/stream/" + oldStream,
	}
	for _, stream := range []string{stage, "/my/streams/" + oldStream} {
		signedIn = append(signedIn, stream+"/events?list=1", stream+"/delete")
		signedIn = append(signedIn, belowInstance(stream+"/instance/"+truck)...)
	}
	signedIn = append(signedIn,
		"/my/streams/"+oldStream+"/",
		"/my/streams/"+oldStream+"/instance/start",
		"/my/streams/"+oldStream+"/instance/"+oldInstance,
	)
	platformAdmin = append([]string{
		"/admin/streams/" + oldStream + "/",
		"/admin/streams/" + oldStream + "/events?list=1",
		"/admin/streams/" + oldStream + "/delete",
		"/admin/streams/" + oldStream + "/instance/" + oldInstance,
	}, append(belowInstance("/admin/streams/"+oldStream+"/instance/"+oldInstance), belowInstance(adminStage+"/"+truck)...)...)

	check := func(paths []string, who ...string) {
		t.Helper()
		for _, name := range who {
			for _, path := range paths {
				for _, method := range []string{http.MethodGet, http.MethodPost} {
					if code := serve(sessions[name], method, path); code != http.StatusNotFound {
						t.Errorf("%s: %s %s = %d, want 404", name, method, path, code)
					}
				}
			}
		}
	}
	account := []string{"platform admin", "org admin", "member", "other org", "unaffiliated"}
	const prefixed = "/my/streams/org-pv-recovery"
	signedIn = append(signedIn,
		prefixed,
		prefixed+"/",
		prefixed+"/instance/start",
		prefixed+"/instance/"+truck,
	)
	check(everybody, append(account, "visitor")...)
	check(signedIn, account...)
	check(platformAdmin, "platform admin")
	// The console refuses everybody else before it looks at the address.
	for _, name := range account[1:] {
		for _, path := range platformAdmin {
			if code := serve(sessions[name], http.MethodGet, path); code != http.StatusForbidden {
				t.Errorf("%s: GET %s = %d, want 403", name, path, code)
			}
		}
	}
}
