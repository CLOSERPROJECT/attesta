package main

import (
	"context"
	"errors"
	"log"
	"net/url"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/streams"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

// CategoriesEditorForm is inline create/edit state for the categories admin panel.
type CategoriesEditorForm struct {
	Open       bool
	Level      string // "group" | "leaf"
	Mode       string // "create" | "edit"
	ParentSlug string
	Slug       string // edit only
	Icon       string
	Error      string
	Text       AdminTextView
	// locale and typed are what the admin posted.
	locale string
	typed  adminText
}

// savedTaxonomyText is what the edited record holds; nothing when the form
// creates one, or when the record is gone.
func (s adminPages) savedTaxonomyText(ctx context.Context, form CategoriesEditorForm) (saved adminText, icon string, err error) {
	switch {
	case form.Mode != "edit":
	case form.Level == "group":
		var category taxonomy.Category
		if category, err = s.categories.Category(ctx, form.Slug); err == nil {
			saved.names, icon = category.Names, category.Icon
		}
	case form.Level == "leaf":
		var sub taxonomy.SubCategory
		if sub, err = s.categories.SubCategory(ctx, form.ParentSlug, form.Slug); err == nil {
			saved, icon = adminText{sub.Names, sub.Descriptions}, sub.Icon
		}
	}
	if errors.Is(err, taxonomy.ErrNotFound) {
		err = nil
	}
	return saved, icon, err
}

// CategoriesEditorView is the server-rendered categories CRUD editor panel.
type CategoriesEditorView struct {
	Categories   []editorCategory
	GroupCount   int
	LeafCount    int
	Form         CategoriesEditorForm
	IconKeys     []string
	Confirmation string
}

// editorCategory is a category with what the editor offers on it.
type editorCategory struct {
	Slug          string
	Name          string
	IconURL       string
	CanDelete     bool
	CanMoveUp     bool
	CanMoveDown   bool
	DeleteReason  string
	SubCategories []editorSubCategory
}

type editorSubCategory struct {
	Slug         string
	Name         string
	IconURL      string
	Description  string
	CanDelete    bool
	CanMoveUp    bool
	CanMoveDown  bool
	DeleteReason string
}

func enrichTaxonomyEditorTree(nodes []taxonomy.CategoryNode, blocked func(categorySlug, subSlug string) string) []editorCategory {
	out := make([]editorCategory, len(nodes))
	for i, category := range nodes {
		row := editorCategory{
			Slug:        category.Slug,
			Name:        category.Name,
			IconURL:     category.IconURL,
			CanDelete:   len(category.SubCategories) == 0,
			CanMoveUp:   i > 0,
			CanMoveDown: i < len(nodes)-1,
		}
		if !row.CanDelete {
			row.DeleteReason = "admin_taxonomy_reason_has_subcategories"
		}
		row.SubCategories = make([]editorSubCategory, len(category.SubCategories))
		for j, sub := range category.SubCategories {
			reason := blocked(category.Slug, sub.Slug)
			row.SubCategories[j] = editorSubCategory{
				Slug:         sub.Slug,
				Name:         sub.Name,
				IconURL:      sub.IconURL,
				Description:  sub.Description,
				CanDelete:    reason == "",
				CanMoveUp:    j > 0,
				CanMoveDown:  j < len(category.SubCategories)-1,
				DeleteReason: reason,
			}
		}
		out[i] = row
	}
	return out
}

func parseCategoriesEditorQuery(q url.Values) CategoriesEditorForm {
	form := CategoriesEditorForm{}

	if newVal := strings.TrimSpace(q.Get("new")); newVal != "" {
		form.Open = true
		form.Mode = "create"
		switch newVal {
		case "group":
			form.Level = "group"
		case "sub":
			form.Level = "leaf"
			form.ParentSlug = strings.TrimSpace(q.Get("parent"))
		}
		return form
	}

	if editVal := strings.TrimSpace(q.Get("edit")); editVal != "" {
		form.Open = true
		form.Mode = "edit"
		switch editVal {
		case "group":
			form.Level = "group"
			form.Slug = strings.TrimSpace(q.Get("slug"))
		case "sub":
			form.Level = "leaf"
			form.ParentSlug = strings.TrimSpace(q.Get("parent"))
			form.Slug = strings.TrimSpace(q.Get("slug"))
		}
	}
	return form
}

func (s adminPages) buildCategoriesEditorView(ctx context.Context, q url.Values, locale, formErr, confirmation string, formState *CategoriesEditorForm) (CategoriesEditorView, error) {
	nodes, err := s.categories.Tree(ctx, locale)
	if err != nil {
		return CategoriesEditorView{}, err
	}

	uses, useErr := s.categories.InUse(ctx)
	if useErr != nil {
		log.Printf("taxonomy: %v", useErr)
	}
	categories := enrichTaxonomyEditorTree(nodes, func(categorySlug, subCategorySlug string) string {
		if useErr != nil {
			return subCategoryUseUnknownKey
		}
		return subCategoryInUseKey(uses[streams.SubCategory{Category: categorySlug, Slug: subCategorySlug}])
	})
	var form CategoriesEditorForm
	if formState != nil {
		form = *formState
	} else {
		form = parseCategoriesEditorQuery(q)
	}
	if form.Open {
		saved, icon, err := s.savedTaxonomyText(ctx, form)
		if err != nil {
			return CategoriesEditorView{}, err
		}
		if formState == nil {
			form.Icon = icon
		}
		form.Text = adminTextView("categories-editor", form.locale, locale, saved, form.typed)
		form.Text.HasDescription = form.Level == "leaf"
	}
	form.Error = strings.TrimSpace(formErr)

	groupCount := len(categories)
	leafCount := 0
	for _, category := range categories {
		leafCount += len(category.SubCategories)
	}

	return CategoriesEditorView{
		Categories:   categories,
		GroupCount:   groupCount,
		LeafCount:    leafCount,
		Form:         form,
		IconKeys:     taxonomy.IconKeys(),
		Confirmation: strings.TrimSpace(confirmation),
	}, nil
}
