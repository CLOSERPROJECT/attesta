package main

import (
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

const (
	streamTaxonomyUncategorized  = "uncategorized"
	homeDiscoveryCatalogTargetID = "home-stream-discovery"
	homeDiscoveryResultsTargetID = "home-stream-discovery-results"

	platformStagesCatalogTargetID = "platform-admin-stage-catalog"
	platformStagesResultsTargetID = "platform-admin-stage-results"
)

type streamTaxonomyCandidate struct {
	Card            ManagedStageCardView
	CategorySlug    string
	SubCategorySlug string
}

type streamTaxonomyCatalogSpec struct {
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
func (s stagePages) ReadOnlyCatalog(w http.ResponseWriter, r *http.Request) (catalog StreamTaxonomyCatalogView, ok bool) {
	fail := func(err error) (StreamTaxonomyCatalogView, bool) {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load platform stage catalog", err, "failed to load platform admin stages")
		return StreamTaxonomyCatalogView{}, false
	}
	categories, err := s.categories.Tree(r.Context(), page.Language(r))
	if err != nil {
		return fail(err)
	}
	stages, err := s.adminStages(r.Context())
	if err != nil {
		return fail(err)
	}
	return s.catalog(w, r, streamTaxonomyCatalogSpec{
		ID:              platformStagesCatalogTargetID,
		FormID:          "platform-admin-stage-filter",
		Action:          page.AdminPath("stages"),
		ResultsID:       platformStagesResultsTargetID,
		CatalogTemplate: "platform_admin_stage_catalog",
		EveryCategory:   true,
		EmptyHintKey:    "platform_admin_stages_empty_hint",
	}, categories, orderByTaxonomy(categories, stages))
}

// orderByTaxonomy orders the stages as the taxonomy does, with the ones it does not
// know last and without a category.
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

func streamTaxonomyTarget(r *http.Request, catalogTargetID, resultsTargetID string) string {
	if r == nil || !page.IsHTMX(r) {
		return ""
	}
	target := strings.TrimSpace(r.Header.Get("HX-Target"))
	if target == catalogTargetID || target == resultsTargetID {
		return target
	}
	return ""
}

func streamTaxonomySelectionFromRequest(r *http.Request, catalogTargetID, resultsTargetID string) (string, string) {
	if streamTaxonomyTarget(r, catalogTargetID, resultsTargetID) == "" {
		return "", ""
	}
	return strings.TrimSpace(r.URL.Query().Get("category")), strings.TrimSpace(r.URL.Query().Get("subCategory"))
}

// catalog filters as the request asks. Not ok means that it has answered with the part
// that the filter swaps.
func (s stagePages) catalog(
	w http.ResponseWriter,
	r *http.Request,
	spec streamTaxonomyCatalogSpec,
	categories []taxonomy.CategoryNode,
	candidates []streamTaxonomyCandidate,
) (catalog StreamTaxonomyCatalogView, ok bool) {
	categorySlug, subCategorySlug := streamTaxonomySelectionFromRequest(r, spec.ID, spec.ResultsID)
	catalog = buildStreamTaxonomyCatalogView(spec, categories, candidates, categorySlug, subCategorySlug)
	return catalog, !s.writeStreamTaxonomyHTMXPartial(w, r, spec.CatalogTemplate, catalog)
}

// writeStreamTaxonomyHTMXPartial writes the catalog or results fragment when
// HX-Target matches. Returns true when a partial response was written.
func (s stagePages) writeStreamTaxonomyHTMXPartial(w http.ResponseWriter, r *http.Request, catalogTemplate string, catalog StreamTaxonomyCatalogView) bool {
	switch streamTaxonomyTarget(r, catalog.ID, catalog.Results.ID) {
	case catalog.ID:
		if err := s.site.Render(w, r, catalogTemplate, catalog); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return true
	case catalog.Results.ID:
		if err := s.site.Render(w, r, "stream_taxonomy_results", catalog.Results); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return true
	}
	return false
}

func streamTaxonomyCategory(categories []taxonomy.CategoryNode, slug string) (taxonomy.CategoryNode, bool) {
	trimmed := strings.TrimSpace(slug)
	for _, category := range categories {
		if category.Slug == trimmed {
			return category, true
		}
	}
	return taxonomy.CategoryNode{}, false
}

func streamTaxonomyCandidateIsUncategorized(candidate streamTaxonomyCandidate, categories []taxonomy.CategoryNode) bool {
	return !taxonomy.HasPath(categories, candidate.CategorySlug, candidate.SubCategorySlug)
}

func streamTaxonomyCategories(categories []taxonomy.CategoryNode, candidates []streamTaxonomyCandidate, includeAll bool) []taxonomy.CategoryNode {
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

func buildStreamTaxonomyCatalogView(spec streamTaxonomyCatalogSpec, categories []taxonomy.CategoryNode, candidates []streamTaxonomyCandidate, requestedCategory, requestedSubCategory string) StreamTaxonomyCatalogView {
	filterCategories := streamTaxonomyCategories(categories, candidates, spec.EveryCategory)
	showUncategorized := spec.EveryCategory
	if !showUncategorized {
		for _, candidate := range candidates {
			if streamTaxonomyCandidateIsUncategorized(candidate, categories) {
				showUncategorized = true
				break
			}
		}
	}

	categorySlug := ""
	subCategorySlug := ""
	switch strings.TrimSpace(requestedCategory) {
	case "":
	case streamTaxonomyUncategorized:
		if showUncategorized {
			categorySlug = streamTaxonomyUncategorized
		}
	default:
		if category, ok := streamTaxonomyCategory(filterCategories, requestedCategory); ok {
			categorySlug = category.Slug
			for _, subCategory := range category.SubCategories {
				if subCategory.Slug == strings.TrimSpace(requestedSubCategory) {
					subCategorySlug = subCategory.Slug
					break
				}
			}
		}
	}

	categoryOptions := make([]StreamTaxonomyOptionView, 0, len(filterCategories))
	var subCategoryOptions []StreamTaxonomyOptionView
	for _, category := range filterCategories {
		categoryOptions = append(categoryOptions, StreamTaxonomyOptionView{
			Value:    category.Slug,
			Label:    category.Name,
			IconURL:  category.IconURL,
			Selected: category.Slug == categorySlug,
		})
		if category.Slug != categorySlug {
			continue
		}
		subCategoryOptions = make([]StreamTaxonomyOptionView, 0, len(category.SubCategories))
		for _, subCategory := range category.SubCategories {
			subCategoryOptions = append(subCategoryOptions, StreamTaxonomyOptionView{
				Value:    subCategory.Slug,
				Label:    subCategory.Name,
				IconURL:  subCategory.IconURL,
				Selected: subCategory.Slug == subCategorySlug,
			})
		}
	}

	streams := make([]ManagedStageCardView, 0, len(candidates))
	for _, candidate := range candidates {
		switch categorySlug {
		case "":
			streams = append(streams, candidate.Card)
		case streamTaxonomyUncategorized:
			if streamTaxonomyCandidateIsUncategorized(candidate, categories) {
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

	return StreamTaxonomyCatalogView{
		ID: spec.ID,
		Filter: StreamTaxonomyFilterView{
			FormID:              spec.FormID,
			Action:              spec.Action,
			CatalogTargetID:     spec.ID,
			ResultsTargetID:     spec.ResultsID,
			CategoryOptions:     categoryOptions,
			SubCategoryOptions:  subCategoryOptions,
			ShowUncategorized:   showUncategorized,
			AllCategoriesActive: categorySlug == "",
			UncategorizedActive: categorySlug == streamTaxonomyUncategorized,
			SubCategoryDisabled: categorySlug == "" || categorySlug == streamTaxonomyUncategorized,
		},
		Results: StreamTaxonomyResultsView{
			ID:           spec.ResultsID,
			Streams:      streams,
			EmptyHintKey: spec.EmptyHintKey,
		},
	}
}

func streamTaxonomyCandidatesFromDiscovery(items []StreamDiscoveryItem, cards []ManagedStageCardView) []streamTaxonomyCandidate {
	taxonomyByKey := make(map[string]StreamDiscoveryItem, len(items))
	for _, item := range items {
		taxonomyByKey[item.WorkflowKey] = item
	}
	candidates := make([]streamTaxonomyCandidate, 0, len(cards))
	for _, card := range cards {
		item, ok := taxonomyByKey[card.Key]
		if !ok {
			continue
		}
		candidates = append(candidates, streamTaxonomyCandidate{
			Card:            card,
			CategorySlug:    item.CategorySlug,
			SubCategorySlug: item.SubCategorySlug,
		})
	}
	return candidates
}

// prepareDiscoveryTaxonomyCandidates returns candidates for a non-empty discovery set.
func prepareDiscoveryTaxonomyCandidates(items []StreamDiscoveryItem, cards []ManagedStageCardView) (candidates []streamTaxonomyCandidate, ok bool) {
	if len(cards) == 0 {
		return nil, false
	}
	return streamTaxonomyCandidatesFromDiscovery(items, cards), true
}

// StreamTaxonomyFilterView is the view model for
// templates/components/stream_taxonomy_filter.html.
type StreamTaxonomyFilterView struct {
	FormID              string
	Action              string
	CatalogTargetID     string
	ResultsTargetID     string
	CategoryOptions     []StreamTaxonomyOptionView
	SubCategoryOptions  []StreamTaxonomyOptionView
	ShowUncategorized   bool
	AllCategoriesActive bool
	UncategorizedActive bool
	SubCategoryDisabled bool
}

// StreamTaxonomyResultsView is the independently swappable card-grid region.
type StreamTaxonomyResultsView struct {
	ID           string
	Streams      []ManagedStageCardView
	EmptyHintKey string
}

// StreamTaxonomyCatalogView contains the filter and its results region.
type StreamTaxonomyCatalogView struct {
	ID      string
	Filter  StreamTaxonomyFilterView
	Results StreamTaxonomyResultsView
}

// StreamTaxonomyOptionView is one option in a taxonomy filter select.
type StreamTaxonomyOptionView struct {
	Value    string
	Label    string
	IconURL  string
	Selected bool
}
