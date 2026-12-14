package org

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// LoadResult is the SPA hydrate for an org: viewer-scoped Worklist + Active
// Config version metadata (+ OperatorIdentity roles for the todo vs active split).
// Full Domain / Org Config stay server-side (json:"-" for Go callers); they are
// not on the wire. ADR-0006: home Load omits bulk Task form bundles — Task
// routes fetch via LoadTaskBundle; Commit returns next + nextTaskFormBundle when advancing.
type LoadResult struct {
	Org                 string `json:"org"`
	ActiveConfigVersion string `json:"activeConfigVersion"`
	ConfigID            string `json:"configId"`
	// Viewer OperatorIdentity projection for SPA chrome ($operator) — not Cerbos.
	UserID      string `json:"userId"`
	DisplayName string `json:"displayName"`
	// Roles are the caller's Config role slugs (OperatorIdentity; not Cerbos).
	Roles []string `json:"roles"`
	// RoleBadges are RoleDefs meta for Roles (SPA topbar chips; same as timeline pills).
	RoleBadges []TimelineRoleBadgeDTO `json:"roleBadges,omitempty"`
	// Revision is the Domain revision this Load reflects (lower bound).
	Revision int64     `json:"revision"`
	Domain   Domain    `json:"-"`
	Config   OrgConfig `json:"-"`
	Worklist Worklist  `json:"worklist"`
	// Empty on home Load (ADR-0006). Kept on the wire as [] for stable JSON shape.
	TaskFormBundles []*TaskFormBundle `json:"taskFormBundles"`
}

// ErrTaskBundleForbidden is returned when the viewer is denied board-scope Task
// form mount (Worklist / ViewerMayMountTask; not Cerbos).
var ErrTaskBundleForbidden = errors.New("org: task form bundle forbidden")

// DomainLoader hydrates Domain + Active Org Config for an org.
type DomainLoader struct {
	Domains DomainStore
	Configs ConfigStore
	// LinkStore supplies post-Commit links for TaskRecapTable rows. Nil → cells only.
	LinkStore LinkStore
}

// Load returns the stream Domain (empty when none stored) and the Active Config
// version document, projecting the unfiltered Worklist. Prefer LoadForStreamInstance
// when an Org stream instance id is known (§5).
func (l *DomainLoader) Load(ctx context.Context, scope Scope, op OperatorIdentity) (LoadResult, error) {
	return l.LoadForStreamInstance(ctx, scope, op, "")
}

// LoadForStreamInstance is Load with Worklist filtered to streamInstanceID when non-empty.
func (l *DomainLoader) LoadForStreamInstance(ctx context.Context, scope Scope, op OperatorIdentity, streamInstanceID string) (LoadResult, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return LoadResult{}, err
	}
	if l.Domains == nil || l.Configs == nil {
		return LoadResult{}, fmt.Errorf("org: stores required")
	}

	version, err := l.Configs.ActiveVersion(ctx, scope)
	if err != nil {
		return LoadResult{}, err
	}
	cfg, err := l.Configs.Get(ctx, scope, version)
	if err != nil {
		return LoadResult{}, err
	}

	domain, revision, err := domainSnapshot(ctx, l.Domains, scope)
	if err != nil {
		return LoadResult{}, err
	}

	var wl Worklist
	if strings.TrimSpace(streamInstanceID) == "" {
		wl = projectWorklistUnfiltered(cfg, domain, op)
	} else {
		wl = ProjectWorklist(cfg, domain, op, streamInstanceID)
	}
	displayName := strings.TrimSpace(op.DisplayName)
	if displayName == "" {
		displayName = strings.TrimSpace(op.UserID)
	}
	roles := append([]string(nil), op.Roles...)
	return LoadResult{
		Org:                 scope.Org,
		ActiveConfigVersion: version,
		ConfigID:            cfg.ID,
		UserID:              strings.TrimSpace(op.UserID),
		DisplayName:         displayName,
		Roles:               roles,
		RoleBadges:          roleBadgesForSlugs(cfg, roles),
		Revision:            revision,
		Domain:              domain,
		Config:              cfg,
		Worklist:            wl,
		TaskFormBundles:     []*TaskFormBundle{},
	}, nil
}

// domainSnapshot reads the revision before the Domain, so the reported revision
// is never newer than the data returned. A stale report costs the client one extra
// refresh; the opposite order could hide a write.
func domainSnapshot(ctx context.Context, domains DomainStore, scope Scope) (Domain, int64, error) {
	revision, err := domains.Revision(ctx, scope)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return Domain{}, 0, err
	}
	domain, err := domains.GetOpen(ctx, scope)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			return Domain{}, 0, err
		}
		domain = EmptyDomain()
	}
	return domain, revision, nil
}

// LoadTaskBundle returns one Task form bundle for jobId+taskId+jobInstanceId
// (empty or "new" = provisional start or upcoming schema preview).
// Denied when outside viewer Worklist / ViewerMayMountTask scope.
func (l *DomainLoader) LoadTaskBundle(
	ctx context.Context,
	scope Scope,
	op OperatorIdentity,
	jobID, taskID, jobInstanceID string,
) (*TaskFormBundle, error) {
	return l.LoadTaskBundleForStreamInstance(ctx, scope, op, jobID, taskID, jobInstanceID, "")
}

// LoadTaskBundleForStreamInstance is LoadTaskBundle with Worklist filtered to streamInstanceID when set.
func (l *DomainLoader) LoadTaskBundleForStreamInstance(
	ctx context.Context,
	scope Scope,
	op OperatorIdentity,
	jobID, taskID, jobInstanceID, streamInstanceID string,
) (*TaskFormBundle, error) {
	return l.loadTaskBundle(ctx, scope, op, jobID, taskID, jobInstanceID, streamInstanceID)
}

// LoadTaskBundleForBootPreview returns locked schema/chrome for SPA /preview
// (no stream instance, no ViewerMayMountTask — blueprint only). Chrome is
// paint-ready via ChromeForBootPreview; live LoadTaskBundle does not share that path.
func (l *DomainLoader) LoadTaskBundleForBootPreview(
	ctx context.Context,
	scope Scope,
	op OperatorIdentity,
	jobID, taskID, jobInstanceID string,
) (*TaskFormBundle, error) {
	bundle, cfg, err := l.loadBootPreviewTaskBundle(ctx, scope, jobID, taskID)
	if err != nil {
		return nil, err
	}
	bundle.Chrome = ChromeForBootPreview(
		bundle.Chrome,
		EmptyDomain(),
		op,
		plantDay(cfg, time.Now()),
	)
	return bundle, nil
}

func (l *DomainLoader) loadBootPreviewTaskBundle(
	ctx context.Context,
	scope Scope,
	jobID, taskID string,
) (*TaskFormBundle, OrgConfig, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return nil, OrgConfig{}, err
	}
	jobID = strings.TrimSpace(jobID)
	taskID = strings.TrimSpace(taskID)
	if jobID == "" || taskID == "" {
		return nil, OrgConfig{}, fmt.Errorf("org: org, jobId, and taskId required")
	}
	if l.Domains == nil || l.Configs == nil {
		return nil, OrgConfig{}, fmt.Errorf("org: stores required")
	}

	version, err := l.Configs.ActiveVersion(ctx, scope)
	if err != nil {
		return nil, OrgConfig{}, err
	}
	cfg, err := l.Configs.Get(ctx, scope, version)
	if err != nil {
		return nil, OrgConfig{}, err
	}

	// Blueprint schema: empty subject, no stream membership / act-now gate.
	ref := ActionableTaskRef{JobID: jobID, TaskID: taskID}
	bundle, err := BuildTaskFormBundle(cfg, EmptyDomain(), ref)
	return bundle, cfg, err
}

func (l *DomainLoader) loadTaskBundle(
	ctx context.Context,
	scope Scope,
	op OperatorIdentity,
	jobID, taskID, jobInstanceID, streamInstanceID string,
) (*TaskFormBundle, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return nil, err
	}
	jobID = strings.TrimSpace(jobID)
	taskID = strings.TrimSpace(taskID)
	jobInstanceID = NormalizeJobInstanceID(jobInstanceID)
	if jobID == "" || taskID == "" {
		return nil, fmt.Errorf("org: org, jobId, and taskId required")
	}
	if l.Domains == nil || l.Configs == nil {
		return nil, fmt.Errorf("org: stores required")
	}

	version, err := l.Configs.ActiveVersion(ctx, scope)
	if err != nil {
		return nil, err
	}
	cfg, err := l.Configs.Get(ctx, scope, version)
	if err != nil {
		return nil, err
	}

	domain, err := l.Domains.GetOpen(ctx, scope)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			return nil, err
		}
		domain = EmptyDomain()
	}

	ref := ActionableTaskRef{
		JobID:            jobID,
		TaskID:           taskID,
		JobInstanceID:    jobInstanceID,
		StreamInstanceID: strings.TrimSpace(streamInstanceID),
	}
	var wl Worklist
	if ref.StreamInstanceID == "" {
		wl = projectWorklistUnfiltered(cfg, domain, op)
	} else {
		wl = ProjectWorklist(cfg, domain, op, ref.StreamInstanceID)
	}
	if !ViewerMayMountTask(cfg, wl, ref, op.Roles) {
		return nil, ErrTaskBundleForbidden
	}
	return BuildTaskFormBundle(cfg, domain, ref)
}

// PeekTaskFormNumberingForStreamInstance peeks `$next.<kind>` over draft for a
// mountable Task (same ViewerMayMountTask gate as LoadTaskBundle). ADR-0021: peek only.
func (l *DomainLoader) PeekTaskFormNumberingForStreamInstance(
	ctx context.Context,
	scope Scope,
	op OperatorIdentity,
	jobID, taskID, jobInstanceID, streamInstanceID string,
	draft map[string]any,
) (map[string]int64, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return nil, err
	}
	jobID = strings.TrimSpace(jobID)
	taskID = strings.TrimSpace(taskID)
	jobInstanceID = NormalizeJobInstanceID(jobInstanceID)
	if jobID == "" || taskID == "" {
		return nil, fmt.Errorf("org: org, jobId, and taskId required")
	}
	if l.Domains == nil || l.Configs == nil {
		return nil, fmt.Errorf("org: stores required")
	}

	version, err := l.Configs.ActiveVersion(ctx, scope)
	if err != nil {
		return nil, err
	}
	cfg, err := l.Configs.Get(ctx, scope, version)
	if err != nil {
		return nil, err
	}

	domain, err := l.Domains.GetOpen(ctx, scope)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			return nil, err
		}
		domain = EmptyDomain()
	}

	ref := ActionableTaskRef{
		JobID:            jobID,
		TaskID:           taskID,
		JobInstanceID:    jobInstanceID,
		StreamInstanceID: strings.TrimSpace(streamInstanceID),
	}
	var wl Worklist
	if ref.StreamInstanceID == "" {
		wl = projectWorklistUnfiltered(cfg, domain, op)
	} else {
		wl = ProjectWorklist(cfg, domain, op, ref.StreamInstanceID)
	}
	if !ViewerMayMountTask(cfg, wl, ref, op.Roles) {
		return nil, ErrTaskBundleForbidden
	}
	return NumberingForTaskDraft(cfg, domain, jobID, taskID, draft, plantDay(cfg, time.Now()))
}

// PeekTaskFormNumberingForBootPreview peeks `$next.<kind>` over draft for SPA
// /preview blueprint forms (empty Domain; no ViewerMayMountTask).
func (l *DomainLoader) PeekTaskFormNumberingForBootPreview(
	ctx context.Context,
	scope Scope,
	jobID, taskID string,
	draft map[string]any,
) (map[string]int64, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return nil, err
	}
	jobID = strings.TrimSpace(jobID)
	taskID = strings.TrimSpace(taskID)
	if jobID == "" || taskID == "" {
		return nil, fmt.Errorf("org: org, jobId, and taskId required")
	}
	if l.Configs == nil {
		return nil, fmt.Errorf("org: stores required")
	}
	version, err := l.Configs.ActiveVersion(ctx, scope)
	if err != nil {
		return nil, err
	}
	cfg, err := l.Configs.Get(ctx, scope, version)
	if err != nil {
		return nil, err
	}
	return NumberingForTaskDraft(cfg, EmptyDomain(), jobID, taskID, draft, plantDay(cfg, time.Now()))
}
