package main

import (
	"context"
	"errors"
	"log"
	"slices"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

type stageActNow struct {
	stage  Stage
	actNow org.ActNow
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

func hasActNowGroup(actNow org.ActNow, kind org.ActNowGroupKind) bool {
	return slices.ContainsFunc(actNow.Groups, func(g org.ActNowGroup) bool { return g.Kind == kind })
}

// hasActNow reports whether any stage has a group of kind, projecting no further
// than the first that does: the attention dot is on every page.
func (s stagePages) hasActNow(ctx context.Context, user *access.User, kind org.ActNowGroupKind) (bool, error) {
	has := func(actNow org.ActNow) bool { return hasActNowGroup(actNow, kind) }
	stages, err := s.viewerActNow(ctx, user, has)
	return slices.ContainsFunc(stages, func(of stageActNow) bool { return has(of.actNow) }), err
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
