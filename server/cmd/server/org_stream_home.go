package main

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/palette"
)

const (
	orgStreamTabHistory = "history"
	orgStreamTabActNow  = "act-now"
)

// orgStreamTab names the tab a request shows: "" is Act now, the default. History
// is shown only when Config declares it, Past instances only when the page has hrefs
// for it.
func orgStreamTab(cfg org.OrgConfig, paths orgStreamPagePaths, qv url.Values) string {
	switch qv.Get(orgStreamTabQueryKey) {
	case orgStreamTabPastInstances:
		if paths.PastInstancesHref != nil {
			return orgStreamTabPastInstances
		}
	case orgStreamTabHistory:
		if cfg.Stream != nil && cfg.Stream.History != nil {
			return orgStreamTabHistory
		}
	}
	return ""
}

// orgStreamBoardTabs lists the tab links in Act now, History, Past instances order, or
// none when Act now is the only tab.
func orgStreamBoardTabs(cfg org.OrgConfig, paths orgStreamPagePaths, tab string) []StreamBoardTabView {
	tabs := []StreamBoardTabView{{Key: orgStreamTabActNow, LabelKey: "stream_act_now_heading", Href: paths.BoardHref, Selected: tab == ""}}
	if cfg.Stream != nil && cfg.Stream.History != nil {
		tabs = append(tabs, StreamBoardTabView{Key: orgStreamTabHistory, LabelKey: "stream_history_heading", Href: orgHistoryQueryURL(paths.HistoryBase, org.HistoryQuery{}), Selected: tab == orgStreamTabHistory})
	}
	if paths.PastInstancesHref != nil {
		tabs = append(tabs, StreamBoardTabView{Key: orgStreamTabPastInstances, LabelKey: "stream_board_tab_past_instances", Href: paths.PastInstancesHref(1), Selected: tab == orgStreamTabPastInstances})
	}
	if len(tabs) == 1 {
		return nil
	}
	return tabs
}

type orgStreamBoard struct {
	Tabs          []StreamBoardTabView
	ActNow        *StreamActNowView
	History       *StreamHistoryView
	PastInstances *StreamPastInstancesView
	LiveRefresh   bool
}

// presentOrgStreamBoard computes only the tab the request shows: Act now reads the
// Open Domain, History and Past instances read closed records, never more than one.
func (s *Server) presentOrgStreamBoard(ctx context.Context, orgCfg org.OrgConfig, scope org.Scope, op org.OperatorIdentity, now time.Time, paths orgStreamPagePaths, qv url.Values, locale string) (orgStreamBoard, error) {
	tab := orgStreamTab(orgCfg, paths, qv)
	// History keeps its range form state across Domain revisions, so only the other
	// tabs refresh; the refresh re-fetches the URL and lands on the same tab.
	out := orgStreamBoard{
		Tabs:        orgStreamBoardTabs(orgCfg, paths, tab),
		LiveRefresh: tab != orgStreamTabHistory,
	}
	switch tab {
	case orgStreamTabPastInstances:
		past, err := org.PresentPastInstances(ctx, s.orgDomains, orgCfg, scope, org.PastInstancesQuery{
			Page: parsePositiveInt(qv.Get("page"), 1),
		})
		out.PastInstances = mapOrgPastInstancesView(past, paths)
		return out, err
	case orgStreamTabHistory:
		hist, err := org.PresentHistory(ctx, s.orgDomains, orgCfg, scope, historyQueryFromURL(qv), now)
		if err == nil {
			hist, err = org.EnrichHistoryDigitalLinks(ctx, hist, s.orgDPPs, scope)
		}
		out.History = mapOrgHistoryView(orgCfg, hist, paths, locale)
		return out, err
	}
	act, err := org.PresentActNow(ctx, s.orgDomains, orgCfg, scope, op)
	out.ActNow = mapOrgActNowView(act, paths, op.RoleBlind, locale)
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

// orgStreamPagePaths is the stream page's href policy. Nil DetailHref / PreviewHref omit
// those links (no AppOrgInstancePath escape). HistoryBase is the page History links and
// forms target; BoardHref is the Act now tab. A nil PastInstancesHref omits that tab.
type orgStreamPagePaths struct {
	DetailHref        func(instanceID string) string
	PreviewHref       func(streamKey, orgScope string) string
	HistoryBase       string // no trailing slash
	BoardHref         string
	PastInstancesHref func(page int) string
}

// orgStreamPageMode is one assembly site's stream page policy: Act-now projection
// (RoleBlind observer vs role-gated) and hrefs travel together so admin/app cannot desync.
type orgStreamPageMode struct {
	Observer bool // maps to org.OperatorIdentity.RoleBlind
	Paths    orgStreamPagePaths
}

func appOrgStreamPageMode(streamKey, workflowPath string) orgStreamPageMode {
	streamKey = strings.TrimSpace(streamKey)
	historyBase := strings.TrimSuffix(strings.TrimSpace(workflowPath), "/")
	return orgStreamPageMode{
		Paths: orgStreamPagePaths{
			DetailHref:        func(id string) string { return org.AppOrgInstancePath(streamKey, id) },
			PreviewHref:       org.AppOrgPreviewPath,
			HistoryBase:       historyBase,
			BoardHref:         historyBase + "/",
			PastInstancesHref: orgPastInstancesPaths(workflowPath),
		},
	}
}

func adminOrgStreamPageMode(orgSlug, streamKey, workflowPath string) orgStreamPageMode {
	orgSlug = strings.TrimSpace(orgSlug)
	streamKey = strings.TrimSpace(streamKey)
	historyBase := strings.TrimSuffix(strings.TrimSpace(workflowPath), "/")
	return orgStreamPageMode{
		Observer: true,
		Paths: orgStreamPagePaths{
			DetailHref:        func(id string) string { return adminOrgStreamInstancePath(orgSlug, streamKey, id) },
			HistoryBase:       historyBase,
			BoardHref:         historyBase + "/",
			PastInstancesHref: orgPastInstancesPaths(workflowPath),
		},
	}
}

func mapOrgActNowView(board org.ActNow, paths orgStreamPagePaths, observer bool, locale string) *StreamActNowView {
	out := &StreamActNowView{EmptyKey: "stream_act_now_empty"}
	if observer {
		out.EmptyKey = "stream_act_now_empty_observer"
	}
	for _, group := range board.Groups {
		view := StreamActNowGroupView{Later: group.Kind == org.ActNowGroupLater}
		switch group.Kind {
		case org.ActNowGroupNow:
			view.HeadingKey = "stream_act_now_group_now"
		case org.ActNowGroupLater:
			view.HeadingKey = "stream_act_now_group_later"
		}
		for _, card := range group.Cards {
			view.Cards = append(view.Cards, mapOrgActNowCard(card, view.Later, paths, locale))
		}
		out.Groups = append(out.Groups, view)
	}
	return out
}

// upperFirst capitalizes the head label; Org Config nouns are lowercase for mid-sentence use.
func upperFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

func mapOrgActNowCard(card org.ActNowCard, later bool, paths orgStreamPagePaths, locale string) StreamActNowCardView {
	view := StreamActNowCardView{
		InstanceID:  card.InstanceID,
		Noun:        card.Noun,
		MemberCount: card.MemberCount,
		MemberNoun:  upperFirst(card.MemberNoun),
		Totals:      mapMeasureValues(card.Totals, locale),
		Later:       later,
	}
	if paths.DetailHref != nil {
		view.Href = paths.DetailHref(card.InstanceID)
	}
	for _, m := range card.Members {
		member := StreamActNowMemberView{ID: m.ID, Status: string(m.Status)}
		if m.Progress != nil {
			member.Progress = formatProgress(*m.Progress, locale)
		}
		view.Members = append(view.Members, member)
	}
	for _, task := range card.ForYou {
		view.ForYou = append(view.ForYou, StreamActNowTaskView{Title: task.Title, Count: task.Count})
	}
	return view
}

func mapOrgHistoryView(orgCfg org.OrgConfig, hist org.History, paths orgStreamPagePaths, locale string) *StreamHistoryView {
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

func orgHistoryViewOptions(views *org.HistoryViews, selected string, paths orgStreamPagePaths) []StreamHistoryViewOptionView {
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
// measures' catalogs, each value once, then each remainder label once.
func orgHistoryRowColumns(cfg org.OrgConfig, show []string) (split, scalar []string, legend []StreamMeasureSliceView) {
	seen := map[string]bool{}
	var rests []StreamMeasureSliceView
	for _, key := range show {
		key = strings.TrimSpace(key)
		label := cfg.Stream.Measures[key].Label
		catalog, ok := org.MeasureCatalog(cfg, key)
		if !ok {
			scalar = append(scalar, label)
			continue
		}
		split = append(split, label)
		if catalog.Rest != "" && !seen["\x00"+catalog.Rest] {
			seen["\x00"+catalog.Rest] = true
			rests = append(rests, StreamMeasureSliceView{Label: catalog.Rest, Rest: true})
		}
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
	return split, scalar, append(legend, rests...)
}

func mapOrgHistoryRows(cfg org.OrgConfig, rows []org.HistoryRow, paths orgStreamPagePaths, locale string) []StreamHistoryRowView {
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
