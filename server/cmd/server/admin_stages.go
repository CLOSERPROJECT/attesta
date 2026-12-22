package main

import "net/http"

const (
	platformStagesCatalogTargetID = "platform-admin-stage-catalog"
	platformStagesResultsTargetID = "platform-admin-stage-results"
)

func (s *Server) handleAdminStages(w http.ResponseWriter, r *http.Request) {
	admin, ok := s.requirePlatformAdmin(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.renderStagesCatalog(w, r, admin)
}

func (s *Server) renderStagesCatalog(w http.ResponseWriter, r *http.Request, admin *AccountUser) {
	categories, groups, err := s.buildMyHomeCatalogData(r.Context(), admin, localeFromRequest(r))
	if err != nil {
		logAndHTTPError(w, r, http.StatusInternalServerError, "failed to load platform stage catalog", err, "failed to load platform admin stages")
		return
	}
	streamCatalog, wrotePartial := s.buildAndWriteStreamTaxonomyCatalog(w, r, streamTaxonomyCatalogSpec{
		ID:                      platformStagesCatalogTargetID,
		FormID:                  "platform-admin-stage-filter",
		Action:                  "/admin/stages",
		ResultsID:               platformStagesResultsTargetID,
		CatalogTemplate:         "platform_admin_stage_catalog",
		IncludeAllCategories:    true,
		AlwaysShowUncategorized: true,
		EmptyHintKey:            "platform_admin_stages_empty_hint",
	}, categories, streamTaxonomyCandidatesFromGroups(groups))
	if wrotePartial {
		return
	}
	showCreateStream, authErr := s.canViewFormataBuilder(r.Context(), admin)
	if authErr != nil {
		logRequestError(r, authErr, "cerbos check failed for formata builder card")
	}
	s.renderAdminConsole(w, r, http.StatusOK, PlatformAdminView{
		PageBase:         s.pageBaseForUser(r, admin, "platform_admin_body", "", ""),
		ActivePanel:      "stages",
		Groups:           groups,
		StreamCatalog:    streamCatalog,
		ShowCreateStream: showCreateStream && authErr == nil,
		Breadcrumbs:      buildPlatformAdminBreadcrumbs("stages"),
	})
}
