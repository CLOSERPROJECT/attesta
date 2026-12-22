package main

import (
	"context"
	"errors"
	"log"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

// StreamDiscoveryItem is a Stream blueprint the user's Organization can take
// part in, for the affiliated Operator home discovery list.
type StreamDiscoveryItem struct {
	WorkflowKey     string
	WorkflowName    string
	Description     string
	CategorySlug    string
	SubCategorySlug string
	Href            string
	Startable       bool
	StartAction     string
}

func (s *Server) listDiscoveryStreams(ctx context.Context, user *AccountUser) ([]StreamDiscoveryItem, error) {
	if s == nil || user == nil || user.IsPlatformAdmin {
		return nil, nil
	}
	orgSlug := strings.TrimSpace(user.OrgSlug)
	if orgSlug == "" {
		return nil, nil
	}
	s.ensureOrgStores()
	if s.orgConfigs == nil {
		return nil, nil
	}
	streams, err := s.orgConfigs.ListStreams(ctx, orgSlug)
	if err != nil {
		return nil, err
	}
	var startable, rest []StreamDiscoveryItem
	for _, streamKey := range streams {
		scope := org.Scope{Org: orgSlug, Stream: streamKey}
		cfg, loadErr := s.loadOrgActiveConfig(ctx, scope)
		if loadErr != nil {
			if errors.Is(loadErr, org.ErrNotFound) {
				continue
			}
			// One broken stage must not blank /my.
			log.Printf("discovery: load stage %s/%s: %v", orgSlug, streamKey, loadErr)
			continue
		}
		if cfg.Stream == nil {
			continue
		}
		key := orgCatalogKey(streamKey)
		canStart := orgStreamIsStartable(user, cfg)
		item := StreamDiscoveryItem{
			WorkflowKey:     key,
			WorkflowName:    strings.TrimSpace(cfg.Stream.Title),
			Description:     normalizeOptionalText(cfg.Stream.Description),
			CategorySlug:    strings.TrimSpace(cfg.Stream.CategorySlug),
			SubCategorySlug: strings.TrimSpace(cfg.Stream.SubCategorySlug),
			Href:            streamPath(key) + "/",
			Startable:       canStart,
		}
		if canStart {
			item.StartAction = streamPath(key) + "/instance/start"
			startable = append(startable, item)
			continue
		}
		rest = append(rest, item)
	}
	return append(startable, rest...), nil
}
