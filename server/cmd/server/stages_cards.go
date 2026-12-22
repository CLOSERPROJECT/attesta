package main

import (
	"context"
	"errors"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

type stageCardView struct {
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

type managedStageCardView struct {
	Card        stageCardView
	Startable   bool
	StartAction string
}

// card leaves Href to the caller: a member and Platform Admin open a stage at
// different addresses.
func (s stagePages) card(ctx context.Context, stage Stage, organization string, roles []string) (stageCardView, error) {
	view := stageCardView{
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
		return stageCardView{}, err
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
		return stageCardView{}, err
	}
	view.InstanceCount += closed
	view.AllCompleted = view.InstanceCount > 0 && view.ActiveCount == 0
	if view.AllCompleted {
		if view.AnyEndedEarly, err = s.records.Domains.AnyOutcome(ctx, stage.scope()); err != nil {
			return stageCardView{}, err
		}
	}
	return view, nil
}
