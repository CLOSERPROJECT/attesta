package org

import (
	"fmt"
	"reflect"
	"sort"
)

// domainWrite is what an Update changed, derived from the Domain it returned
// rather than reported by the callback (ADR-0019): appended Submissions and Job
// instances, the entities those Submissions say they touched, the counters the
// mints of numbered kinds moved (ADR-0021), and the closing stamps it set on
// records that already existed (ADR-0020). Appended records carry their stamps.
type domainWrite struct {
	Submissions        []Submission
	JobInstances       []JobInstance
	Entities           []entityWrite
	Counters           []counterWrite
	ClosedJobInstances []jobInstanceClose
	ClosedEntities     []entityClose
}

type jobInstanceClose struct {
	JobID, ID string
	Closing   Closing
	Outcome   Outcome
}

type entityClose struct {
	Kind, ID string
	Closing  Closing
}

// counterWrite is a counter's after-value, written whole.
type counterWrite struct {
	Kind, Bucket string
	N            int64
}

type entityWrite struct {
	Kind, ID string
	Minted   bool
	// Facts are the after-facts, written whole: a null patch has already unset its key.
	Facts map[string]any
	// Meta is the after-meta. A mint writes it whole. A patch writes only its
	// Refs, which follow the facts; it never changes CreatedAt or Closing, and
	// closing a patched entity is an entityClose.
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
	closedJobs, err := deriveJobInstanceCloses(before.JobInstances, after.JobInstances)
	if err != nil {
		return domainWrite{}, err
	}
	write.ClosedJobInstances = closedJobs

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
				write.Entities = append(write.Entities, entityWrite{
					Kind: touch.Entity, ID: touch.ID, Facts: facts,
					Meta: after.EntityMeta[touch.Entity][touch.ID],
				})
			}
			_, existed := before.Entities[touch.Entity][touch.ID]
			switch touch.Op {
			case "mint":
				if existed || write.Entities[i].Minted {
					return domainWrite{}, fmt.Errorf("org: update minted %s/%s, which already exists", touch.Entity, touch.ID)
				}
				write.Entities[i].Minted = true
				if err := checkClosingStamp(write.Entities[i].Meta.Closing); err != nil {
					return domainWrite{}, fmt.Errorf("org: update minted %s/%s: %w", touch.Entity, touch.ID, err)
				}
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

	counters, err := deriveCounterWrites(before.Counters, after.Counters, mints)
	if err != nil {
		return domainWrite{}, err
	}
	write.Counters = counters
	closedEntities, err := deriveEntityCloses(before, after)
	if err != nil {
		return domainWrite{}, err
	}
	write.ClosedEntities = closedEntities
	for _, inst := range write.JobInstances {
		if err := checkJobInstanceStamp(inst); err != nil {
			return domainWrite{}, fmt.Errorf("org: update appended Job instance %s/%s: %w", inst.JobID, inst.ID, err)
		}
	}
	return write, nil
}

// checkJobInstanceStamp: a Job instance is never carried, so a stamp has a time.
func checkJobInstanceStamp(inst JobInstance) error {
	c, o := inst.Closing, inst.Outcome
	if !c.isZero() && !c.Closed() {
		return fmt.Errorf("a Job instance closes with a closing time")
	}
	if !o.isZero() && (!c.Closed() || o.Key == "" || o.Reason == "") {
		return fmt.Errorf("an outcome has a key and a reason, and comes with a closing")
	}
	return checkClosingStamp(c)
}

// checkClosingStamp holds a stamp to its shape: a closing time needs an owner.
func checkClosingStamp(c Closing) error {
	if c.Instance == "" && !c.At.IsZero() {
		return fmt.Errorf("closing time without an Org stream instance")
	}
	return nil
}

// closingStep allows only the two moves a closing makes: nothing to an owner
// (zero to {S,·}), and a carried record to closed ({S,0} to {S,t}). A stamp is
// never unset, reassigned or moved back, so a closed instance is never reopened.
func closingStep(before, after Closing) (changed bool, err error) {
	if before.equal(after) {
		return false, nil
	}
	if err := checkClosingStamp(after); err != nil {
		return false, err
	}
	switch {
	case before.isZero():
		return true, nil
	case before.Instance == after.Instance && !before.Closed() && after.Closed():
		return true, nil
	}
	return false, fmt.Errorf("closing %v to %v is not allowed: a stamp is never unset, reassigned or moved back", before, after)
}

func deriveJobInstanceCloses(before, after []JobInstance) ([]jobInstanceClose, error) {
	var out []jobInstanceClose
	for i, was := range before {
		now := after[i]
		if was.key() != now.key() {
			return nil, fmt.Errorf("org: update reordered Job instances (%s/%s became %s/%s)", was.JobID, was.ID, now.JobID, now.ID)
		}
		changed, err := closingStep(was.Closing, now.Closing)
		if err != nil {
			return nil, fmt.Errorf("org: update of Job instance %s/%s: %w", was.JobID, was.ID, err)
		}
		if !changed {
			if was.Outcome != now.Outcome {
				return nil, fmt.Errorf("org: update of Job instance %s/%s: an outcome is set by the write that closes, and never changes", was.JobID, was.ID)
			}
			continue
		}
		if err := checkJobInstanceStamp(now); err != nil {
			return nil, fmt.Errorf("org: update of Job instance %s/%s: %w", was.JobID, was.ID, err)
		}
		out = append(out, jobInstanceClose{JobID: was.JobID, ID: was.ID, Closing: now.Closing, Outcome: now.Outcome})
	}
	return out, nil
}

// deriveEntityCloses finds stamp changes on entities that existed before. A
// minted entity carries its stamp in its own write.
func deriveEntityCloses(before, after Domain) ([]entityClose, error) {
	seen := map[entityKey]struct{}{}
	var out []entityClose
	for _, meta := range []map[string]map[string]EntityMeta{before.EntityMeta, after.EntityMeta} {
		for kind, byID := range meta {
			for id := range byID {
				key := entityKey{kind, id}
				if _, dup := seen[key]; dup {
					continue
				}
				seen[key] = struct{}{}
				if _, existed := before.Entities[kind][id]; !existed {
					continue
				}
				was, now := before.EntityMeta[kind][id].Closing, after.EntityMeta[kind][id].Closing
				changed, err := closingStep(was, now)
				if err != nil {
					return nil, fmt.Errorf("org: update of %s/%s: %w", kind, id, err)
				}
				if changed {
					out = append(out, entityClose{Kind: kind, ID: id, Closing: now})
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// deriveCounterWrites holds counters to what a mint can do: each takes one
// number, so a kind's counters gain at most as much as it minted, and none goes
// back or disappears.
func deriveCounterWrites(before, after map[string]map[string]int64, mints map[string]int) ([]counterWrite, error) {
	for kind, buckets := range before {
		for bucket := range buckets {
			if _, ok := after[kind][bucket]; !ok {
				return nil, fmt.Errorf("org: update removed counter %s/%q", kind, bucket)
			}
		}
	}
	var out []counterWrite
	gained := map[string]int64{}
	for kind, buckets := range after {
		for bucket, n := range buckets {
			prev, existed := before[kind][bucket]
			if n < 1 {
				return nil, fmt.Errorf("org: update set counter %s/%q to %d", kind, bucket, n)
			}
			if n < prev {
				return nil, fmt.Errorf("org: update moved counter %s/%q back (%d to %d)", kind, bucket, prev, n)
			}
			if existed && n == prev {
				continue
			}
			gained[kind] += n - prev
			out = append(out, counterWrite{Kind: kind, Bucket: bucket, N: n})
		}
	}
	for kind, n := range gained {
		if n > int64(mints[kind]) {
			return nil, fmt.Errorf("org: update advanced %q counters by %d with %d mints", kind, n, mints[kind])
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Bucket < out[j].Bucket
	})
	return out, nil
}

func (w domainWrite) files() []string {
	var out []string
	for _, sub := range w.Submissions {
		out = append(out, sub.Files...)
	}
	return out
}

// applyTo returns d with the write applied, leaving d unchanged.
func (w domainWrite) applyTo(d Domain) Domain {
	out := cloneDomain(d)
	w.apply(&out)
	return out
}

// apply writes into d, which the caller owns.
func (w domainWrite) apply(d *Domain) {
	ensureEntities(d)
	d.Submissions = append(d.Submissions, cloneSubmissions(w.Submissions)...)
	d.JobInstances = append(d.JobInstances, w.JobInstances...)
	for _, e := range w.Entities {
		if d.Entities[e.Kind] == nil {
			d.Entities[e.Kind] = EntityMap{}
		}
		d.Entities[e.Kind][e.ID] = cloneFacts(e.Facts)
		if e.Minted {
			setEntityMeta(d, e.Kind, e.ID, e.Meta)
		} else {
			setEntityRefs(d, e.Kind, e.ID, e.Meta.Refs)
		}
	}
	for _, c := range w.Counters {
		setCounter(d, c.Kind, c.Bucket, c.N)
	}
	if len(w.ClosedJobInstances) > 0 {
		at := make(map[jobKey]int, len(d.JobInstances))
		for i, inst := range d.JobInstances {
			at[inst.key()] = i
		}
		for _, c := range w.ClosedJobInstances {
			if i, ok := at[jobKey{c.JobID, c.ID}]; ok {
				d.JobInstances[i].Closing, d.JobInstances[i].Outcome = c.Closing, c.Outcome
			}
		}
	}
	for _, c := range w.ClosedEntities {
		setEntityClosing(d, c.Kind, c.ID, c.Closing)
	}
}

// reusesClosedID reports a minted entity or appended Job instance whose id a
// closed record of full holds. The write came from the Open Domain, so a record
// of full that the Open Domain lacked is closed.
func (w domainWrite) reusesClosedID(full Domain) bool {
	for _, e := range w.Entities {
		if _, held := full.Entities[e.Kind][e.ID]; held && e.Minted {
			return true
		}
	}
	for _, inst := range w.JobInstances {
		if hasJobInstance(full, inst.JobID, inst.ID) {
			return true
		}
	}
	return false
}

// submissionClosings maps each Job instance this write closes, or appends
// already closed, to its stamp. A Submission takes its Job instance's stamp
// (ADR-0020), so a store stamps the Submissions it holds and inserts.
func (w domainWrite) submissionClosings() map[jobKey]Closing {
	out := map[jobKey]Closing{}
	for _, inst := range w.JobInstances {
		if inst.Closing.Closed() {
			out[inst.key()] = inst.Closing
		}
	}
	for _, c := range w.ClosedJobInstances {
		out[jobKey{c.JobID, c.ID}] = c.Closing
	}
	return out
}

// Refuses an Update whose Domain is not reproduced by applying the derived write
// (undeclared fact edits that deriveDomainWrite misses).
func derivedWriteMustMatch(current, next Domain, write domainWrite) error {
	if domainsEquivalent(write.applyTo(current), next) {
		return nil
	}
	return fmt.Errorf("org: update result differs from the write derived from its Submissions")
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
			if meta.isZero() {
				delete(m, id)
				continue
			}
			norm := EntityMeta{CreatedAt: meta.CreatedAt.UTC(), Closing: Closing{Instance: meta.Closing.Instance, At: meta.Closing.At.UTC()}}
			if len(meta.Refs) > 0 {
				norm.Refs = meta.Refs
			}
			m[id] = norm
		}
		out.EntityMeta[kind] = m
	}
	for i, inst := range out.JobInstances {
		out.JobInstances[i].Closing.At = inst.Closing.At.UTC()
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
	for kind, m := range out.Counters {
		if len(m) == 0 {
			delete(out.Counters, kind)
		}
	}
	if len(out.Counters) == 0 {
		out.Counters = nil
	}
	return out
}
