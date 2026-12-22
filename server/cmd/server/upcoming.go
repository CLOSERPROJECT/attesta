package main

import (
	"context"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

// StreamUpcomingItem is an active stream instance the user cannot act on yet, from the
// Later group of Act now. A watchlist, not an Attention item: it lights no dot.
type StreamUpcomingItem struct {
	ProcessID    string
	WorkflowKey  string
	WorkflowName string
	InstanceName string
	// The viewer's own next Tasks: Act now does not know who they wait on.
	Detail Message
	Href   string
}

func (s *Server) listUpcomingStreamInstances(ctx context.Context, user *AccountUser) ([]StreamUpcomingItem, error) {
	if !s.hasStreamRows(user) {
		return nil, nil
	}
	rows, err := s.orgActNowRows(ctx, user, org.ActNowGroupLater)
	if err != nil {
		return nil, err
	}
	items := make([]StreamUpcomingItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, StreamUpcomingItem{
			ProcessID:    row.instanceID,
			WorkflowKey:  row.workflowKey,
			WorkflowName: row.stageTitle,
			InstanceName: row.name,
			Detail:       catalogMessage("my_home_upcoming_next", "tasks", row.tasks),
			Href:         row.href,
		})
	}
	return items, nil
}
