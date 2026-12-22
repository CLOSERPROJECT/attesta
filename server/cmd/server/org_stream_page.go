package main

import (
	"cmp"
	"context"
	"net/url"
	"strconv"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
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
// is shown only when Config declares it.
func orgStreamTab(cfg org.OrgConfig, qv url.Values) string {
	switch qv.Get(orgStreamTabQueryKey) {
	case orgStreamTabPastInstances:
		return orgStreamTabPastInstances
	case orgStreamTabHistory:
		if cfg.Stream.History != nil {
			return orgStreamTabHistory
		}
	}
	return orgStreamTabActNow
}

func orgStreamPageTabs(cfg org.OrgConfig, paths stagePaths, tab string) []StreamPageTabView {
	tabs := []StreamPageTabView{{Key: orgStreamTabActNow, LabelKey: "stream_act_now_heading", Href: paths.Stage + "/", Selected: tab == orgStreamTabActNow}}
	if cfg.Stream.History != nil {
		tabs = append(tabs, StreamPageTabView{Key: orgStreamTabHistory, LabelKey: "stream_history_heading", Href: orgHistoryQueryURL(paths.Stage, org.HistoryQuery{}), Selected: tab == orgStreamTabHistory})
	}
	return append(tabs, StreamPageTabView{Key: orgStreamTabPastInstances, LabelKey: "stream_board_tab_past_instances", Href: paths.PastInstances(1), Selected: tab == orgStreamTabPastInstances})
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

// presentTab computes only the tab the request shows: Act now reads the
// Open Domain, History and Past instances read closed records, never more than one.
func (s stagePages) presentTab(ctx context.Context, stage Stage, roles []string, mode stageMode, qv url.Values, locale string) (OrgStreamPageView, error) {
	paths := mode.Paths
	cfg, scope := stage.Config, stage.scope()
	op := orgViewer(stage.Org, roles, mode.Observer)
	tab := orgStreamTab(cfg, qv)
	// History keeps its range form state across Domain revisions, so only the other
	// tabs refresh; the refresh re-fetches the URL and lands on the same tab.
	out := OrgStreamPageView{
		Tab:         tab,
		Tabs:        orgStreamPageTabs(cfg, paths, tab),
		LiveRefresh: tab != orgStreamTabHistory,
	}
	switch tab {
	case orgStreamTabPastInstances:
		past, err := org.PresentPastInstances(ctx, s.records.Domains, cfg, scope, org.PastInstancesQuery{
			Page: parsePositiveInt(qv.Get("page"), 1),
		})
		out.PastInstances = mapOrgPastInstancesView(past, paths)
		return out, err
	case orgStreamTabHistory:
		hist, err := org.PresentHistory(ctx, s.records.Domains, s.records.Passports, cfg, scope, historyQueryFromURL(qv), s.now())
		out.History = mapOrgHistoryView(cfg, hist, paths, locale)
		return out, err
	}
	act, err := org.PresentActNow(ctx, s.records.Domains, cfg, scope, op)
	out.ActNow = mapOrgActNowView(act, paths, op.RoleBlind, locale)
	return out, err
}

// stagePaths are the addresses that a stage page links to.
type stagePaths struct {
	Stage    string // the page itself, without a slash at the end
	Instance func(instanceID string) string
	Preview  string // empty offers no preview
}

// PastInstances keeps tab and page in the URL so the domain-revision
// refresh, which re-fetches location, lands on the same tab and page.
func (p stagePaths) PastInstances(page int) string {
	query := url.Values{orgStreamTabQueryKey: {orgStreamTabPastInstances}}
	if page > 1 {
		query.Set("page", strconv.Itoa(page))
	}
	return p.Stage + "/?" + query.Encode()
}

// stageMode keeps what a viewer sees of the work and where the links go together, so
// that members and Platform Admin cannot get one half of the other.
type stageMode struct {
	Observer bool // maps to org.OperatorIdentity.RoleBlind
	Paths    stagePaths
}

func memberMode(scope org.Scope) stageMode {
	return stageMode{Paths: stagePaths{
		Stage:    stagePath(scope.Stream),
		Instance: func(id string) string { return org.AppOrgInstancePath(scope.Stream, id) },
		Preview:  org.AppOrgPreviewPath(scope.Stream, scope.Org),
	}}
}

func readOnlyMode(scope org.Scope) stageMode {
	return stageMode{Observer: true, Paths: stagePaths{
		Stage:    strings.TrimSuffix(readOnlyStagePath(scope), "/"),
		Instance: func(id string) string { return readOnlyInstancePath(scope, id) },
	}}
}

// mapOrgPastInstancesView maps closed-only Past instances (no open branch).
func mapOrgPastInstancesView(past org.PastInstances, paths stagePaths) *StreamPastInstancesView {
	out := &StreamPastInstancesView{
		HeadingKey: "stream_past_instances_heading",
		EmptyKey:   "stream_past_instances_empty",
		Noun:       past.Noun,
		Rows:       make([]StreamPastInstanceRowView, 0, len(past.Rows)),
		TotalPages: past.TotalPages,
		Pagination: buildOrgPastInstancesPagination(paths.PastInstances, past.Page, past.TotalPages),
	}
	for _, row := range past.Rows {
		out.Rows = append(out.Rows, StreamPastInstanceRowView{
			InstanceID:  row.ID,
			Label:       pastInstanceRowLabel(row),
			DetailHref:  paths.Instance(row.ID),
			ClosedAt:    page.Timestamp(row.ClosedAt),
			ClosedAtISO: untp.FormatRFC3339UTC(row.ClosedAt),
			Outcome:     row.Outcome,
		})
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
	currentPage = min(max(currentPage, 1), max(totalPages, 1))
	return page.Pagination{
		AriaLabelKey: "stream_past_instances_pagination", Inline: true, HxTarget: "#" + orgPastInstancesSectionID, PushURL: true,
	}.Numbered(currentPage, totalPages, href)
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
	Breadcrumbs         []page.Breadcrumb
	WorkflowDescription string
	Start               *StartStreamInstanceView
	PreviewIframeSrc    string // empty hides the preview button
	OrgEventsURL        string // /api/org/events?…; the page re-reads itself when it fires
	Org                 OrgStreamPageView
}

type ProcessPageView struct {
	page.Base
	Breadcrumbs  []page.Breadcrumb
	ProcessID    string
	InstanceName string
	// Outcome is nil unless the instance was ended early.
	Outcome  *org.TimelineOutcomeDTO
	Timeline []TimelineStep
}

func stageBreadcrumbs(stage Stage) []page.Breadcrumb {
	return []page.Breadcrumb{
		{Label: page.Say("chrome_dashboard"), Href: page.HomePath},
		{Label: page.Say("stream_breadcrumb_stream", "name", cmp.Or(stage.name(), stage.Key)), Href: stagePath(stage.Key), Current: true},
	}
}

func stagePath(key string) string {
	return "/my/streams/" + strings.TrimSpace(key)
}

func stageStartPath(key string) string {
	return stagePath(key) + "/instance/start"
}

// stageEventsPath names the Organization because Platform Admin has none.
func stageEventsPath(scope org.Scope) string {
	return "/api/org/events?stream=" + url.QueryEscape(scope.Stream) + "&org=" + url.QueryEscape(scope.Org)
}
