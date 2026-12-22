package main

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

const (
	orgStreamTabQueryKey      = "tab"
	orgStreamTabActNow        = "act-now"
	orgStreamTabHistory       = "history"
	orgStreamTabPastInstances = "past-instances"
	orgPastInstancesPageSize  = 10
	orgPastInstancesSectionID = "stream-past-instances"
)

// orgStreamTab names the tab a request shows; Act now is the default. History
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
	return orgStreamTabActNow
}

// orgStreamPageTabs lists the tab links in Act now, History, Past instances order, or
// none when Act now is the only tab.
func orgStreamPageTabs(cfg org.OrgConfig, paths orgStreamPagePaths, tab string) []StreamPageTabView {
	tabs := []StreamPageTabView{{Key: orgStreamTabActNow, LabelKey: "stream_act_now_heading", Href: paths.ActNowHref, Selected: tab == orgStreamTabActNow}}
	if cfg.Stream != nil && cfg.Stream.History != nil {
		tabs = append(tabs, StreamPageTabView{Key: orgStreamTabHistory, LabelKey: "stream_history_heading", Href: orgHistoryQueryURL(paths.HistoryBase, org.HistoryQuery{}), Selected: tab == orgStreamTabHistory})
	}
	if paths.PastInstancesHref != nil {
		tabs = append(tabs, StreamPageTabView{Key: orgStreamTabPastInstances, LabelKey: "stream_board_tab_past_instances", Href: paths.PastInstancesHref(1), Selected: tab == orgStreamTabPastInstances})
	}
	if len(tabs) == 1 {
		return nil
	}
	return tabs
}

// OrgStreamPageView carries exactly the body its Tab selects.
type OrgStreamPageView struct {
	Tab           string
	Tabs          []StreamPageTabView
	ActNow        *StreamActNowView
	History       *StreamHistoryView
	PastInstances *StreamPastInstancesView
	LiveRefresh   bool
}

func orgViewer(orgSlug string, roles []string, observer bool) org.OperatorIdentity {
	return org.OperatorIdentity{Org: orgSlug, Roles: append([]string(nil), roles...), RoleBlind: observer}
}

// presentOrgStreamPage computes only the tab the request shows: Act now reads the
// Open Domain, History and Past instances read closed records, never more than one.
func (s *Server) presentOrgStreamPage(ctx context.Context, orgCfg org.OrgConfig, scope org.Scope, roles []string, mode orgStreamPageMode, qv url.Values, locale string) (OrgStreamPageView, error) {
	paths := mode.Paths
	op := orgViewer(scope.Org, roles, mode.Observer)
	now := time.Now()
	if s.now != nil {
		now = s.now()
	}
	tab := orgStreamTab(orgCfg, paths, qv)
	// History keeps its range form state across Domain revisions, so only the other
	// tabs refresh; the refresh re-fetches the URL and lands on the same tab.
	out := OrgStreamPageView{
		Tab:         tab,
		Tabs:        orgStreamPageTabs(orgCfg, paths, tab),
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
		hist, err := org.PresentHistory(ctx, s.orgDomains, s.orgDPPs, orgCfg, scope, historyQueryFromURL(qv), now)
		out.History = mapOrgHistoryView(orgCfg, hist, paths, locale)
		return out, err
	}
	act, err := org.PresentActNow(ctx, s.orgDomains, orgCfg, scope, op)
	out.ActNow = mapOrgActNowView(act, paths, op.RoleBlind, locale)
	return out, err
}

func orgStreamURL(base string, vals url.Values) string {
	href := strings.TrimSuffix(strings.TrimSpace(base), "/") + "/"
	if enc := vals.Encode(); enc != "" {
		href += "?" + enc
	}
	return href
}

// orgStreamPagePaths is the stream page's href policy. Nil DetailHref / PreviewHref omit
// those links (no AppOrgInstancePath escape). HistoryBase is the page History links and
// forms target; ActNowHref is the Act now tab. A nil PastInstancesHref omits that tab.
type orgStreamPagePaths struct {
	DetailHref        func(instanceID string) string
	PreviewHref       func(streamKey, orgScope string) string
	HistoryBase       string // no trailing slash
	ActNowHref        string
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
			ActNowHref:        historyBase + "/",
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
			ActNowHref:        historyBase + "/",
			PastInstancesHref: orgPastInstancesPaths(workflowPath),
		},
	}
}

// orgPastInstancesPaths keeps tab and page in the URL so the domain-revision
// refresh, which re-fetches location, lands on the same tab and page.
func orgPastInstancesPaths(workflowPath string) func(page int) string {
	base := strings.TrimSuffix(strings.TrimSpace(workflowPath), "/") + "/"
	return func(page int) string {
		vals := url.Values{}
		vals.Set(orgStreamTabQueryKey, orgStreamTabPastInstances)
		if page > 1 {
			vals.Set("page", strconv.Itoa(page))
		}
		return base + "?" + vals.Encode()
	}
}

// mapOrgPastInstancesView maps closed-only Past instances (no open branch).
func mapOrgPastInstancesView(past org.PastInstances, paths orgStreamPagePaths) *StreamPastInstancesView {
	out := &StreamPastInstancesView{
		HeadingKey: "stream_past_instances_heading",
		EmptyKey:   "stream_past_instances_empty",
		Noun:       past.Noun,
		Rows:       make([]StreamPastInstanceRowView, 0, len(past.Rows)),
		TotalPages: past.TotalPages,
		Pagination: buildOrgPastInstancesPagination(paths.PastInstancesHref, past.Page, past.TotalPages),
	}
	for _, row := range past.Rows {
		view := StreamPastInstanceRowView{
			InstanceID:  row.ID,
			Label:       pastInstanceRowLabel(row),
			ClosedAt:    page.Timestamp(row.ClosedAt),
			ClosedAtISO: untp.FormatRFC3339UTC(row.ClosedAt),
			Outcome:     row.Outcome,
		}
		if paths.DetailHref != nil {
			view.DetailHref = paths.DetailHref(row.ID)
		}
		out.Rows = append(out.Rows, view)
	}
	return out
}

// pastInstanceRowLabel drops a label that only repeats the instance id.
func pastInstanceRowLabel(row org.PastInstance) string {
	label := strings.TrimSpace(row.Label)
	if label == strings.TrimSpace(row.ID) {
		return ""
	}
	return label
}

// buildOrgPastInstancesPagination swaps only the Past instances panel, like the
// /my home bands, but pushes the URL so live refresh keeps the page.
func buildOrgPastInstancesPagination(href func(page int) string, currentPage, totalPages int) page.Pagination {
	totalPages = max(totalPages, 1)
	currentPage = min(max(currentPage, 1), totalPages)
	links := make([]page.PaginationLink, 0, totalPages)
	for shownPage := 1; shownPage <= totalPages; shownPage++ {
		links = append(links, page.PaginationLink{Page: shownPage, URL: href(shownPage), IsCurrent: shownPage == currentPage})
	}
	target := "#" + orgPastInstancesSectionID
	return page.Pagination{
		AriaLabelKey:    "stream_past_instances_pagination",
		Inline:          true,
		Links:           links,
		HasPreviousPage: currentPage > 1,
		HasNextPage:     currentPage < totalPages,
		PreviousURL:     href(max(currentPage-1, 1)),
		NextURL:         href(min(currentPage+1, totalPages)),
		HxTarget:        target,
		HxSelect:        target,
		PushURL:         true,
	}
}

// StartStreamInstanceView is the view model for templates/components/start_stream_instance.html.
type StartStreamInstanceView struct {
	StartAction string
	CardTrigger bool
}

// StreamPageTabView is one tab link on the Org stream page.
type StreamPageTabView struct {
	Key      string
	LabelKey string
	Href     string
	Selected bool
}

// StreamPastInstancesView is the Org stream page Past instances tab: one page
// of the stream's closed anchor instances.
type StreamPastInstancesView struct {
	HeadingKey string
	EmptyKey   string
	Noun       string
	Rows       []StreamPastInstanceRowView
	TotalPages int
	Pagination page.Pagination
}

// StreamPastInstanceRowView is one closed Past instances row. ClosedAt /
// ClosedAtISO carry the Closing stamp (ADR-0020).
type StreamPastInstanceRowView struct {
	InstanceID  string
	Label       string
	DetailHref  string
	ClosedAt    string
	ClosedAtISO string
	// Outcome is nil unless the instance was ended early.
	Outcome *org.TimelineOutcomeDTO
}

type HomeView struct {
	page.Base
	Breadcrumbs         page.Breadcrumbs
	WorkflowDescription string
	Start               *StartStreamInstanceView
	PreviewIframeSrc    string // empty hides the preview button
	OrgEventsURL        string // /api/org/events?…; the page re-reads itself when it fires
	Org                 OrgStreamPageView
}

type ProcessPageView struct {
	page.Base
	Breadcrumbs  page.Breadcrumbs
	ProcessID    string
	InstanceName string
	// Outcome is nil unless the instance was ended early.
	Outcome  *org.TimelineOutcomeDTO
	Timeline []TimelineStep
}

type orgWorkflowHomeOptions struct {
	Scope           org.Scope
	PathBase        string // filter hx-get base (no trailing slash)
	Present         orgStreamPageMode
	Breadcrumbs     page.Breadcrumbs
	OrgEventsStream string
	AllowStart      bool
	// OrgConfig, when non-nil, is used as Active Config (no second load).
	OrgConfig *org.OrgConfig
}

func buildStreamBreadcrumbs(workflowKey, workflowName string) page.Breadcrumbs {
	key := strings.TrimSpace(workflowKey)
	return page.Breadcrumbs{Items: []page.Breadcrumb{
		{Label: page.Say("chrome_dashboard"), Href: page.HomePath},
		{Label: page.Say("stream_breadcrumb_stream", "name", firstNonEmpty(workflowName, key)), Href: streamPath(key), Current: true},
	}}
}

func streamPath(key string) string {
	return "/my/streams/" + strings.TrimSpace(key)
}
