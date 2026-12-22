package main

import (
	"context"
	"log"
)

func (s *Server) buildDiscoveryManagedCards(ctx context.Context, user *AccountUser, items []StreamDiscoveryItem) []ManagedPublicStreamCardView {
	cards := make([]ManagedPublicStreamCardView, 0, len(items))
	for _, item := range items {
		cfg, err := s.resolveWorkflowForUser(ctx, item.WorkflowKey, user)
		if err != nil {
			continue
		}
		card, err := s.buildOrgPublicStreamCardView(ctx, user.OrgSlug, user.RoleSlugs, cfg)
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
