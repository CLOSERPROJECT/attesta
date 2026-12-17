package main

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/palette"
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
		{LabelKey: "stream_history_heading", Href: orgHistoryQueryURL(base, org.HistoryQuery{}), Selected: tab == orgStreamTabHistory},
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
func (s *Server) presentOrgStreamBoard(ctx context.Context, orgCfg org.OrgConfig, scope org.Scope, op org.OperatorIdentity, now time.Time, paths orgPresentBoardPaths, qv url.Values, locale string) (orgStreamBoard, error) {
	tab := orgStreamTab(orgCfg, qv)
	out := orgStreamBoard{
		Tabs:        orgStreamBoardTabs(orgCfg, paths.HistoryBase, tab),
		LiveRefresh: tab != orgStreamTabHistory,
	}
	if tab == orgStreamTabHistory {
		hist, err := org.PresentHistory(ctx, s.orgDomains, orgCfg, scope, historyQueryFromURL(qv), now)
		if err == nil {
			hist, err = org.EnrichHistoryDigitalLinks(ctx, hist, s.orgDPPs, scope)
		}
		out.History = mapOrgHistoryView(orgCfg, hist, paths, locale)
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

// historyQueryFromURL reads the History query from the page URL; org resolves defaults
// and bad input.
func historyQueryFromURL(qv url.Values) org.HistoryQuery {
	rows, _ := strconv.Atoi(qv.Get("rows"))
	return org.HistoryQuery{
		View:  qv.Get("view"),
		Range: qv.Get("range"),
		From:  qv.Get("from"),
		To:    qv.Get("to"),
		Rows:  rows,
	}
}

// orgHistoryQueryURL is the page URL for a History query. Only what the query sets is
// written, so a link names what changes and leaves the rest to org's defaults; it
// always stays on the History tab.
func orgHistoryQueryURL(workflowPath string, q org.HistoryQuery) string {
	vals := url.Values{orgStreamTabQueryKey: {orgStreamTabHistory}}
	for key, value := range map[string]string{"view": q.View, "range": q.Range, "from": q.From, "to": q.To} {
		if value != "" {
			vals.Set(key, value)
		}
	}
	if q.Rows > 0 {
		vals.Set("rows", strconv.Itoa(q.Rows))
	}
	return orgStreamURL(workflowPath, vals)
}

// orgPresentBoardPaths is the stream page's href policy. Nil DetailHref / TaskHref / PreviewHref omit those links
// (no AppOrgInstancePath escape). HistoryBase is the page History links and forms target.
type orgPresentBoardPaths struct {
	DetailHref  func(instanceID string) string
	TaskHref    func(streamKey, instanceID string, item org.ActNowItem) string
	PreviewHref func(streamKey, orgScope string) string
	HistoryBase string // no trailing slash
}

// orgPresentBoardMode is one assembly site's PresentBoard policy: Act-now projection
// (RoleBlind observer vs role-gated) and hrefs travel together so admin/app cannot desync.
type orgPresentBoardMode struct {
	Observer bool // maps to org.OperatorIdentity.RoleBlind
	Paths    orgPresentBoardPaths
}

func appOrgPresentBoardMode(streamKey, workflowPath string) orgPresentBoardMode {
	streamKey = strings.TrimSpace(streamKey)
	return orgPresentBoardMode{
		Paths: orgPresentBoardPaths{
			DetailHref:  func(id string) string { return org.AppOrgInstancePath(streamKey, id) },
			TaskHref:    orgActNowItemHref,
			PreviewHref: org.AppOrgPreviewPath,
			HistoryBase: strings.TrimSuffix(strings.TrimSpace(workflowPath), "/"),
		},
	}
}

func adminOrgPresentBoardMode(orgSlug, streamKey, workflowPath string) orgPresentBoardMode {
	orgSlug = strings.TrimSpace(orgSlug)
	streamKey = strings.TrimSpace(streamKey)
	return orgPresentBoardMode{
		Observer: true,
		Paths: orgPresentBoardPaths{
			DetailHref:  func(id string) string { return adminOrgStreamInstancePath(orgSlug, streamKey, id) },
			HistoryBase: strings.TrimSuffix(strings.TrimSpace(workflowPath), "/"),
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

func mapOrgHistoryView(orgCfg org.OrgConfig, hist org.History, paths orgPresentBoardPaths, locale string) *StreamHistoryView {
	q := hist.Query
	out := &StreamHistoryView{
		HeadingKey: "stream_history_heading",
		EmptyKey:   "stream_history_empty",
		QueryBase:  paths.HistoryBase,
		View:       q.View,
		Count:      hist.Count,
		Range:      q.Range,
		From:       q.From,
		To:         q.To,
	}
	if orgCfg.Stream == nil || orgCfg.Stream.History == nil {
		return out
	}
	h := orgCfg.Stream.History
	out.ViewOptions = orgHistoryViewOptions(h.Views, q.View, paths)
	nouns := org.EntityNouns(orgCfg, h.Entity)
	switch q.View {
	case org.HistoryViewRows:
		out.IDHeading = nouns.One
		out.SplitHeads, out.ScalarHeads, out.Legend = orgHistoryRowColumns(orgCfg, h.Show)
		out.Rows = mapOrgHistoryRows(orgCfg, hist.Rows, paths, locale)
		if hist.More && q.Rows < org.HistoryRowsCap {
			out.MoreHref = orgHistoryQueryURL(paths.HistoryBase, org.HistoryQuery{View: org.HistoryViewRows, Rows: min(q.Rows+org.HistoryRowsPageSize, org.HistoryRowsCap)})
		}
	case org.HistoryViewTotals:
		out.EmptyKey = "stream_history_empty_range"
		out.CountNoun = org.EntityNounForCount(nouns, hist.Count)
		out.Totals, out.Breakdowns = mapOrgHistoryTotals(orgCfg, hist.Totals, locale)
		for _, key := range org.HistoryRanges {
			out.Ranges = append(out.Ranges, StreamHistoryRangeView{Key: key, LabelKey: "stream_history_range_" + key, Selected: key == q.Range})
		}
	}
	return out
}

func orgHistoryViewOptions(views *org.HistoryViews, selected string, paths orgPresentBoardPaths) []StreamHistoryViewOptionView {
	if views == nil {
		return nil
	}
	var out []StreamHistoryViewOptionView
	for _, v := range []struct {
		key  string
		view *org.HistoryView
	}{{org.HistoryViewRows, views.Rows}, {org.HistoryViewTotals, views.Totals}} {
		if v.view == nil {
			continue
		}
		out = append(out, StreamHistoryViewOptionView{
			Key:      v.key,
			Label:    v.view.Label,
			Selected: v.key == selected,
			Href:     orgHistoryQueryURL(paths.HistoryBase, org.HistoryQuery{View: v.key}),
		})
	}
	return out
}

// orgHistoryRowColumns lays out the rows table: every split measure first (its bar needs
// the width), then the scalar ones, both in show order. The legend is the split
// measures' catalogs, each value once.
func orgHistoryRowColumns(cfg org.OrgConfig, show []string) (split, scalar []string, legend []StreamMeasureSliceView) {
	seen := map[string]bool{}
	for _, key := range show {
		key = strings.TrimSpace(key)
		label := cfg.Stream.Measures[key].Label
		catalog, ok := org.MeasureCatalog(cfg, key)
		if !ok {
			scalar = append(scalar, label)
			continue
		}
		split = append(split, label)
		for _, row := range catalog.Rows {
			if seen[row.Key] {
				continue
			}
			seen[row.Key] = true
			hue := row.Palette
			if hue == "" {
				hue = palette.Fallback
			}
			legend = append(legend, StreamMeasureSliceView{Label: row.Label, Palette: hue})
		}
	}
	return split, scalar, legend
}

func mapOrgHistoryRows(cfg org.OrgConfig, rows []org.HistoryRow, paths orgPresentBoardPaths, locale string) []StreamHistoryRowView {
	out := make([]StreamHistoryRowView, 0, len(rows))
	for _, row := range rows {
		href := ""
		if row.StreamInstanceID != "" && paths.DetailHref != nil {
			href = paths.DetailHref(row.StreamInstanceID)
		}
		view := StreamHistoryRowView{ID: row.EntityID, Href: href, Day: row.Day, DPPHref: row.DigitalLink}
		for _, m := range mapMeasureValues(row.Measures, locale) {
			if _, split := org.MeasureCatalog(cfg, m.Key); split {
				view.Split = append(view.Split, m)
			} else {
				view.Scalar = append(view.Scalar, m)
			}
		}
		out = append(out, view)
	}
	return out
}

// mapOrgHistoryTotals shows every measure as a tile and each split one again as a
// breakdown headed with the noun of its values. A tile carries no slices: the breakdown
// draws them.
func mapOrgHistoryTotals(cfg org.OrgConfig, totals []org.MeasureValue, locale string) (tiles, breakdowns []StreamMeasureView) {
	for _, m := range mapMeasureValues(totals, locale) {
		if catalog, split := org.MeasureCatalog(cfg, m.Key); split {
			breakdown := m
			if catalog.Noun != nil {
				breakdown.Noun = catalog.Noun.One
			}
			breakdowns = append(breakdowns, breakdown)
			m.Slices = nil
		}
		tiles = append(tiles, m)
	}
	return tiles, breakdowns
}
