package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestTheLanguageLinkLeadsBackToThePage(t *testing.T) {
	app := appUnderTest(t)
	for address, visitor := range map[string]string{
		"/my?category=supply-chain":           "member",
		"/my/streams/acme-stage?history=2":    "member",
		"/my/organization/roles":              "Org admin",
		"/my/onboarding":                      "no Org",
		"/my/onboarding/join?q=acme&page=1":   "no Org",
		"/my/onboarding/request-organization": "no Org",
	} {
		link := "/locale?lang=it&next=" + url.QueryEscape(address)
		page := app.ask(t, visitor, http.MethodGet, address)
		if !strings.Contains(page.Body.String(), strings.ReplaceAll(link, "&", "&amp;")) {
			t.Errorf("%s has no link to %s", address, link)
		}
		if to := app.ask(t, visitor, http.MethodGet, link).Header().Get("Location"); to != address {
			t.Errorf("%s leads to %s", link, to)
		}
	}
}

func TestStageRowsWhileTheConfigStoreIsDown(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	server := newMyOrgServer(t)
	server.orgConfigs = failingStreamConfigStore{ConfigStore: server.orgConfigs, stream: "pv-recovery"}
	for session, want := range map[string]struct {
		status int
		body   string
	}{
		myOrgLineSession:            {http.StatusInternalServerError, "failed to load stream\n"},
		platformAdminSessionValue(): {http.StatusNotFound, "404 page not found\n"},
	} {
		for _, request := range []string{
			"GET /my/streams/pv-recovery",
			"GET /my/streams/pv-recovery/instance/start",
			"POST /my/streams/pv-recovery/instance/start",
			"GET /my/streams/pv-recovery/instance/x",
			"GET /my/streams/pv-recovery/nope",
		} {
			method, address, _ := strings.Cut(request, " ")
			req := httptest.NewRequest(method, address, nil)
			req.AddCookie(&http.Cookie{Name: "attesta_session", Value: session})
			rec := httptest.NewRecorder()
			server.newMux().ServeHTTP(rec, req)
			if rec.Code != want.status || rec.Body.String() != want.body {
				t.Errorf("%s: %d %q, want %d %q", request, rec.Code, rec.Body.String(), want.status, want.body)
			}
		}
	}
}
