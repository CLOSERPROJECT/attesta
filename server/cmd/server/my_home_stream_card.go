package main

import (
	"context"
	"strings"
)

const publicStreamCardOrgAvatarLimit = 4

func (s *Server) buildPublicStreamCardView(ctx context.Context, key string, cfg RuntimeConfig, logoURLs map[string]string) (PublicStreamCardView, error) {
	steps := sortedSteps(cfg.Workflow)
	orgs, overflow := publicStreamCardOrganizations(cfg.Organizations, logoURLs)
	orgCount := len(orgs) + overflow
	instanceCount := 0
	activeCount := 0
	allCompleted := false
	if !cfg.isOrgKind() && s.store != nil {
		processes, listErr := s.store.ListRecentProcessesByWorkflow(ctx, key, 0)
		if listErr != nil {
			return PublicStreamCardView{}, listErr
		}
		instanceCount = len(processes)
		if instanceCount > 0 {
			for i := range processes {
				processes[i].Progress = normalizeProgressKeys(processes[i].Progress)
				if deriveProcessStatus(cfg.Workflow, &processes[i]) == processStatusActive {
					activeCount++
				}
			}
			allCompleted = activeCount == 0
		}
	}
	return PublicStreamCardView{
		Name:                  cfg.Workflow.Name,
		Description:           normalizeOptionalText(cfg.Workflow.Description),
		PassportEnabled:       cfg.DPP.Enabled,
		InstanceCount:         instanceCount,
		ActiveCount:           activeCount,
		AllCompleted:          allCompleted,
		StepCount:             len(steps),
		RoleCount:             publicStreamCardRoleCount(cfg.Workflow),
		OrganizationCount:     orgCount,
		Organizations:         orgs,
		OrganizationsOverflow: overflow,
	}, nil
}

func publicStreamCardOrganizations(orgs []WorkflowOrganization, logoURLs map[string]string) ([]PublicStreamCardOrgView, int) {
	out := make([]PublicStreamCardOrgView, 0, len(orgs))
	for _, org := range orgs {
		name := strings.TrimSpace(org.Name)
		if name == "" {
			name = strings.TrimSpace(org.Slug)
		}
		if name == "" {
			continue
		}
		slug := strings.TrimSpace(org.Slug)
		view := PublicStreamCardOrgView{
			Name:     name,
			Initials: organizationInitials(name),
		}
		if logoURLs != nil {
			view.LogoURL = strings.TrimSpace(logoURLs[slug])
		}
		out = append(out, view)
	}
	if len(out) > publicStreamCardOrgAvatarLimit {
		return out[:publicStreamCardOrgAvatarLimit], len(out) - publicStreamCardOrgAvatarLimit
	}
	return out, 0
}

func publicStreamCardRoleCount(def WorkflowDef) int {
	seen := map[string]struct{}{}
	for _, step := range def.Steps {
		for _, sub := range step.Substep {
			for _, role := range substepRoles(sub) {
				seen[role] = struct{}{}
			}
		}
	}
	return len(seen)
}
