package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

func appOrgStreamNewPath(streamKey string) string {
	return "/app/" + strings.TrimSpace(streamKey) + "/new"
}

func runtimeConfigFromOrgStream(cfg org.OrgConfig, owningOrg string) RuntimeConfig {
	stream := cfg.Stream
	if stream == nil {
		return RuntimeConfig{}
	}
	out := RuntimeConfig{
		OrgStreamKey: strings.TrimSpace(stream.Key),
		Workflow: WorkflowDef{
			Name:        strings.TrimSpace(stream.Title),
			Description: strings.TrimSpace(stream.Description),
		},
	}
	orgSlug := strings.TrimSpace(owningOrg)
	if orgSlug == "" {
		orgSlug = strings.TrimSpace(cfg.Org)
	}
	if orgSlug != "" {
		out.Organizations = []WorkflowOrganization{{Slug: orgSlug, Name: orgSlug}}
	}
	return out
}

func (s stagePages) loadOrgActiveConfig(ctx context.Context, scope org.Scope) (org.OrgConfig, error) {
	return org.LoadActiveConfig(ctx, s.records.Configs, scope)
}

// resolveWorkflowForUser finds a stage of the user's own Organization.
func (s stagePages) resolveWorkflowForUser(ctx context.Context, streamKey string, user *access.User) (RuntimeConfig, org.OrgConfig, error) {
	streamKey = strings.TrimSpace(streamKey)
	notFound := fmt.Errorf("workflow %q: %w", streamKey, org.ErrNotFound)
	if user == nil || user.IsPlatformAdmin || streamKey == "" || strings.Contains(streamKey, "/") {
		return RuntimeConfig{}, org.OrgConfig{}, notFound
	}
	orgSlug := strings.TrimSpace(user.OrgSlug)
	if orgSlug == "" {
		return RuntimeConfig{}, org.OrgConfig{}, notFound
	}
	cfg, err := s.loadOrgActiveConfig(ctx, org.Scope{Org: orgSlug, Stream: streamKey})
	if err != nil {
		return RuntimeConfig{}, org.OrgConfig{}, err
	}
	if cfg.Stream == nil || strings.TrimSpace(cfg.Stream.Key) != streamKey {
		return RuntimeConfig{}, org.OrgConfig{}, notFound
	}
	return runtimeConfigFromOrgStream(cfg, orgSlug), cfg, nil
}

func orgStreamIsStartable(user *access.User, cfg org.OrgConfig) bool {
	if user == nil || user.IsPlatformAdmin {
		return false
	}
	if strings.TrimSpace(user.OrgSlug) == "" {
		return false
	}
	allowed := org.AnchorStartRoles(cfg)
	if len(allowed) == 0 {
		return false
	}
	return len(intersectRoles(allowed, user.RoleSlugs)) > 0
}

// adminStages lists the stages of every Organization, in the order of the
// Organizations. Platform Admin only reads, so no card can start work.
func (s stagePages) adminStages(ctx context.Context) ([]streamTaxonomyCandidate, error) {
	orgs, err := s.people.ListOrganizations(ctx)
	if err != nil {
		return nil, err
	}
	var stages []streamTaxonomyCandidate
	for _, identityOrg := range orgs {
		orgSlug := strings.TrimSpace(identityOrg.Slug)
		if orgSlug == "" {
			continue
		}
		streams, err := s.records.Configs.ListStreams(ctx, orgSlug)
		if err != nil {
			return nil, err
		}
		for _, streamKey := range streams {
			streamKey = strings.TrimSpace(streamKey)
			if streamKey == "" {
				continue
			}
			cfg, err := s.loadOrgActiveConfig(ctx, org.Scope{Org: orgSlug, Stream: streamKey})
			if errors.Is(err, org.ErrNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if cfg.Stream == nil {
				continue
			}
			runtime := runtimeConfigFromOrgStream(cfg, orgSlug)
			runtime.Organizations = []WorkflowOrganization{{Slug: orgSlug, Name: identityOrg.Name}}
			card, err := s.buildOrgStageCardView(ctx, orgSlug, nil, runtime)
			if err != nil {
				return nil, err
			}
			card.Href = adminOrgStreamPath(orgSlug, streamKey)
			stages = append(stages, streamTaxonomyCandidate{
				Card:            ManagedStageCardView{Card: card},
				CategorySlug:    strings.TrimSpace(cfg.Stream.CategorySlug),
				SubCategorySlug: strings.TrimSpace(cfg.Stream.SubCategorySlug),
			})
		}
	}
	return stages, nil
}

// buildOrgStageCardView leaves Href to the caller: a member and Platform Admin
// open a stage at different addresses.
func (s stagePages) buildOrgStageCardView(ctx context.Context, owningOrg string, roles []string, cfg RuntimeConfig) (StageCardView, error) {
	view := StageCardView{
		Name:              cfg.Workflow.Name,
		Description:       normalizeOptionalText(cfg.Workflow.Description),
		OrganizationCount: len(cfg.Organizations),
		Organizations:     stageCardOrganizations(cfg.Organizations),
	}
	owningOrg = strings.TrimSpace(owningOrg)
	if owningOrg == "" || cfg.OrgStreamKey == "" {
		return view, nil
	}
	scope := org.Scope{Org: owningOrg, Stream: cfg.OrgStreamKey}
	orgCfg, err := s.loadOrgActiveConfig(ctx, scope)
	if err != nil && !errors.Is(err, org.ErrNotFound) {
		page.LogError(nil, err, "failed to load Org Config for stream %s of %s", scope.Stream, scope.Org)
	}
	if err != nil || orgCfg.Stream == nil {
		return view, nil
	}
	view.StepCount = len(orgCfg.Stream.Steps)
	view.RoleCount = len(orgCfg.Roles)

	domain, err := s.records.Domains.GetOpen(ctx, scope)
	if errors.Is(err, org.ErrNotFound) {
		return view, nil
	}
	if err != nil {
		return StageCardView{}, err
	}
	for _, instance := range org.ListStreamInstances(orgCfg, domain, org.OperatorIdentity{Org: scope.Org, Roles: roles}) {
		view.InstanceCount++
		if instance.Status == org.StreamInstanceActive {
			view.ActiveCount++
		}
	}
	// A limit of 0 counts the closed instances without loading their records.
	_, closed, err := s.records.Domains.ListClosedJobInstances(ctx, scope, orgCfg.Stream.Instance.Job, 0, 0)
	if err != nil {
		return StageCardView{}, err
	}
	view.InstanceCount += closed
	view.AllCompleted = view.InstanceCount > 0 && view.ActiveCount == 0
	if view.AllCompleted {
		if view.AnyEndedEarly, err = s.records.Domains.AnyOutcome(ctx, scope); err != nil {
			return StageCardView{}, err
		}
	}
	return view, nil
}

func stageCardOrganizations(orgs []WorkflowOrganization) []page.OrganizationMark {
	out := make([]page.OrganizationMark, 0, len(orgs))
	for _, o := range orgs {
		name := strings.TrimSpace(o.Name)
		if name == "" {
			name = strings.TrimSpace(o.Slug)
		}
		if name == "" {
			continue
		}
		out = append(out, page.OrganizationMark{Name: name})
	}
	return out
}

type StageCardView struct {
	Name          string
	Description   string
	Href          string // empty keeps a non-link article
	InstanceCount int
	ActiveCount   int
	AllCompleted  bool // true when there are instances and none is active
	// AnyEndedEarly is only set with AllCompleted: the two chips it picks between.
	AnyEndedEarly     bool
	StepCount         int
	RoleCount         int
	OrganizationCount int
	Organizations     []page.OrganizationMark
}
