package main

import (
	"context"
	"errors"
	"log"
	"slices"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

// orgStageActNow is one Org stage's Act now for one viewer.
type orgStageActNow struct {
	streamKey string
	title     string
	actNow    org.ActNow
}

type actNowMemoKey struct{}

type actNowMemo struct {
	loaded bool
	stages []orgStageActNow
}

// withActNowMemo makes one request project Act now once per stage, however many
// of the /my bands and the attention dot ask. It is for one viewer and one goroutine.
func withActNowMemo(ctx context.Context) context.Context {
	return context.WithValue(ctx, actNowMemoKey{}, &actNowMemo{})
}

// viewerActNow skips, and logs, a stage that fails to load. A non-nil enough ends
// the walk at the first stage it accepts.
func (s *Server) viewerActNow(ctx context.Context, user *AccountUser, enough func(org.ActNow) bool) ([]orgStageActNow, error) {
	memo, _ := ctx.Value(actNowMemoKey{}).(*actNowMemo)
	if memo != nil && memo.loaded {
		return memo.stages, nil
	}
	orgSlug := strings.TrimSpace(user.OrgSlug)
	s.ensureOrgStores()
	streams, err := s.orgConfigs.ListStreams(ctx, orgSlug)
	if err != nil {
		return nil, err
	}
	op := orgViewer(orgSlug, user.RoleSlugs, false)
	stages := make([]orgStageActNow, 0, len(streams))
	for _, streamKey := range streams {
		scope := org.Scope{Org: orgSlug, Stream: streamKey}
		cfg, err := s.loadOrgActiveConfig(ctx, scope)
		if errors.Is(err, org.ErrNotFound) || (err == nil && cfg.Stream == nil) {
			continue
		}
		var actNow org.ActNow
		if err == nil {
			actNow, err = org.PresentActNow(ctx, s.orgDomains, cfg, scope, op)
		}
		if err != nil {
			log.Printf("act now for stage %s/%s: %v", orgSlug, streamKey, err)
			continue
		}
		stages = append(stages, orgStageActNow{streamKey: streamKey, title: strings.TrimSpace(cfg.Stream.Title), actNow: actNow})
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

// hasOrgActNow reports whether any stage has a group of kind, projecting no further
// than the first that does: the attention dot is on every page.
func (s *Server) hasOrgActNow(ctx context.Context, user *AccountUser, kind org.ActNowGroupKind) (bool, error) {
	has := func(actNow org.ActNow) bool { return hasActNowGroup(actNow, kind) }
	stages, err := s.viewerActNow(ctx, user, has)
	return slices.ContainsFunc(stages, func(stage orgStageActNow) bool { return has(stage.actNow) }), err
}

// orgActNowRow is one Org stream instance as a /my band lists it.
type orgActNowRow struct {
	instanceID  string
	workflowKey string
	stageTitle  string
	name        string
	tasks       string
	href        string
}

func (s *Server) orgActNowRows(ctx context.Context, user *AccountUser, kind org.ActNowGroupKind) ([]orgActNowRow, error) {
	stages, err := s.viewerActNow(ctx, user, nil)
	if err != nil {
		return nil, err
	}
	var rows []orgActNowRow
	for _, stage := range stages {
		for _, group := range stage.actNow.Groups {
			if group.Kind != kind {
				continue
			}
			for _, card := range group.Cards {
				titles := make([]string, 0, len(card.ForYou))
				for _, task := range card.ForYou {
					titles = append(titles, task.Title)
				}
				rows = append(rows, orgActNowRow{
					instanceID:  card.InstanceID,
					workflowKey: orgCatalogKey(stage.streamKey),
					stageTitle:  stage.title,
					name:        strings.TrimSpace(upperFirst(card.Noun) + " " + card.InstanceID),
					tasks:       strings.Join(titles, ", "),
					href:        org.AppOrgInstancePath(stage.streamKey, card.InstanceID),
				})
			}
		}
	}
	return rows, nil
}
