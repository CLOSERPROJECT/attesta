package main

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"

	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
)

var categoryNameInput = regexp.MustCompile(`<input id="categories-editor-name" name="(name_[a-z]+)" type="text" lang="[a-z]+" value="([^"]*)"`)

func nameField(t *testing.T, p shownPage) string {
	t.Helper()
	m := categoryNameInput.FindStringSubmatch(p.raw)
	if m == nil {
		t.Fatalf("no name field in %s", p.raw)
	}
	return m[1] + "=" + m[2]
}

func (b *adminStreamsBench) submit(target string, form url.Values) shownPage {
	b.Helper()
	rec := b.do(http.MethodPost, target, accesstest.PlatformAdminSession(), form)
	if rec.Code != http.StatusOK {
		b.Fatalf("POST %s = %d: %s", target, rec.Code, rec.Body)
	}
	return readPage(rec)
}

func TestAdminCategoriesLanguages(t *testing.T) {
	const subs = "/admin/categories/supply-chain/subcategories"
	const editSub = "/admin/categories?edit=sub&parent=supply-chain&slug=procurement"
	form := func(pairs ...string) url.Values {
		v := url.Values{"icon": {"weee"}, "slug": {"procurement"}}
		for i := 0; i < len(pairs); i += 2 {
			v.Set(pairs[i], pairs[i+1])
		}
		if v.Get("intent") == "create" {
			v.Del("slug") // the create form posts none
		}
		return v
	}
	bench := func(t *testing.T) *adminStreamsBench {
		b := newAdminStreamsBench(t)
		seedBilingualTaxonomy(t, b.store)
		b.locale = "it"
		return b
	}
	stored := func(b *adminStreamsBench, slug string) taxonomy.SubCategory {
		sub, err := readTaxonomy(b.store).SubCategory(b.Context(), "supply-chain", slug)
		if err != nil {
			b.Fatal(err)
		}
		return sub
	}

	t.Run("edit opens in the reader's language, create in English", func(t *testing.T) {
		b := bench(t)
		if got := nameField(t, b.get(editSub)); got != "name_it=Approvvigionamento" {
			t.Errorf("edit = %s", got)
		}
		p := b.get("/admin/categories?new=sub&parent=supply-chain")
		if got := nameField(t, p); got != "name_en=" {
			t.Errorf("create = %s", got)
		}
		b.says(p, "admin_text_hint_english")
	})

	t.Run("saving one language keeps the other", func(t *testing.T) {
		b := bench(t)
		b.submit(subs, form("intent", "update", "locale", "it", "name_it", "Acquisti", "description_it", ""))
		got := stored(b, "procurement")
		if !maps.Equal(got.Names, localized.Text{"en": "Procurement", "it": "Acquisti"}) || !maps.Equal(got.Descriptions, english("Purchase orders")) {
			t.Errorf("stored %v / %v", got.Names, got.Descriptions)
		}
		b.submit("/admin/categories", url.Values{"intent": {"update"}, "slug": {"supply-chain"}, "icon": {"weee"}, "locale": {"en"}, "name_en": {"Chain"}})
		category, err := readTaxonomy(b.store).Category(b.Context(), "supply-chain")
		if err != nil || !maps.Equal(category.Names, localized.Text{"en": "Chain", "it": "Filiera"}) {
			t.Errorf("category = %v, %v", category, err)
		}
	})

	t.Run("switching language keeps the typed text", func(t *testing.T) {
		b := bench(t)
		p := b.submit(subs, form("intent", "switch-en", "locale", "it", "name_it", "Acquisti", "description_it", "Ordini di acquisto"))
		if got := nameField(t, p); got != "name_en=Procurement" {
			t.Errorf("field = %s", got)
		}
		if !strings.Contains(p.raw, `<input type="hidden" name="name_it" value="Acquisti"`) {
			t.Errorf("the typed Italian name is lost: %s", p.raw)
		}
		if strings.Contains(p.raw, `name="description_it"`) {
			t.Errorf("an unchanged text is carried: %s", p.raw)
		}
		if got := stored(b, "procurement").Names["it"]; got != "Approvvigionamento" {
			t.Errorf("switching saved %q", got)
		}
	})

	t.Run("without English the editor goes there and says so", func(t *testing.T) {
		b := bench(t)
		p := b.submit(subs, form("intent", "create", "locale", "it", "name_it", "Vetro"))
		b.says(p, "admin_text_error_name_english")
		if got := nameField(t, p); got != "name_en=" {
			t.Errorf("field = %s", got)
		}
		if !strings.Contains(p.raw, `<input type="hidden" name="name_it" value="Vetro"`) {
			t.Errorf("the typed Italian name is lost: %s", p.raw)
		}
		p = b.submit(subs, form("intent", "update", "locale", "it", "name_it", "Acquisti", "description_it", "Solo italiano", "name_en", "Procurement", "description_en", ""))
		b.says(p, "admin_taxonomy_error_description_english")
		if got := nameField(t, p); got != "name_en=Procurement" {
			t.Errorf("field = %s", got)
		}
	})

	t.Run("the slug comes from the English name and stays", func(t *testing.T) {
		b := bench(t)
		b.submit(subs, form("intent", "create", "locale", "it", "name_en", "Glass Cullet", "name_it", "Rottame di vetro"))
		if got := stored(b, "glass-cullet"); got.Names["it"] != "Rottame di vetro" {
			t.Errorf("stored %v", got.Names)
		}
		b.submit(subs, form("intent", "update", "slug", "glass-cullet", "locale", "en", "name_en", "Cullet"))
		if got := stored(b, "glass-cullet"); got.Names["en"] != "Cullet" {
			t.Errorf("stored %v", got.Names)
		}
	})
}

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
		req.Header.Set("HX-Target", homeDiscoveryCatalogTargetID)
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

func seedBilingualTaxonomy(t *testing.T, store taxonomy.Store) {
	t.Helper()
	err := store.Replace(t.Context(), []taxonomy.Category{
		{Slug: "supply-chain", Names: localized.Text{"en": "Supply Chain", "it": "Filiera"}, Icon: "batch-traceability", SortOrder: 1},
	}, []taxonomy.SubCategory{
		{CategorySlug: "supply-chain", Slug: "procurement", Icon: "procurement-workflow", SortOrder: 1,
			Names:        localized.Text{"en": "Procurement", "it": "Approvvigionamento"},
			Descriptions: localized.Text{"en": "Purchase orders", "it": "Ordini di acquisto"}},
		{CategorySlug: "supply-chain", Slug: "order-fulfillment", Icon: "order-fulfillment", SortOrder: 2,
			Names: english("Order Fulfillment"), Descriptions: english("Ship orders")},
	})
	if err != nil {
		t.Fatalf("Replace: %v", err)
	}
}
