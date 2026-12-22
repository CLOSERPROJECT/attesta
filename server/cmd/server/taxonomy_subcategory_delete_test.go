package main

import (
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
)

func TestSeedReplaceBypassesTheInUseCheck(t *testing.T) {
	b := newSubCategoryUseBench(t)
	b.stage("a", "energy", "solar")
	wantInUse(t, b.server.DeleteSubCategory(t.Context(), "energy", "solar"), streams.Use{Stage: true})

	empty := writeTempTaxonomySeed(t, "categories: []\n")
	if err := seedTaxonomyFromFile(t.Context(), b.store, empty, supportedLocales); err != nil {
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
