package main

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func (s stagePages) Stage(w http.ResponseWriter, r *http.Request, visitor access.Verified, stage Stage) {
	s.renderStage(w, r, s.stageView(r, visitor.User, stage, memberMode(stage.scope()), stageBreadcrumbs(stage)))
}

func (s stagePages) Start(w http.ResponseWriter, r *http.Request, visitor access.Verified, stage Stage) {
	if !stage.startableBy(visitor.User) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	http.Redirect(w, r, org.AppOrgPlayPath(stage.Key), http.StatusSeeOther)
}

func (s stagePages) OpenInstance(w http.ResponseWriter, r *http.Request, _ access.Verified, stage Stage) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	instanceID := r.PathValue("instance")
	_, err := org.ReadStreamInstanceDomain(r.Context(), s.records.Domains, stage.Config, stage.scope(), instanceID)
	if errors.Is(err, org.ErrNotFound) {
		http.Error(w, "process not found", http.StatusNotFound)
		return
	}
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load stream", err, "failed to load instance %s of stream %s", instanceID, stage.Key)
		return
	}
	// The timeline of an instance has one home, in /app.
	http.Redirect(w, r, org.AppOrgInstancePath(stage.Key, instanceID), http.StatusFound)
}

// renderStage leaves the frame of the page out for a request that swaps the rest.
func (s stagePages) renderStage(w http.ResponseWriter, r *http.Request, view stageView) {
	template := "stream.html"
	if page.IsHTMX(r) {
		template = "stream_dashboard_results"
	}
	if err := s.site.Render(w, r, template, view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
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

type startInstanceView struct {
	StartAction string
	CardTrigger bool
}

func (s stagePages) stageView(r *http.Request, user *access.User, stage Stage, mode stageMode, breadcrumbs []page.Breadcrumb) stageView {
	shown, err := s.presentTab(r.Context(), stage, user.RoleSlugs, mode, r.URL.Query(), page.Language(r))
	if err != nil {
		page.LogError(r, err, "failed to present Org stream page for stream %s", stage.Key)
	}
	base := s.site.BaseFor(r, user.Person(), "home_body")
	base.WorkflowName = stage.name()
	view := stageView{
		Base:                base,
		Breadcrumbs:         breadcrumbs,
		WorkflowDescription: stage.description(),
		PreviewIframeSrc:    mode.Paths.Preview,
		OrgEventsURL:        stageEventsPath(stage.scope()),
		Org:                 shown,
	}
	if !mode.Observer && stage.startableBy(user) {
		view.Start = &startInstanceView{StartAction: stageStartPath(stage.Key)}
	}
	return view
}

func stageBreadcrumbs(stage Stage) []page.Breadcrumb {
	return []page.Breadcrumb{
		{Label: page.Say("chrome_dashboard"), Href: page.HomePath},
		{Label: page.Say("stream_breadcrumb_stream", "name", cmp.Or(stage.name(), stage.Key)), Href: stagePath(stage.Key), Current: true},
	}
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

type tabLinkView struct {
	Key      string
	LabelKey string
	Href     string
	Selected bool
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

func viewerIdentity(orgSlug string, roles []string, observer bool) org.OperatorIdentity {
	return org.OperatorIdentity{Org: orgSlug, Roles: append([]string(nil), roles...), RoleBlind: observer}
}
