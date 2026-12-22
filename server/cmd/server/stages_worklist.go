package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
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

type actNowRow struct {
	stageTitle string
	name       string
	tasks      string
	href       string
}

func (s stagePages) actNowRows(ctx context.Context, user *access.User, kind org.ActNowGroupKind) ([]actNowRow, error) {
	stages, err := s.viewerActNow(ctx, user, nil)
	if err != nil {
		return nil, err
	}
	var rows []actNowRow
	for _, of := range stages {
		for _, group := range of.actNow.Groups {
			if group.Kind != kind {
				continue
			}
			for _, card := range group.Cards {
				titles := make([]string, 0, len(card.ForYou))
				for _, task := range card.ForYou {
					titles = append(titles, task.Title)
				}
				rows = append(rows, actNowRow{
					stageTitle: of.stage.name(),
					name:       strings.TrimSpace(upperFirst(card.Noun) + " " + card.InstanceID),
					tasks:      strings.Join(titles, ", "),
					href:       org.AppOrgInstancePath(of.stage.Key, card.InstanceID),
				})
			}
		}
	}
	return rows, nil
}

// hasActNow reports whether any stage has a group of kind, projecting no further
// than the first that does: the attention dot is on every page.
func (s stagePages) hasActNow(ctx context.Context, user *access.User, kind org.ActNowGroupKind) (bool, error) {
	has := func(actNow org.ActNow) bool { return hasActNowGroup(actNow, kind) }
	stages, err := s.viewerActNow(ctx, user, has)
	return slices.ContainsFunc(stages, func(of stageActNow) bool { return has(of.actNow) }), err
}

func hasActNowGroup(actNow org.ActNow, kind org.ActNowGroupKind) bool {
	return slices.ContainsFunc(actNow.Groups, func(g org.ActNowGroup) bool { return g.Kind == kind })
}

type stageActNow struct {
	stage  Stage
	actNow org.ActNow
}

// viewerActNow skips, and logs, a stage that fails to load. A non-nil enough ends
// the walk at the first stage it accepts.
func (s stagePages) viewerActNow(ctx context.Context, user *access.User, enough func(org.ActNow) bool) ([]stageActNow, error) {
	memo, _ := ctx.Value(actNowMemoKey{}).(*actNowMemo)
	if memo != nil && memo.loaded {
		return memo.stages, nil
	}
	orgSlug := strings.TrimSpace(user.OrgSlug)
	keys, err := s.records.Configs.ListStreams(ctx, orgSlug)
	if err != nil {
		return nil, err
	}
	op := viewerIdentity(orgSlug, user.RoleSlugs, false)
	stages := make([]stageActNow, 0, len(keys))
	for _, key := range keys {
		stage, err := s.load(ctx, org.Scope{Org: orgSlug, Stream: key})
		if errors.Is(err, org.ErrNotFound) {
			continue
		}
		var actNow org.ActNow
		if err == nil {
			actNow, err = org.PresentActNow(ctx, s.records.Domains, stage.Config, stage.scope(), op)
		}
		if err != nil {
			log.Printf("act now for stage %s/%s: %v", orgSlug, key, err)
			continue
		}
		stages = append(stages, stageActNow{stage: stage, actNow: actNow})
		if enough != nil && enough(actNow) {
			return stages, nil
		}
	}
	if memo != nil {
		memo.loaded, memo.stages = true, stages
	}
	return stages, nil
}

type actNowMemoKey struct{}

type actNowMemo struct {
	loaded bool
	stages []stageActNow
}

// withActNowMemo makes one request project Act now once per stage, however many
// of the /my bands and the attention dot ask. It is for one viewer and one goroutine.
func withActNowMemo(ctx context.Context) context.Context {
	return context.WithValue(ctx, actNowMemoKey{}, &actNowMemo{})
}
