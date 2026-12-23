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
	Domains OpenDomainStore
	Configs ConfigStore
	// LinkStore supplies post-Commit links for TaskRecapTable rows. Nil → cells only.
	LinkStore LinkStore
	// DPPs resolves Passport inputs for the Lock form's snapshot preview.
	DPPs DPPStore
	// Files says which files of that preview exist.
	Files FileStore
	// MaxFileBytes is told to the forms; TaskCommitter enforces it.
	MaxFileBytes int64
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
	cfg, err := LoadActiveConfig(ctx, l.Configs, scope)
	if err != nil {
		return LoadResult{}, err
	}
	return l.loadWithConfig(ctx, scope, op, cfg, streamInstanceID)
}

// loadWithConfig is LoadForStreamInstance for a caller that already has the
// Active Config of a normalized scope.
func (l *DomainLoader) loadWithConfig(ctx context.Context, scope Scope, op OperatorIdentity, cfg OrgConfig, streamInstanceID string) (LoadResult, error) {
	if l.Domains == nil {
		return LoadResult{}, fmt.Errorf("org: stores required")
	}
	var err error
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
		ActiveConfigVersion: cfg.Version,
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
func domainSnapshot(ctx context.Context, domains OpenDomainStore, scope Scope) (Domain, int64, error) {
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
	jobID, taskID, jobInstanceID, locale string,
) (*TaskFormBundle, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return nil, err
	}
	if l.Domains == nil || l.Configs == nil {
		return nil, fmt.Errorf("org: stores required")
	}
	cfg, err := LoadActiveConfig(ctx, l.Configs, scope)
	if err != nil {
		return nil, err
	}
	return bootPreviewTaskBundle(cfg, op, jobID, taskID, locale)
}

func bootPreviewTaskBundle(cfg OrgConfig, op OperatorIdentity, jobID, taskID, locale string) (*TaskFormBundle, error) {
	jobID = strings.TrimSpace(jobID)
	taskID = strings.TrimSpace(taskID)
	if jobID == "" || taskID == "" {
		return nil, fmt.Errorf("org: org, jobId, and taskId required")
	}
	// Blueprint schema: empty subject, no stream membership / act-now gate.
	ref := ActionableTaskRef{JobID: jobID, TaskID: taskID}
	bundle, err := BuildTaskFormBundle(cfg, EmptyDomain(), ref, locale)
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

// taskFormMount is Active Config + open Domain + plant day after ViewerMayMountTask.
// Shared by LoadTaskBundle and numbering Peek so the mount gate lives once.
type taskFormMount struct {
	Config OrgConfig
	Domain Domain
	Day    string
	Ref    ActionableTaskRef
	Roles  []string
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
	return l.buildTaskFormBundle(ctx, m, "")
}

func (l *DomainLoader) buildTaskFormBundle(ctx context.Context, m taskFormMount, locale string) (*TaskFormBundle, error) {
	return BuildTaskFormBundleWith(ctx, m.Config, m.Domain, m.Ref, locale, BundleDeps{Passports: l.DPPs, Files: l.Files, MaxFileBytes: l.MaxFileBytes, ReaderRoles: m.Roles})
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
	cfg, err := LoadActiveConfig(ctx, l.Configs, scope)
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
	wl := mountWorklist(cfg, domain, op, ref.StreamInstanceID)
	if !ViewerMayMountTask(cfg, wl, ref, op.Roles) {
		return taskFormMount{}, ErrTaskBundleForbidden
	}
	return taskFormMount{
		Config: cfg,
		Domain: domain,
		Day:    plantDay(cfg, time.Now()),
		Ref:    ref,
		Roles:  op.Roles,
	}, nil
}

// mountWorklist is the board ViewerMayMountTask judges a Task form against.
func mountWorklist(cfg OrgConfig, domain Domain, op OperatorIdentity, streamInstanceID string) Worklist {
	if streamInstanceID == "" {
		return projectWorklistUnfiltered(cfg, domain, op)
	}
	return ProjectWorklist(cfg, domain, op, streamInstanceID)
}

// taskFormInstance is the stream instance whose board judges a Task form opened from focus:
// "" is Play's board, which every start belongs to. ok is false when the form needs an
// instance and focus names none.
func taskFormInstance(cfg OrgConfig, focus TimelineFocus, jobID, taskID, jobInstanceID string) (streamInstanceID string, ok bool) {
	if IsAnchorStartTask(cfg, jobID, taskID) && NormalizeJobInstanceID(jobInstanceID) == "" {
		return "", true
	}
	return focus.InstanceID()
}

// taskFormServed is whether GET task-form serves the form at this address. board is asked
// for the Worklist of a stream instance, or of Play for "".
func taskFormServed(cfg OrgConfig, op OperatorIdentity, focus TimelineFocus, board func(streamInstanceID string) Worklist, jobID, taskID, jobInstanceID string) bool {
	if focus.IsBootPreview() {
		return true
	}
	id, ok := taskFormInstance(cfg, focus, jobID, taskID, jobInstanceID)
	return ok && ViewerMayMountTask(cfg, board(id), ActionableTaskRef{
		JobID: jobID, TaskID: taskID, JobInstanceID: jobInstanceID, StreamInstanceID: id,
	}, op.Roles)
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
