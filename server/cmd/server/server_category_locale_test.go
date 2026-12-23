package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

func TestPagesShowCategoriesInTheReadersLanguage(t *testing.T) {
	inBothLocales(t, func(t *testing.T, locale string) {
		b := newAdminStreamsBench(t)
		seedBilingualTaxonomy(t, b.store)
		b.putConfig(org.OrgConfig{
			Org:    "a",
			Stream: &org.StreamConfig{Key: "s", Title: "A", CategorySlug: "supply-chain", SubCategorySlug: "procurement"},
			DPP:    &org.DPPConfig{Subject: org.DPPSubjectConfig{Entity: "item"}},
			Domain: org.DomainConfig{Entities: map[string]org.EntityKindSpec{"item": {}}},
		})
		b.locale = locale
		record := b.publish("a--s", procurement, localized.Text{"en": "Glass", "it": "Vetro"})

		category, sub, other := "Supply Chain", "Procurement", "Filiera"
		if locale == "it" {
			category, sub, other = "Filiera", "Approvvigionamento", "Supply Chain"
		}
		// Choosing a category is what fills the sub-category select of /my.
		req := httptest.NewRequest(http.MethodGet, "/my?category=supply-chain", nil)
		req.Header.Set("HX-Request", "true")
		req.Header.Set("HX-Target", "home-stream-discovery")
		req.AddCookie(&http.Cookie{Name: localeCookie, Value: locale})
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "member-session"})
		member := httptest.NewRecorder()
		b.mux.ServeHTTP(member, req)
		if member.Code != http.StatusOK {
			t.Fatalf("GET /my = %d: %s", member.Code, member.Body)
		}
		for target, tc := range map[string]struct {
			page  shownPage
			wants []string
		}{
			"/":                        {b.visit("/?category=supply-chain&subCategory=procurement"), []string{category, sub}},
			"/streams/glass":           {b.visit("/streams/glass"), []string{sub}},
			"/my":                      {readPage(member), []string{category, sub}},
			"/admin/categories":        {b.get("/admin/categories"), []string{category, sub}},
			adminStreamPath(record.ID): {b.get(adminStreamPath(record.ID)), []string{category, sub}},
		} {
			for _, want := range tc.wants {
				if !strings.Contains(tc.page.text, want) && !strings.Contains(tc.page.raw, `"`+want+`"`) {
					t.Errorf("%s does not show %q", target, want)
				}
			}
			if strings.Contains(tc.page.raw, other) {
				t.Errorf("%s shows %q", target, other)
			}
		}
	})
}
