package main

import (
	"context"
	"log"
	"strings"
)

func myHomeAnchorID(categorySlug, subCategorySlug string, uncategorized bool) string {
	if uncategorized {
		return "cat-uncategorized"
	}
	return "cat-" + strings.TrimSpace(categorySlug) + "--" + strings.TrimSpace(subCategorySlug)
}

func buildMyHomeStreamGroups(categories []TaxonomyCategoryNode, cardsByKey map[string]ManagedPublicStreamCardView, catalog map[string]RuntimeConfig, accessibleKeys []string) []MyHomeStreamGroupView {
	remaining := make(map[string]struct{}, len(accessibleKeys))
	for _, key := range accessibleKeys {
		remaining[key] = struct{}{}
	}

	var groups []MyHomeStreamGroupView
	for _, category := range categories {
		categoryHeaderEmitted := false
		for _, sub := range category.SubCategories {
			var streams []ManagedPublicStreamCardView
			for _, key := range accessibleKeys {
				if _, ok := remaining[key]; !ok {
					continue
				}
				cfg, ok := catalog[key]
				if !ok {
					continue
				}
				if cfg.Workflow.CategorySlug != category.Slug || cfg.Workflow.SubCategorySlug != sub.Slug {
					continue
				}
				card, ok := cardsByKey[key]
				if !ok {
					delete(remaining, key)
					continue
				}
				streams = append(streams, card)
				delete(remaining, key)
			}
			if len(streams) == 0 {
				continue
			}
			group := MyHomeStreamGroupView{
				CategoryName:           category.Name,
				CategoryIconURL:        category.IconURL,
				CategorySlug:           category.Slug,
				SubCategorySlug:        sub.Slug,
				SubCategoryName:        sub.Name,
				SubCategoryIconURL:     sub.IconURL,
				SubCategoryDescription: sub.Description,
				AnchorID:               myHomeAnchorID(category.Slug, sub.Slug, false),
				ShowCategoryHeader:     !categoryHeaderEmitted,
				Streams:                streams,
			}
			categoryHeaderEmitted = true
			groups = append(groups, group)
		}
	}

	var uncategorized []ManagedPublicStreamCardView
	for _, key := range accessibleKeys {
		if _, ok := remaining[key]; !ok {
			continue
		}
		card, ok := cardsByKey[key]
		if !ok {
			continue
		}
		uncategorized = append(uncategorized, card)
	}
	if len(uncategorized) > 0 {
		groups = append(groups, MyHomeStreamGroupView{
			AnchorID:           myHomeAnchorID("", "", true),
			ShowCategoryHeader: true,
			Uncategorized:      true,
			Streams:            uncategorized,
		})
	}
	return groups
}

func buildMyHomeCategorySidebar(groups []MyHomeStreamGroupView) CategorySidebarView {
	var cats []CategorySidebarCategoryView
	var current *CategorySidebarCategoryView

	flush := func() {
		if current != nil {
			current.Expanded = len(cats) == 0
			cats = append(cats, *current)
			current = nil
		}
	}

	for _, g := range groups {
		if g.Uncategorized {
			flush()
			cats = append(cats, CategorySidebarCategoryView{
				Slug:     "uncategorized",
				Name:     catalogMessage("stream_taxonomy_uncategorized"),
				Expanded: len(cats) == 0,
				SubCategories: []CategorySidebarLeafView{{
					Slug: "uncategorized",
					Name: catalogMessage("stream_taxonomy_uncategorized"),
					Href: "#" + g.AnchorID,
				}},
			})
			continue
		}
		if current == nil || current.Slug != g.CategorySlug {
			flush()
			current = &CategorySidebarCategoryView{
				Slug:    g.CategorySlug,
				Name:    literalMessage(g.CategoryName),
				IconURL: g.CategoryIconURL,
			}
		}
		current.SubCategories = append(current.SubCategories, CategorySidebarLeafView{
			Slug:    g.SubCategorySlug,
			Name:    literalMessage(g.SubCategoryName),
			IconURL: g.SubCategoryIconURL,
			Href:    "#" + g.AnchorID,
		})
	}
	flush()
	return CategorySidebarView{
		TitleKey:      "my_home_categories_title",
		CloseTargetID: "my-home-category-sidebar",
		Categories:    cats,
	}
}

func (s *Server) buildMyHomeCatalogData(ctx context.Context, locale string) ([]TaxonomyCategoryNode, []MyHomeStreamGroupView, error) {
	var categories []TaxonomyCategoryNode
	if s.store != nil {
		var err error
		categories, err = loadTaxonomyTree(ctx, s.store, locale)
		if err != nil {
			return nil, nil, err
		}
	}
	keys, cardsByKey, catalog, err := s.adminStages(ctx)
	if err != nil {
		return nil, nil, err
	}
	return categories, buildMyHomeStreamGroups(categories, cardsByKey, catalog, keys), nil
}

func (s *Server) buildDiscoveryManagedCards(ctx context.Context, user *AccountUser, items []StreamDiscoveryItem) []ManagedPublicStreamCardView {
	cards := make([]ManagedPublicStreamCardView, 0, len(items))
	for _, item := range items {
		cfg, err := s.resolveWorkflowForUser(ctx, item.WorkflowKey, user)
		if err != nil {
			continue
		}
		card, err := s.buildOrgPublicStreamCardView(ctx, user.OrgSlug, user.RoleSlugs, item.WorkflowKey, cfg)
		if err != nil {
			// One broken stage must not blank /my.
			log.Printf("discovery: card for stage %s/%s: %v", user.OrgSlug, cfg.OrgStreamKey, err)
			continue
		}
		card.Href = item.Href
		cards = append(cards, ManagedPublicStreamCardView{
			Key:         item.WorkflowKey,
			Card:        card,
			Startable:   item.Startable,
			StartAction: item.StartAction,
		})
	}
	return cards
}
