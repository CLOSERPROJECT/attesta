package stages

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

// ReadOnlyCatalog shows the stages of every Organization, filtered as the request asks.
// Not ok means that it has answered: with the part that the filter swaps, or with an error.
func (s Pages) ReadOnlyCatalog(w http.ResponseWriter, r *http.Request) (catalog CatalogView, ok bool) {
	fail := func(err error) (CatalogView, bool) {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load platform stage catalog", err, "failed to load platform admin stages")
		return CatalogView{}, false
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

// everyStage lists the stages of every Organization, in the order of the
// Organizations. Platform Admin only reads, so no card can start work.
func (s Pages) everyStage(ctx context.Context) ([]stageCandidate, error) {
	organizations, err := s.people.ListOrganizations(ctx)
	if err != nil {
		return nil, err
	}
	var stages []stageCandidate
	for _, organization := range organizations {
		slug := strings.TrimSpace(organization.Slug)
		if slug == "" {
			continue
		}
		keys, err := s.records.Configs.ListStreams(ctx, slug)
		if err != nil {
			return nil, err
		}
		for _, key := range keys {
			stage, err := s.load(ctx, org.Scope{Org: slug, Stream: key})
			if errors.Is(err, org.ErrNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			card, err := s.card(ctx, stage, cmp.Or(strings.TrimSpace(organization.Name), slug), nil)
			if err != nil {
				return nil, err
			}
			card.Href = ReadOnlyPath(stage.scope())
			stages = append(stages, candidateFor(stage, managedStageCardView{Card: card}))
		}
	}
	return stages, nil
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

func (s Pages) ReadOnlyStage(w http.ResponseWriter, r *http.Request, visitor access.PlatformAdmin) {
	stage, ok := s.find(w, r, readOnlyScope(r))
	if !ok {
		return
	}
	s.renderStage(w, r, s.stageView(r, visitor.User, stage, readOnlyMode(stage.scope()), readOnlyBreadcrumbs(stage)))
}

func (s Pages) ReadOnlyInstance(w http.ResponseWriter, r *http.Request, visitor access.PlatformAdmin) {
	stage, ok := s.find(w, r, readOnlyScope(r))
	if !ok {
		return
	}
	instanceID := strings.TrimSpace(r.PathValue("instance"))
	domain, err := org.ReadStreamInstanceDomain(r.Context(), s.records.Domains, stage.config, stage.scope(), instanceID)
	if errors.Is(err, org.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load stream", err, "failed to load instance %s of stream %s", instanceID, stage.key)
		return
	}
	if err := s.site.Render(w, r, "instance.html", s.readOnlyInstanceView(r, visitor.User, stage, domain, instanceID)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func readOnlyScope(r *http.Request) org.Scope {
	return org.Scope{Org: strings.TrimSpace(r.PathValue("org")), Stream: strings.TrimSpace(r.PathValue("stage"))}
}

type instanceView struct {
	page.Base
	Breadcrumbs  []page.Breadcrumb
	StageName    string
	InstanceID   string
	InstanceName string
	// Outcome is nil unless the instance was ended early.
	Outcome  *org.TimelineOutcomeDTO
	Timeline []timelineStep
}

func (s Pages) readOnlyInstanceView(r *http.Request, admin *access.User, stage Stage, domain org.Domain, instanceID string) instanceView {
	focus, err := org.TimelineInstance(instanceID)
	if err != nil {
		focus = org.TimelineBoot()
	}
	timeline := org.BuildOrgTimelineViewWith(stage.config, domain, org.OperatorIdentity{Org: stage.org}, stage.key, focus, org.ReadOnlyTimelineHrefPolicy(stage.key, focus))
	base := s.site.BaseFor(r, admin.Person(), "instance_body")
	return instanceView{
		Base:         base,
		Breadcrumbs:  readOnlyInstanceBreadcrumbs(stage, instanceID, timeline.Label),
		StageName:    stage.name(),
		InstanceID:   instanceID,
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
		{Label: page.Say("stream_breadcrumb_stream", "name", cmp.Or(stage.name(), stage.key)), Href: strings.TrimSuffix(ReadOnlyPath(stage.scope()), "/"), Current: true},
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
func ReadOnlyPath(scope org.Scope) string {
	return page.AdminPath("streams/org/" + strings.TrimSpace(scope.Org) + "/" + strings.TrimSpace(scope.Stream) + "/")
}

func readOnlyInstancePath(scope org.Scope, instanceID string) string {
	return ReadOnlyPath(scope) + strings.TrimSpace(instanceID) + "/"
}
