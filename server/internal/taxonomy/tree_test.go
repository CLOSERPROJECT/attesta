package taxonomy

import (
	"context"
	"errors"
	"testing"
)

func TestLoadTaxonomyTree(t *testing.T) {
	store := NewMemoryStore()
	err := store.ReplaceTaxonomy(t.Context(), []Category{
		{Slug: "supply-chain", Names: english("Supply Chain"), Icon: "batch-traceability", SortOrder: 1},
	}, []SubCategory{
		{CategorySlug: "supply-chain", Slug: "order-fulfillment", Names: english("Order Fulfillment"), Icon: "order-fulfillment", SortOrder: 2, Descriptions: english("Ship orders")},
		{CategorySlug: "supply-chain", Slug: "procurement", Names: english("Procurement"), Icon: "procurement-workflow", SortOrder: 1, Descriptions: english("PO management")},
	})
	if err != nil {
		t.Fatalf("ReplaceTaxonomy: %v", err)
	}

	got, err := LoadTree(t.Context(), store, "en")
	if err != nil {
		t.Fatalf("LoadTree: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("len(categories) = %d, want 1", len(got))
	}

	cat := got[0]
	if cat.Name != "Supply Chain" || cat.Slug != "supply-chain" || cat.Icon != "batch-traceability" {
		t.Fatalf("category = %#v", cat)
	}
	if cat.SortOrder != 1 {
		t.Fatalf("category SortOrder = %d, want 1", cat.SortOrder)
	}
	if cat.IconURL != "/static/taxonomy/batch-traceability.svg" {
		t.Fatalf("category IconURL = %q, want /static/taxonomy/batch-traceability.svg", cat.IconURL)
	}
	if len(cat.SubCategories) != 2 {
		t.Fatalf("len(subcategories) = %d, want 2", len(cat.SubCategories))
	}
	if cat.SubCategories[0].Slug != "procurement" || cat.SubCategories[1].Slug != "order-fulfillment" {
		t.Fatalf("sub order = %q, %q; want procurement then order-fulfillment",
			cat.SubCategories[0].Slug, cat.SubCategories[1].Slug)
	}
	if cat.SubCategories[0].SortOrder != 1 || cat.SubCategories[1].SortOrder != 2 {
		t.Fatalf("sub SortOrder = %d, %d; want 1, 2",
			cat.SubCategories[0].SortOrder, cat.SubCategories[1].SortOrder)
	}
	if cat.SubCategories[0].IconURL != "/static/taxonomy/procurement-workflow.svg" {
		t.Fatalf("procurement IconURL = %q", cat.SubCategories[0].IconURL)
	}
	if cat.SubCategories[1].IconURL != "/static/taxonomy/order-fulfillment.svg" {
		t.Fatalf("order-fulfillment IconURL = %q", cat.SubCategories[1].IconURL)
	}
	if cat.SubCategories[0].Description != "PO management" {
		t.Fatalf("procurement description = %q", cat.SubCategories[0].Description)
	}
}

func TestLoadTaxonomyTreeListSubCategoriesError(t *testing.T) {
	store := NewMemoryStore()
	err := store.ReplaceTaxonomy(t.Context(), []Category{
		{Slug: "supply-chain", Names: english("Supply Chain"), Icon: "batch-traceability", SortOrder: 1},
	}, []SubCategory{
		{CategorySlug: "supply-chain", Slug: "procurement", Names: english("Procurement"), Icon: "procurement-workflow", SortOrder: 1},
	})
	if err != nil {
		t.Fatalf("ReplaceTaxonomy: %v", err)
	}

	listSubErr := errors.New("list subcategories failed")
	failing := &brokenSubListStore{MemoryStore: store, err: listSubErr}

	_, err = LoadTree(context.Background(), failing, "en")
	if !errors.Is(err, listSubErr) {
		t.Fatalf("LoadTree err = %v, want %v", err, listSubErr)
	}
}

func TestTaxonomyIconKeys(t *testing.T) {
	keys := IconKeys()
	if len(keys) != len(iconAllowlist) {
		t.Fatalf("len(keys) = %d, want %d", len(keys), len(iconAllowlist))
	}
	for i := 1; i < len(keys); i++ {
		if keys[i] < keys[i-1] {
			t.Fatalf("keys not sorted: %q before %q", keys[i-1], keys[i])
		}
	}
	if keys[0] != "approval-workflow" {
		t.Fatalf("first key = %q, want approval-workflow", keys[0])
	}
}
