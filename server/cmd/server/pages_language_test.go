package main

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestPagesShowCategoriesInTheReadersLanguage(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	server := newTestServer(t, now, accesstest.People(now, map[string]access.User{
		"member": {Email: "member@acme.test", OrgSlug: "acme", RoleSlugs: []string{"operator"}},
	}))
	if err := server.taxonomy.Replace(t.Context(), []taxonomy.Category{
		{Slug: "supply-chain", Names: localized.Text{"en": "Supply Chain", "it": "Filiera"}},
	}, []taxonomy.SubCategory{
		{CategorySlug: "supply-chain", Slug: "procurement", Names: localized.Text{"en": "Procurement", "it": "Approvvigionamento"}},
	}); err != nil {
		t.Fatal(err)
	}
	putStage(t, server, org.Scope{Org: "acme", Stream: "weighing"}, testStage{Title: "Weighing", Category: "supply-chain", SubCategory: "procurement"})
	publish(t, server, "acme--weighing", streams.Text{
		Names: localized.Text{"en": "Glass", "it": "Vetro"}, Descriptions: localized.Text{"en": "About Glass", "it": "Su Vetro"},
	})
	admin := accesstest.PlatformAdminSession()

	for locale, words := range map[string]struct{ category, sub, other string }{
		"en": {"Supply Chain", "Procurement", "Filiera"},
		"it": {"Filiera", "Approvvigionamento", "Supply Chain"},
	} {
		t.Run(locale, func(t *testing.T) {
			for _, tc := range []struct {
				session, address string
				wants            []string
			}{
				{"", "/?category=supply-chain&subCategory=procurement", []string{words.category, words.sub}},
				{"", "/streams/glass", []string{words.sub}},
				// Choosing a category is what fills the sub-category select of /my.
				{"member", "/my?category=supply-chain", []string{words.category, words.sub}},
				{admin, "/admin/categories", []string{words.category, words.sub}},
				{admin, "/admin/streams/calculated/acme--weighing", []string{words.category, words.sub}},
			} {
				req := httptest.NewRequest(http.MethodGet, tc.address, nil)
				req.AddCookie(&http.Cookie{Name: "PARAGLIDE_LOCALE", Value: locale})
				req.AddCookie(&http.Cookie{Name: "attesta_session", Value: tc.session})
				if strings.HasPrefix(tc.address, "/my") {
					req.Header.Set("HX-Request", "true")
					req.Header.Set("HX-Target", "home-stream-discovery")
				}
				rec := httptest.NewRecorder()
				server.ServeHTTP(rec, req)
				body := html.UnescapeString(rec.Body.String())
				if rec.Code != http.StatusOK {
					t.Fatalf("GET %s = %d: %s", tc.address, rec.Code, body)
				}
				for _, want := range tc.wants {
					if !strings.Contains(body, want) {
						t.Errorf("%s does not show %q", tc.address, want)
					}
				}
				if strings.Contains(body, words.other) {
					t.Errorf("%s shows %q", tc.address, words.other)
				}
			}
		})
	}
}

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
