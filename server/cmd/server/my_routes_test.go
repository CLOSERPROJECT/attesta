package main

import (
	"net/http"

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

func TestLegacyOrgAdminRoutesReturnNotFound(t *testing.T) {
	rec := appUnderTest(t).ask(t, "Org admin", http.MethodGet, "/org-admin/profile")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestMyOrganizationProfileRouteViaMux(t *testing.T) {
	rec := appUnderTest(t).ask(t, "Org admin", http.MethodGet, "/my/organization/profile")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestUnknownMyRoutesReturnNotFound(t *testing.T) {
	app := appUnderTest(t)
	for _, path := range []string{"/my/not-a-page", "/my/organization/not-a-section"} {
		t.Run(path, func(t *testing.T) {
			rec := app.ask(t, "Org admin", http.MethodGet, path)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
			}
		})
	}
}
