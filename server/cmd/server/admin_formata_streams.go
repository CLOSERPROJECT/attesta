package main

import (
	"errors"
	"net/http"
	"strings"
)

func (s *Server) handleAdminFormataStreamRoutes(w http.ResponseWriter, r *http.Request, parts []string) {
	admin, ok := s.requirePlatformAdmin(w, r)
	if !ok {
		return
	}
	if len(parts) == 0 {
		http.NotFound(w, r)
		return
	}
	streamKey := strings.TrimSpace(parts[0])
	if streamKey == "" {
		http.NotFound(w, r)
		return
	}
	tail := parts[1:]
	switch {
	case len(tail) == 0 || (len(tail) == 1 && tail[0] == ""):
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		s.handleAdminFormataStreamList(w, r, admin, streamKey)
		return
	case len(tail) >= 2 && strings.TrimSpace(tail[0]) == "instance" && strings.TrimSpace(tail[1]) != "" && strings.TrimSpace(tail[1]) != "start":
		if len(tail) == 2 || (len(tail) == 3 && tail[2] == "") {
			if r.Method != http.MethodGet {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			s.handleAdminFormataStreamInstance(w, r, admin, streamKey, strings.TrimSpace(tail[1]))
			return
		}
	}
	// Mutating / SSE Formata routes reuse /streams handlers under the admin prefix.
	s.handleStreamRoutes(w, cloneRequestWithPath(r, "/streams/"+strings.Join(parts, "/")))
}

func (s *Server) handleAdminFormataStreamList(w http.ResponseWriter, r *http.Request, admin *AccountUser, streamKey string) {
	cfg, err := s.workflowByKey(streamKey)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	workflowError := homePickerMessage(r, "error")
	if validationErr := s.validateWorkflowRefs(ctx, cfg); validationErr != nil {
		var refErr *WorkflowRefValidationError
		if !errors.As(validationErr, &refErr) {
			http.Error(w, validationErr.Error(), http.StatusInternalServerError)
			return
		}
		if workflowError == "" {
			workflowError = refErr.Error()
		}
	}
	pathBase := strings.TrimSuffix(adminFormataStreamPath(streamKey), "/")
	view := s.buildWorkflowHomeViewWith(ctx, r, admin, streamKey, cfg, workflowError, formataWorkflowHomeOptions{
		PathBase:    pathBase,
		DetailHref:  func(id string) string { return adminFormataStreamInstancePath(streamKey, id) },
		Breadcrumbs: buildAdminChromeBreadcrumbs(pathBase, cfg.Workflow.Name, streamKey, "", "", ""),
	})
	if isHTMXRequest(r) {
		s.renderStreamDashboardResults(w, r, view)
		return
	}
	s.renderStreamDashboard(w, r, view)
}

func (s *Server) handleAdminFormataStreamInstance(w http.ResponseWriter, r *http.Request, admin *AccountUser, streamKey, processID string) {
	cfg, err := s.workflowByKey(streamKey)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	process, err := s.loadProcess(ctx, processID)
	if err != nil {
		http.Error(w, "process not found", http.StatusNotFound)
		return
	}
	if !s.processBelongsToWorkflow(process, streamKey) {
		http.Error(w, "process not found", http.StatusNotFound)
		return
	}
	process = s.ensureProcessCompletionArtifacts(ctx, cfg, streamKey, process)
	actor := Actor{
		ID:          accountActorID(admin),
		OrgSlug:     admin.OrgSlug,
		RoleSlugs:   append([]string(nil), admin.RoleSlugs...),
		WorkflowKey: streamKey,
	}
	if len(actor.RoleSlugs) == 0 && !s.enforceAuth {
		actor.RoleSlugs = s.roles(cfg)
	}
	if len(actor.RoleSlugs) > 0 {
		actor.Role = actor.RoleSlugs[0]
	}
	pathBase := strings.TrimSuffix(adminFormataStreamPath(streamKey), "/")
	view := s.buildProcessPageViewWith(
		ctx,
		s.pageBaseForUser(r, admin, "process_body", streamKey, cfg.Workflow.Name),
		cfg,
		streamKey,
		process,
		actor,
		strings.TrimSpace(r.URL.Query().Get("substep")),
		"",
		formataProcessPageOptions{
			PathBase: pathBase,
			Breadcrumbs: buildAdminChromeBreadcrumbs(
				pathBase,
				cfg.Workflow.Name,
				streamKey,
				adminFormataStreamInstancePath(streamKey, process.ID.Hex()),
				strings.TrimSpace(process.Name),
				process.ID.Hex(),
			),
		},
	)
	if err := s.render(w, r, "process.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
