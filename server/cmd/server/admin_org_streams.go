package main

import (
	"errors"
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

func (s *Server) handleAdminStreamRoutes(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requirePlatformAdmin(w, r); !ok {
		return
	}
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/admin/streams"), "/")
	if rest == "" {
		http.NotFound(w, r)
		return
	}
	parts := strings.Split(rest, "/")
	if strings.TrimSpace(parts[0]) == "org" {
		s.handleAdminOrgStreamRoutes(w, r, parts[1:])
		return
	}
	// Formata (multi-org): reuse /streams handlers under the admin prefix.
	s.handleStreamRoutes(w, cloneRequestWithPath(r, "/streams/"+rest))
}

func (s *Server) handleAdminOrgStreamRoutes(w http.ResponseWriter, r *http.Request, parts []string) {
	admin, ok := s.requirePlatformAdmin(w, r)
	if !ok {
		return
	}
	if len(parts) < 2 {
		http.NotFound(w, r)
		return
	}
	orgSlug := strings.TrimSpace(parts[0])
	streamKey := strings.TrimSpace(parts[1])
	if orgSlug == "" || streamKey == "" {
		http.NotFound(w, r)
		return
	}
	tail := parts[2:]
	switch {
	case len(tail) == 0 || (len(tail) == 1 && tail[0] == ""):
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		s.handleAdminOrgStreamList(w, r, admin, orgSlug, streamKey)
		return
	case len(tail) == 1 || (len(tail) == 2 && tail[1] == ""):
		instanceID := strings.TrimSpace(tail[0])
		if instanceID == "" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		s.handleAdminOrgStreamInstance(w, r, admin, orgSlug, streamKey, instanceID)
		return
	default:
		// No start/delete/terminate/complete/override under admin Org paths.
		http.NotFound(w, r)
	}
}

func (s *Server) handleAdminOrgStreamList(w http.ResponseWriter, r *http.Request, admin *AccountUser, orgSlug, streamKey string) {
	scope := org.Scope{Org: orgSlug, Stream: streamKey}
	orgCfg, err := s.loadOrgActiveConfig(r.Context(), scope)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	cfg := runtimeConfigFromOrgStream(orgCfg, orgSlug)
	if strings.TrimSpace(cfg.OrgStreamKey) == "" {
		http.NotFound(w, r)
		return
	}
	pathBase := strings.TrimSuffix(adminOrgStreamPath(orgSlug, streamKey), "/")
	view := s.buildOrgWorkflowHomeViewWith(r.Context(), r, admin, streamKey, cfg, "", orgWorkflowHomeOptions{
		Scope:           scope,
		PathBase:        pathBase,
		DetailHref:      func(id string) string { return adminOrgStreamInstancePath(orgSlug, streamKey, id) },
		Breadcrumbs: buildAdminChromeBreadcrumbs(pathBase, cfg.Workflow.Name, streamKey, "", "", ""),
		LiveUpdates:     true,
		OrgEventsStream: strings.TrimSpace(cfg.OrgStreamKey),
		AllowStart:      false,
	})
	if isHTMXRequest(r) {
		s.renderStreamDashboardResults(w, r, view)
		return
	}
	s.renderStreamDashboard(w, r, view)
}

func (s *Server) handleAdminOrgStreamInstance(w http.ResponseWriter, r *http.Request, admin *AccountUser, orgSlug, streamKey, instanceID string) {
	scope := org.Scope{Org: orgSlug, Stream: streamKey}
	orgCfg, err := s.loadOrgActiveConfig(r.Context(), scope)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	domain := org.EmptyDomain()
	if s.orgDomains != nil {
		if loaded, domainErr := s.orgDomains.Get(r.Context(), scope); domainErr == nil {
			domain = loaded
		} else if !errors.Is(domainErr, org.ErrNotFound) {
			http.NotFound(w, r)
			return
		}
	}
	if !org.StreamInstanceExists(orgCfg, domain, instanceID) {
		http.NotFound(w, r)
		return
	}
	cfg := runtimeConfigFromOrgStream(orgCfg, orgSlug)
	view := s.buildAdminOrgInstancePageView(r, admin, orgSlug, streamKey, instanceID, orgCfg, domain, cfg)
	if err := s.render(w, r, "process.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) buildAdminOrgInstancePageView(r *http.Request, admin *AccountUser, orgSlug, streamKey, instanceID string, orgCfg org.OrgConfig, domain org.Domain, cfg RuntimeConfig) ProcessPageView {
	op := org.OperatorIdentity{Org: orgSlug}
	focus, err := org.TimelineInstance(instanceID)
	if err != nil {
		focus = org.TimelineBoot()
	}
	view := org.BuildOrgTimelineViewWith(orgCfg, domain, op, streamKey, focus, org.ReadOnlyTimelineHrefPolicy(streamKey, focus))
	steps := timelineStepsFromDTO(view.Steps)

	label := view.Label
	status := view.Status
	if strings.TrimSpace(status) == "" {
		status = processStatusActive
	}

	pathBase := strings.TrimSuffix(adminOrgStreamPath(orgSlug, streamKey), "/")
	base := s.pageBaseForUser(r, admin, "process_body", streamKey, cfg.Workflow.Name)
	base.WorkflowPath = pathBase

	return ProcessPageView{
		PageBase:     base,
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
		Status:       status,
		Detail: StreamInstanceDetailView{
			WorkflowKey:  streamKey,
			WorkflowPath: pathBase,
			ProcessID:    instanceID,
			Timeline:     steps,
			ProcessDone:  status == processStatusDone,
		},
		LiveUpdates: false,
	}
}
