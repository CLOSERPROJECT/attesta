package main

import (
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
)

func TestPagesShowCategoriesInTheReadersLanguage(t *testing.T) {
	for _, locale := range page.Languages {
		t.Run(locale, func(t *testing.T) {
			p := newPublication(t)
			seedBilingualTaxonomy(t, p.server.store)
			procurement := streams.SubCategory{Category: "supply-chain", Slug: "procurement"}
			p.stage("a", "s", "A", procurement)
			record := p.publish("a--s", procurement, localized.Text{"en": "Glass", "it": "Vetro"})

			category, sub, other := "Supply Chain", "Procurement", "Filiera"
			if locale == "it" {
				category, sub, other = "Filiera", "Approvvigionamento", "Supply Chain"
			}
			admin := accesstest.PlatformAdminSession()
			for target, tc := range map[string]struct {
				page  shown
				wants []string
			}{
				"/":              {p.get("/?category=supply-chain&subCategory=procurement", locale, ""), []string{category, sub}},
				"/streams/glass": {p.get("/streams/glass", locale, ""), []string{sub}},
				// Choosing a category is what fills the sub-category select of /my.
				"/my":                         {p.get("/my?category=supply-chain", locale, "member-session", "HX-Request", "true", "HX-Target", "home-stream-discovery"), []string{category, sub}},
				"/admin/categories":           {p.get("/admin/categories", locale, admin), []string{category, sub}},
				adminStreamAddress(record.ID): {p.get(adminStreamAddress(record.ID), locale, admin), []string{category, sub}},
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
}
