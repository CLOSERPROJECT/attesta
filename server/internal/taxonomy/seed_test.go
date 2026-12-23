package taxonomy_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

const oneCategory = `
categories:
  - slug: supply-chain
    name: {en: Supply Chain, it: Filiera}
    icon: batch-traceability
    sortOrder: 2
    subCategories:
      - slug: procurement
        name: {en: Procurement}
        icon: procurement-workflow
        sortOrder: 1
        description: {en: Orders, it: Ordini}
  - {slug: recycling, name: {en: Recycling}, icon: weee, sortOrder: 1}
`

func seedDir(t *testing.T, contents string) string {
	t.Helper()
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "categories.yaml"), []byte(contents), 0o644))
	return dir
}

func newMemory() *taxonomy.Taxonomy {
	return taxonomy.New(taxonomy.NewMemoryStore(), languages, nil)
}

func TestSeedReplacesEverything(t *testing.T) {
	subject := newMemory()
	must(t, subject.AddCategory(t.Context(), english("Old"), "weee"))
	must(t, subject.AddSubCategory(t.Context(), "old", english("Old leaf"), nil, "weee"))

	must(t, subject.Seed(t.Context(), "", seedDir(t, oneCategory)))
	if got := outline(t, subject); got != "recycling[] supply-chain[procurement]" {
		t.Fatalf("tree = %s", got)
	}
	sub, err := subject.SubCategory(t.Context(), "supply-chain", "procurement")
	must(t, err)
	if sub.ID.IsZero() || sub.Descriptions["it"] != "Ordini" {
		t.Errorf("sub-category = %+v", sub)
	}

	other := filepath.Join(seedDir(t, "categories: []\n"), "categories.yaml")
	must(t, subject.Seed(t.Context(), " "+other+" ", "ignored"))
	if got := outline(t, subject); got != "" {
		t.Errorf("tree after an empty file = %s", got)
	}
}

func TestSeedDefaultsToTheConfigDirectory(t *testing.T) {
	t.Chdir("../..")
	subject := newMemory()
	must(t, subject.Seed(t.Context(), "", " "))
	if got := outline(t, subject); !strings.HasPrefix(got, "recycling-and-recovery[photovoltaic-panels ") {
		t.Errorf("tree = %s", got)
	}
}

func TestShippedTaxonomyIsInItalianToo(t *testing.T) {
	subject := newMemory()
	must(t, subject.Seed(t.Context(), "", "../../config"))
	tree, err := subject.Tree(t.Context(), "en")
	must(t, err)
	subs := 0
	for _, node := range tree {
		category, err := subject.Category(t.Context(), node.Slug)
		must(t, err)
		if category.Names["it"] == "" {
			t.Errorf("%s has no Italian name", category.Slug)
		}
		for _, leaf := range node.SubCategories {
			subs++
			sub, err := subject.SubCategory(t.Context(), node.Slug, leaf.Slug)
			must(t, err)
			if sub.Names["it"] == "" || sub.Descriptions["it"] == "" || sub.Descriptions["en"] == "" {
				t.Errorf("%s: names %v, descriptions %v", sub.Slug, sub.Names, sub.Descriptions)
			}
		}
	}
	if len(tree) != 4 || subs != 20 {
		t.Errorf("%d categories, %d sub-categories", len(tree), subs)
	}
}

func TestSeedRefusesABadFileAndChangesNothing(t *testing.T) {
	subject := newMemory()
	must(t, subject.AddCategory(t.Context(), english("Kept"), "weee"))
	category := func(rest string) string {
		return "categories:\n  - slug: supply-chain\n    icon: weee\n    name: {en: S}\n" + rest
	}
	sub := func(rest string) string { return category("    subCategories:\n" + rest) }
	for name, tc := range map[string]struct{ yaml, want string }{
		"not YAML":            {"categories: [", "parse taxonomy seed"},
		"no slug":             {"categories:\n  - {name: {en: S}, icon: weee}\n", "category slug is required"},
		"slug twice":          {category("  - {slug: supply-chain, name: {en: T}, icon: weee}\n"), "duplicate category slug"},
		"unknown icon":        {"categories:\n  - {slug: s, name: {en: S}, icon: nope}\n", "invalid taxonomy icon"},
		"flat name":           {"categories:\n  - {slug: s, name: S, icon: weee}\n", "as en: and it:"},
		"no English":          {"categories:\n  - {slug: s, name: {it: S}, icon: weee}\n", "English name"},
		"unknown language":    {"categories:\n  - {slug: s, name: {en: S, itt: S}, icon: weee}\n", `"itt"`},
		"no sub slug":         {sub("      - {name: {en: P}, icon: weee}\n"), "sub-category slug is required"},
		"sub slug twice":      {sub("      - {slug: p, name: {en: P}, icon: weee}\n      - {slug: p, name: {en: P}, icon: weee}\n"), "duplicate sub-category slug"},
		"unknown sub icon":    {sub("      - {slug: p, name: {en: P}, icon: nope}\n"), "invalid taxonomy icon"},
		"no English sub name": {sub("      - {slug: p, icon: weee}\n"), "English name"},
		"flat description":    {sub("      - {slug: p, icon: weee, name: {en: P}, description: Orders}\n"), "as en: and it:"},
	} {
		err := subject.Seed(t.Context(), "", seedDir(t, tc.yaml))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want it to say %q", name, err, tc.want)
		}
	}
	if err := subject.Seed(t.Context(), "", t.TempDir()); !os.IsNotExist(err) {
		t.Errorf("missing file: %v", err)
	}
	if got := outline(t, subject); got != "kept[]" {
		t.Errorf("tree = %s", got)
	}
}

func TestBootstrapFillsOnlyAnEmptyTaxonomy(t *testing.T) {
	subject := newMemory()
	must(t, subject.Bootstrap(t.Context(), t.TempDir()))
	if got := outline(t, subject); got != "" {
		t.Fatalf("tree without a seed file = %s", got)
	}
	must(t, subject.Bootstrap(t.Context(), seedDir(t, oneCategory)))
	if got := outline(t, subject); got != "recycling[] supply-chain[procurement]" {
		t.Fatalf("tree = %s", got)
	}
	must(t, subject.Bootstrap(t.Context(), seedDir(t, "categories: []\n")))
	if got := outline(t, subject); got != "recycling[] supply-chain[procurement]" {
		t.Errorf("a second start changed the taxonomy: %s", got)
	}
}

func TestBootstrapReportsASeedFileItCannotReach(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	must(t, os.WriteFile(file, nil, 0o644))
	if err := newMemory().Bootstrap(t.Context(), file); err == nil || !strings.Contains(err.Error(), "taxonomy bootstrap stat") {
		t.Errorf("err = %v", err)
	}
}
