package main

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

const (
	orgStreamTabQueryKey = "tab"
	orgStreamTabHistory  = "history"
)

// orgStreamTab names the tab a request shows: "" is Act now, the default. History
// is shown only when Config declares it.
func orgStreamTab(cfg org.OrgConfig, qv url.Values) string {
	if qv.Get(orgStreamTabQueryKey) == orgStreamTabHistory && cfg.Stream != nil && cfg.Stream.History != nil {
		return orgStreamTabHistory
	}
	return ""
}

// orgStreamBoardTabs lists the tab links, or none when Act now is the only tab.
func orgStreamBoardTabs(cfg org.OrgConfig, base, tab string) []StreamBoardTabView {
	if cfg.Stream == nil || cfg.Stream.History == nil {
		return nil
	}
	return []StreamBoardTabView{
		{LabelKey: "stream_act_now_heading", Href: orgStreamURL(base, nil), Selected: tab == ""},
		{LabelKey: "stream_history_heading", Href: orgStreamURL(base, historyTabValues()), Selected: tab == orgStreamTabHistory},
	}
}

type orgStreamBoard struct {
	Tabs        []StreamBoardTabView
	ActNow      *StreamActNowView
	History     *StreamHistoryView
	LiveRefresh bool
}

// presentOrgStreamBoard computes only the tab the request shows: Act now reads the
// Open Domain, History reads closed records, never both.
func (s *Server) presentOrgStreamBoard(ctx context.Context, orgCfg org.OrgConfig, scope org.Scope, op org.OperatorIdentity, now time.Time, paths orgPresentBoardPaths, qv url.Values) (orgStreamBoard, error) {
	tab := orgStreamTab(orgCfg, qv)
	out := orgStreamBoard{
		Tabs:        orgStreamBoardTabs(orgCfg, paths.HistoryBase, tab),
		LiveRefresh: tab != orgStreamTabHistory,
	}
	if tab == orgStreamTabHistory {
		hist, err := org.PresentHistory(ctx, s.orgDomains, orgCfg, scope, org.HistoryQuery{
			Zoom: qv.Get("zoom"),
			From: qv.Get("from"),
			To:   qv.Get("to"),
		}, now)
		if err == nil {
			hist, err = org.EnrichHistoryDigitalLinks(ctx, hist, s.orgDPPs, scope)
		}
		out.History = mapOrgHistoryView(orgCfg, hist, paths, qv.Get("view"))
		return out, err
	}
	act, err := org.PresentActNow(ctx, s.orgDomains, orgCfg, scope, op)
	out.ActNow = mapOrgActNowView(scope.Stream, act, paths)
	return out, err
}

// orgStreamURL is the stream page at base with query vals.
func orgStreamURL(base string, vals url.Values) string {
	href := strings.TrimSuffix(strings.TrimSpace(base), "/") + "/"
	if enc := vals.Encode(); enc != "" {
		href += "?" + enc
	}
	return href
}

// orgHistoryQueryURL and orgHistoryViewQueryURL stay on the History tab.
func orgHistoryQueryURL(workflowPath, zoom, from, to string) string {
	return orgStreamURL(workflowPath, historyTabValues("zoom", zoom, "from", from, "to", to))
}

func orgHistoryViewQueryURL(workflowPath, view, from, to string) string {
	return orgStreamURL(workflowPath, historyTabValues("view", view, "from", from, "to", to))
}

// historyTabValues is tab=history plus the non-empty key, value pairs.
func historyTabValues(pairs ...string) url.Values {
	vals := url.Values{orgStreamTabQueryKey: {orgStreamTabHistory}}
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i+1] != "" {
			vals.Set(pairs[i], pairs[i+1])
		}
	}
	return vals
}

func orgHistoryCardHref(from, to, drill string, card org.HistoryCard, paths orgPresentBoardPaths) string {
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

func orgHistoryDayBarHref(paths orgPresentBoardPaths, drillZoom, day string) string {
	day = strings.TrimSpace(day)
	drillZoom = strings.TrimSpace(drillZoom)
	if day == "" || drillZoom == "" || paths.HistoryQueryHref == nil {
		return ""
	}
	return paths.HistoryQueryHref(drillZoom, day, day)
}

// orgPresentBoardPaths is PresentBoard href policy. Nil DetailHref / TaskHref / PreviewHref omit those links
// (no AppOrgInstancePath escape). HistoryQueryHref + HistoryBase own zoom/drill/day-bar navigation.
type orgPresentBoardPaths struct {
	DetailHref       func(instanceID string) string
	TaskHref         func(streamKey, instanceID string, item org.ActNowItem) string
	PreviewHref      func(streamKey, orgScope string) string
	HistoryBase      string // QueryBase for History view (no trailing slash)
	HistoryQueryHref func(zoom, from, to string) string
}

// orgPresentBoardMode is one assembly site's PresentBoard policy: Act-now projection
// (RoleBlind observer vs role-gated) and hrefs travel together so admin/app cannot desync.
type orgPresentBoardMode struct {
	Observer bool // maps to org.OperatorIdentity.RoleBlind
	Paths    orgPresentBoardPaths
}

func orgHistoryPaths(workflowPath string) (base string, query func(zoom, from, to string) string) {
	base = strings.TrimSuffix(strings.TrimSpace(workflowPath), "/")
	return base, func(zoom, from, to string) string {
		return orgHistoryQueryURL(base, zoom, from, to)
	}
}

func appOrgPresentBoardMode(streamKey, workflowPath string) orgPresentBoardMode {
	streamKey = strings.TrimSpace(streamKey)
	historyBase, historyQuery := orgHistoryPaths(workflowPath)
	return orgPresentBoardMode{
		Paths: orgPresentBoardPaths{
			DetailHref:       func(id string) string { return org.AppOrgInstancePath(streamKey, id) },
			TaskHref:         orgActNowItemHref,
			PreviewHref:      org.AppOrgPreviewPath,
			HistoryBase:      historyBase,
			HistoryQueryHref: historyQuery,
		},
	}
}

func adminOrgPresentBoardMode(orgSlug, streamKey, workflowPath string) orgPresentBoardMode {
	orgSlug = strings.TrimSpace(orgSlug)
	streamKey = strings.TrimSpace(streamKey)
	historyBase, historyQuery := orgHistoryPaths(workflowPath)
	return orgPresentBoardMode{
		Observer: true,
		Paths: orgPresentBoardPaths{
			DetailHref:       func(id string) string { return adminOrgStreamInstancePath(orgSlug, streamKey, id) },
			HistoryBase:      historyBase,
			HistoryQueryHref: historyQuery,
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

func mapOrgActNowView(streamKey string, board org.ActNow, paths orgPresentBoardPaths) *StreamActNowView {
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

func mapOrgHistoryView(orgCfg org.OrgConfig, hist org.History, paths orgPresentBoardPaths, selectedView string) *StreamHistoryView {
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

func orgHistoryViewOptions(orgCfg org.OrgConfig, paths orgPresentBoardPaths, selected, from, to string) []StreamHistoryViewOptionView {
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

func mapOrgHistoryCards(hist org.History, paths orgPresentBoardPaths) []StreamHistoryCardView {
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

func mapOrgHistoryMeasures(in []org.MeasureValue) []StreamHistoryMeasureView {
	if len(in) == 0 {
		return nil
	}
	out := make([]StreamHistoryMeasureView, 0, len(in))
	for _, m := range in {
		unit := string(m.Unit)
		if m.Unit == org.MeasureUnitPercent {
			unit = ""
		}
		out = append(out, StreamHistoryMeasureView{
			Label: m.Label,
			Unit:  unit,
			Value: m.Value,
			By:    mapOrgHistoryMeasureBy(m.Slices),
		})
	}
	return out
}

func mapOrgHistoryMeasureBy(in []org.MeasureSlice) []StreamHistoryMeasureByView {
	if len(in) == 0 {
		return nil
	}
	out := make([]StreamHistoryMeasureByView, 0, len(in))
	for _, s := range in {
		out = append(out, StreamHistoryMeasureByView{
			Key: s.Key, Label: s.Label, Palette: s.Palette, Value: s.Value,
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

func mapOrgHistoryDayBars(paths orgPresentBoardPaths, drillZoom string, bars []org.HistoryDayBar) []StreamHistoryDayBarView {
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
