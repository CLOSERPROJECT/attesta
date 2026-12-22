package main

import (
	"cmp"
	"context"
	"errors"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

// everyStage lists the stages of every Organization, in the order of the
// Organizations. Platform Admin only reads, so no card can start work.
func (s stagePages) everyStage(ctx context.Context) ([]streamTaxonomyCandidate, error) {
	organizations, err := s.people.ListOrganizations(ctx)
	if err != nil {
		return nil, err
	}
	var stages []streamTaxonomyCandidate
	for _, organization := range organizations {
		slug := strings.TrimSpace(organization.Slug)
		if slug == "" {
			continue
		}
		keys, err := s.records.Configs.ListStreams(ctx, slug)
		if err != nil {
			return nil, err
		}
		for _, key := range keys {
			stage, err := s.load(ctx, org.Scope{Org: slug, Stream: key})
			if errors.Is(err, org.ErrNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			card, err := s.card(ctx, stage, cmp.Or(strings.TrimSpace(organization.Name), slug), nil)
			if err != nil {
				return nil, err
			}
			card.Href = readOnlyStagePath(stage.scope())
			stages = append(stages, candidateFor(stage, ManagedStageCardView{Card: card}))
		}
	}
	return stages, nil
}

// card leaves Href to the caller: a member and Platform Admin open a stage at
// different addresses.
func (s stagePages) card(ctx context.Context, stage Stage, organization string, roles []string) (StageCardView, error) {
	view := StageCardView{
		Name:              stage.name(),
		Description:       stage.description(),
		StepCount:         len(stage.Config.Stream.Steps),
		RoleCount:         len(stage.Config.Roles),
		OrganizationCount: 1,
		Organizations:     []page.OrganizationMark{{Name: organization}},
	}
	domain, err := s.records.Domains.GetOpen(ctx, stage.scope())
	if errors.Is(err, org.ErrNotFound) {
		return view, nil
	}
	if err != nil {
		return StageCardView{}, err
	}
	for _, instance := range org.ListStreamInstances(stage.Config, domain, org.OperatorIdentity{Org: stage.Org, Roles: roles}) {
		view.InstanceCount++
		if instance.Status == org.StreamInstanceActive {
			view.ActiveCount++
		}
	}
	// A limit of 0 counts the closed instances without loading their records.
	_, closed, err := s.records.Domains.ListClosedJobInstances(ctx, stage.scope(), stage.Config.Stream.Instance.Job, 0, 0)
	if err != nil {
		return StageCardView{}, err
	}
	view.InstanceCount += closed
	view.AllCompleted = view.InstanceCount > 0 && view.ActiveCount == 0
	if view.AllCompleted {
		if view.AnyEndedEarly, err = s.records.Domains.AnyOutcome(ctx, stage.scope()); err != nil {
			return StageCardView{}, err
		}
	}
	return view, nil
}

type StageCardView struct {
	Name          string
	Description   string
	Href          string // empty keeps a non-link article
	InstanceCount int
	ActiveCount   int
	AllCompleted  bool // true when there are instances and none is active
	// AnyEndedEarly is only set with AllCompleted: the two chips it picks between.
	AnyEndedEarly     bool
	StepCount         int
	RoleCount         int
	OrganizationCount int
	Organizations     []page.OrganizationMark
}
