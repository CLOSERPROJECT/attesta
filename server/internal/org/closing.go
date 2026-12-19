package org

import (
	"fmt"
	"time"
)

// closeAfterCommit applies what a Commit's write closes (ADR-0020): carried
// entities it patched whose openWhile ended, then the Org stream instance it
// finished. before is the Domain the Commit started from.
func closeAfterCommit(cfg OrgConfig, next, before Domain, jobID, jobInstanceID string, now time.Time) (Domain, error) {
	next, err := closeCarriedEntities(cfg, next, touchedSince(next, before), now)
	if err != nil {
		return Domain{}, err
	}
	ev := newExprDomain(next, cfg.Catalogs, plantDay(cfg, now))
	return closeFinishedInstance(cfg, ev, next, jobID, jobInstanceID, now)
}

// touchedSince lists the entities the Submissions next appended to before touched.
func touchedSince(next, before Domain) []EntityTouch {
	var touched []EntityTouch
	for _, sub := range next.Submissions[len(before.Submissions):] {
		touched = append(touched, sub.EntitiesTouched...)
	}
	return touched
}

// closeFinishedInstance closes the Org stream instance that owns the Commit's
// Job instance when this Commit finished it (ADR-0020). It stamps the instance's
// Job instances and the entities its Submissions minted at {S, at}; the stores
// stamp the Submissions with their Job instance. An entity whose openWhile still
// holds is carried: owned by S, with no closing time. Membership is evaluated
// once, here, over next. ev is built over next.
func closeFinishedInstance(cfg OrgConfig, ev *exprDomain, next Domain, jobID, jobInstanceID string, at time.Time) (Domain, error) {
	streamID := resolveStreamInstanceIDWith(cfg, ev, jobID, jobInstanceID)
	if streamID == "" {
		return next, nil
	}
	members := resolveStreamMembers(cfg, ev, streamID)
	finished := func(jobID, id string) bool { return jobInstanceFinished(cfg, ev, jobID, id) }
	if !streamInstanceFinished(members, finished) {
		return next, nil
	}

	closing := Closing{Instance: streamID, At: at}
	owned := map[jobKey]struct{}{{members.anchorJob, streamID}: {}}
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
		return false, &CommitError{Kind: "prep", Message: fmt.Sprintf("openWhile of %s/%s: %v", kind, id, err)}
	}
	return truthy(value), nil
}
