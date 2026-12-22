package main

import (
	"context"
	"net/http"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

const (
	platformStagesCatalogTargetID = "platform-admin-stage-catalog"
	platformStagesResultsTargetID = "platform-admin-stage-results"
)

func (s adminPages) Stages(w http.ResponseWriter, r *http.Request, visitor access.PlatformAdmin) {
	s.renderStagesCatalog(w, r, visitor.User)
}

func (s *Server) renderStagesCatalog(w http.ResponseWriter, r *http.Request, admin *access.User) {
	categories, stages, err := s.adminStageCatalog(r.Context(), page.Language(r))
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load platform stage catalog", err, "failed to load platform admin stages")
		return
	}
	streamCatalog, wrotePartial := s.stagePages().buildAndWriteStreamTaxonomyCatalog(w, r, streamTaxonomyCatalogSpec{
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
		Base:          s.site.BaseFor(r, admin.Person(), "platform_admin_body"),
		ActivePanel:   "stages",
		StreamCatalog: streamCatalog,
		Breadcrumbs:   buildPlatformAdminBreadcrumbs("stages"),
	})
}

// adminStageCatalog orders the stages as the taxonomy does, with the ones it does not
// know last and without a category.
func (s *Server) adminStageCatalog(ctx context.Context, locale string) ([]taxonomy.CategoryNode, []streamTaxonomyCandidate, error) {
	var categories []taxonomy.CategoryNode
	if s.store != nil {
		var err error
		categories, err = s.categories().Tree(ctx, locale)
		if err != nil {
			return nil, nil, err
		}
	}
	stages, err := s.stagePages().adminStages(ctx)
	if err != nil {
		return nil, nil, err
	}
	return categories, orderByTaxonomy(categories, stages), nil
}

func orderByTaxonomy(categories []taxonomy.CategoryNode, candidates []streamTaxonomyCandidate) []streamTaxonomyCandidate {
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
