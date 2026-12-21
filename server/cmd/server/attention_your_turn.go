package main

import (
	"context"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

// ListYourTurn lists the Org stream instances in the Now group of each stage's Act
// now, then the Formata ones (same eligibility as the stream page's "available").
func (s *Server) ListYourTurn(ctx context.Context, user *AccountUser) ([]StreamAttentionItem, error) {
	return s.listYourTurnStreamAttention(ctx, user)
}

// HasYourTurn answers for the attention dot without listing every Org stage.
func (s *Server) HasYourTurn(ctx context.Context, user *AccountUser) (bool, error) {
	if !s.hasStreamRows(user) {
		return false, nil
	}
	has, err := s.hasOrgActNow(ctx, user, org.ActNowGroupNow)
	if err != nil || has {
		return has, err
	}
	items, err := s.formataYourTurn(ctx, user)
	return len(items) > 0, err
}

// hasStreamRows excludes Platform Admin and people without an Organization.
func (s *Server) hasStreamRows(user *AccountUser) bool {
	return s != nil && s.store != nil && user != nil && !user.IsPlatformAdmin && strings.TrimSpace(user.OrgSlug) != ""
}

func (s *Server) listYourTurnStreamAttention(ctx context.Context, user *AccountUser) ([]StreamAttentionItem, error) {
	if !s.hasStreamRows(user) {
		return nil, nil
	}
	rows, err := s.orgActNowRows(ctx, user, org.ActNowGroupNow)
	if err != nil {
		return nil, err
	}
	items := make([]StreamAttentionItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, StreamAttentionItem{
			ProcessID:    row.instanceID,
			WorkflowKey:  row.workflowKey,
			WorkflowName: row.stageTitle,
			InstanceName: row.name,
			SubstepTitle: row.tasks,
			Href:         row.href,
		})
	}
	formata, err := s.formataYourTurn(ctx, user)
	if err != nil {
		return nil, err
	}
	return append(items, formata...), nil
}

func (s *Server) formataYourTurn(ctx context.Context, user *AccountUser) ([]StreamAttentionItem, error) {
	catalog, err := s.workflowCatalog()
	if err != nil {
		// Chrome runs on pages without a workflow configDir; treat unloadable
		// catalogs as no your-turn items rather than poisoning Join Attention.
		return nil, nil
	}
	roleMeta := s.roleMetaIndex(ctx)
	items := make([]StreamAttentionItem, 0)
	for _, key := range sortedWorkflowKeys(catalog) {
		cfg := catalog[key]
		if !userCanAccessStream(user, cfg) {
			continue
		}
		processes, listErr := s.store.ListRecentProcessesByWorkflow(ctx, key, 0)
		if listErr != nil {
			return nil, listErr
		}
		actor := actorFromAccountUser(user, key)
		for i := range processes {
			process := processes[i]
			process.Progress = normalizeProgressKeys(process.Progress)
			if deriveProcessStatus(cfg.Workflow, &process) != processStatusActive {
				continue
			}
			action, ok := nextAuthorizedSubstepBody(cfg.Workflow, &process, key, "", actor, roleMeta, cfg.Roles)
			if !ok {
				continue
			}
			instanceName := strings.TrimSpace(process.Name)
			if instanceName == "" {
				instanceName = strings.TrimSpace(cfg.Workflow.Name)
			}
			items = append(items, StreamAttentionItem{
				ProcessID:    process.ID.Hex(),
				WorkflowKey:  key,
				WorkflowName: strings.TrimSpace(cfg.Workflow.Name),
				InstanceName: instanceName,
				SubstepTitle: strings.TrimSpace(action.Title),
				Href:         streamInstanceSubstepPath(key, process.ID.Hex(), action.SubstepID),
			})
		}
	}
	return items, nil
}
