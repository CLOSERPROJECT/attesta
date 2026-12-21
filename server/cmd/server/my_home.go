package main

import (
	"context"
	"errors"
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

// streamManagementFlags derives CanClone/CanEdit/CanDelete for managed stream cards.
func (s *Server) streamManagementFlags(ctx context.Context, user *AccountUser, key string, stream FormataBuilderStream, hasProcesses, canEditSavedStreams bool) (canClone, canEdit, editRequiresPurge, canDelete bool, deleteReasonKey string) {
	if s.authorizer == nil || user == nil {
		return false, false, false, false, ""
	}
	canClone = canEditSavedStreams
	if canEditSavedStreams {
		if allowed, err := s.canEditStream(ctx, user, key, formataStreamCreatorID(stream), hasProcesses); err == nil {
			canEdit = allowed
			editRequiresPurge = allowed && hasProcesses
		}
	}
	if allowed, err := s.authorizer.CanDeleteStream(ctx, user, key, formataStreamCreatorID(stream), hasProcesses); err == nil {
		canDelete = allowed
	}
	if !canDelete {
		if hasProcesses {
			deleteReasonKey = "home_stream_delete_has_processes"
		} else {
			deleteReasonKey = "home_stream_delete_forbidden"
		}
	}
	return canClone, canEdit, editRequiresPurge, canDelete, deleteReasonKey
}

func (s *Server) buildMyHomeCatalogData(ctx context.Context, user *AccountUser) ([]TaxonomyCategoryNode, []MyHomeStreamGroupView, error) {
	catalog, err := s.workflowCatalog()
	if err != nil {
		return nil, nil, err
	}
	var categories []TaxonomyCategoryNode
	if s.store != nil {
		categories, err = loadTaxonomyTree(ctx, s.store)
		if err != nil {
			return nil, nil, err
		}
	}
	logoURLs := organizationLogoURLMap(ctx, s.identity)

	canEditSavedStreams := false
	if user != nil {
		if allowed, err := s.canViewFormataBuilder(ctx, user); err == nil {
			canEditSavedStreams = allowed
		}
	}

	streamsByKey := map[string]FormataBuilderStream{}
	if s.store != nil {
		streams, listErr := s.store.ListFormataBuilderStreams(ctx)
		if listErr != nil {
			return nil, nil, listErr
		}
		for _, stream := range streams {
			if stream.ID.IsZero() {
				continue
			}
			streamsByKey[stream.ID.Hex()] = stream
		}
	}

	var accessibleKeys []string
	for _, key := range sortedWorkflowKeys(catalog) {
		if userCanAccessStream(user, catalog[key]) {
			accessibleKeys = append(accessibleKeys, key)
		}
	}

	cardsByKey := make(map[string]ManagedPublicStreamCardView, len(accessibleKeys))
	for _, key := range accessibleKeys {
		cfg := catalog[key]
		card, buildErr := s.buildPublicStreamCardView(ctx, key, cfg, logoURLs)
		if buildErr != nil {
			return nil, nil, buildErr
		}
		href := streamPath(key) + "/"
		deleteAction := streamPath(key) + "/delete"
		if user != nil && user.IsPlatformAdmin {
			href = adminFormataStreamPath(key)
			deleteAction = strings.TrimSuffix(adminFormataStreamPath(key), "/") + "/delete"
		}
		card.Href = href

		managed := ManagedPublicStreamCardView{
			Key:          key,
			Card:         card,
			EditAction:   organizationPath("formata-builder?stream=" + key),
			DeleteAction: deleteAction,
		}
		if stream, ok := streamsByKey[key]; ok {
			hasProcesses := card.InstanceCount > 0
			managed.CanClone, managed.CanEdit, managed.EditRequiresPurge, managed.CanDelete, managed.DeleteReasonKey = s.streamManagementFlags(ctx, user, key, stream, hasProcesses, canEditSavedStreams)
		}
		cardsByKey[key] = managed
	}

	if user != nil && user.IsPlatformAdmin {
		if mergeErr := s.mergeAdminOrgCatalogStreams(ctx, logoURLs, &accessibleKeys, cardsByKey, catalog); mergeErr != nil {
			return nil, nil, mergeErr
		}
	}

	return categories, buildMyHomeStreamGroups(categories, cardsByKey, catalog, accessibleKeys), nil
}

func (s *Server) buildDiscoveryManagedCards(ctx context.Context, user *AccountUser, items []StreamDiscoveryItem, returnPath string) ([]ManagedPublicStreamCardView, error) {
	if len(items) == 0 {
		return nil, nil
	}
	catalog := map[string]RuntimeConfig{}
	if loaded, err := s.workflowCatalog(); err == nil {
		catalog = loaded
	} else if !errors.Is(err, errFormataWorkflowCatalogEmpty) {
		return nil, err
	}
	logoURLs := organizationLogoURLMap(ctx, s.identity)

	canEditSavedStreams := false
	if user != nil {
		if allowed, err := s.canViewFormataBuilder(ctx, user); err == nil {
			canEditSavedStreams = allowed
		}
	}

	streamsByKey := map[string]FormataBuilderStream{}
	if s.store != nil {
		streams, listErr := s.store.ListFormataBuilderStreams(ctx)
		if listErr != nil {
			return nil, listErr
		}
		for _, stream := range streams {
			if stream.ID.IsZero() {
				continue
			}
			streamsByKey[stream.ID.Hex()] = stream
		}
	}

	cards := make([]ManagedPublicStreamCardView, 0, len(items))
	for _, item := range items {
		if streamKey, isOrg := parseOrgCatalogKey(item.WorkflowKey); isOrg {
			orgCfg, resolveErr := s.orgRuntimeConfigForUser(ctx, user, streamKey)
			if resolveErr != nil {
				continue
			}
			card, buildErr := s.buildOrgPublicStreamCardView(ctx, user.OrgSlug, user.RoleSlugs, item.WorkflowKey, orgCfg)
			if buildErr != nil {
				// One broken stage must not blank /my.
				log.Printf("discovery: card for stage %s/%s: %v", user.OrgSlug, streamKey, buildErr)
				continue
			}
			href := strings.TrimSpace(item.Href)
			if href == "" {
				href = streamPath(item.WorkflowKey) + "/"
			}
			card.Href = href
			managed := ManagedPublicStreamCardView{
				Key:         item.WorkflowKey,
				Card:        card,
				Startable:   item.Startable,
				StartAction: item.StartAction,
				ReturnPath:  returnPath,
				StartDirect: true,
			}
			cards = append(cards, managed)
			continue
		}

		cfg, ok := catalog[item.WorkflowKey]
		if !ok {
			continue
		}
		card, buildErr := s.buildPublicStreamCardView(ctx, item.WorkflowKey, cfg, logoURLs)
		if buildErr != nil {
			return nil, buildErr
		}
		href := strings.TrimSpace(item.Href)
		if href == "" {
			href = streamPath(item.WorkflowKey) + "/"
		}
		card.Href = href

		managed := ManagedPublicStreamCardView{
			Key:          item.WorkflowKey,
			Card:         card,
			EditAction:   organizationPath("formata-builder?stream=" + item.WorkflowKey),
			DeleteAction: streamPath(item.WorkflowKey) + "/delete",
			Startable:    item.Startable,
			StartAction:  item.StartAction,
			ReturnPath:   returnPath,
		}
		if stream, ok := streamsByKey[item.WorkflowKey]; ok {
			hasProcesses := card.InstanceCount > 0
			managed.CanClone, managed.CanEdit, managed.EditRequiresPurge, managed.CanDelete, managed.DeleteReasonKey = s.streamManagementFlags(ctx, user, item.WorkflowKey, stream, hasProcesses, canEditSavedStreams)
		}
		cards = append(cards, managed)
	}
	return cards, nil
}
