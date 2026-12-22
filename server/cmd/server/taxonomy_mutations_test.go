package main

import (
	"errors"
	"testing"

	"go.mongodb.org/mongo-driver/mongo"
)

func TestMemoryStoreCreateCategoryAppendsSortOrder(t *testing.T) {
	store := NewMemoryStore()
	_, err := store.CreateCategory(t.Context(), Category{
		Slug: "supply-chain", Names: english("Supply Chain"), Icon: "batch-traceability",
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := store.CreateCategory(t.Context(), Category{
		Slug: "recycling-and-recovery", Names: english("Recycling"), Icon: "weee",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.SortOrder != 2 {
		t.Fatalf("SortOrder=%d, want 2", got.SortOrder)
	}
}

func TestMemoryStoreCreateCategoryDuplicateSlug(t *testing.T) {
	store := NewMemoryStore()
	_, err := store.CreateCategory(t.Context(), Category{
		Slug: "supply-chain", Names: english("A"), Icon: "batch-traceability",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.CreateCategory(t.Context(), Category{
		Slug: "supply-chain", Names: english("B"), Icon: "weee",
	})
	if !errors.Is(err, ErrTaxonomySlugExists) {
		t.Fatalf("err=%v, want ErrTaxonomySlugExists", err)
	}
}

func TestMemoryStoreUpdateCategoryDoesNotChangeSlug(t *testing.T) {
	store := NewMemoryStore()
	_, err := store.CreateCategory(t.Context(), Category{
		Slug: "supply-chain", Names: english("Old"), Icon: "batch-traceability",
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := store.UpdateCategory(t.Context(), "supply-chain", english("New Name"), "weee")
	if err != nil {
		t.Fatal(err)
	}
	if got.Slug != "supply-chain" || got.Names["en"] != "New Name" || got.Icon != "weee" {
		t.Fatalf("got %+v", got)
	}
	_, err = store.UpdateCategory(t.Context(), "missing", english("X"), "weee")
	if !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatalf("err=%v", err)
	}
}

func TestMemoryStoreCreateSubCategoryAppendsWithinParent(t *testing.T) {
	store := NewMemoryStore()
	_, err := store.CreateCategory(t.Context(), Category{
		Slug: "supply-chain", Names: english("Supply Chain"), Icon: "batch-traceability",
	})
	if err != nil {
		t.Fatal(err)
	}
	first, err := store.CreateSubCategory(t.Context(), SubCategory{
		CategorySlug: "supply-chain", Slug: "procurement", Names: english("Procurement"),
		Icon: "procurement-workflow", Descriptions: english("PO"),
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.CreateSubCategory(t.Context(), SubCategory{
		CategorySlug: "supply-chain", Slug: "order-fulfillment", Names: english("Fulfillment"),
		Icon: "order-fulfillment",
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.SortOrder != 1 || second.SortOrder != 2 {
		t.Fatalf("orders %d %d", first.SortOrder, second.SortOrder)
	}
}

func TestMemoryStoreCreateSubCategoryRequiresParent(t *testing.T) {
	store := NewMemoryStore()
	_, err := store.CreateSubCategory(t.Context(), SubCategory{
		CategorySlug: "missing", Slug: "leaf", Names: english("Leaf"), Icon: "weee",
	})
	if !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatalf("err=%v", err)
	}
}

func TestMemoryStoreCreateSubCategoryDuplicateSlug(t *testing.T) {
	store := NewMemoryStore()
	_, err := store.CreateCategory(t.Context(), Category{
		Slug: "supply-chain", Names: english("Supply Chain"), Icon: "batch-traceability",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.CreateSubCategory(t.Context(), SubCategory{
		CategorySlug: "supply-chain", Slug: "procurement", Names: english("A"),
		Icon: "procurement-workflow",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.CreateSubCategory(t.Context(), SubCategory{
		CategorySlug: "supply-chain", Slug: "procurement", Names: english("B"),
		Icon: "order-fulfillment",
	})
	if !errors.Is(err, ErrTaxonomySlugExists) {
		t.Fatalf("err=%v, want ErrTaxonomySlugExists", err)
	}
}

func TestMemoryStoreUpdateSubCategory(t *testing.T) {
	store := NewMemoryStore()
	_, _ = store.CreateCategory(t.Context(), Category{
		Slug: "supply-chain", Names: english("Supply Chain"), Icon: "batch-traceability",
	})
	_, err := store.CreateSubCategory(t.Context(), SubCategory{
		CategorySlug: "supply-chain", Slug: "procurement", Names: english("Old"),
		Icon: "procurement-workflow", Descriptions: english("d1"),
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := store.UpdateSubCategory(t.Context(), "supply-chain", "procurement", english("New"), "order-fulfillment", english("d2"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Names["en"] != "New" || got.Icon != "order-fulfillment" || got.Descriptions["en"] != "d2" || got.Slug != "procurement" {
		t.Fatalf("%+v", got)
	}
}

func TestMemoryStoreReorderCategoryUpDown(t *testing.T) {
	store := NewMemoryStore()
	_, _ = store.CreateCategory(t.Context(), Category{Slug: "a", Names: english("A"), Icon: "weee"})
	_, _ = store.CreateCategory(t.Context(), Category{Slug: "b", Names: english("B"), Icon: "batch-traceability"})
	if err := store.ReorderCategory(t.Context(), "b", "up"); err != nil {
		t.Fatal(err)
	}
	list, _ := store.ListCategories(t.Context())
	if list[0].Slug != "b" || list[1].Slug != "a" {
		t.Fatalf("order=%v %v", list[0].Slug, list[1].Slug)
	}
	if err := store.ReorderCategory(t.Context(), "b", "up"); !errors.Is(err, ErrTaxonomyReorderBoundary) {
		t.Fatalf("err=%v", err)
	}
}

func TestMemoryStoreReorderSubCategoryWithinParent(t *testing.T) {
	store := NewMemoryStore()
	_, _ = store.CreateCategory(t.Context(), Category{Slug: "g", Names: english("G"), Icon: "weee"})
	_, _ = store.CreateSubCategory(t.Context(), SubCategory{CategorySlug: "g", Slug: "s1", Names: english("S1"), Icon: "weee"})
	_, _ = store.CreateSubCategory(t.Context(), SubCategory{CategorySlug: "g", Slug: "s2", Names: english("S2"), Icon: "batch-traceability"})
	if err := store.ReorderSubCategory(t.Context(), "g", "s2", "up"); err != nil {
		t.Fatal(err)
	}
	subs, _ := store.ListSubCategories(t.Context(), "g")
	if subs[0].Slug != "s2" {
		t.Fatalf("got %s", subs[0].Slug)
	}
}

func TestMemoryStoreTaxonomyMutationValidationGaps(t *testing.T) {
	store := NewMemoryStore()
	_, err := store.CreateCategory(t.Context(), Category{Slug: "g", Names: english("G"), Icon: "batch-traceability"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpdateCategory(t.Context(), "g", english("G"), "not-a-real-icon"); err == nil {
		t.Fatal("expected invalid icon on update")
	}
	if _, err := store.UpdateCategory(t.Context(), "missing", english("G"), "batch-traceability"); err == nil {
		t.Fatal("expected missing category")
	}
	if _, err := store.CreateSubCategory(t.Context(), SubCategory{CategorySlug: "g", Slug: "s", Names: english("S"), Icon: "not-a-real-icon"}); err == nil {
		t.Fatal("expected invalid leaf icon")
	}
	_, err = store.CreateSubCategory(t.Context(), SubCategory{CategorySlug: "g", Slug: "s", Names: english("S"), Icon: "procurement-workflow"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpdateSubCategory(t.Context(), "g", "s", english(""), "procurement-workflow", english("")); err == nil {
		t.Fatal("expected empty name")
	}
	if _, err := store.UpdateSubCategory(t.Context(), "g", "s", english("S"), "not-a-real-icon", english("")); err == nil {
		t.Fatal("expected invalid icon on leaf update")
	}
	if _, err := store.UpdateSubCategory(t.Context(), "g", "missing", english("S"), "procurement-workflow", english("")); err == nil {
		t.Fatal("expected missing leaf")
	}
	if err := store.ReorderSubCategory(t.Context(), "g", "missing", "up"); err == nil {
		t.Fatal("expected missing reorder")
	}
}

func TestTaxonomyIconURLEmpty(t *testing.T) {
	if got := taxonomyIconURL(""); got != "" {
		t.Fatalf("got %q", got)
	}
	if got := taxonomyIconURL("batch-traceability"); got == "" {
		t.Fatal("expected non-empty url")
	}
}
