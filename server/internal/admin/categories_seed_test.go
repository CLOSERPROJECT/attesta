package admin

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
)

func TestSeedReplaceBypassesTheInUseCheck(t *testing.T) {
	b := newSubCategoryUseBench(t)
	b.stage("a", "energy", "solar")
	wantInUse(t, b.server.categories().DeleteSubCategory(t.Context(), "energy", "solar"), streams.Use{Stage: true})

	empty := filepath.Join(t.TempDir(), "categories.yaml")
	if err := os.WriteFile(empty, []byte("categories: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := readTaxonomy(b.store).Seed(t.Context(), empty, ""); err != nil {
		t.Fatalf("seed wipe: %v", err)
	}
	subs, err := b.store.ListSubCategories(t.Context(), "")
	if err != nil {
		t.Fatalf("ListSubCategories: %v", err)
	}
	if len(subs) != 0 {
		t.Fatalf("expected seed full-replace to wipe sub-categories, got %#v", subs)
	}
}
