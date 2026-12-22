package taxonomy

import (
	"context"
	"fmt"
	"strings"
)

// CategoryNode has its texts in one language; IconURL is empty for an unknown icon.
type CategoryNode struct {
	Slug          string
	Name          string
	IconURL       string
	SubCategories []SubCategoryNode
}

type SubCategoryNode struct {
	Slug        string
	Name        string
	IconURL     string
	Description string
}

// Tree is every category with its sub-categories, in order, in the language of the reader.
func (t *Taxonomy) Tree(ctx context.Context, locale string) ([]CategoryNode, error) {
	categories, err := t.store.ListCategories(ctx)
	if err != nil {
		return nil, err
	}

	nodes := make([]CategoryNode, 0, len(categories))
	for _, category := range categories {
		subs, err := t.store.ListSubCategories(ctx, category.Slug)
		if err != nil {
			return nil, err
		}

		subNodes := make([]SubCategoryNode, 0, len(subs))
		for _, sub := range subs {
			subNodes = append(subNodes, SubCategoryNode{
				Slug:        sub.Slug,
				Name:        sub.Names.In(locale),
				IconURL:     iconURL(sub.Icon),
				Description: sub.Descriptions.In(locale),
			})
		}

		nodes = append(nodes, CategoryNode{
			Slug:          category.Slug,
			Name:          category.Names.In(locale),
			IconURL:       iconURL(category.Icon),
			SubCategories: subNodes,
		})
	}

	return nodes, nil
}

func iconURL(icon string) string {
	key, err := cleanIcon(icon)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("/static/taxonomy/%s.svg", key)
}

// HasPath is false when either slug is empty.
func HasPath(categories []CategoryNode, categorySlug, subCategorySlug string) bool {
	cat := strings.TrimSpace(categorySlug)
	sub := strings.TrimSpace(subCategorySlug)
	if cat == "" || sub == "" {
		return false
	}
	for _, category := range categories {
		if category.Slug != cat {
			continue
		}
		for _, leaf := range category.SubCategories {
			if leaf.Slug == sub {
				return true
			}
		}
		return false
	}
	return false
}
