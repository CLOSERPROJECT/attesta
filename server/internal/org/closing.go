package org

import (
	"fmt"
	"time"
)

// close is the step of a Commit between its write and its Passport (ADR-0020): it closes the
// carried entities the write patched whose openWhile ended, then the Org stream instance the write
// finished, or that the Task declares ended. before is the Domain the Commit started from.
// Membership is evaluated once, here.
func (t taskCommit) close(before Domain, applied appliedCommit) (appliedCommit, error) {
	next, err := closeCarriedEntities(t.cfg, applied.Domain, touchedSince(applied.Domain, before), t.at)
	if err != nil {
		return appliedCommit{}, err
	}
	if applied.Outcome, err = t.declaredOutcome(applied); err != nil {
		return appliedCommit{}, err
	}
	ev := t.on(next)
	if streamID := resolveStreamInstanceIDWith(t.cfg, ev, applied.JobID, applied.JobInstanceID); streamID != "" {
		members := resolveStreamMembers(t.cfg, ev, streamID)
		finished := func(jobID, id string) bool { return jobInstanceFinished(t.cfg, ev, jobID, id) }
		if !applied.Outcome.isZero() || streamInstanceFinished(members, finished) {
			if next, err = closeInstance(t.cfg, next, members, t.at, applied.Outcome); err != nil {
				return appliedCommit{}, err
			}
		}
	}
	applied.Domain = next
	return applied, nil
}

// touchedSince lists the entities the Submissions next appended to before touched.
func touchedSince(next, before Domain) []EntityTouch {
	var touched []EntityTouch
	for _, sub := range next.Submissions[len(before.Submissions):] {
		touched = append(touched, sub.EntitiesTouched...)
	}
	return touched
}

// closeInstance stamps the instance's Job instances and the entities its Submissions minted at
// {S, at}; the stores stamp the Submissions with their Job instance. An entity whose openWhile
// still holds is carried: owned by S, with no closing time. The outcome goes on the anchor alone.
// It does not ask whether the instance is finished.
func closeInstance(cfg OrgConfig, next Domain, members *streamMembers, at time.Time, outcome Outcome) (Domain, error) {
	closing := Closing{Instance: members.id, At: at}
	anchor := jobKey{members.anchorJob, members.id}
	owned := map[jobKey]struct{}{anchor: {}}
	for _, step := range members.steps {
		if step.Each == nil {
			continue
		}
		for _, id := range members.eachIDs(step) {
			owned[jobKey{step.Job, id}] = struct{}{}
		}
	}
	for i, inst := range next.JobInstances {
		if _, ok := owned[inst.key()]; ok {
			next.JobInstances[i].Closing = closing
		}
		if inst.key() == anchor {
			next.JobInstances[i].Outcome = outcome
		}
	}
	for _, sub := range next.Submissions {
		if _, ok := owned[jobKey{sub.JobID, sub.JobInstanceID}]; !ok {
			continue
		}
		for _, touch := range sub.EntitiesTouched {
			if touch.Op != "mint" {
				continue
			}
			carried, err := entityHoldsOpenWhile(cfg, next, touch.Entity, touch.ID)
			if err != nil {
				return Domain{}, err
			}
			stamp := closing
			if carried {
				stamp.At = time.Time{}
			}
			setEntityClosing(&next, touch.Entity, touch.ID, stamp)
		}
	}
	return next, nil
}

// closeCarriedEntities closes each carried entity this Commit patched whose
// openWhile no longer holds, or whose kind no longer declares one. It runs in
// every Commit, inside an instance or not, and only on what the Commit touched:
// openWhile is never evaluated on read or on a Config change.
func closeCarriedEntities(cfg OrgConfig, next Domain, touched []EntityTouch, at time.Time) (Domain, error) {
	seen := map[entityKey]struct{}{}
	for _, touch := range touched {
		key := entityKey{touch.Entity, touch.ID}
		if _, dup := seen[key]; dup || touch.Op != "patch" {
			continue
		}
		seen[key] = struct{}{}
		stamp := next.EntityMeta[touch.Entity][touch.ID].Closing
		if stamp.Instance == "" || stamp.Closed() {
			continue
		}
		holds, err := entityHoldsOpenWhile(cfg, next, touch.Entity, touch.ID)
		if err != nil {
			return Domain{}, err
		}
		if !holds {
			setEntityClosing(&next, touch.Entity, touch.ID, Closing{Instance: stamp.Instance, At: at})
		}
	}
	return next, nil
}

// entityHoldsOpenWhile evaluates the kind's openWhile over the entity's facts,
// with no variables bound. A kind with none never holds. A runtime error fails
// the Commit: closing is final, so a guess either way would be permanent.
func entityHoldsOpenWhile(cfg OrgConfig, d Domain, kind, id string) (bool, error) {
	expr := cfg.Domain.Entities[kind].OpenWhile
	if expr == "" {
		return false, nil
	}
	value, err := evaluateExpr(expr, d.Entities[kind][id], nil)
	if err != nil {
		return false, refuseExpr(fmt.Errorf("openWhile of %s/%s: %w", kind, id, err))
	}
	return truthy(value), nil
}
