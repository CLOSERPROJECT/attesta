package main

import (
	"context"
	"errors"
	"log"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

// ownStages lists the stages of the user's Organization, the ones that the user can start
// first. One broken stage must not blank /my, so it only logs what fails to load.
func (s stagePages) ownStages(ctx context.Context, user *access.User) ([]streamTaxonomyCandidate, error) {
	if !s.hasStreamRows(user) {
		return nil, nil
	}
	keys, err := s.records.Configs.ListStreams(ctx, user.OrgSlug)
	if err != nil {
		return nil, err
	}
	var startable, rest []streamTaxonomyCandidate
	for _, key := range keys {
		stage, err := s.load(ctx, org.Scope{Org: user.OrgSlug, Stream: key})
		if errors.Is(err, org.ErrNotFound) {
			continue
		}
		if err != nil {
			log.Printf("discovery: load stage %s/%s: %v", user.OrgSlug, key, err)
			continue
		}
		card, err := s.card(ctx, stage, stage.Org, user.RoleSlugs)
		if err != nil {
			log.Printf("discovery: card for stage %s/%s: %v", stage.Org, stage.Key, err)
			continue
		}
		card.Href = stagePath(stage.Key) + "/"
		if stage.startableBy(user) {
			managed := ManagedStageCardView{Card: card, Startable: true, StartAction: stageStartPath(stage.Key)}
			startable = append(startable, candidateFor(stage, managed))
			continue
		}
		rest = append(rest, candidateFor(stage, ManagedStageCardView{Card: card}))
	}
	return append(startable, rest...), nil
}
