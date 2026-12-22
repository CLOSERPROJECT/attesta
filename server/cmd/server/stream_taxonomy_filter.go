package main

import (
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

const (
	uncategorized        = "uncategorized"
	homeCatalogID        = "home-stream-discovery"
	homeCatalogResultsID = "home-stream-discovery-results"

	readOnlyCatalogID        = "platform-admin-stage-catalog"
	readOnlyCatalogResultsID = "platform-admin-stage-results"
)

type stageCandidate struct {
	Card            managedStageCardView
	CategorySlug    string
	SubCategorySlug string
}

func candidateFor(stage Stage, card managedStageCardView) stageCandidate {
	return stageCandidate{
		Card:            card,
		CategorySlug:    strings.TrimSpace(stage.Config.Stream.CategorySlug),
		SubCategorySlug: strings.TrimSpace(stage.Config.Stream.SubCategorySlug),
	}
}

type catalogSpec struct {
	ID              string
	FormID          string
	Action          string
	ResultsID       string
	CatalogTemplate string
	// EveryCategory offers the categories without a stage too.
	EveryCategory bool
	EmptyHintKey  string
}

// ReadOnlyCatalog shows the stages of every Organization, filtered as the request asks.
// Not ok means that it has answered: with the part that the filter swaps, or with an error.
func (s stagePages) ReadOnlyCatalog(w http.ResponseWriter, r *http.Request) (catalog StageCatalogView, ok bool) {
	fail := func(err error) (StageCatalogView, bool) {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load platform stage catalog", err, "failed to load platform admin stages")
		return StageCatalogView{}, false
	}
	categories, err := s.categories.Tree(r.Context(), page.Language(r))
	if err != nil {
		return fail(err)
	}
	stages, err := s.everyStage(r.Context())
	if err != nil {
		return fail(err)
	}
	return s.catalog(w, r, catalogSpec{
		ID:              readOnlyCatalogID,
		FormID:          "platform-admin-stage-filter",
		Action:          page.AdminPath("stages"),
		ResultsID:       readOnlyCatalogResultsID,
		CatalogTemplate: "platform_admin_stage_catalog",
		EveryCategory:   true,
		EmptyHintKey:    "platform_admin_stages_empty_hint",
	}, categories, orderByTaxonomy(categories, stages))
}

// orderByTaxonomy orders the stages as the taxonomy does, with the ones it does not
// know last and without a category.
func orderByTaxonomy(categories []taxonomy.CategoryNode, candidates []stageCandidate) []stageCandidate {
	ordered := make([]stageCandidate, 0, len(candidates))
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
		if isUncategorized(candidate, categories) {
			ordered = append(ordered, stageCandidate{Card: candidate.Card})
		}
	}
	return ordered
}

func chosenCategory(r *http.Request, catalogID, resultsID string) (string, string) {
	if !page.Swaps(r, catalogID) && !page.Swaps(r, resultsID) {
		return "", ""
	}
	return strings.TrimSpace(r.URL.Query().Get("category")), strings.TrimSpace(r.URL.Query().Get("subCategory"))
}

// catalog filters as the request asks. Not ok means that it has answered with the part
// that the filter swaps.
func (s stagePages) catalog(
	w http.ResponseWriter,
	r *http.Request,
	spec catalogSpec,
	categories []taxonomy.CategoryNode,
	candidates []stageCandidate,
) (catalog StageCatalogView, ok bool) {
	categorySlug, subCategorySlug := chosenCategory(r, spec.ID, spec.ResultsID)
	catalog = buildCatalog(spec, categories, candidates, categorySlug, subCategorySlug)
	return catalog, !s.writeCatalogPart(w, r, spec.CatalogTemplate, catalog)
}

// writeCatalogPart writes the catalog or results fragment when
// HX-Target matches. Returns true when a partial response was written.
func (s stagePages) writeCatalogPart(w http.ResponseWriter, r *http.Request, catalogTemplate string, catalog StageCatalogView) bool {
	switch {
	case page.Swaps(r, catalog.ID):
		if err := s.site.Render(w, r, catalogTemplate, catalog); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return true
	case page.Swaps(r, catalog.Results.ID):
		if err := s.site.Render(w, r, "stream_taxonomy_results", catalog.Results); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return true
	}
	return false
}

func findCategory(categories []taxonomy.CategoryNode, slug string) (taxonomy.CategoryNode, bool) {
	trimmed := strings.TrimSpace(slug)
	for _, category := range categories {
		if category.Slug == trimmed {
			return category, true
		}
	}
	return taxonomy.CategoryNode{}, false
}

func isUncategorized(candidate stageCandidate, categories []taxonomy.CategoryNode) bool {
	return !taxonomy.HasPath(categories, candidate.CategorySlug, candidate.SubCategorySlug)
}

func offeredCategories(categories []taxonomy.CategoryNode, candidates []stageCandidate, includeAll bool) []taxonomy.CategoryNode {
	if includeAll {
		return categories
	}
	used := make(map[string]struct{})
	for _, candidate := range candidates {
		if taxonomy.HasPath(categories, candidate.CategorySlug, candidate.SubCategorySlug) {
			used[strings.TrimSpace(candidate.CategorySlug)] = struct{}{}
		}
	}
	filtered := make([]taxonomy.CategoryNode, 0, len(used))
	for _, category := range categories {
		if _, ok := used[category.Slug]; ok {
			filtered = append(filtered, category)
		}
	}
	return filtered
}

func buildCatalog(spec catalogSpec, categories []taxonomy.CategoryNode, candidates []stageCandidate, requestedCategory, requestedSubCategory string) StageCatalogView {
	filterCategories := offeredCategories(categories, candidates, spec.EveryCategory)
	showUncategorized := spec.EveryCategory
	if !showUncategorized {
		for _, candidate := range candidates {
			if isUncategorized(candidate, categories) {
				showUncategorized = true
				break
			}
		}
	}

	categorySlug := ""
	subCategorySlug := ""
	switch strings.TrimSpace(requestedCategory) {
	case "":
	case uncategorized:
		if showUncategorized {
			categorySlug = uncategorized
		}
	default:
		if category, ok := findCategory(filterCategories, requestedCategory); ok {
			categorySlug = category.Slug
			for _, subCategory := range category.SubCategories {
				if subCategory.Slug == strings.TrimSpace(requestedSubCategory) {
					subCategorySlug = subCategory.Slug
					break
				}
			}
		}
	}

	categoryOptions := make([]categoryOptionView, 0, len(filterCategories))
	var subCategoryOptions []categoryOptionView
	for _, category := range filterCategories {
		categoryOptions = append(categoryOptions, categoryOptionView{
			Value:    category.Slug,
			Label:    category.Name,
			IconURL:  category.IconURL,
			Selected: category.Slug == categorySlug,
		})
		if category.Slug != categorySlug {
			continue
		}
		subCategoryOptions = make([]categoryOptionView, 0, len(category.SubCategories))
		for _, subCategory := range category.SubCategories {
			subCategoryOptions = append(subCategoryOptions, categoryOptionView{
				Value:    subCategory.Slug,
				Label:    subCategory.Name,
				IconURL:  subCategory.IconURL,
				Selected: subCategory.Slug == subCategorySlug,
			})
		}
	}

	streams := make([]managedStageCardView, 0, len(candidates))
	for _, candidate := range candidates {
		switch categorySlug {
		case "":
			streams = append(streams, candidate.Card)
		case uncategorized:
			if isUncategorized(candidate, categories) {
				streams = append(streams, candidate.Card)
			}
		default:
			if candidate.CategorySlug != categorySlug {
				continue
			}
			if subCategorySlug != "" && candidate.SubCategorySlug != subCategorySlug {
				continue
			}
			streams = append(streams, candidate.Card)
		}
	}

	return StageCatalogView{
		ID: spec.ID,
		Filter: catalogFilterView{
			FormID:              spec.FormID,
			Action:              spec.Action,
			CatalogTargetID:     spec.ID,
			ResultsTargetID:     spec.ResultsID,
			CategoryOptions:     categoryOptions,
			SubCategoryOptions:  subCategoryOptions,
			ShowUncategorized:   showUncategorized,
			AllCategoriesActive: categorySlug == "",
			UncategorizedActive: categorySlug == uncategorized,
			SubCategoryDisabled: categorySlug == "" || categorySlug == uncategorized,
		},
		Results: catalogResultsView{
			ID:           spec.ResultsID,
			Streams:      streams,
			EmptyHintKey: spec.EmptyHintKey,
		},
	}
}

type catalogFilterView struct {
	FormID              string
	Action              string
	CatalogTargetID     string
	ResultsTargetID     string
	CategoryOptions     []categoryOptionView
	SubCategoryOptions  []categoryOptionView
	ShowUncategorized   bool
	AllCategoriesActive bool
	UncategorizedActive bool
	SubCategoryDisabled bool
}

type catalogResultsView struct {
	ID           string
	Streams      []managedStageCardView
	EmptyHintKey string
}

type StageCatalogView struct {
	ID      string
	Filter  catalogFilterView
	Results catalogResultsView
}

type categoryOptionView struct {
	Value    string
	Label    string
	IconURL  string
	Selected bool
}
