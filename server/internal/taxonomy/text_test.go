package taxonomy

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/mongoenv"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func SeedBilingualTaxonomy(t *testing.T, store Store) {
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
	SeedBilingualTaxonomy(t, store)
	tree, err := LoadTree(t.Context(), store, "it")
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
	SeedBilingualTaxonomy(t, store)
	italian := localized.Text{"it": "Solo italiano", "en": "  "}

	errs := map[string]error{}
	_, errs["create category"] = store.CreateCategory(ctx, Category{Slug: "x", Names: italian, Icon: "weee"})
	_, errs["update category"] = store.UpdateCategory(ctx, "supply-chain", italian, "weee")
	_, errs["create sub-category"] = store.CreateSubCategory(ctx, SubCategory{CategorySlug: "supply-chain", Slug: "x", Names: italian, Icon: "weee"})
	_, errs["update sub-category"] = store.UpdateSubCategory(ctx, "supply-chain", "procurement", italian, "weee", nil)
	errs["replace"] = store.ReplaceTaxonomy(ctx, []Category{{Slug: "x", Names: italian, Icon: "weee"}}, nil)
	for what, err := range errs {
		if !errors.Is(err, ErrNameMissing) {
			t.Errorf("%s without an English name: %v", what, err)
		}
	}
	_, err := store.UpdateSubCategory(ctx, "supply-chain", "procurement", english("P"), "weee", localized.Text{"it": "Solo italiano"})
	if !errors.Is(err, ErrDescriptionMissing) {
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
	SeedBilingualTaxonomy(t, store)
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
	categories, subs, err := parseSeedYAML([]byte(seed(
		"    name: {en: Supply Chain, it: Filiera}\n    subCategories:\n      - slug: procurement\n        icon: weee\n        name: {en: Procurement}\n        description: {en: Orders, it: Ordini}\n")), testLanguages)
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
		if _, _, err := parseSeedYAML([]byte(seed(tc.yaml)), testLanguages); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want it to say %q", name, err, tc.want)
		}
	}
}

func TestShippedTaxonomyIsInItalianToo(t *testing.T) {
	categories, subs, err := loadSeedFile("../../config/categories.yaml", testLanguages)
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
