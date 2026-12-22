package org

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"sync"
	"time"
)

// exprDomain is a Domain as expressions see it. Build one per projection call and
// never keep it: the bag is a snapshot, so a Domain changed afterwards needs a new one.
type exprDomain struct {
	Domain
	catalogs map[string]any
	today    string
	bag      map[string]any

	bagOnce        sync.Once
	indexOnce      sync.Once
	jobsByID       map[string][]JobInstance
	jobKeys        map[jobKey]struct{}
	subsByInst     map[jobKey]map[string]int
	subsHas        map[jobKey]map[string]bool
	fieldIndexOnce sync.Map
	fieldIndex     sync.Map
	startsWhen     sync.Map

	// memo is nil unless a read-only projection calls memoize. Commit paths evaluate
	// readyWhen, apply a write, then evaluate again, so the default must stay uncached.
	memo *sync.Map
}

type exprMemoKey struct {
	kind, expr, instanceID, streamKey, streamID string
}

type exprMemoValue struct {
	value any
	err   error
}

// memoize caches readyWhen and blockedReason results for this exprDomain's lifetime.
// Only call it when Domain is never changed afterwards: one ProjectActNow evaluates the
// same expression for the same instance id and stream many times across slots and trucks.
func (e *exprDomain) memoize() { e.memo = &sync.Map{} }

func (e *exprDomain) memoized(kind, expr, jobInstanceID string, stream *streamBinding, eval func() (any, error)) (any, error) {
	if e.memo == nil {
		return eval()
	}
	k := exprMemoKey{kind: kind, expr: expr, instanceID: jobInstanceID}
	if stream != nil {
		k.streamKey, k.streamID = stream.Key, stream.ID
	}
	if v, ok := e.memo.Load(k); ok {
		r := v.(exprMemoValue)
		return r.value, r.err
	}
	value, err := eval()
	e.memo.Store(k, exprMemoValue{value, err})
	return value, err
}

// today is the plant day $today binds; "" leaves it unbound.
func newExprDomain(d Domain, catalogs map[string]any, today string) *exprDomain {
	return &exprDomain{Domain: d, catalogs: catalogs, today: today}
}

// configExprDomain is the entry for reads, which evaluate at request time: $today is the plant
// day of now. Commit evaluates against its own clock, so it uses newExprDomain with plantDay.
func configExprDomain(cfg OrgConfig, d Domain, now time.Time) *exprDomain {
	return newExprDomain(d, cfg.Catalogs, plantDay(cfg, now))
}

// bindings returns a fresh top-level map on every call: callers add $instance.label,
// $value and aliases. The shared $domain bag below it must stay untouched.
func (e *exprDomain) bindings(jobInstanceID string, stream *streamBinding) ExprBindings {
	e.bagOnce.Do(func() { e.bag = domainBag(e.Domain) })
	b := ExprBindings{
		"domain":   e.bag,
		"catalogs": catalogsBag(e.catalogs),
	}
	if e.today != "" {
		b["today"] = e.today
	}
	if jobInstanceID != "" {
		b["instance"] = map[string]any{"id": jobInstanceID}
	}
	bindStream(b, stream)
	return b
}

func (e *exprDomain) ensureIndexes() {
	e.indexOnce.Do(func() {
		e.jobsByID = make(map[string][]JobInstance)
		e.jobKeys = make(map[jobKey]struct{}, len(e.JobInstances))
		e.subsByInst = make(map[jobKey]map[string]int)
		e.subsHas = make(map[jobKey]map[string]bool)
		for _, inst := range e.JobInstances {
			e.jobsByID[inst.JobID] = append(e.jobsByID[inst.JobID], inst)
			e.jobKeys[inst.key()] = struct{}{}
		}
		for _, s := range e.Submissions {
			k := jobKey{s.JobID, s.JobInstanceID}
			if e.subsByInst[k] == nil {
				e.subsByInst[k] = map[string]int{}
				e.subsHas[k] = map[string]bool{}
			}
			e.subsByInst[k][s.TaskID]++
			e.subsHas[k][s.TaskID] = true
		}
	})
}

func (e *exprDomain) hasJobInstance(jobID, id string) bool {
	e.ensureIndexes()
	_, ok := e.jobKeys[jobKey{jobID, id}]
	return ok
}

func (e *exprDomain) jobInstancesFor(jobID string) []JobInstance {
	e.ensureIndexes()
	return e.jobsByID[jobID]
}

func (e *exprDomain) submissionCounts(jobID, jobInstanceID string) map[string]int {
	e.ensureIndexes()
	src := e.subsByInst[jobKey{jobID, jobInstanceID}]
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]int, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func (e *exprDomain) hasSubmission(jobID, taskID, jobInstanceID string) bool {
	e.ensureIndexes()
	return e.subsHas[jobKey{jobID, jobInstanceID}][taskID]
}

var whereFieldEqInstanceRE = regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_]*)\s*=\s*\$instance\.id\s*$`)

// idsByEntityFieldValue is the Open Domain list of entity ids of kind where the
// named ref field holds value (ADR-0022 "entities of kind where ref field = id").
// It indexes live facts via refID — not Meta.Refs — so membership (eachIDs) and
// resolveRead (`where: field = $instance.id`, key id) stay in agreement with `$`
// fact reads. Store-side reverse lookup is LoadReferencing / ListEntitiesByRef
// over Meta.Refs; Commit stamps Meta from facts so production writes agree, but
// unstamped / pre-ref records still appear here and nowhere in the store index.
// Ids are lex-sorted at index time (stable membership / eachIDs). Domain reads
// that need another contract call sortReadIDs after — the lookup has no sort mode.
func (e *exprDomain) idsByEntityFieldValue(entity, field, value string) []string {
	key := entity + "\x00" + field
	onceVal, _ := e.fieldIndexOnce.LoadOrStore(key, &sync.Once{})
	onceVal.(*sync.Once).Do(func() {
		idx := map[string][]string{}
		entities, err := listEntities(e.Domain, EntityType(entity))
		if err == nil {
			for id, facts := range entities {
				v := refID(facts, field)
				if v == "" {
					continue
				}
				idx[v] = append(idx[v], id)
			}
			for v, ids := range idx {
				sort.Strings(ids)
				idx[v] = ids
			}
		}
		e.fieldIndex.Store(key, idx)
	})
	v, ok := e.fieldIndex.Load(key)
	if !ok {
		return nil
	}
	ids := v.(map[string][]string)[value]
	if len(ids) == 0 {
		return nil
	}
	out := make([]string, len(ids))
	copy(out, ids)
	return out
}

// domainBag holds entity kinds only; Submissions are read by address in Go projections (ADR-0020).
func domainBag(d Domain) map[string]any {
	entityMaps := d.EntityMaps()
	bag := make(map[string]any, len(entityMaps))
	for kind, m := range entityMaps {
		bag[kind] = entityMapToAny(m)
	}
	return bag
}

var submissionsBindingRE = regexp.MustCompile(`\$domain\s*(\.\s*submissions\b|\[\s*["']submissions["']\s*\])`)

// validateNoSubmissionsBinding rejects Config strings that read $domain.submissions, which
// domainBag no longer binds.
func validateNoSubmissionsBinding(cfg OrgConfig) error {
	return walkConfigStrings(cfg, func(path, s string) error {
		if submissionsBindingRE.MatchString(s) {
			return fmt.Errorf("%s: $domain.submissions is not bound (ADR-0020)", path)
		}
		return nil
	})
}

// walkConfigStrings calls fn on every string of the Config's stored JSON encoding, so every
// expression is covered without a per-field walker. Keys are visited in sorted order.
func walkConfigStrings(cfg OrgConfig, fn func(path, s string) error) error {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	var tree any
	if err := json.Unmarshal(raw, &tree); err != nil {
		return err
	}
	return walkStrings(tree, "", fn)
}

func walkStrings(node any, path string, fn func(path, s string) error) error {
	switch v := node.(type) {
	case string:
		return fn(path, v)
	case []any:
		for i, item := range v {
			if err := walkStrings(item, fmt.Sprintf("%s[%d]", path, i), fn); err != nil {
				return err
			}
		}
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			child := k
			if path != "" {
				child = path + "." + k
			}
			if err := walkStrings(v[k], child, fn); err != nil {
				return err
			}
		}
	}
	return nil
}
