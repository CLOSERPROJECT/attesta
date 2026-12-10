package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

const (
	workflowKindOrg     = "org"
	orgCatalogKeyPrefix = "org-"
)

func orgCatalogKey(streamKey string) string {
	return orgCatalogKeyPrefix + strings.TrimSpace(streamKey)
}

// platformOrgCatalogKey uniquely identifies an Org stream in the platform-admin catalog.
func platformOrgCatalogKey(orgSlug, streamKey string) string {
	return orgCatalogKeyPrefix + strings.TrimSpace(orgSlug) + "--" + strings.TrimSpace(streamKey)
}

// parsePlatformOrgCatalogKey splits org-{orgSlug}--{streamKey} (platform-admin catalog form).
func parsePlatformOrgCatalogKey(key string) (orgSlug, streamKey string, ok bool) {
	key = strings.TrimSpace(key)
	if !strings.HasPrefix(key, orgCatalogKeyPrefix) {
		return "", "", false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(key, orgCatalogKeyPrefix))
	orgSlug, streamKey, found := strings.Cut(rest, "--")
	orgSlug = strings.TrimSpace(orgSlug)
	streamKey = strings.TrimSpace(streamKey)
	if !found || orgSlug == "" || streamKey == "" ||
		strings.Contains(orgSlug, "/") || strings.Contains(streamKey, "/") ||
		strings.Contains(orgSlug, "--") || strings.Contains(streamKey, "--") {
		return "", "", false
	}
	return orgSlug, streamKey, true
}

func parseOrgCatalogKey(key string) (streamKey string, ok bool) {
	key = strings.TrimSpace(key)
	if !strings.HasPrefix(key, orgCatalogKeyPrefix) {
		return "", false
	}
	if _, _, isPlatform := parsePlatformOrgCatalogKey(key); isPlatform {
		return "", false
	}
	streamKey = strings.TrimSpace(strings.TrimPrefix(key, orgCatalogKeyPrefix))
	if streamKey == "" || strings.Contains(streamKey, "/") || strings.Contains(streamKey, "--") {
		return "", false
	}
	return streamKey, true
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

func (s *Server) orgRuntimeConfigForScope(ctx context.Context, user *AccountUser, orgSlug, streamKey, catalogKey string) (RuntimeConfig, error) {
	catalogKey = strings.TrimSpace(catalogKey)
	if catalogKey == "" {
		catalogKey = orgCatalogKey(streamKey)
	}
	if user == nil {
		return RuntimeConfig{}, fmt.Errorf("workflow %q not found", catalogKey)
	}
	orgSlug = strings.TrimSpace(orgSlug)
	streamKey = strings.TrimSpace(streamKey)
	if orgSlug == "" || streamKey == "" {
		return RuntimeConfig{}, fmt.Errorf("workflow %q not found", catalogKey)
	}
	if !user.IsPlatformAdmin {
		userOrg := strings.TrimSpace(user.OrgSlug)
		if userOrg == "" || userOrg != orgSlug {
			return RuntimeConfig{}, fmt.Errorf("workflow %q not found", catalogKey)
		}
	}
	scope := org.Scope{Org: orgSlug, Stream: streamKey}
	cfg, err := s.loadOrgActiveConfig(ctx, scope)
	if err != nil {
		if errors.Is(err, org.ErrNotFound) {
			return RuntimeConfig{}, fmt.Errorf("workflow %q not found", catalogKey)
		}
		return RuntimeConfig{}, err
	}
	if cfg.Stream == nil || strings.TrimSpace(cfg.Stream.Key) != streamKey {
		return RuntimeConfig{}, fmt.Errorf("workflow %q not found", catalogKey)
	}
	return runtimeConfigFromOrgStream(cfg, orgSlug), nil
}

// orgRuntimeConfigForUser loads Active Config for an affiliated (short) org-{stream} key.
// Platform admins must use platformOrgCatalogKey form instead.
func (s *Server) orgRuntimeConfigForUser(ctx context.Context, user *AccountUser, streamKey string) (RuntimeConfig, error) {
	if user == nil {
		return RuntimeConfig{}, fmt.Errorf("workflow %q not found", orgCatalogKey(streamKey))
	}
	orgSlug := strings.TrimSpace(user.OrgSlug)
	if orgSlug == "" || user.IsPlatformAdmin {
		return RuntimeConfig{}, fmt.Errorf("workflow %q not found", orgCatalogKey(streamKey))
	}
	return s.orgRuntimeConfigForScope(ctx, user, orgSlug, streamKey, orgCatalogKey(streamKey))
}

func (s *Server) resolveWorkflowForUser(ctx context.Context, key string, user *AccountUser) (RuntimeConfig, error) {
	if orgSlug, streamKey, ok := parsePlatformOrgCatalogKey(key); ok {
		return s.orgRuntimeConfigForScope(ctx, user, orgSlug, streamKey, key)
	}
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
			return nil, loadErr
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

func owningOrgSlug(user *AccountUser, cfg RuntimeConfig) string {
	if user != nil {
		if orgSlug := strings.TrimSpace(user.OrgSlug); orgSlug != "" {
			return orgSlug
		}
	}
	if len(cfg.Organizations) > 0 {
		return strings.TrimSpace(cfg.Organizations[0].Slug)
	}
	return ""
}

func (s *Server) buildOrgPublicStreamCardView(ctx context.Context, user *AccountUser, key string, cfg RuntimeConfig) (PublicStreamCardView, error) {
	instanceCount := 0
	activeCount := 0
	orgSlug := owningOrgSlug(user, cfg)
	if orgSlug != "" && s.orgConfigs != nil && s.orgDomains != nil {
		scope := org.Scope{Org: orgSlug, Stream: cfg.OrgStreamKey}
		orgCfg, err := s.loadOrgActiveConfig(ctx, scope)
		if err == nil {
			domain, domainErr := s.orgDomains.Get(ctx, scope)
			if domainErr != nil && !errors.Is(domainErr, org.ErrNotFound) {
				return PublicStreamCardView{}, domainErr
			}
			if errors.Is(domainErr, org.ErrNotFound) {
				domain = org.EmptyDomain()
			}
			var roles []string
			if user != nil {
				roles = append([]string(nil), user.RoleSlugs...)
			}
			op := org.OperatorIdentity{
				Org:   scope.Org,
				Roles: roles,
			}
			summaries := org.ListStreamInstances(orgCfg, domain, op)
			instanceCount = len(summaries)
			for _, sum := range summaries {
				if sum.Status == org.StreamInstanceActive {
					activeCount++
				}
			}
		}
	}
	stepCount := 0
	if cfg.OrgStreamKey != "" && orgSlug != "" {
		if orgCfg, err := s.loadOrgActiveConfig(ctx, org.Scope{Org: orgSlug, Stream: cfg.OrgStreamKey}); err == nil && orgCfg.Stream != nil {
			stepCount = len(orgCfg.Stream.Steps)
		}
	}
	return PublicStreamCardView{
		Name:              cfg.Workflow.Name,
		Description:       normalizeOptionalText(cfg.Workflow.Description),
		Href:              streamPath(key) + "/",
		InstanceCount:     instanceCount,
		ActiveCount:       activeCount,
		AllCompleted:      instanceCount > 0 && activeCount == 0,
		StepCount:         stepCount,
		OrganizationCount: len(cfg.Organizations),
		Organizations:     publicStreamCardOrgViews(cfg.Organizations),
	}, nil
}

// appendPlatformOrgStreams adds Org-backed streams from every organization to the
// platform-admin catalog. Cards link to the stream dashboard; Formata manage actions stay off.
func (s *Server) appendPlatformOrgStreams(ctx context.Context, catalog map[string]RuntimeConfig, cardsByKey map[string]ManagedPublicStreamCardView, accessibleKeys []string) ([]string, error) {
	if s == nil || s.identity == nil || catalog == nil || cardsByKey == nil {
		return accessibleKeys, nil
	}
	s.ensureOrgStores()
	if s.orgConfigs == nil {
		return accessibleKeys, nil
	}
	orgs, err := s.identity.ListOrganizations(ctx)
	if err != nil {
		return accessibleKeys, err
	}
	type orgEntry struct {
		key  string
		cfg  RuntimeConfig
		card ManagedPublicStreamCardView
	}
	var entries []orgEntry
	for _, o := range orgs {
		orgSlug := strings.TrimSpace(o.Slug)
		if orgSlug == "" {
			continue
		}
		streams, listErr := s.orgConfigs.ListStreams(ctx, orgSlug)
		if listErr != nil {
			return accessibleKeys, listErr
		}
		for _, streamKey := range streams {
			scope := org.Scope{Org: orgSlug, Stream: streamKey}
			cfg, loadErr := s.loadOrgActiveConfig(ctx, scope)
			if loadErr != nil {
				if errors.Is(loadErr, org.ErrNotFound) {
					continue
				}
				return accessibleKeys, loadErr
			}
			if cfg.Stream == nil {
				continue
			}
			rt := runtimeConfigFromOrgStream(cfg, orgSlug)
			if name := strings.TrimSpace(o.Name); name != "" && len(rt.Organizations) > 0 {
				rt.Organizations[0].Name = name
			}
			key := platformOrgCatalogKey(orgSlug, streamKey)
			card, buildErr := s.buildOrgPublicStreamCardView(ctx, &AccountUser{OrgSlug: orgSlug}, key, rt)
			if buildErr != nil {
				return accessibleKeys, buildErr
			}
			entries = append(entries, orgEntry{
				key: key,
				cfg: rt,
				card: ManagedPublicStreamCardView{
					Key:  key,
					Card: card,
				},
			})
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].key < entries[j].key })
	for _, entry := range entries {
		catalog[entry.key] = entry.cfg
		cardsByKey[entry.key] = entry.card
		accessibleKeys = append(accessibleKeys, entry.key)
	}
	return accessibleKeys, nil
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

func orgStreamInstanceCards(cfg org.OrgConfig, domain org.Domain, op org.OperatorIdentity, workflowKey string) []StreamInstanceCard {
	summaries := org.ListStreamInstances(cfg, domain, op)
	out := make([]StreamInstanceCard, 0, len(summaries))
	for _, sum := range summaries {
		done, total := 0, 0
		for _, step := range sum.Steps {
			done += step.Done
			total += step.Total
		}
		percent := 0
		if total > 0 {
			percent = int(float64(done) / float64(total) * 100)
		}
		createdAt, createdAtISO := "", ""
		var createdAtTime time.Time
		if ts := strings.TrimSpace(sum.CreatedAt); ts != "" {
			if parsed, err := time.Parse(time.RFC3339, ts); err == nil {
				createdAtTime = parsed
				createdAt = humanReadableTraceabilityTime(parsed)
				createdAtISO = rfc3339UTC(parsed)
			} else {
				createdAt = ts
				createdAtISO = ts
			}
		}
		status := sum.Status
		if status == "" {
			status = processStatusActive
		}
		out = append(out, StreamInstanceCard{
			ID:            sum.ID,
			Name:          strings.TrimSpace(sum.Label),
			Status:        status,
			StatusLabel:   processStatusLabel(status),
			DetailHref:    streamInstancePath(workflowKey, sum.ID),
			CreatedAt:     createdAt,
			CreatedAtISO:  createdAtISO,
			CreatedAtTime: createdAtTime,
			DoneSubsteps:  done,
			TotalSubsteps: total,
			Percent:       percent,
		})
	}
	return out
}
