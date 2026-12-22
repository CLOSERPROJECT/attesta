package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/mongoenv"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func seedBilingualTaxonomy(t *testing.T, store Store) {
	t.Helper()
	err := store.ReplaceTaxonomy(t.Context(), []Category{
		{Slug: "supply-chain", Names: localized.Text{"en": "Supply Chain", "it": "Filiera"}, Icon: "batch-traceability", SortOrder: 1},
	}, []SubCategory{
		{CategorySlug: "supply-chain", Slug: "procurement", Icon: "procurement-workflow", SortOrder: 1,
			Names:        localized.Text{"en": "Procurement", "it": "Approvvigionamento"},
			Descriptions: localized.Text{"en": "Purchase orders", "it": "Ordini di acquisto"}},
		{CategorySlug: "supply-chain", Slug: "order-fulfillment", Icon: "order-fulfillment", SortOrder: 2,
			Names: english("Order Fulfillment"), Descriptions: english("Ship orders")},
	})
	if err != nil {
		t.Fatalf("ReplaceTaxonomy: %v", err)
	}
}

func TestLoadTaxonomyTreeResolvesTheReadersLanguage(t *testing.T) {
	store := NewMemoryStore()
	seedBilingualTaxonomy(t, store)
	tree, err := loadTaxonomyTree(t.Context(), store, "it")
	if err != nil {
		t.Fatal(err)
	}
	first, second := tree[0].SubCategories[0], tree[0].SubCategories[1]
	got := []string{tree[0].Name, first.Name, first.Description, second.Name, second.Description}
	want := []string{"Filiera", "Approvvigionamento", "Ordini di acquisto", "Order Fulfillment", "Ship orders"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("tree = %q, want %q", got, want)
	}
}

func TestMemoryStoreTaxonomyText(t *testing.T) {
	runTaxonomyTextContract(t, NewMemoryStore())
}

func TestMongoStoreTaxonomyText(t *testing.T) {
	if os.Getenv("MONGODB_URI") == "" {
		t.Skip("MONGODB_URI not set")
	}
	client, err := mongo.Connect(t.Context(), options.Client().ApplyURI(mongoenv.URI()).SetServerSelectionTimeout(5*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	db := client.Database(fmt.Sprintf("attesta_taxonomy_%d", time.Now().UnixNano()))
	t.Cleanup(func() {
		_ = db.Drop(context.Background())
		_ = client.Disconnect(context.Background())
	})
	store := &MongoStore{db: db}
	if err := store.EnsureTaxonomyIndexes(t.Context()); err != nil {
		t.Fatal(err)
	}
	runTaxonomyTextContract(t, store)
}

func runTaxonomyTextContract(t *testing.T, store Store) {
	ctx := t.Context()
	seedBilingualTaxonomy(t, store)
	italian := localized.Text{"it": "Solo italiano", "en": "  "}

	errs := map[string]error{}
	_, errs["create category"] = store.CreateCategory(ctx, Category{Slug: "x", Names: italian, Icon: "weee"})
	_, errs["update category"] = store.UpdateCategory(ctx, "supply-chain", italian, "weee")
	_, errs["create sub-category"] = store.CreateSubCategory(ctx, SubCategory{CategorySlug: "supply-chain", Slug: "x", Names: italian, Icon: "weee"})
	_, errs["update sub-category"] = store.UpdateSubCategory(ctx, "supply-chain", "procurement", italian, "weee", nil)
	errs["replace"] = store.ReplaceTaxonomy(ctx, []Category{{Slug: "x", Names: italian, Icon: "weee"}}, nil)
	for what, err := range errs {
		if !errors.Is(err, ErrTaxonomyNameMissing) {
			t.Errorf("%s without an English name: %v", what, err)
		}
	}
	_, err := store.UpdateSubCategory(ctx, "supply-chain", "procurement", english("P"), "weee", localized.Text{"it": "Solo italiano"})
	if !errors.Is(err, ErrTaxonomyDescriptionMissing) {
		t.Errorf("Italian description alone: %v", err)
	}

	read := func() SubCategory {
		sub, err := store.GetSubCategoryBySlug(ctx, "supply-chain", "procurement")
		if err != nil {
			t.Fatal(err)
		}
		return *sub
	}
	if got := read(); got.Names["it"] != "Approvvigionamento" || got.Descriptions["it"] != "Ordini di acquisto" {
		t.Errorf("after refused writes: %v / %v", got.Names, got.Descriptions)
	}
	if _, err := store.UpdateSubCategory(ctx, "supply-chain", "procurement", localized.Text{"en": " P ", "it": " "}, "weee", localized.Text{"en": ""}); err != nil {
		t.Fatal(err)
	}
	if got := read(); !maps.Equal(got.Names, english("P")) || len(got.Descriptions) != 0 {
		t.Errorf("stored %v / %v, want trimmed texts and no blanks", got.Names, got.Descriptions)
	}
}

func TestMemoryStoreTaxonomyTextIsACopy(t *testing.T) {
	store := NewMemoryStore()
	seedBilingualTaxonomy(t, store)
	got, err := store.GetSubCategoryBySlug(t.Context(), "supply-chain", "procurement")
	if err != nil {
		t.Fatal(err)
	}
	got.Names["en"], got.Descriptions["en"] = "changed", "changed"
	again, err := store.GetSubCategoryBySlug(t.Context(), "supply-chain", "procurement")
	if err != nil {
		t.Fatal(err)
	}
	if again.Names["en"] != "Procurement" || again.Descriptions["en"] != "Purchase orders" {
		t.Errorf("a caller changed the store: %v", again)
	}
}

func TestTaxonomySeedLanguages(t *testing.T) {
	seed := func(category string) string {
		return "categories:\n  - slug: supply-chain\n    icon: weee\n    sortOrder: 1\n" + category
	}
	categories, subs, err := parseTaxonomySeedYAML([]byte(seed(
		"    name: {en: Supply Chain, it: Filiera}\n    subCategories:\n      - slug: procurement\n        icon: weee\n        name: {en: Procurement}\n        description: {en: Orders, it: Ordini}\n")), supportedLocales)
	if err != nil {
		t.Fatal(err)
	}
	if categories[0].Names["it"] != "Filiera" || !maps.Equal(subs[0].Descriptions, localized.Text{"en": "Orders", "it": "Ordini"}) {
		t.Fatalf("parsed %v %v", categories, subs)
	}

	for name, tc := range map[string]struct{ yaml, want string }{
		"flat name":        {"    name: Supply Chain\n", "as en: and it:"},
		"no English":       {"    name: {it: Filiera}\n", "English name"},
		"unknown language": {"    name: {en: Supply Chain, itt: Filiera}\n", `"itt"`},
		"flat description": {"    name: {en: S}\n    subCategories:\n      - {slug: p, icon: weee, name: {en: P}, description: Orders}\n", "as en: and it:"},
	} {
		if _, _, err := parseTaxonomySeedYAML([]byte(seed(tc.yaml)), supportedLocales); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want it to say %q", name, err, tc.want)
		}
	}
}

func TestShippedTaxonomyIsInItalianToo(t *testing.T) {
	categories, subs, err := loadTaxonomySeedFile("../../config/categories.yaml", supportedLocales)
	if err != nil {
		t.Fatal(err)
	}
	for _, category := range categories {
		if category.Names["it"] == "" {
			t.Errorf("%s has no Italian name", category.Slug)
		}
	}
	for _, sub := range subs {
		if sub.Names["it"] == "" || sub.Descriptions["it"] == "" || sub.Descriptions["en"] == "" {
			t.Errorf("%s: names %v, descriptions %v", sub.Slug, sub.Names, sub.Descriptions)
		}
	}
}

var categoryNameInput = regexp.MustCompile(`<input id="categories-editor-name" name="(name_[a-z]+)" type="text" lang="[a-z]+" value="([^"]*)"`)

func nameField(t *testing.T, p page) string {
	t.Helper()
	m := categoryNameInput.FindStringSubmatch(p.raw)
	if m == nil {
		t.Fatalf("no name field in %s", p.raw)
	}
	return m[1] + "=" + m[2]
}

func (b *adminStreamsBench) submit(target string, form url.Values) page {
	b.Helper()
	rec := b.do(http.MethodPost, target, platformAdminSessionValue(), form)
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
	stored := func(b *adminStreamsBench, slug string) SubCategory {
		sub, err := b.store.GetSubCategoryBySlug(b.Context(), "supply-chain", slug)
		if err != nil {
			b.Fatal(err)
		}
		return *sub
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
		category, err := b.store.GetCategoryBySlug(b.Context(), "supply-chain")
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
			page  page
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
