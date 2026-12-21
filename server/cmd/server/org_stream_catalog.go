package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

const (
	workflowKindOrg     = "org"
	orgCatalogKeyPrefix = "org-"
)

func orgCatalogKey(streamKey string) string {
	return orgCatalogKeyPrefix + strings.TrimSpace(streamKey)
}

func parseOrgCatalogKey(key string) (streamKey string, ok bool) {
	key = strings.TrimSpace(key)
	if !strings.HasPrefix(key, orgCatalogKeyPrefix) {
		return "", false
	}
	streamKey = strings.TrimSpace(strings.TrimPrefix(key, orgCatalogKeyPrefix))
	if streamKey == "" || strings.Contains(streamKey, "/") {
		return "", false
	}
	return streamKey, true
}

// adminOrgCatalogKey is collision-safe for Platform Admin catalog maps only
// (not a /my URL; href uses adminOrgStreamPath).
func adminOrgCatalogKey(org, stream string) string {
	return "admin-org-" + strings.TrimSpace(org) + "--" + strings.TrimSpace(stream)
}

func (cfg RuntimeConfig) isOrgKind() bool {
	return strings.TrimSpace(cfg.Kind) == workflowKindOrg
}

func appOrgStreamNewPath(streamKey string) string {
	return "/app/" + strings.TrimSpace(streamKey) + "/new"
}

func runtimeConfigFromOrgStream(cfg org.OrgConfig, owningOrg string) RuntimeConfig {
	stream := cfg.Stream
	if stream == nil {
		return RuntimeConfig{Kind: workflowKindOrg}
	}
	out := RuntimeConfig{
		Kind:         workflowKindOrg,
		OrgStreamKey: strings.TrimSpace(stream.Key),
		Workflow: WorkflowDef{
			Name:            strings.TrimSpace(stream.Title),
			Description:     strings.TrimSpace(stream.Description),
			CategorySlug:    strings.TrimSpace(stream.CategorySlug),
			SubCategorySlug: strings.TrimSpace(stream.SubCategorySlug),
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

func (s *Server) loadOrgActiveConfig(ctx context.Context, scope org.Scope) (org.OrgConfig, error) {
	s.ensureOrgStores()
	if s.orgConfigs == nil {
		return org.OrgConfig{}, org.ErrNotFound
	}
	version, err := s.orgConfigs.ActiveVersion(ctx, scope)
	if err != nil {
		return org.OrgConfig{}, err
	}
	return s.orgConfigs.Get(ctx, scope, version)
}

func (s *Server) orgRuntimeConfigForUser(ctx context.Context, user *AccountUser, streamKey string) (RuntimeConfig, error) {
	if user == nil {
		return RuntimeConfig{}, fmt.Errorf("workflow %q not found", orgCatalogKey(streamKey))
	}
	orgSlug := strings.TrimSpace(user.OrgSlug)
	if orgSlug == "" || user.IsPlatformAdmin {
		return RuntimeConfig{}, fmt.Errorf("workflow %q not found", orgCatalogKey(streamKey))
	}
	streamKey = strings.TrimSpace(streamKey)
	scope := org.Scope{Org: orgSlug, Stream: streamKey}
	cfg, err := s.loadOrgActiveConfig(ctx, scope)
	if err != nil {
		if errors.Is(err, org.ErrNotFound) {
			return RuntimeConfig{}, fmt.Errorf("workflow %q not found", orgCatalogKey(streamKey))
		}
		return RuntimeConfig{}, err
	}
	if cfg.Stream == nil || strings.TrimSpace(cfg.Stream.Key) != streamKey {
		return RuntimeConfig{}, fmt.Errorf("workflow %q not found", orgCatalogKey(streamKey))
	}
	return runtimeConfigFromOrgStream(cfg, orgSlug), nil
}

func (s *Server) resolveWorkflowForUser(ctx context.Context, key string, user *AccountUser) (RuntimeConfig, error) {
	if streamKey, ok := parseOrgCatalogKey(key); ok {
		return s.orgRuntimeConfigForUser(ctx, user, streamKey)
	}
	return s.workflowByKey(key)
}

func orgStreamIsStartable(user *AccountUser, cfg org.OrgConfig) bool {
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

func (s *Server) listOrgDiscoveryStreams(ctx context.Context, user *AccountUser) ([]StreamDiscoveryItem, error) {
	if s == nil || user == nil || user.IsPlatformAdmin {
		return nil, nil
	}
	orgSlug := strings.TrimSpace(user.OrgSlug)
	if orgSlug == "" {
		return nil, nil
	}
	s.ensureOrgStores()
	if s.orgConfigs == nil {
		return nil, nil
	}
	streams, err := s.orgConfigs.ListStreams(ctx, orgSlug)
	if err != nil {
		return nil, err
	}
	var startable, rest []StreamDiscoveryItem
	for _, streamKey := range streams {
		scope := org.Scope{Org: orgSlug, Stream: streamKey}
		cfg, loadErr := s.loadOrgActiveConfig(ctx, scope)
		if loadErr != nil {
			if errors.Is(loadErr, org.ErrNotFound) {
				continue
			}
			// One broken stage must not blank /my.
			log.Printf("discovery: load stage %s/%s: %v", orgSlug, streamKey, loadErr)
			continue
		}
		if cfg.Stream == nil {
			continue
		}
		key := orgCatalogKey(streamKey)
		canStart := orgStreamIsStartable(user, cfg)
		item := StreamDiscoveryItem{
			WorkflowKey:     key,
			WorkflowName:    strings.TrimSpace(cfg.Stream.Title),
			Description:     normalizeOptionalText(cfg.Stream.Description),
			CategorySlug:    strings.TrimSpace(cfg.Stream.CategorySlug),
			SubCategorySlug: strings.TrimSpace(cfg.Stream.SubCategorySlug),
			Href:            streamPath(key) + "/",
			Startable:       canStart,
		}
		if canStart {
			item.StartAction = streamPath(key) + "/instance/start"
			startable = append(startable, item)
			continue
		}
		rest = append(rest, item)
	}
	return append(startable, rest...), nil
}

// mergeAdminOrgCatalogStreams: management flags stay false; hrefs use adminOrgStreamPath.
func (s *Server) mergeAdminOrgCatalogStreams(ctx context.Context, logoURLs map[string]string, accessibleKeys *[]string, cardsByKey map[string]ManagedPublicStreamCardView, catalog map[string]RuntimeConfig) error {
	if s == nil || s.identity == nil {
		return nil
	}
	s.ensureOrgStores()
	if s.orgConfigs == nil {
		return nil
	}
	orgs, err := s.identity.ListOrganizations(ctx)
	if err != nil {
		return err
	}
	for _, identityOrg := range orgs {
		orgSlug := strings.TrimSpace(identityOrg.Slug)
		if orgSlug == "" {
			continue
		}
		streams, listErr := s.orgConfigs.ListStreams(ctx, orgSlug)
		if listErr != nil {
			return listErr
		}
		orgName := strings.TrimSpace(identityOrg.Name)
		if orgName == "" {
			orgName = orgSlug
		}
		for _, streamKey := range streams {
			streamKey = strings.TrimSpace(streamKey)
			if streamKey == "" {
				continue
			}
			scope := org.Scope{Org: orgSlug, Stream: streamKey}
			cfg, loadErr := s.loadOrgActiveConfig(ctx, scope)
			if loadErr != nil {
				if errors.Is(loadErr, org.ErrNotFound) {
					continue
				}
				return loadErr
			}
			if cfg.Stream == nil {
				continue
			}
			runtime := runtimeConfigFromOrgStream(cfg, orgSlug)
			runtime.Organizations = []WorkflowOrganization{{Slug: orgSlug, Name: orgName}}
			key := adminOrgCatalogKey(orgSlug, streamKey)
			card, buildErr := s.buildOrgPublicStreamCardView(ctx, orgSlug, nil, key, runtime)
			if buildErr != nil {
				return buildErr
			}
			card.Href = adminOrgStreamPath(orgSlug, streamKey)
			cardsByKey[key] = ManagedPublicStreamCardView{
				Key:  key,
				Card: card,
			}
			catalog[key] = runtime
			*accessibleKeys = append(*accessibleKeys, key)
		}
	}
	return nil
}

func (s *Server) buildOrgPublicStreamCardView(ctx context.Context, owningOrg string, roles []string, key string, cfg RuntimeConfig) (PublicStreamCardView, error) {
	view := PublicStreamCardView{
		Name:              cfg.Workflow.Name,
		Description:       normalizeOptionalText(cfg.Workflow.Description),
		Href:              streamPath(key) + "/",
		OrganizationCount: len(cfg.Organizations),
		Organizations:     publicStreamCardOrgViews(cfg.Organizations),
	}
	owningOrg = strings.TrimSpace(owningOrg)
	if owningOrg == "" || cfg.OrgStreamKey == "" || s.orgConfigs == nil {
		return view, nil
	}
	scope := org.Scope{Org: owningOrg, Stream: cfg.OrgStreamKey}
	orgCfg, err := s.loadOrgActiveConfig(ctx, scope)
	if err != nil || orgCfg.Stream == nil {
		return view, nil
	}
	view.StepCount = len(orgCfg.Stream.Steps)
	view.RoleCount = len(orgCfg.Roles)
	if s.orgDomains == nil {
		return view, nil
	}

	domain, err := s.orgDomains.GetOpen(ctx, scope)
	if errors.Is(err, org.ErrNotFound) {
		return view, nil
	}
	if err != nil {
		return PublicStreamCardView{}, err
	}
	for _, instance := range org.ListStreamInstances(orgCfg, domain, org.OperatorIdentity{Org: scope.Org, Roles: roles}) {
		view.InstanceCount++
		if instance.Status == org.StreamInstanceActive {
			view.ActiveCount++
		}
	}
	// A limit of 0 counts the closed instances without loading their records.
	_, closed, err := s.orgDomains.ListClosedJobInstances(ctx, scope, orgCfg.Stream.Instance.Job, 0, 0)
	if err != nil {
		return PublicStreamCardView{}, err
	}
	view.InstanceCount += closed
	view.AllCompleted = view.InstanceCount > 0 && view.ActiveCount == 0
	return view, nil
}

func publicStreamCardOrgViews(orgs []WorkflowOrganization) []PublicStreamCardOrgView {
	out := make([]PublicStreamCardOrgView, 0, len(orgs))
	for _, o := range orgs {
		name := strings.TrimSpace(o.Name)
		if name == "" {
			name = strings.TrimSpace(o.Slug)
		}
		if name == "" {
			continue
		}
		out = append(out, PublicStreamCardOrgView{
			Name:     name,
			Initials: organizationInitials(name),
		})
	}
	return out
}
