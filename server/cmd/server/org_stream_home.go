package main

import (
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

func orgHistoryCardHref(from, to, streamKey, drill string, card org.HistoryCard, paths orgPresentBoardPaths) string {
	drill = strings.TrimSpace(drill)
	if drill == "" {
		if link := strings.TrimSpace(card.DigitalLink); link != "" {
			return link
		}
		id := strings.TrimSpace(card.StreamInstanceID)
		if id == "" {
			return ""
		}
		if paths.DetailHref != nil {
			return paths.DetailHref(id)
		}
		if strings.TrimSpace(streamKey) != "" {
			return org.AppOrgInstancePath(streamKey, id)
		}
		return ""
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

// orgPresentBoardPaths is PresentBoard href policy. Nil TaskHref / PreviewHref omit those links.
// HistoryQueryHref + HistoryBase own zoom/drill/day-bar navigation so /my vs admin stay on one seam.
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
		var cardHref string
		if paths.DetailHref != nil {
			cardHref = paths.DetailHref(card.InstanceID)
		} else {
			cardHref = org.AppOrgInstancePath(streamKey, card.InstanceID)
		}
		viewCard := StreamActNowCardView{
			InstanceID: card.InstanceID,
			Label:      card.Label,
			DetailHref: cardHref,
			Items:      make([]StreamActNowItemView, 0, len(card.Items)),
		}
		if ts := strings.TrimSpace(card.WaitSince); ts != "" {
			if parsed, err := time.Parse(time.RFC3339, ts); err == nil {
				viewCard.WaitSince = humanReadableTraceabilityTime(parsed)
				viewCard.WaitSinceISO = rfc3339UTC(parsed)
			} else {
				viewCard.WaitSince = ts
				viewCard.WaitSinceISO = ts
			}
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

func mapOrgHistoryView(orgCfg org.OrgConfig, streamKey string, hist org.History, paths orgPresentBoardPaths) *StreamHistoryView {
	return &StreamHistoryView{
		HeadingKey:  "stream_history_heading",
		EmptyKey:    "stream_history_empty",
		Zoom:        hist.Zoom,
		From:        hist.From,
		To:          hist.To,
		QueryBase:   paths.HistoryBase,
		ZoomOptions: orgHistoryZoomOptions(orgCfg, paths, hist.Zoom, hist.From, hist.To),
		Cards:       mapOrgHistoryCards(hist, streamKey, paths),
	}
}

func orgHistoryZoomOptions(orgCfg org.OrgConfig, paths orgPresentBoardPaths, selected, from, to string) []StreamHistoryZoomOptionView {
	if orgCfg.Stream == nil || orgCfg.Stream.History == nil || paths.HistoryQueryHref == nil {
		return nil
	}
	out := make([]StreamHistoryZoomOptionView, 0, len(orgCfg.Stream.History.Zoom))
	for _, z := range orgCfg.Stream.History.Zoom {
		key := strings.TrimSpace(z.Key)
		if key == "" {
			continue
		}
		out = append(out, StreamHistoryZoomOptionView{
			Key:      key,
			Label:    "stream_history_zoom_" + key,
			Selected: key == selected,
			Href:     paths.HistoryQueryHref(key, from, to),
		})
	}
	return out
}

func mapOrgHistoryCards(hist org.History, streamKey string, paths orgPresentBoardPaths) []StreamHistoryCardView {
	drill := strings.TrimSpace(hist.Drill)
	out := make([]StreamHistoryCardView, 0, len(hist.Cards))
	for _, card := range hist.Cards {
		href := orgHistoryCardHref(hist.From, hist.To, streamKey, drill, card, paths)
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
			By:    m.By,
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
