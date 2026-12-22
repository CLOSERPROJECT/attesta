package taxonomy_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

var languages = []string{"en", "it"}

func english(text string) localized.Text { return localized.Text{"en": text} }

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func refused(t *testing.T, what string, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("%s: err = %v, want %v", what, err, want)
	}
}

// outline is the tree as "category[sub sub] category[]".
func outline(t *testing.T, subject *taxonomy.Taxonomy) string {
	t.Helper()
	tree, err := subject.Tree(t.Context(), "en")
	must(t, err)
	var out []string
	for _, category := range tree {
		var subs []string
		for _, sub := range category.SubCategories {
			subs = append(subs, sub.Slug)
		}
		out = append(out, fmt.Sprintf("%s[%s]", category.Slug, strings.Join(subs, " ")))
	}
	return strings.Join(out, " ")
}

// contract is what the taxonomy does, whatever keeps it. The store starts empty.
func contract(t *testing.T, store taxonomy.Store) {
	ctx := t.Context()
	uses := map[streams.SubCategory]streams.Use{}
	var useErr error
	subject := taxonomy.New(store, languages, func(context.Context) (map[streams.SubCategory]streams.Use, error) { return uses, useErr })

	// Adding.
	must(t, subject.AddCategory(ctx, localized.Text{"en": " Supply Chain ", "it": "Filiera"}, " weee "))
	must(t, subject.AddCategory(ctx, english("Recycling"), "pcb"))
	must(t, subject.AddSubCategory(ctx, " supply-chain ", localized.Text{"en": "Procurement", "it": "Acquisti"}, localized.Text{"en": "Orders", "it": "Ordini"}, "pcb"))
	must(t, subject.AddSubCategory(ctx, "supply-chain", english("Shipping"), nil, "weee"))
	must(t, subject.AddSubCategory(ctx, "recycling", english("Shipping"), nil, "weee"))
	const added = "supply-chain[procurement shipping] recycling[shipping]"
	if got := outline(t, subject); got != added {
		t.Fatalf("tree = %s", got)
	}

	italian := localized.Text{"it": "Solo italiano", "en": "  "}
	refused(t, "no English name, bad icon", subject.AddCategory(ctx, italian, "nope"), taxonomy.ErrNameMissing)
	refused(t, "bad icon, slug taken", subject.AddCategory(ctx, english("Recycling"), "nope"), taxonomy.ErrInvalidIcon)
	refused(t, "slug taken", subject.AddCategory(ctx, english("recycling!"), "weee"), taxonomy.ErrSlugExists)
	refused(t, "no English sub name, no parent", subject.AddSubCategory(ctx, "nope", italian, nil, "nope"), taxonomy.ErrNameMissing)
	refused(t, "no English description", subject.AddSubCategory(ctx, "recycling", english("X"), italian, "weee"), taxonomy.ErrDescriptionMissing)
	refused(t, "bad sub icon, no parent", subject.AddSubCategory(ctx, "nope", english("X"), nil, "nope"), taxonomy.ErrInvalidIcon)
	refused(t, "no parent", subject.AddSubCategory(ctx, "nope", english("X"), nil, "weee"), taxonomy.ErrNotFound)
	refused(t, "sub slug taken", subject.AddSubCategory(ctx, "recycling", english("Shipping"), nil, "weee"), taxonomy.ErrSlugExists)
	if got := outline(t, subject); got != added {
		t.Errorf("after refused additions: %s", got)
	}

	// Reading.
	tree, err := subject.Tree(ctx, "it")
	must(t, err)
	want := taxonomy.CategoryNode{Slug: "supply-chain", Name: "Filiera", IconURL: "/static/taxonomy/weee.svg", SubCategories: []taxonomy.SubCategoryNode{
		{Slug: "procurement", Name: "Acquisti", Description: "Ordini", IconURL: "/static/taxonomy/pcb.svg"},
		{Slug: "shipping", Name: "Shipping", IconURL: "/static/taxonomy/weee.svg"},
	}}
	if !reflect.DeepEqual(tree[0], want) {
		t.Errorf("tree[0] = %+v", tree[0])
	}

	category, err := subject.Category(ctx, " supply-chain ")
	must(t, err)
	if category.ID.IsZero() || category.SortOrder != 1 || category.Icon != "weee" || category.Names["en"] != "Supply Chain" {
		t.Errorf("category = %+v", category)
	}
	sub, err := subject.SubCategory(ctx, "supply-chain", "shipping")
	must(t, err)
	if sub.ID.IsZero() || sub.SortOrder != 2 || sub.CategorySlug != "supply-chain" {
		t.Errorf("sub-category = %+v", sub)
	}
	category.Names["en"] = "changed by the caller"
	_, err = subject.Category(ctx, "nope")
	refused(t, "category", err, taxonomy.ErrNotFound)
	_, err = subject.SubCategory(ctx, "supply-chain", "nope")
	refused(t, "sub-category", err, taxonomy.ErrNotFound)
	_, err = subject.SubCategory(ctx, "", "shipping")
	refused(t, "sub-category of no category", err, taxonomy.ErrNotFound)

	// Editing.
	read := func() (taxonomy.Category, taxonomy.SubCategory) {
		category, err := subject.Category(ctx, "supply-chain")
		must(t, err)
		sub, err := subject.SubCategory(ctx, "supply-chain", "procurement")
		must(t, err)
		return category, sub
	}
	refused(t, "edit without English", subject.EditCategory(ctx, "supply-chain", italian, "nope"), taxonomy.ErrNameMissing)
	refused(t, "edit bad icon", subject.EditCategory(ctx, "supply-chain", english("S"), "nope"), taxonomy.ErrInvalidIcon)
	refused(t, "edit nothing there", subject.EditCategory(ctx, "nope", english("S"), "weee"), taxonomy.ErrNotFound)
	refused(t, "edit nothing there, no name", subject.EditCategory(ctx, "nope", nil, "weee"), taxonomy.ErrNameMissing)
	refused(t, "edit sub without English", subject.EditSubCategory(ctx, "supply-chain", "procurement", english(""), nil, "nope"), taxonomy.ErrNameMissing)
	refused(t, "edit Italian description alone", subject.EditSubCategory(ctx, "supply-chain", "procurement", nil, english(""), "nope"), taxonomy.ErrDescriptionMissing)
	refused(t, "edit sub bad icon", subject.EditSubCategory(ctx, "supply-chain", "procurement", nil, nil, "nope"), taxonomy.ErrInvalidIcon)
	refused(t, "edit no sub", subject.EditSubCategory(ctx, "supply-chain", "nope", english("S"), nil, "weee"), taxonomy.ErrNotFound)
	category, sub = read()
	if category.Names["en"] != "Supply Chain" || sub.Descriptions["it"] != "Ordini" {
		t.Errorf("after refused edits: %+v %+v", category, sub)
	}

	must(t, subject.EditCategory(ctx, "supply-chain", english(" Chain "), "pcb"))
	must(t, subject.EditSubCategory(ctx, "supply-chain", "procurement", english("Buying"), english("POs"), "weee"))
	category, sub = read()
	if !maps.Equal(category.Names, localized.Text{"en": "Chain", "it": "Filiera"}) || category.Icon != "pcb" || category.SortOrder != 1 {
		t.Errorf("edited category = %+v", category)
	}
	if !maps.Equal(sub.Names, localized.Text{"en": "Buying", "it": "Acquisti"}) || !maps.Equal(sub.Descriptions, localized.Text{"en": "POs", "it": "Ordini"}) || sub.Icon != "weee" {
		t.Errorf("edited sub-category = %+v", sub)
	}
	must(t, subject.EditSubCategory(ctx, "supply-chain", "procurement", localized.Text{"it": " "}, localized.Text{"en": "", "it": ""}, "weee"))
	_, sub = read()
	if !maps.Equal(sub.Names, english("Buying")) || len(sub.Descriptions) != 0 {
		t.Errorf("blank texts stored: %v / %v", sub.Names, sub.Descriptions)
	}

	// Moving.
	refused(t, "first up", subject.MoveCategory(ctx, "supply-chain", "up"), taxonomy.ErrReorderBoundary)
	refused(t, "last down", subject.MoveCategory(ctx, "recycling", "down"), taxonomy.ErrReorderBoundary)
	refused(t, "move nothing", subject.MoveCategory(ctx, "nope", "up"), taxonomy.ErrNotFound)
	refused(t, "first sub up", subject.MoveSubCategory(ctx, "supply-chain", "procurement", "up"), taxonomy.ErrReorderBoundary)
	refused(t, "move no sub", subject.MoveSubCategory(ctx, "supply-chain", "nope", "up"), taxonomy.ErrNotFound)
	if err := subject.MoveCategory(ctx, "recycling", "left"); err == nil {
		t.Error("moved sideways")
	}
	must(t, subject.MoveCategory(ctx, "recycling", "up"))
	must(t, subject.MoveSubCategory(ctx, "supply-chain", "procurement", " down "))
	const moved = "recycling[shipping] supply-chain[shipping procurement]"
	if got := outline(t, subject); got != moved {
		t.Fatalf("moved tree = %s", got)
	}

	// Deleting.
	refused(t, "category with subs", subject.DeleteCategory(ctx, "recycling"), taxonomy.ErrCategoryHasSubCategories)
	refused(t, "no category", subject.DeleteCategory(ctx, "nope"), taxonomy.ErrNotFound)
	refused(t, "category without slug", subject.DeleteCategory(ctx, " "), taxonomy.ErrNotFound)

	at := streams.SubCategory{Category: "recycling", Slug: "shipping"}
	uses[at] = streams.Use{Record: true}
	var inUse *taxonomy.InUseError
	if err := subject.DeleteSubCategory(ctx, " recycling ", "shipping"); !errors.As(err, &inUse) || inUse.Use != uses[at] || !strings.Contains(err.Error(), "in use") {
		t.Errorf("delete in use: %v", err)
	}
	if got, err := subject.InUse(ctx); err != nil || !maps.Equal(got, uses) {
		t.Errorf("in use = %v (%v)", got, err)
	}
	// The same slug under another category is another sub-category.
	must(t, subject.DeleteSubCategory(ctx, "supply-chain", "shipping"))

	useErr = errors.New("configs down")
	err = subject.DeleteSubCategory(ctx, "recycling", "shipping")
	refused(t, "delete unchecked", err, taxonomy.ErrUseUnknown)
	refused(t, "delete unchecked, cause", err, useErr)
	_, err = taxonomy.New(store, languages, nil).InUse(ctx)
	refused(t, "nothing to ask", err, taxonomy.ErrUseUnknown)
	useErr = nil
	delete(uses, at)

	must(t, subject.DeleteSubCategory(ctx, "recycling", "shipping"))
	refused(t, "delete twice", subject.DeleteSubCategory(ctx, "recycling", "shipping"), taxonomy.ErrNotFound)
	must(t, subject.DeleteCategory(ctx, " recycling "))
	if got := outline(t, subject); got != "supply-chain[procurement]" {
		t.Errorf("after deletes: %s", got)
	}
	// A new one goes after the highest, whatever was deleted.
	must(t, subject.AddCategory(ctx, english("Later"), "weee"))
	must(t, subject.MoveCategory(ctx, "later", "up"))
	if got := outline(t, subject); got != "later[] supply-chain[procurement]" {
		t.Errorf("after adding again: %s", got)
	}
}

func TestIconKeys(t *testing.T) {
	keys := taxonomy.IconKeys()
	if len(keys) != 24 || !slices.IsSorted(keys) {
		t.Fatalf("keys = %v", keys)
	}
}

// failingStore fails the second order write from now on, and lists of
// sub-categories with listErr.
type failingStore struct {
	taxonomy.Store
	orderWrites int
	orderErr    error
	listErr     error
}

func (s *failingStore) ListSubCategories(ctx context.Context, categorySlug string) ([]taxonomy.SubCategory, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	return s.Store.ListSubCategories(ctx, categorySlug)
}

func (s *failingStore) orderWrite() error {
	s.orderWrites++
	if s.orderWrites == 2 {
		return s.orderErr
	}
	return nil
}

func (s *failingStore) SetCategoryOrder(ctx context.Context, categorySlug string, order int) error {
	if err := s.orderWrite(); err != nil {
		return err
	}
	return s.Store.SetCategoryOrder(ctx, categorySlug, order)
}

func (s *failingStore) SetSubCategoryOrder(ctx context.Context, categorySlug, subSlug string, order int) error {
	if err := s.orderWrite(); err != nil {
		return err
	}
	return s.Store.SetSubCategoryOrder(ctx, categorySlug, subSlug, order)
}

func TestMoveReportsAFailingSecondWrite(t *testing.T) {
	down := errors.New("down")
	store := &failingStore{Store: taxonomy.NewMemoryStore(), orderErr: down}
	subject := taxonomy.New(store, languages, nil)
	ctx := t.Context()
	must(t, subject.AddCategory(ctx, english("A"), "weee"))
	must(t, subject.AddCategory(ctx, english("B"), "weee"))
	must(t, subject.AddSubCategory(ctx, "a", english("X"), nil, "weee"))
	must(t, subject.AddSubCategory(ctx, "a", english("Y"), nil, "weee"))

	refused(t, "category", subject.MoveCategory(ctx, "a", "down"), down)
	store.orderWrites = 0
	refused(t, "sub-category", subject.MoveSubCategory(ctx, "a", "x", "down"), down)
}

func TestTreeHasNoURLForAnIconItDoesNotKnow(t *testing.T) {
	store := taxonomy.NewMemoryStore()
	ctx := t.Context()
	for _, icon := range []string{"", "nope"} {
		must(t, store.InsertCategory(ctx, taxonomy.Category{Slug: "c" + icon, Icon: icon}))
		must(t, store.InsertSubCategory(ctx, taxonomy.SubCategory{CategorySlug: "c" + icon, Slug: "s", Icon: icon}))
	}
	tree, err := taxonomy.New(store, languages, nil).Tree(ctx, "en")
	must(t, err)
	if len(tree) != 2 {
		t.Fatalf("tree = %+v", tree)
	}
	for _, category := range tree {
		if len(category.SubCategories) != 1 || category.IconURL != "" || category.SubCategories[0].IconURL != "" {
			t.Errorf("category = %+v", category)
		}
	}
}

func TestTreeFailsWithItsSubCategories(t *testing.T) {
	down := errors.New("down")
	store := &failingStore{Store: taxonomy.NewMemoryStore()}
	subject := taxonomy.New(store, languages, nil)
	must(t, subject.AddCategory(t.Context(), english("A"), "weee"))
	store.listErr = down
	_, err := subject.Tree(t.Context(), "en")
	refused(t, "tree", err, down)
}
