package taxonomy

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

type CategoryNode struct {
	Slug          string            `json:"slug"`
	Name          string            `json:"name"`
	Icon          string            `json:"icon"`
	IconURL       string            `json:"iconURL"`
	SortOrder     int               `json:"sortOrder"`
	CanDelete     bool              `json:"canDelete"`
	CanMoveUp     bool              `json:"canMoveUp"`
	CanMoveDown   bool              `json:"canMoveDown"`
	DeleteReason  string            `json:"deleteReason"`
	SubCategories []SubCategoryNode `json:"subCategories"`
}

type SubCategoryNode struct {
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

func iconURL(icon string) string {
	key := strings.TrimSpace(icon)
	if err := validateIcon(key); err != nil {
		return ""
	}
	return fmt.Sprintf("/static/taxonomy/%s.svg", key)
}

func IconKeys() []string {
	keys := make([]string, 0, len(iconAllowlist))
	for key := range iconAllowlist {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// LoadTree gives the names and descriptions in the language of the reader.
func LoadTree(ctx context.Context, store Store, locale string) ([]CategoryNode, error) {
	categories, err := store.ListCategories(ctx)
	if err != nil {
		return nil, err
	}

	nodes := make([]CategoryNode, 0, len(categories))
	for _, category := range categories {
		subs, err := store.ListSubCategories(ctx, category.Slug)
		if err != nil {
			return nil, err
		}

		subNodes := make([]SubCategoryNode, 0, len(subs))
		for _, sub := range subs {
			subNodes = append(subNodes, SubCategoryNode{
				Name:        sub.Names.In(locale),
				Slug:        sub.Slug,
				Icon:        sub.Icon,
				IconURL:     iconURL(sub.Icon),
				SortOrder:   sub.SortOrder,
				Description: sub.Descriptions.In(locale),
			})
		}

		nodes = append(nodes, CategoryNode{
			Name:          category.Names.In(locale),
			Slug:          category.Slug,
			Icon:          category.Icon,
			IconURL:       iconURL(category.Icon),
			SortOrder:     category.SortOrder,
			SubCategories: subNodes,
		})
	}

	return nodes, nil
}
