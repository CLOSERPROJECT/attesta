package main

import (
	"cmp"
	"errors"
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

func (s stagePages) ReadOnlyStage(w http.ResponseWriter, r *http.Request, visitor access.PlatformAdmin) {
	stage, ok := s.find(w, r, readOnlyScope(r))
	if !ok {
		return
	}
	s.renderStage(w, r, s.stageView(r, visitor.User, stage, readOnlyMode(stage.scope()), readOnlyBreadcrumbs(stage)))
}

func (s stagePages) ReadOnlyInstance(w http.ResponseWriter, r *http.Request, visitor access.PlatformAdmin) {
	stage, ok := s.find(w, r, readOnlyScope(r))
	if !ok {
		return
	}
	instanceID := strings.TrimSpace(r.PathValue("instance"))
	domain, err := org.ReadStreamInstanceDomain(r.Context(), s.records.Domains, stage.Config, stage.scope(), instanceID)
	if errors.Is(err, org.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load stream", err, "failed to load instance %s of stream %s", instanceID, stage.Key)
		return
	}
	if err := s.site.Render(w, r, "process.html", s.readOnlyInstanceView(r, visitor.User, stage, domain, instanceID)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func readOnlyScope(r *http.Request) org.Scope {
	return org.Scope{Org: strings.TrimSpace(r.PathValue("org")), Stream: strings.TrimSpace(r.PathValue("stage"))}
}

func (s stagePages) readOnlyInstanceView(r *http.Request, admin *access.User, stage Stage, domain org.Domain, instanceID string) ProcessPageView {
	focus, err := org.TimelineInstance(instanceID)
	if err != nil {
		focus = org.TimelineBoot()
	}
	timeline := org.BuildOrgTimelineViewWith(stage.Config, domain, org.OperatorIdentity{Org: stage.Org}, stage.Key, focus, org.ReadOnlyTimelineHrefPolicy(stage.Key, focus))
	base := s.site.BaseFor(r, admin.Person(), "process_body")
	base.WorkflowName = stage.name()
	return ProcessPageView{
		Base:         base,
		Breadcrumbs:  readOnlyInstanceBreadcrumbs(stage, instanceID, timeline.Label),
		ProcessID:    instanceID,
		InstanceName: timeline.Label,
		Outcome:      timeline.Outcome,
		Timeline:     timelineStepsFromDTO(timeline.Steps, timeline.Status),
	}
}

func readOnlyBreadcrumbs(stage Stage) []page.Breadcrumb {
	return []page.Breadcrumb{
		{Label: page.Say("chrome_dashboard"), Href: page.HomePath},
		{Label: page.Say("chrome_breadcrumb_platform_admin"), Href: page.AdminPath("")},
		{Label: page.Say("admin_console_nav_stages"), Href: page.AdminPath("stages")},
		{Label: page.Say("stream_breadcrumb_stream", "name", cmp.Or(stage.name(), stage.Key)), Href: strings.TrimSuffix(readOnlyStagePath(stage.scope()), "/"), Current: true},
	}
}

func readOnlyInstanceBreadcrumbs(stage Stage, instanceID, label string) []page.Breadcrumb {
	items := readOnlyBreadcrumbs(stage)
	items[len(items)-1].Current = false
	return append(items, page.Breadcrumb{
		Label:   page.Say("stream_breadcrumb_instance", "name", label),
		Href:    readOnlyInstancePath(stage.scope(), instanceID),
		Current: true,
	})
}

// readOnlyStagePath is where Platform Admin reads a stage of any Organization (ADR-0017).
func readOnlyStagePath(scope org.Scope) string {
	return page.AdminPath("streams/org/" + strings.TrimSpace(scope.Org) + "/" + strings.TrimSpace(scope.Stream) + "/")
}

func readOnlyInstancePath(scope org.Scope, instanceID string) string {
	return readOnlyStagePath(scope) + strings.TrimSpace(instanceID) + "/"
}
