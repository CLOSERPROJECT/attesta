package main

import (
	"context"
	"errors"
	"log"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

func (s stagePages) buildDiscoveryManagedCards(ctx context.Context, user *access.User, items []StreamDiscoveryItem) []ManagedStageCardView {
	cards := make([]ManagedStageCardView, 0, len(items))
	for _, item := range items {
		cfg, _, err := s.resolveWorkflowForUser(ctx, item.WorkflowKey, user)
		if err != nil {
			if !errors.Is(err, org.ErrNotFound) {
				log.Printf("discovery: load stage %s/%s: %v", user.OrgSlug, item.WorkflowKey, err)
			}
			continue
		}
		card, err := s.buildOrgStageCardView(ctx, user.OrgSlug, user.RoleSlugs, cfg)
		if err != nil {
			// One broken stage must not blank /my.
			log.Printf("discovery: card for stage %s/%s: %v", user.OrgSlug, cfg.OrgStreamKey, err)
			continue
		}
		card.Href = item.Href
		cards = append(cards, ManagedStageCardView{
			Key:         item.WorkflowKey,
			Card:        card,
			Startable:   item.Startable,
			StartAction: item.StartAction,
		})
	}
	return cards
}

type ManagedStageCardView struct {
	Card        StageCardView
	Key         string
	Startable   bool
	StartAction string
}

type HomeWorkflowPickerView struct {
	page.Base
	DiscoveryCatalog           *StreamTaxonomyCatalogView
	PendingJoinRequests        []page.JoinRequestRow
	PendingStreamActions       []StreamAttentionItem
	UpcomingStreams            []StreamUpcomingItem
	YourTurnBand               MyHomeYourTurnBandView
	UpcomingBand               MyHomeUpcomingBandView
	JoinRequestsBand           MyHomeJoinRequestsBandView
	OrgCreationBand            MyHomeOrgCreationBandView
	PendingOrgCreationRequests []page.OrganizationRequestRow
	Error                      string
	Confirmation               string
}
