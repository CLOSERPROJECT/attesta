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

func orgHistoryCardHref(workflowPath, from, to, streamKey string, zoom org.HistoryZoom, card org.HistoryCard, detailHref func(string) string) string {
	drill := strings.TrimSpace(zoom.Drill)
	if drill == "" {
		if link := strings.TrimSpace(card.DigitalLink); link != "" {
			return link
		}
		id := strings.TrimSpace(card.StreamInstanceID)
		if id == "" {
			return ""
		}
		if detailHref != nil {
			return detailHref(id)
		}
		if strings.TrimSpace(streamKey) != "" {
			return org.AppOrgInstancePath(streamKey, id)
		}
		return ""
	}
	day := strings.TrimSpace(card.Day)
	if day == "" && org.HistoryZoomGroupMode(zoom) == org.HistoryZoomByDay {
		day = strings.TrimSpace(card.Key)
	}
	if day != "" {
		return orgHistoryQueryURL(workflowPath, drill, day, day)
	}
	return orgHistoryQueryURL(workflowPath, drill, from, to)
}

func orgHistoryDayBarHref(workflowPath, drillZoom, day string) string {
	day = strings.TrimSpace(day)
	drillZoom = strings.TrimSpace(drillZoom)
	if day == "" || drillZoom == "" {
		return ""
	}
	return orgHistoryQueryURL(workflowPath, drillZoom, day, day)
}

// orgPresentBoardPaths is PresentBoard href policy. Nil TaskHref / PreviewHref omit those links.
type orgPresentBoardPaths struct {
	DetailHref  func(instanceID string) string
	TaskHref    func(streamKey, instanceID string, item org.ActNowItem) string
	PreviewHref func(streamKey, orgScope string) string
}

// orgPresentBoardMode is one assembly site's PresentBoard policy: Act-now projection
// (observer vs role-gated) and hrefs travel together so admin/app cannot desync.
type orgPresentBoardMode struct {
	Observer bool
	Paths    orgPresentBoardPaths
}

func appOrgPresentBoardMode(streamKey string) orgPresentBoardMode {
	streamKey = strings.TrimSpace(streamKey)
	return orgPresentBoardMode{
		Paths: orgPresentBoardPaths{
			DetailHref:  func(id string) string { return org.AppOrgInstancePath(streamKey, id) },
			TaskHref:    orgActNowItemHref,
			PreviewHref: org.AppOrgPreviewPath,
		},
	}
}

func adminOrgPresentBoardMode(orgSlug, streamKey string) orgPresentBoardMode {
	orgSlug = strings.TrimSpace(orgSlug)
	streamKey = strings.TrimSpace(streamKey)
	return orgPresentBoardMode{
		Observer: true,
		Paths: orgPresentBoardPaths{
			DetailHref: func(id string) string { return adminOrgStreamInstancePath(orgSlug, streamKey, id) },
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

func mapOrgHistoryView(orgCfg org.OrgConfig, streamKey, workflowPath string, hist org.History, detailHref func(string) string) *StreamHistoryView {
	return &StreamHistoryView{
		HeadingKey:  "stream_history_heading",
		EmptyKey:    "stream_history_empty",
		Zoom:        hist.Zoom,
		From:        hist.From,
		To:          hist.To,
		QueryBase:   workflowPath,
		ZoomOptions: orgHistoryZoomOptions(orgCfg, workflowPath, hist.Zoom, hist.From, hist.To),
		Cards:       mapOrgHistoryCards(orgCfg, workflowPath, hist.Zoom, hist.From, hist.To, streamKey, hist.Cards, detailHref),
	}
}

func orgHistoryZoomOptions(orgCfg org.OrgConfig, workflowPath, selected, from, to string) []StreamHistoryZoomOptionView {
	if orgCfg.Stream == nil || orgCfg.Stream.History == nil {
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
			Href:     orgHistoryQueryURL(workflowPath, key, from, to),
		})
	}
	return out
}

func mapOrgHistoryCards(orgCfg org.OrgConfig, workflowPath, zoom, from, to, streamKey string, cards []org.HistoryCard, detailHref func(string) string) []StreamHistoryCardView {
	var zoomCfg org.HistoryZoom
	if orgCfg.Stream != nil && orgCfg.Stream.History != nil {
		if z, err := org.FindHistoryZoom(orgCfg.Stream.History, zoom); err == nil {
			zoomCfg = z
		}
	}
	drill := strings.TrimSpace(zoomCfg.Drill)
	out := make([]StreamHistoryCardView, 0, len(cards))
	for _, card := range cards {
		href := orgHistoryCardHref(workflowPath, from, to, streamKey, zoomCfg, card, detailHref)
		viewCard := StreamHistoryCardView{
			Key:      card.Key,
			Title:    card.Title,
			Day:      card.Day,
			Measures: mapOrgHistoryMeasures(card.Measures),
			Ratios:   mapOrgHistoryRatios(card.Ratios),
			DayBars:  mapOrgHistoryDayBars(workflowPath, drill, card.DayBars),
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

func mapOrgHistoryDayBars(workflowPath, drillZoom string, bars []org.HistoryDayBar) []StreamHistoryDayBarView {
	if len(bars) == 0 {
		return nil
	}
	out := make([]StreamHistoryDayBarView, 0, len(bars))
	for _, bar := range bars {
		out = append(out, StreamHistoryDayBarView{
			Day:      bar.Day,
			Measures: mapOrgHistoryMeasures(bar.Measures),
			Href:     orgHistoryDayBarHref(workflowPath, drillZoom, bar.Day),
		})
	}
	return out
}
