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
// Non-empty instance id loads Domain via ReadStreamInstanceDomain (open-or-owned,
// same seam as timeline); home Load (empty id) keeps domainSnapshot (Open only).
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

	streamInstanceID = strings.TrimSpace(streamInstanceID)
	var domain Domain
	var revision int64
	if streamInstanceID == "" {
		domain, revision, err = domainSnapshot(ctx, l.Domains, scope)
		if err != nil {
			return LoadResult{}, err
		}
	} else {
		// Revision before Domain: same lower-bound rule as domainSnapshot / timeline.
		revision, err = l.Domains.Revision(ctx, scope)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return LoadResult{}, err
		}
		domain, err = ReadStreamInstanceDomain(ctx, l.Domains, cfg, scope, streamInstanceID)
		if err != nil {
			return LoadResult{}, err
		}
	}

	var wl Worklist
	if streamInstanceID == "" {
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

// taskFormMount is Active Config + open Domain + plant day after ViewerMayMountTask.
// Shared by LoadTaskBundle and numbering Peek so the mount gate lives once.
type taskFormMount struct {
	Config OrgConfig
	Domain Domain
	Day    string
	Ref    ActionableTaskRef
}

// PeekTaskFormNumbering peeks `$next.<kind>` over draft for an already-gated mount.
// Numbering stays NumberingForTaskDraft (ADR-0021: peek only).
func PeekTaskFormNumbering(m taskFormMount, draft map[string]any) (map[string]int64, error) {
	return NumberingForTaskDraft(m.Config, m.Domain, m.Ref.JobID, m.Ref.TaskID, draft, m.Day)
}

func (l *DomainLoader) loadTaskBundle(
	ctx context.Context,
	scope Scope,
	op OperatorIdentity,
	jobID, taskID, jobInstanceID, streamInstanceID string,
) (*TaskFormBundle, error) {
	m, err := l.prepareTaskFormMount(ctx, scope, op, jobID, taskID, jobInstanceID, streamInstanceID)
	if err != nil {
		return nil, err
	}
	return BuildTaskFormBundle(m.Config, m.Domain, m.Ref)
}

// PeekTaskFormNumberingForStreamInstance peeks `$next.<kind>` over draft for a
// mountable Task (same prepareTaskFormMount gate as LoadTaskBundle). ADR-0021: peek only.
func (l *DomainLoader) PeekTaskFormNumberingForStreamInstance(
	ctx context.Context,
	scope Scope,
	op OperatorIdentity,
	jobID, taskID, jobInstanceID, streamInstanceID string,
	draft map[string]any,
) (map[string]int64, error) {
	m, err := l.prepareTaskFormMount(ctx, scope, op, jobID, taskID, jobInstanceID, streamInstanceID)
	if err != nil {
		return nil, err
	}
	return PeekTaskFormNumbering(m, draft)
}

// prepareTaskFormMount loads Active Config then gates open Domain + Worklist.
func (l *DomainLoader) prepareTaskFormMount(
	ctx context.Context,
	scope Scope,
	op OperatorIdentity,
	jobID, taskID, jobInstanceID, streamInstanceID string,
) (taskFormMount, error) {
	scope, jobID, taskID, jobInstanceID, err := normalizeTaskFormAddress(scope, jobID, taskID, jobInstanceID)
	if err != nil {
		return taskFormMount{}, err
	}
	if l.Domains == nil || l.Configs == nil {
		return taskFormMount{}, fmt.Errorf("org: stores required")
	}
	version, err := l.Configs.ActiveVersion(ctx, scope)
	if err != nil {
		return taskFormMount{}, err
	}
	cfg, err := l.Configs.Get(ctx, scope, version)
	if err != nil {
		return taskFormMount{}, err
	}
	return l.prepareTaskFormMountWithConfig(ctx, scope, op, cfg, jobID, taskID, jobInstanceID, streamInstanceID)
}

// prepareTaskFormMountWithConfig gates open Domain + Worklist using an already-resolved Config
// (HTTP gateTaskForm). Does not reload Active Config.
func (l *DomainLoader) prepareTaskFormMountWithConfig(
	ctx context.Context,
	scope Scope,
	op OperatorIdentity,
	cfg OrgConfig,
	jobID, taskID, jobInstanceID, streamInstanceID string,
) (taskFormMount, error) {
	scope, jobID, taskID, jobInstanceID, err := normalizeTaskFormAddress(scope, jobID, taskID, jobInstanceID)
	if err != nil {
		return taskFormMount{}, err
	}
	if l.Domains == nil {
		return taskFormMount{}, fmt.Errorf("org: stores required")
	}
	domain, err := l.Domains.GetOpen(ctx, scope)
	if err != nil {
		if !errors.Is(err, ErrNotFound) {
			return taskFormMount{}, err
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
		return taskFormMount{}, ErrTaskBundleForbidden
	}
	return taskFormMount{
		Config: cfg,
		Domain: domain,
		Day:    plantDay(cfg, time.Now()),
		Ref:    ref,
	}, nil
}

func normalizeTaskFormAddress(scope Scope, jobID, taskID, jobInstanceID string) (Scope, string, string, string, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return Scope{}, "", "", "", err
	}
	jobID = strings.TrimSpace(jobID)
	taskID = strings.TrimSpace(taskID)
	jobInstanceID = NormalizeJobInstanceID(jobInstanceID)
	if jobID == "" || taskID == "" {
		return Scope{}, "", "", "", fmt.Errorf("org: org, jobId, and taskId required")
	}
	return scope, jobID, taskID, jobInstanceID, nil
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
