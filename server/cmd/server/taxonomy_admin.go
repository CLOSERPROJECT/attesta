package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"sort"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"go.mongodb.org/mongo-driver/mongo"
)

// TaxonomyCategoryNode is a nested category in the platform taxonomy tree.
type TaxonomyCategoryNode struct {
	Slug          string                    `json:"slug"`
	Name          string                    `json:"name"`
	Icon          string                    `json:"icon"`
	IconURL       string                    `json:"iconURL"`
	SortOrder     int                       `json:"sortOrder"`
	CanDelete     bool                      `json:"canDelete"`
	CanMoveUp     bool                      `json:"canMoveUp"`
	CanMoveDown   bool                      `json:"canMoveDown"`
	DeleteReason  string                    `json:"deleteReason"`
	SubCategories []TaxonomySubCategoryNode `json:"subCategories"`
}

// TaxonomySubCategoryNode is a nested sub-category leaf under a category.
type TaxonomySubCategoryNode struct {
	Slug         string `json:"slug"`
	Name         string `json:"name"`
	Icon         string `json:"icon"`
	IconURL      string `json:"iconURL"`
	SortOrder    int    `json:"sortOrder"`
	Description  string `json:"description"`
	CanDelete    bool   `json:"canDelete"`
	CanMoveUp    bool   `json:"canMoveUp"`
	CanMoveDown  bool   `json:"canMoveDown"`
	DeleteReason string `json:"deleteReason"`
}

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
func (s *Server) savedTaxonomyText(ctx context.Context, form CategoriesEditorForm) (saved adminText, icon string, err error) {
	switch {
	case form.Mode != "edit":
	case form.Level == "group":
		var category *Category
		if category, err = s.store.GetCategoryBySlug(ctx, form.Slug); err == nil {
			saved.names, icon = category.Names, category.Icon
		}
	case form.Level == "leaf":
		var sub *SubCategory
		if sub, err = s.store.GetSubCategoryBySlug(ctx, form.ParentSlug, form.Slug); err == nil {
			saved, icon = adminText{sub.Names, sub.Descriptions}, sub.Icon
		}
	}
	if errors.Is(err, mongo.ErrNoDocuments) {
		err = nil
	}
	return saved, icon, err
}

// CategoriesEditorView is the server-rendered categories CRUD editor panel.
type CategoriesEditorView struct {
	Categories   []TaxonomyCategoryNode
	GroupCount   int
	LeafCount    int
	Form         CategoriesEditorForm
	IconKeys     []string
	Confirmation string
}

func taxonomyIconURL(icon string) string {
	key := strings.TrimSpace(icon)
	if err := validateTaxonomyIcon(key); err != nil {
		return ""
	}
	return fmt.Sprintf("/static/taxonomy/%s.svg", key)
}

func taxonomyIconKeys() []string {
	keys := make([]string, 0, len(taxonomyIconAllowlist))
	for key := range taxonomyIconAllowlist {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func enrichTaxonomyEditorTree(nodes []TaxonomyCategoryNode, blocked func(categorySlug, subSlug string) string) []TaxonomyCategoryNode {
	out := make([]TaxonomyCategoryNode, len(nodes))
	for i, category := range nodes {
		enriched := category
		enriched.CanDelete = len(category.SubCategories) == 0
		if !enriched.CanDelete {
			enriched.DeleteReason = adminTaxonomyReasonHasSubcategories
		} else {
			enriched.DeleteReason = ""
		}
		enriched.CanMoveUp = i > 0
		enriched.CanMoveDown = i < len(nodes)-1

		subs := make([]TaxonomySubCategoryNode, len(category.SubCategories))
		for j, sub := range category.SubCategories {
			enrichedSub := sub
			enrichedSub.DeleteReason = blocked(category.Slug, sub.Slug)
			enrichedSub.CanDelete = enrichedSub.DeleteReason == ""
			enrichedSub.CanMoveUp = j > 0
			enrichedSub.CanMoveDown = j < len(category.SubCategories)-1
			subs[j] = enrichedSub
		}
		enriched.SubCategories = subs
		out[i] = enriched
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

func (s *Server) buildCategoriesEditorView(ctx context.Context, q url.Values, locale, formErr, confirmation string, formState *CategoriesEditorForm) (CategoriesEditorView, error) {
	nodes, err := loadTaxonomyTree(ctx, s.store, locale)
	if err != nil {
		return CategoriesEditorView{}, err
	}

	uses, useErr := s.subCategoryUses(ctx)
	if useErr != nil {
		log.Printf("taxonomy: %v", useErr)
	}
	categories := enrichTaxonomyEditorTree(nodes, func(categorySlug, subCategorySlug string) string {
		if useErr != nil {
			return adminTaxonomyUseUnknown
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
		IconKeys:     taxonomyIconKeys(),
		Confirmation: strings.TrimSpace(confirmation),
	}, nil
}

// loadTaxonomyTree gives the names and descriptions in the language of the reader.
func loadTaxonomyTree(ctx context.Context, store Store, locale string) ([]TaxonomyCategoryNode, error) {
	categories, err := store.ListCategories(ctx)
	if err != nil {
		return nil, err
	}

	nodes := make([]TaxonomyCategoryNode, 0, len(categories))
	for _, category := range categories {
		subs, err := store.ListSubCategories(ctx, category.Slug)
		if err != nil {
			return nil, err
		}

		subNodes := make([]TaxonomySubCategoryNode, 0, len(subs))
		for _, sub := range subs {
			subNodes = append(subNodes, TaxonomySubCategoryNode{
				Name:        sub.Names.In(locale),
				Slug:        sub.Slug,
				Icon:        sub.Icon,
				IconURL:     taxonomyIconURL(sub.Icon),
				SortOrder:   sub.SortOrder,
				Description: sub.Descriptions.In(locale),
			})
		}

		nodes = append(nodes, TaxonomyCategoryNode{
			Name:          category.Names.In(locale),
			Slug:          category.Slug,
			Icon:          category.Icon,
			IconURL:       taxonomyIconURL(category.Icon),
			SortOrder:     category.SortOrder,
			SubCategories: subNodes,
		})
	}

	return nodes, nil
}
