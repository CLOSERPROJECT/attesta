package main

import (
	"context"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

// upcomingItem is an active stream instance the user cannot act on yet, from the
// Later group of Act now. A watchlist, not an Attention item: it lights no dot.
type upcomingItem struct {
	WorkflowName string
	InstanceName string
	// The viewer's own next Tasks: Act now does not know who they wait on.
	Detail page.Message
	Href   string
}

func (s stagePages) listUpcoming(ctx context.Context, user *access.User) ([]upcomingItem, error) {
	if !s.hasStages(user) {
		return nil, nil
	}
	rows, err := s.actNowRows(ctx, user, org.ActNowGroupLater)
	if err != nil {
		return nil, err
	}
	items := make([]upcomingItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, upcomingItem{
			WorkflowName: row.stageTitle,
			InstanceName: row.name,
			Detail:       page.Say("my_home_upcoming_next", "tasks", row.tasks),
			Href:         row.href,
		})
	}
	return items, nil
}
