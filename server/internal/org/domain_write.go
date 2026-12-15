package org

import (
	"fmt"
	"reflect"
)

// domainWrite is what an Update changed, derived from the Domain it returned
// rather than reported by the callback (ADR-0019): appended Submissions and Job
// instances, and the entities those Submissions say they touched.
type domainWrite struct {
	Submissions  []Submission
	JobInstances []JobInstance
	Entities     []entityWrite
}

type entityWrite struct {
	Kind, ID string
	Minted   bool
	// Facts are the after-facts, written whole: a null patch has already unset its key.
	Facts map[string]any
	// Meta is set for mints only; a patch never changes it.
	Meta EntityMeta
}

// deriveDomainWrite fails with a plain error, not a conflict, when after is not
// before plus a write the appended Submissions fully account for. The store
// persists only what the Submissions name, so anything else would be lost.
func deriveDomainWrite(before, after Domain) (domainWrite, error) {
	if len(after.Submissions) < len(before.Submissions) {
		return domainWrite{}, fmt.Errorf("org: update dropped Submissions (%d to %d)", len(before.Submissions), len(after.Submissions))
	}
	if len(after.JobInstances) < len(before.JobInstances) {
		return domainWrite{}, fmt.Errorf("org: update dropped Job instances (%d to %d)", len(before.JobInstances), len(after.JobInstances))
	}
	write := domainWrite{
		Submissions:  after.Submissions[len(before.Submissions):],
		JobInstances: after.JobInstances[len(before.JobInstances):],
	}

	type entityKey struct{ kind, id string }
	at := map[entityKey]int{}
	mints := map[string]int{}
	for _, sub := range write.Submissions {
		for _, touch := range sub.EntitiesTouched {
			key := entityKey{touch.Entity, touch.ID}
			facts, ok := after.Entities[touch.Entity][touch.ID]
			if !ok {
				return domainWrite{}, fmt.Errorf("org: update touched %s/%s, which is not in the result", touch.Entity, touch.ID)
			}
			i, seen := at[key]
			if !seen {
				i = len(write.Entities)
				at[key] = i
				write.Entities = append(write.Entities, entityWrite{Kind: touch.Entity, ID: touch.ID, Facts: facts})
			}
			_, existed := before.Entities[touch.Entity][touch.ID]
			switch touch.Op {
			case "mint":
				if existed || write.Entities[i].Minted {
					return domainWrite{}, fmt.Errorf("org: update minted %s/%s, which already exists", touch.Entity, touch.ID)
				}
				write.Entities[i].Minted = true
				write.Entities[i].Meta = after.EntityMeta[touch.Entity][touch.ID]
				mints[touch.Entity]++
			case "patch":
				if !existed && !write.Entities[i].Minted {
					return domainWrite{}, fmt.Errorf("org: update patched %s/%s, which neither existed nor was minted by it", touch.Entity, touch.ID)
				}
			default:
				return domainWrite{}, fmt.Errorf("org: update touched %s/%s with unknown op %q", touch.Entity, touch.ID, touch.Op)
			}
		}
	}

	kinds := map[string]struct{}{}
	for kind := range before.Entities {
		kinds[kind] = struct{}{}
	}
	for kind := range after.Entities {
		kinds[kind] = struct{}{}
	}
	for kind := range kinds {
		if want := len(before.Entities[kind]) + mints[kind]; len(after.Entities[kind]) != want {
			return domainWrite{}, fmt.Errorf("org: update changed %q entities beyond its Submissions (%d, want %d)", kind, len(after.Entities[kind]), want)
		}
	}
	return write, nil
}

// applyTo returns d with the write applied, leaving d unchanged.
func (w domainWrite) applyTo(d Domain) Domain {
	out := cloneDomain(d)
	out.Submissions = append(out.Submissions, cloneSubmissions(w.Submissions)...)
	out.JobInstances = append(out.JobInstances, w.JobInstances...)
	for _, e := range w.Entities {
		if out.Entities[e.Kind] == nil {
			out.Entities[e.Kind] = EntityMap{}
		}
		out.Entities[e.Kind][e.ID] = cloneFacts(e.Facts)
		if e.Minted && !e.Meta.CreatedAt.IsZero() {
			stampEntity(&out, e.Kind, e.ID, e.Meta.CreatedAt)
		}
	}
	return out
}

// domainsEquivalent compares Domains the way a store round trip would see them:
// nil and empty lists, kinds and metadata are the same.
func domainsEquivalent(a, b Domain) bool {
	return reflect.DeepEqual(normalizedDomain(a), normalizedDomain(b))
}

func normalizedDomain(d Domain) Domain {
	out := cloneDomain(d)
	for kind, m := range out.EntityMeta {
		for id, meta := range m {
			m[id] = EntityMeta{CreatedAt: meta.CreatedAt.UTC()}
		}
		out.EntityMeta[kind] = m
	}
	for kind, m := range out.Entities {
		if len(m) == 0 {
			delete(out.Entities, kind)
		}
	}
	for kind, m := range out.EntityMeta {
		if len(m) == 0 {
			delete(out.EntityMeta, kind)
		}
	}
	if len(out.EntityMeta) == 0 {
		out.EntityMeta = nil
	}
	return out
}
