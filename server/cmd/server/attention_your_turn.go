package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

// yourTurnItem is an active Stream instance whose next actionable Task
// is the current user's to complete (your-turn). Distinct from Upcoming / Waiting.
type yourTurnItem struct {
	WorkflowName string
	InstanceName string
	SubstepTitle string
	Href         string
}

// listYourTurn lists the stream instances in the Now group of each stage's Act now.
func (s stagePages) listYourTurn(ctx context.Context, user *access.User) ([]yourTurnItem, error) {
	if !s.hasStages(user) {
		return nil, nil
	}
	rows, err := s.actNowRows(ctx, user, org.ActNowGroupNow)
	if err != nil {
		return nil, err
	}
	items := make([]yourTurnItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, yourTurnItem{
			WorkflowName: row.stageTitle,
			InstanceName: row.name,
			SubstepTitle: row.tasks,
			Href:         row.href,
		})
	}
	return items, nil
}

// HasWork answers for the attention dot without listing every stage. It must agree with
// listYourTurn being non-empty.
func (s stagePages) HasWork(ctx context.Context, visitor identity.User) (bool, error) {
	user := access.FromPage(visitor)
	if user.IdentityUserID == "" || !s.hasStages(user) {
		return false, nil
	}
	has, err := s.hasActNow(ctx, user, org.ActNowGroupNow)
	if err != nil {
		return false, fmt.Errorf("stream attention check failed for %s: %w", visitor.Email, err)
	}
	return has, nil
}

// hasStages excludes Platform Admin and people without an Organization.
func (s stagePages) hasStages(user *access.User) bool {
	return user != nil && !user.IsPlatformAdmin && strings.TrimSpace(user.OrgSlug) != ""
}
