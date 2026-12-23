package main

import (
	"net/http"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

func TestRemovedRoutesAnswerNotFound(t *testing.T) {
	app := appUnderTest(t)
	const instance = "item-1"
	passport := untp.URL("09506000134352", "LOT", "1")
	serve := func(visitor, method, path string) int { return app.ask(t, visitor, method, path).Code }

	stage, adminStage := "/my/streams/acme-stage", "/admin/streams/org/acme/acme-stage"
	// What the removed addresses hang from must answer, or their 404 proves nothing.
	for path, session := range map[string]string{
		stage + "/":                 "Org admin",
		adminStage + "/" + instance: "Platform Admin",
		passport:                    "signed out",
		"/admin/stages":             "Platform Admin",
		"/my":                       "Org admin",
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
		"/events?stream=acme-stage",
		"/formata-arch",
		"/formata-arch/",
		"/formata-arch/assets/index.js",
		"/api/catalog",
		"/org-admin/profile",
		"/admin/orgs",
		"/admin/orgs/",
		"/admin/orgs/logo/x",
		passport + "/events",
		passport + "/attachments/000000000000000000000000",
		passport + "/attachment/000000000000000000000000/file",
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
		signedIn = append(signedIn, belowInstance(stream+"/instance/"+instance)...)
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
	}, append(belowInstance("/admin/streams/"+oldStream+"/instance/"+oldInstance), belowInstance(adminStage+"/"+instance)...)...)

	check := func(paths []string, who ...string) {
		t.Helper()
		for _, name := range who {
			for _, path := range paths {
				for _, method := range []string{http.MethodGet, http.MethodPost} {
					if code := serve(name, method, path); code != http.StatusNotFound {
						t.Errorf("%s: %s %s = %d, want 404", name, method, path, code)
					}
				}
			}
		}
	}
	account := []string{"Platform Admin", "Org admin", "member", "other Org", "no Org"}
	const prefixed = "/my/streams/org-acme-stage"
	signedIn = append(signedIn,
		prefixed,
		prefixed+"/",
		prefixed+"/instance/start",
		prefixed+"/instance/"+instance,
	)
	check(everybody, append(account, "signed out")...)
	check(signedIn, account...)
	check(platformAdmin, "Platform Admin")
	// The console refuses everybody else before it looks at the address.
	for _, name := range account[1:] {
		for _, path := range platformAdmin {
			if code := serve(name, http.MethodGet, path); code != http.StatusForbidden {
				t.Errorf("%s: GET %s = %d, want 403", name, path, code)
			}
		}
	}
}
