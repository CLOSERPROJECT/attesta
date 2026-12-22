package main

import (
	"context"
	"net/http"
)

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
	categories, stages, err := s.adminStageCatalog(r.Context(), localeFromRequest(r))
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
	}, categories, stages)
	if wrotePartial {
		return
	}
	s.renderAdminConsole(w, r, http.StatusOK, PlatformAdminView{
		PageBase:      s.pageBaseForUser(r, admin, "platform_admin_body", ""),
		ActivePanel:   "stages",
		StreamCatalog: streamCatalog,
		Breadcrumbs:   buildPlatformAdminBreadcrumbs("stages"),
	})
}

// adminStageCatalog orders the stages as the taxonomy does, with the ones it does not
// know last and without a category.
func (s *Server) adminStageCatalog(ctx context.Context, locale string) ([]TaxonomyCategoryNode, []streamTaxonomyCandidate, error) {
	var categories []TaxonomyCategoryNode
	if s.store != nil {
		var err error
		categories, err = loadTaxonomyTree(ctx, s.store, locale)
		if err != nil {
			return nil, nil, err
		}
	}
	stages, err := s.adminStages(ctx)
	if err != nil {
		return nil, nil, err
	}
	return categories, orderByTaxonomy(categories, stages), nil
}

func orderByTaxonomy(categories []TaxonomyCategoryNode, candidates []streamTaxonomyCandidate) []streamTaxonomyCandidate {
	ordered := make([]streamTaxonomyCandidate, 0, len(candidates))
	for _, category := range categories {
		for _, sub := range category.SubCategories {
			for _, candidate := range candidates {
				if candidate.CategorySlug == category.Slug && candidate.SubCategorySlug == sub.Slug {
					ordered = append(ordered, candidate)
				}
			}
		}
	}
	for _, candidate := range candidates {
		if streamTaxonomyCandidateIsUncategorized(candidate, categories) {
			ordered = append(ordered, streamTaxonomyCandidate{Card: candidate.Card})
		}
	}
	return ordered
}
