package main

import (
	"net/url"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestEnrichTaxonomyEditorTreeDeleteAndMoveEligibility(t *testing.T) {
	nodes := []taxonomy.CategoryNode{
		{
			Slug: "group-a",
			SubCategories: []taxonomy.SubCategoryNode{
				{Slug: "leaf-referenced"},
				{Slug: "leaf-free"},
			},
		},
		{Slug: "group-empty"},
	}

	blocked := func(categorySlug, subSlug string) string {
		if categorySlug == "group-a" && subSlug == "leaf-referenced" {
			return "admin_taxonomy_in_use_by_stream"
		}
		return ""
	}

	got := enrichTaxonomyEditorTree(nodes, blocked)

	groupA := got[0]
	if groupA.CanDelete {
		t.Fatal("group with subcategories should not be deletable")
	}
	if groupA.DeleteReason != "admin_taxonomy_reason_has_subcategories" {
		t.Fatalf("group DeleteReason = %q", groupA.DeleteReason)
	}
	if groupA.CanMoveUp {
		t.Fatal("first group should not move up")
	}
	if !groupA.CanMoveDown {
		t.Fatal("first group should move down")
	}

	refLeaf := groupA.SubCategories[0]
	if refLeaf.CanDelete {
		t.Fatal("referenced leaf should not be deletable")
	}
	if refLeaf.DeleteReason != "admin_taxonomy_in_use_by_stream" {
		t.Fatalf("referenced leaf DeleteReason = %q", refLeaf.DeleteReason)
	}
	if refLeaf.CanMoveUp {
		t.Fatal("first leaf should not move up")
	}
	if !refLeaf.CanMoveDown {
		t.Fatal("first leaf should move down")
	}

	freeLeaf := groupA.SubCategories[1]
	if !freeLeaf.CanDelete {
		t.Fatal("unreferenced leaf should be deletable")
	}
	if freeLeaf.CanMoveUp != true || freeLeaf.CanMoveDown != false {
		t.Fatalf("second leaf move flags = up:%v down:%v", freeLeaf.CanMoveUp, freeLeaf.CanMoveDown)
	}

	groupEmpty := got[1]
	if !groupEmpty.CanDelete {
		t.Fatal("empty group should be deletable")
	}
	if groupEmpty.DeleteReason != "" {
		t.Fatalf("empty group DeleteReason = %q, want empty", groupEmpty.DeleteReason)
	}
	if !groupEmpty.CanMoveUp || groupEmpty.CanMoveDown {
		t.Fatalf("last group move flags = up:%v down:%v", groupEmpty.CanMoveUp, groupEmpty.CanMoveDown)
	}
}

func TestParseCategoriesEditorQuery(t *testing.T) {
	t.Run("closed by default", func(t *testing.T) {
		form := parseCategoriesEditorQuery(url.Values{})
		if form.Open {
			t.Fatal("expected closed form")
		}
	})

	t.Run("create group", func(t *testing.T) {
		form := parseCategoriesEditorQuery(url.Values{"new": {"group"}})
		if !form.Open || form.Mode != "create" || form.Level != "group" {
			t.Fatalf("form = %#v", form)
		}
	})

	t.Run("create leaf", func(t *testing.T) {
		form := parseCategoriesEditorQuery(url.Values{
			"new":    {"sub"},
			"parent": {"supply-chain"},
		})
		if !form.Open || form.Mode != "create" || form.Level != "leaf" || form.ParentSlug != "supply-chain" {
			t.Fatalf("form = %#v", form)
		}
	})

	t.Run("edit group", func(t *testing.T) {
		form := parseCategoriesEditorQuery(url.Values{
			"edit": {"group"},
			"slug": {"supply-chain"},
		})
		if !form.Open || form.Mode != "edit" || form.Level != "group" || form.Slug != "supply-chain" {
			t.Fatalf("form = %#v", form)
		}
	})

	t.Run("edit leaf", func(t *testing.T) {
		form := parseCategoriesEditorQuery(url.Values{
			"edit":   {"sub"},
			"parent": {"supply-chain"},
			"slug":   {"procurement"},
		})
		if !form.Open || form.Mode != "edit" || form.Level != "leaf" ||
			form.ParentSlug != "supply-chain" || form.Slug != "procurement" {
			t.Fatalf("form = %#v", form)
		}
	})
}

func TestBuildCategoriesEditorViewCountsAndCatalogReference(t *testing.T) {
	store := taxonomy.NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)

	server := &Server{store: store}
	putStage(t, server, org.Scope{Org: "acme", Stream: "buying"}, testStage{Title: "Buying", Category: "supply-chain", SubCategory: "procurement"})
	view, err := server.adminPages().buildCategoriesEditorView(t.Context(), url.Values{}, "en", "", "saved", nil)
	if err != nil {
		t.Fatalf("buildCategoriesEditorView: %v", err)
	}
	if view.GroupCount != 1 || view.LeafCount != 2 {
		t.Fatalf("counts = %d groups, %d leaves; want 1, 2", view.GroupCount, view.LeafCount)
	}
	if view.Confirmation != "saved" {
		t.Fatalf("Confirmation = %q", view.Confirmation)
	}
	if len(view.IconKeys) != len(taxonomy.IconKeys()) {
		t.Fatalf("len(IconKeys) = %d", len(view.IconKeys))
	}

	cat := view.Categories[0]
	if cat.CanDelete {
		t.Fatal("group with leaves should not be deletable")
	}
	if cat.SubCategories[0].CanDelete || cat.SubCategories[0].DeleteReason != "admin_taxonomy_in_use_by_stage" {
		t.Fatalf("procurement leaf = CanDelete:%v reason:%q", cat.SubCategories[0].CanDelete, cat.SubCategories[0].DeleteReason)
	}
	if !cat.SubCategories[1].CanDelete {
		t.Fatal("order-fulfillment leaf should be deletable")
	}
}

func TestBuildCategoriesEditorViewEditFormPopulation(t *testing.T) {
	store := taxonomy.NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)

	server := &Server{store: store}

	q := url.Values{
		"edit":   {"sub"},
		"parent": {"supply-chain"},
		"slug":   {"procurement"},
	}
	view, err := server.adminPages().buildCategoriesEditorView(t.Context(), q, "en", "name required", "", nil)
	if err != nil {
		t.Fatalf("buildCategoriesEditorView: %v", err)
	}
	form := view.Form
	if !form.Open || form.Mode != "edit" || form.Level != "leaf" {
		t.Fatalf("form = %#v", form)
	}
	if form.Text.Name != "Procurement" || form.Icon != "procurement-workflow" || form.Text.Description != "PO management" {
		t.Fatalf("form fields = %#v", form)
	}
	if form.Error != "name required" {
		t.Fatalf("form.Error = %q", form.Error)
	}
}
