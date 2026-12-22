package org

import (
	"context"
	"strings"
	"time"
)

// Membership rests on one id rule, authored in Config: the anchor kind's entity ids
// are the anchor Job instance ids (`intake.instanceId: $truck.id`), and an each
// Job's instanceId is the id of the member entity it runs on.

// memberStep is an each step resolved to the ref that ties its kind to the stream
// instance's entity.
type memberStep struct{ job, kind, via string }

type streamMembers struct {
	ev        *exprDomain
	steps     []StreamStep
	anchorJob string
	id        string
	stream    *streamBinding
	each      map[string]memberStep
}

// resolveStreamMembers builds Open Domain membership for one stream instance.
// Joins go through JoinVia-selected ref fields, reading fact values
// (idsByEntityFieldValue / refID) so membership agrees with $ / resolveRead on the
// same Domain. It does not consult Meta.Refs or LoadReferencing — that store path
// is for History and indexed reads across open/closed Domains (dual path, ADR-0022).
func resolveStreamMembers(cfg OrgConfig, ev *exprDomain, streamInstanceID string) *streamMembers {
	m := &streamMembers{ev: ev, id: streamInstanceID, stream: streamBindingFrom(cfg, streamInstanceID)}
	if cfg.Stream != nil {
		m.steps = cfg.Stream.Steps
		m.anchorJob = cfg.Stream.Instance.Job
		m.each = memberSteps(cfg)
	}
	return m
}

// memberSteps resolves each each step by Job; the first step for a Job wins, and a
// step whose ref does not resolve has no members.
func memberSteps(cfg OrgConfig) map[string]memberStep {
	var out map[string]memberStep
	for _, step := range cfg.Stream.Steps {
		if _, seen := out[step.Job]; seen || step.Each == nil {
			continue
		}
		via, err := cfg.Domain.JoinVia(strings.TrimSpace(step.Each.Kind), cfg.Stream.Instance.Entity, step.Each.Via)
		if err != nil {
			continue
		}
		if out == nil {
			out = map[string]memberStep{}
		}
		out[step.Job] = memberStep{job: step.Job, kind: strings.TrimSpace(step.Each.Kind), via: via}
	}
	return out
}

func jobInstanceByID(instances []JobInstance, id string) (JobInstance, bool) {
	for _, inst := range instances {
		if inst.ID == id {
			return inst, true
		}
	}
	return JobInstance{}, false
}

// closed: a closed stream instance takes no more work, however much of it was done (ADR-0020).
// An Open Domain read after the close has no anchor record at all, which counts the same.
func (m *streamMembers) closed() bool {
	if m.id == "" || m.anchorJob == "" {
		return false
	}
	anchor, ok := jobInstanceByID(m.ev.jobInstancesFor(m.anchorJob), m.id)
	return !ok || anchor.Closing.Closed()
}

// has reports whether a Job instance is in the filtered view of this stream instance (§3
// membership, ADR-0022): the anchor matches only its own id; an each-step Job's instance is a member
// when its entity's JoinVia ref fact equals this instance (refID on facts — point
// check, not the inverted index, not Meta.Refs). The first each step for the Job decides.
func (m *streamMembers) has(jobID, jobInstanceID string) bool {
	if m.id == "" || jobID == "" || jobInstanceID == "" {
		return false
	}
	if jobID == m.anchorJob {
		return jobInstanceID == m.id
	}
	ms, ok := m.each[jobID]
	return ok && refID(m.ev.Entities[ms.kind][jobInstanceID], ms.via) == m.id
}

// eachIDs are the ids of the entities referencing this instance, sorted. Field from
// JoinVia; list from idsByEntityFieldValue (facts). A step whose ref does not
// resolve has no members.
func (m *streamMembers) eachIDs(step StreamStep) []string {
	ms, ok := m.each[step.Job]
	if !ok {
		return nil
	}
	return m.ev.idsByEntityFieldValue(ms.kind, ms.via, m.id)
}

func streamBindingFrom(cfg OrgConfig, streamInstanceID string) *streamBinding {
	if cfg.Stream == nil {
		return nil
	}
	key := cfg.Stream.Key
	if key == "" {
		return nil
	}
	return &streamBinding{Key: key, ID: streamInstanceID}
}

// ResolveStreamInstanceID returns the Org stream instance that owns jobInstanceID,
// or "" when unbound (Play / unknown). Anchor Job instances are themselves; each
// rows reverse-lookup via membership.
func ResolveStreamInstanceID(cfg OrgConfig, domain Domain, jobID, jobInstanceID string) string {
	if id, settled := streamInstanceWithoutDomain(cfg, jobID, jobInstanceID); settled {
		return id
	}
	return resolveStreamInstanceIDWith(cfg, configExprDomain(cfg, domain, time.Now()), jobID, jobInstanceID)
}

// resolveStreamInstanceIDWith is ResolveStreamInstanceID over a caller-built ev, so
// a Commit resolves with its own clock and one binding.
func resolveStreamInstanceIDWith(cfg OrgConfig, ev *exprDomain, jobID, jobInstanceID string) string {
	if id, settled := streamInstanceWithoutDomain(cfg, jobID, jobInstanceID); settled {
		return id
	}
	ms, ok := memberSteps(cfg)[jobID]
	if !ok {
		return ""
	}
	owner := refID(ev.Entities[ms.kind][jobInstanceID], ms.via)
	if owner == "" || !ev.hasJobInstance(cfg.Stream.Instance.Job, owner) {
		return ""
	}
	return owner
}

// streamInstanceWithoutDomain settles the cases that need no Domain: no stream,
// an anchor (its own instance), or an each row with no id yet.
func streamInstanceWithoutDomain(cfg OrgConfig, jobID, jobInstanceID string) (id string, settled bool) {
	switch {
	case cfg.Stream == nil || jobID == "":
		return "", true
	case jobID == cfg.Stream.Instance.Job:
		return jobInstanceID, true
	case jobInstanceID == "":
		return "", true
	}
	return "", false
}

// EffectiveStreamInstanceID prefers ResolveStreamInstanceID; when unbound (e.g.
// provisional each-step start with empty jobInstanceID), falls back to the
// explicit stream instance from HTTP / Load.
func EffectiveStreamInstanceID(cfg OrgConfig, domain Domain, jobID, jobInstanceID, explicitStreamInstanceID string) string {
	if id := ResolveStreamInstanceID(cfg, domain, jobID, jobInstanceID); id != "" {
		return id
	}
	return strings.TrimSpace(explicitStreamInstanceID)
}

// StreamInstanceExists reports whether instanceID is an anchor Job instance for the stream.
func StreamInstanceExists(cfg OrgConfig, domain Domain, instanceID string) bool {
	if cfg.Stream == nil || instanceID == "" {
		return false
	}
	anchor := cfg.Stream.Instance.Job
	for _, inst := range domain.JobInstances {
		if inst.JobID == anchor && inst.ID == instanceID {
			return true
		}
	}
	return false
}

// ReadStreamInstanceDomain returns the Domain a projection of one Org stream
// instance reads: the Open Domain while the instance is open, else the records it
// closed with (ADR-0020). ErrNotFound when no such instance exists.
func ReadStreamInstanceDomain(ctx context.Context, domains OpenDomainStore, cfg OrgConfig, scope Scope, instanceID string) (Domain, error) {
	open, err := domains.GetOpen(ctx, scope)
	if err != nil {
		return EmptyDomain(), err
	}
	if StreamInstanceExists(cfg, open, instanceID) {
		return open, nil
	}
	closed, err := domains.GetInstance(ctx, scope, instanceID)
	if err != nil {
		return EmptyDomain(), err
	}
	if !StreamInstanceExists(cfg, closed, instanceID) {
		return EmptyDomain(), ErrNotFound
	}
	return closed, nil
}

// IsAnchorStartTask reports whether jobID/taskID is the anchor Job's first Task (Play).
func IsAnchorStartTask(cfg OrgConfig, jobID, taskID string) bool {
	if cfg.Stream == nil || jobID == "" || taskID == "" {
		return false
	}
	if jobID != cfg.Stream.Instance.Job {
		return false
	}
	jobVal, ok := cfg.Jobs.Get(jobID)
	if !ok {
		return false
	}
	job, ok := AsJob(jobVal)
	if !ok {
		return false
	}
	ordered := OrderedTaskIDs(job.Tasks)
	return len(ordered) > 0 && ordered[0] == taskID
}
