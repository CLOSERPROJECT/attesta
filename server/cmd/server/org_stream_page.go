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
	tabQueryKey            = "tab"
	tabActNow              = "act-now"
	tabHistory             = "history"
	tabPastInstances       = "past-instances"
	pastInstancesSectionID = "stream-past-instances"
)

// chosenTab names the tab a request shows; Act now is the default. History
// is shown only when Config declares it.
func chosenTab(cfg org.OrgConfig, qv url.Values) string {
	switch qv.Get(tabQueryKey) {
	case tabPastInstances:
		return tabPastInstances
	case tabHistory:
		if cfg.Stream.History != nil {
			return tabHistory
		}
	}
	return tabActNow
}

func tabLinks(cfg org.OrgConfig, paths stagePaths, tab string) []tabLinkView {
	tabs := []tabLinkView{{Key: tabActNow, LabelKey: "stream_act_now_heading", Href: paths.Stage + "/", Selected: tab == tabActNow}}
	if cfg.Stream.History != nil {
		tabs = append(tabs, tabLinkView{Key: tabHistory, LabelKey: "stream_history_heading", Href: historyHref(paths.Stage, org.HistoryQuery{}), Selected: tab == tabHistory})
	}
	return append(tabs, tabLinkView{Key: tabPastInstances, LabelKey: "stream_board_tab_past_instances", Href: paths.PastInstances(1), Selected: tab == tabPastInstances})
}

// tabView carries exactly the body its Tab selects.
type tabView struct {
	Tab           string
	Tabs          []tabLinkView
	ActNow        *actNowView
	History       *historyView
	PastInstances *pastInstancesView
	LiveRefresh   bool
}

func viewerIdentity(orgSlug string, roles []string, observer bool) org.OperatorIdentity {
	return org.OperatorIdentity{Org: orgSlug, Roles: append([]string(nil), roles...), RoleBlind: observer}
}

// presentTab computes only the tab the request shows: Act now reads the
// Open Domain, History and Past instances read closed records, never more than one.
func (s stagePages) presentTab(ctx context.Context, stage Stage, roles []string, mode stageMode, qv url.Values, locale string) (tabView, error) {
	paths := mode.Paths
	cfg, scope := stage.Config, stage.scope()
	op := viewerIdentity(stage.Org, roles, mode.Observer)
	tab := chosenTab(cfg, qv)
	// History keeps its range form state across Domain revisions, so only the other
	// tabs refresh; the refresh re-fetches the URL and lands on the same tab.
	out := tabView{
		Tab:         tab,
		Tabs:        tabLinks(cfg, paths, tab),
		LiveRefresh: tab != tabHistory,
	}
	switch tab {
	case tabPastInstances:
		past, err := org.PresentPastInstances(ctx, s.records.Domains, cfg, scope, org.PastInstancesQuery{
			Page: page.Number(qv.Get("page"), 1),
		})
		out.PastInstances = mapPastInstances(past, paths)
		return out, err
	case tabHistory:
		hist, err := org.PresentHistory(ctx, s.records.Domains, s.records.Passports, cfg, scope, historyQueryFromURL(qv), s.now())
		out.History = mapHistory(cfg, hist, paths, locale)
		return out, err
	}
	act, err := org.PresentActNow(ctx, s.records.Domains, cfg, scope, op)
	out.ActNow = mapActNow(act, paths, op.RoleBlind, locale)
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
	query := url.Values{tabQueryKey: {tabPastInstances}}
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

// mapPastInstances maps closed-only Past instances (no open branch).
func mapPastInstances(past org.PastInstances, paths stagePaths) *pastInstancesView {
	out := &pastInstancesView{
		HeadingKey: "stream_past_instances_heading",
		EmptyKey:   "stream_past_instances_empty",
		Noun:       past.Noun,
		Rows:       make([]pastInstanceRowView, 0, len(past.Rows)),
		TotalPages: past.TotalPages,
		Pagination: pastInstancesPagination(paths.PastInstances, past.Page, past.TotalPages),
	}
	for _, row := range past.Rows {
		out.Rows = append(out.Rows, pastInstanceRowView{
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

// pastInstancesPagination swaps only the Past instances panel, like the
// /my home bands, but pushes the URL so live refresh keeps the page.
func pastInstancesPagination(href func(page int) string, currentPage, totalPages int) page.Pagination {
	currentPage = min(max(currentPage, 1), max(totalPages, 1))
	return page.Pagination{
		AriaLabelKey: "stream_past_instances_pagination", Inline: true, HxTarget: "#" + pastInstancesSectionID, PushURL: true,
	}.Numbered(currentPage, totalPages, href)
}

type startInstanceView struct {
	StartAction string
	CardTrigger bool
}

type tabLinkView struct {
	Key      string
	LabelKey string
	Href     string
	Selected bool
}

type pastInstancesView struct {
	HeadingKey string
	EmptyKey   string
	Noun       string
	Rows       []pastInstanceRowView
	TotalPages int
	Pagination page.Pagination
}

// pastInstanceRowView is one closed Past instances row. ClosedAt /
// ClosedAtISO carry the Closing stamp (ADR-0020).
type pastInstanceRowView struct {
	InstanceID  string
	Label       string
	DetailHref  string
	ClosedAt    string
	ClosedAtISO string
	// Outcome is nil unless the instance was ended early.
	Outcome *org.TimelineOutcomeDTO
}

type stageView struct {
	page.Base
	Breadcrumbs         []page.Breadcrumb
	WorkflowDescription string
	Start               *startInstanceView
	PreviewIframeSrc    string // empty hides the preview button
	OrgEventsURL        string // /api/org/events?…; the page re-reads itself when it fires
	Org                 tabView
}

type instanceView struct {
	page.Base
	Breadcrumbs  []page.Breadcrumb
	ProcessID    string
	InstanceName string
	// Outcome is nil unless the instance was ended early.
	Outcome  *org.TimelineOutcomeDTO
	Timeline []timelineStep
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
