package main

import (
	"context"
	"fmt"
	"sort"
	"strings"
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
