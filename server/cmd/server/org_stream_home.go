package main

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

func orgHistoryQueryURL(workflowPath, zoom, from, to string) string {
	base := strings.TrimSuffix(strings.TrimSpace(workflowPath), "/") + "/"
	vals := url.Values{}
	if zoom != "" {
		vals.Set("zoom", zoom)
	}
	if from != "" {
		vals.Set("from", from)
	}
	if to != "" {
		vals.Set("to", to)
	}
	enc := vals.Encode()
	if enc == "" {
		return base
	}
	return base + "?" + enc
}

func orgHistoryViewQueryURL(workflowPath, view, from, to string) string {
	base := strings.TrimSuffix(strings.TrimSpace(workflowPath), "/") + "/"
	vals := url.Values{}
	if view != "" {
		vals.Set("view", view)
	}
	if from != "" {
		vals.Set("from", from)
	}
	if to != "" {
		vals.Set("to", to)
	}
	enc := vals.Encode()
	if enc == "" {
		return base
	}
	return base + "?" + enc
}

func orgHistoryCardHref(from, to, drill string, card org.HistoryCard, paths orgStreamPagePaths) string {
	drill = strings.TrimSpace(drill)
	if drill == "" {
		if link := strings.TrimSpace(card.DigitalLink); link != "" {
			return link
		}
		id := strings.TrimSpace(card.StreamInstanceID)
		if id == "" || paths.DetailHref == nil {
			return ""
		}
		return paths.DetailHref(id)
	}
	if paths.HistoryQueryHref == nil {
		return ""
	}
	// ProjectHistory sets Day for by:day cards; otherwise drill keeps the board window.
	day := strings.TrimSpace(card.Day)
	if day != "" {
		return paths.HistoryQueryHref(drill, day, day)
	}
	return paths.HistoryQueryHref(drill, from, to)
}

func orgHistoryDayBarHref(paths orgStreamPagePaths, drillZoom, day string) string {
	day = strings.TrimSpace(day)
	drillZoom = strings.TrimSpace(drillZoom)
	if day == "" || drillZoom == "" || paths.HistoryQueryHref == nil {
		return ""
	}
	return paths.HistoryQueryHref(drillZoom, day, day)
}

// orgStreamPagePaths is Org stream page href policy (Present board + Past instances tabs).
// Nil DetailHref / TaskHref / PreviewHref omit those links (no AppOrgInstancePath escape).
// HistoryQueryHref + HistoryBase own zoom/drill/day-bar navigation.
// Nil PastInstancesHref omits the tab nav; BoardHref is the default (Act now + History) tab.
type orgStreamPagePaths struct {
	DetailHref        func(instanceID string) string
	TaskHref          func(streamKey, instanceID string, item org.ActNowItem) string
	PreviewHref       func(streamKey, orgScope string) string
	HistoryBase       string // QueryBase for History view (no trailing slash)
	HistoryQueryHref  func(zoom, from, to string) string
	BoardHref         string
	PastInstancesHref func(page int) string
}

// orgStreamPageMode is one assembly site's stream-page policy: Act-now projection
// (RoleBlind observer vs role-gated) and hrefs travel together so admin/app cannot desync.
type orgStreamPageMode struct {
	Observer bool // maps to org.OperatorIdentity.RoleBlind
	Paths    orgStreamPagePaths
}

func orgHistoryPaths(workflowPath string) (base string, query func(zoom, from, to string) string) {
	base = strings.TrimSuffix(strings.TrimSpace(workflowPath), "/")
	return base, func(zoom, from, to string) string {
		return orgHistoryQueryURL(base, zoom, from, to)
	}
}

func appOrgStreamPageMode(streamKey, workflowPath string) orgStreamPageMode {
	streamKey = strings.TrimSpace(streamKey)
	historyBase, historyQuery := orgHistoryPaths(workflowPath)
	return orgStreamPageMode{
		Paths: orgStreamPagePaths{
			DetailHref:        func(id string) string { return org.AppOrgInstancePath(streamKey, id) },
			TaskHref:          orgActNowItemHref,
			PreviewHref:       org.AppOrgPreviewPath,
			HistoryBase:       historyBase,
			HistoryQueryHref:  historyQuery,
			BoardHref:         historyBase + "/",
			PastInstancesHref: orgPastInstancesPaths(workflowPath),
		},
	}
}

func adminOrgStreamPageMode(orgSlug, streamKey, workflowPath string) orgStreamPageMode {
	orgSlug = strings.TrimSpace(orgSlug)
	streamKey = strings.TrimSpace(streamKey)
	historyBase, historyQuery := orgHistoryPaths(workflowPath)
	return orgStreamPageMode{
		Observer: true,
		Paths: orgStreamPagePaths{
			DetailHref:        func(id string) string { return adminOrgStreamInstancePath(orgSlug, streamKey, id) },
			HistoryBase:       historyBase,
			HistoryQueryHref:  historyQuery,
			BoardHref:         historyBase + "/",
			PastInstancesHref: orgPastInstancesPaths(workflowPath),
		},
	}
}

// Provisional Act now start uses JobInstanceID "new" in the SPA Task path.
func orgActNowItemHref(streamKey, instanceID string, item org.ActNowItem) string {
	if !item.Actionable || strings.TrimSpace(streamKey) == "" || strings.TrimSpace(instanceID) == "" {
		return ""
	}
	jobInstanceID := strings.TrimSpace(item.JobInstanceID)
	if jobInstanceID == "" {
		jobInstanceID = "new"
	}
	return org.AppOrgTaskPath(streamKey, instanceID, item.JobID, jobInstanceID, item.TaskID)
}

func mapOrgActNowView(streamKey string, board org.ActNow, paths orgStreamPagePaths) *StreamActNowView {
	out := &StreamActNowView{
		HeadingKey: "stream_act_now_heading",
		EmptyKey:   "stream_act_now_empty",
		Cards:      make([]StreamActNowCardView, 0, len(board.Cards)),
	}
	for _, card := range board.Cards {
		cardHref := ""
		if paths.DetailHref != nil {
			cardHref = paths.DetailHref(card.InstanceID)
		}
		viewCard := StreamActNowCardView{
			InstanceID:  card.InstanceID,
			Label:       card.Label,
			MemberCount: card.MemberCount,
			MemberNoun:  card.MemberNoun,
			DetailHref:  cardHref,
			Items:       make([]StreamActNowItemView, 0, len(card.Items)),
		}
		for _, item := range card.Items {
			href := ""
			if paths.TaskHref != nil {
				href = paths.TaskHref(streamKey, card.InstanceID, item)
			}
			viewCard.Items = append(viewCard.Items, StreamActNowItemView{
				Title: item.Title,
				Kind:  item.Kind,
				Href:  href,
			})
		}
		out.Cards = append(out.Cards, viewCard)
	}
	return out
}

func mapOrgHistoryView(orgCfg org.OrgConfig, hist org.History, paths orgStreamPagePaths, selectedView string) *StreamHistoryView {
	return &StreamHistoryView{
		HeadingKey:  "stream_history_heading",
		EmptyKey:    "stream_history_empty",
		Zoom:        hist.Zoom,
		From:        hist.From,
		To:          hist.To,
		QueryBase:   paths.HistoryBase,
		ViewOptions: orgHistoryViewOptions(orgCfg, paths, selectedView, hist.From, hist.To),
		Cards:       mapOrgHistoryCards(hist, paths),
	}
}

func orgHistoryViewOptions(orgCfg org.OrgConfig, paths orgStreamPagePaths, selected, from, to string) []StreamHistoryViewOptionView {
	h := orgCfg.Stream
	if h == nil || h.History == nil || h.History.Views == nil {
		return nil
	}
	views := h.History.Views
	selected = resolveHistoryViewSelected(views, selected)
	base := paths.HistoryBase
	out := make([]StreamHistoryViewOptionView, 0, 2)
	if views.Rows != nil {
		out = append(out, StreamHistoryViewOptionView{
			Key:      "rows",
			Label:    views.Rows.Label,
			Selected: selected == "rows",
			Href:     orgHistoryViewQueryURL(base, "rows", from, to),
		})
	}
	if views.Totals != nil {
		out = append(out, StreamHistoryViewOptionView{
			Key:      "totals",
			Label:    views.Totals.Label,
			Selected: selected == "totals",
			Href:     orgHistoryViewQueryURL(base, "totals", from, to),
		})
	}
	return out
}

func resolveHistoryViewSelected(views *org.HistoryViews, selected string) string {
	selected = strings.TrimSpace(selected)
	if selected == "rows" && views != nil && views.Rows != nil {
		return "rows"
	}
	if selected == "totals" && views != nil && views.Totals != nil {
		return "totals"
	}
	if views != nil && views.Rows != nil {
		return "rows"
	}
	if views != nil && views.Totals != nil {
		return "totals"
	}
	return ""
}

func mapOrgHistoryCards(hist org.History, paths orgStreamPagePaths) []StreamHistoryCardView {
	drill := strings.TrimSpace(hist.Drill)
	out := make([]StreamHistoryCardView, 0, len(hist.Cards))
	for _, card := range hist.Cards {
		href := orgHistoryCardHref(hist.From, hist.To, drill, card, paths)
		viewCard := StreamHistoryCardView{
			Key:      card.Key,
			Title:    card.Title,
			Day:      card.Day,
			Measures: mapOrgHistoryMeasures(card.Measures),
			Ratios:   mapOrgHistoryRatios(card.Ratios),
			DayBars:  mapOrgHistoryDayBars(paths, drill, card.DayBars),
			Href:     href,
			LiveSwap: href != "" && drill != "",
		}
		out = append(out, viewCard)
	}
	return out
}

func mapOrgHistoryMeasures(in []org.HistoryMeasureValue) []StreamHistoryMeasureView {
	if len(in) == 0 {
		return nil
	}
	out := make([]StreamHistoryMeasureView, 0, len(in))
	for _, m := range in {
		out = append(out, StreamHistoryMeasureView{
			Label: m.Label,
			Unit:  m.Unit,
			Value: m.Value,
			By:    mapOrgHistoryMeasureBy(m.By),
		})
	}
	return out
}

func mapOrgHistoryMeasureBy(in []org.HistoryMeasureBy) []StreamHistoryMeasureByView {
	if len(in) == 0 {
		return nil
	}
	out := make([]StreamHistoryMeasureByView, 0, len(in))
	for _, b := range in {
		out = append(out, StreamHistoryMeasureByView{
			Key: b.Key, Label: b.Label, Palette: b.Palette, Value: b.Value,
		})
	}
	return out
}

func mapOrgHistoryRatios(in []org.HistoryRatioValue) []StreamHistoryRatioView {
	if len(in) == 0 {
		return nil
	}
	out := make([]StreamHistoryRatioView, 0, len(in))
	for _, r := range in {
		out = append(out, StreamHistoryRatioView{Label: r.Label, Value: r.Value})
	}
	return out
}

func mapOrgHistoryDayBars(paths orgStreamPagePaths, drillZoom string, bars []org.HistoryDayBar) []StreamHistoryDayBarView {
	if len(bars) == 0 {
		return nil
	}
	out := make([]StreamHistoryDayBarView, 0, len(bars))
	for _, bar := range bars {
		out = append(out, StreamHistoryDayBarView{
			Day:      bar.Day,
			Measures: mapOrgHistoryMeasures(bar.Measures),
			Href:     orgHistoryDayBarHref(paths, drillZoom, bar.Day),
		})
	}
	return out
}

// orgStreamHomePanels is the mutually exclusive stream-page body: Past instances
// or Act now + History. One HomeView still carries nils for the inactive side.
type orgStreamHomePanels struct {
	BoardTabs     []StreamBoardTabView
	PastInstances *StreamPastInstancesView
	ActNow        *StreamActNowView
	History       *StreamHistoryView
}

// assembleOrgStreamHomePanels owns tab mutual exclusion and which presenter runs.
// Start dialog stays with home chrome so both tabs keep it.
func assembleOrgStreamHomePanels(
	ctx context.Context,
	store org.DomainStore,
	dpps org.DPPStore,
	orgCfg org.OrgConfig,
	scope org.Scope,
	op org.OperatorIdentity,
	now time.Time,
	streamKey string,
	paths orgStreamPagePaths,
	q url.Values,
) (orgStreamHomePanels, error) {
	pastActive := orgPastInstancesTabActive(paths, q)
	out := orgStreamHomePanels{BoardTabs: mapOrgStreamBoardTabs(paths, pastActive)}
	if pastActive {
		past, err := org.PresentPastInstances(ctx, store, orgCfg, scope, org.PastInstancesQuery{
			Page: parsePositiveInt(q.Get("page"), 1),
		})
		out.PastInstances = mapOrgPastInstancesView(past, paths)
		return out, err
	}
	board, err := org.PresentBoard(ctx, store, orgCfg, scope, op, now, org.HistoryQuery{
		Zoom: q.Get("zoom"),
		From: q.Get("from"),
		To:   q.Get("to"),
	})
	if err == nil {
		enriched, enrichErr := org.EnrichHistoryDigitalLinks(ctx, board.History, dpps, scope)
		if enrichErr != nil {
			err = enrichErr
		} else {
			board.History = enriched
		}
	}
	out.ActNow = mapOrgActNowView(streamKey, board.ActNow, paths)
	if orgCfg.Stream != nil && orgCfg.Stream.History != nil {
		out.History = mapOrgHistoryView(orgCfg, board.History, paths, q.Get("view"))
	}
	return out, err
}
