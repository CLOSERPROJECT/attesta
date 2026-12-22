package main

import (
	"errors"
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

func (s stagePages) ReadOnlyStage(w http.ResponseWriter, r *http.Request, visitor access.PlatformAdmin) {
	orgSlug, streamKey := strings.TrimSpace(r.PathValue("org")), strings.TrimSpace(r.PathValue("stage"))
	scope := org.Scope{Org: orgSlug, Stream: streamKey}
	orgCfg, err := s.loadOrgActiveConfig(r.Context(), scope)
	if err != nil {
		failStageLookup(w, r, err, streamKey)
		return
	}
	cfg := runtimeConfigFromOrgStream(orgCfg, orgSlug)
	if strings.TrimSpace(cfg.OrgStreamKey) == "" {
		http.NotFound(w, r)
		return
	}
	pathBase := strings.TrimSuffix(adminOrgStreamPath(orgSlug, streamKey), "/")
	view := s.buildOrgWorkflowHomeViewWith(r.Context(), r, visitor.User, streamKey, cfg, orgWorkflowHomeOptions{
		Scope:           scope,
		PathBase:        pathBase,
		Present:         adminOrgStreamPageMode(orgSlug, streamKey, pathBase),
		Breadcrumbs:     buildAdminChromeBreadcrumbs(pathBase, cfg.Workflow.Name, streamKey, "", "", ""),
		OrgEventsStream: strings.TrimSpace(cfg.OrgStreamKey),
		AllowStart:      false,
		OrgConfig:       &orgCfg,
	})
	if page.IsHTMX(r) {
		s.renderStreamDashboardResults(w, r, view)
		return
	}
	s.renderStreamDashboard(w, r, view)
}

func (s stagePages) ReadOnlyInstance(w http.ResponseWriter, r *http.Request, visitor access.PlatformAdmin) {
	orgSlug, streamKey := strings.TrimSpace(r.PathValue("org")), strings.TrimSpace(r.PathValue("stage"))
	instanceID := strings.TrimSpace(r.PathValue("instance"))
	scope := org.Scope{Org: orgSlug, Stream: streamKey}
	orgCfg, err := s.loadOrgActiveConfig(r.Context(), scope)
	if err != nil {
		failStageLookup(w, r, err, streamKey)
		return
	}
	if s.orgDomains == nil {
		http.NotFound(w, r)
		return
	}
	domain, err := org.ReadStreamInstanceDomain(r.Context(), s.orgDomains, orgCfg, scope, instanceID)
	if errors.Is(err, org.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load stream", err, "failed to load instance %s of stream %s", instanceID, streamKey)
		return
	}
	cfg := runtimeConfigFromOrgStream(orgCfg, orgSlug)
	view := s.buildAdminOrgInstancePageView(r, visitor.User, orgSlug, streamKey, instanceID, orgCfg, domain, cfg)
	if err := s.site.Render(w, r, "process.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) buildAdminOrgInstancePageView(r *http.Request, admin *access.User, orgSlug, streamKey, instanceID string, orgCfg org.OrgConfig, domain org.Domain, cfg RuntimeConfig) ProcessPageView {
	op := org.OperatorIdentity{Org: orgSlug}
	focus, err := org.TimelineInstance(instanceID)
	if err != nil {
		focus = org.TimelineBoot()
	}
	view := org.BuildOrgTimelineViewWith(orgCfg, domain, op, streamKey, focus, org.ReadOnlyTimelineHrefPolicy(streamKey, focus))
	steps := timelineStepsFromDTO(view.Steps, view.Status)

	label := view.Label

	pathBase := strings.TrimSuffix(adminOrgStreamPath(orgSlug, streamKey), "/")

	base := s.site.BaseFor(r, admin.Person(), "process_body")
	base.WorkflowName = strings.TrimSpace(cfg.Workflow.Name)
	return ProcessPageView{
		Base: base,
		Breadcrumbs: buildAdminChromeBreadcrumbs(
			pathBase,
			cfg.Workflow.Name,
			streamKey,
			adminOrgStreamInstancePath(orgSlug, streamKey, instanceID),
			label,
			instanceID,
		),
		ProcessID:    instanceID,
		InstanceName: label,
		Outcome:      view.Outcome,
		Timeline:     steps,
	}
}

func adminOrgStreamInstancePath(org, stream, instance string) string {
	return adminOrgStreamPath(org, stream) + strings.TrimSpace(instance) + "/"
}

func buildAdminChromeBreadcrumbs(streamHref, streamName, streamKey, instanceHref, instanceName, instanceID string) []page.Breadcrumb {
	streamHref = strings.TrimSuffix(streamHref, "/")
	items := []page.Breadcrumb{
		{Label: page.Say("chrome_dashboard"), Href: page.HomePath},
		{Label: page.Say("chrome_breadcrumb_platform_admin"), Href: page.AdminPath("")},
		{Label: page.Say("admin_console_nav_stages"), Href: page.AdminPath("stages")},
		{Label: page.Say("stream_breadcrumb_stream", "name", firstNonEmpty(streamName, streamKey)), Href: streamHref},
	}
	if strings.TrimSpace(instanceHref) == "" {
		items[len(items)-1].Current = true
		return items
	}
	items = append(items, page.Breadcrumb{
		Label:   page.Say("stream_breadcrumb_instance", "name", firstNonEmpty(instanceName, instanceID)),
		Href:    instanceHref,
		Current: true,
	})
	return items
}

// adminOrgStreamPath is the Platform Admin Org stream URL (ADR-0017).
func adminOrgStreamPath(org, stream string) string {
	return "/admin/streams/org/" + strings.TrimSpace(org) + "/" + strings.TrimSpace(stream) + "/"
}
