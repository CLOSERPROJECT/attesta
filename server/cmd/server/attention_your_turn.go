package main

import (
	"context"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

// ListYourTurn lists the stream instances in the Now group of each stage's Act now.
func (s *Server) ListYourTurn(ctx context.Context, user *AccountUser) ([]StreamAttentionItem, error) {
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
	return items, nil
}

// HasYourTurn answers for the attention dot without listing every stage.
func (s *Server) HasYourTurn(ctx context.Context, user *AccountUser) (bool, error) {
	if !s.hasStreamRows(user) {
		return false, nil
	}
	return s.hasOrgActNow(ctx, user, org.ActNowGroupNow)
}

// hasStreamRows excludes Platform Admin and people without an Organization.
func (s *Server) hasStreamRows(user *AccountUser) bool {
	return s != nil && s.store != nil && user != nil && !user.IsPlatformAdmin && strings.TrimSpace(user.OrgSlug) != ""
}
