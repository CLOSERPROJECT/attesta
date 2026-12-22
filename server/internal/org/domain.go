package org

import "time"

// Domain is the org's accumulating facts (entities + submissions + job instances).
// Entities kind names are Org Config vocabulary (e.g. load); EntityMaps shares
// nested map headers with Entities (caller must clone before mutating).
type Domain struct {
	Entities     map[string]EntityMap             `json:"entities"`
	Submissions  []Submission                     `json:"submissions"`
	JobInstances []JobInstance                    `json:"jobInstances"`
	EntityMeta   map[string]map[string]EntityMeta `json:"-"`
	// Counters holds the last number each numbered entity kind took, per bucket
	// (ADR-0021). It is storage state like EntityMeta: expressions never see it.
	Counters map[string]map[string]int64 `json:"-"`
}

// EntityMeta is platform metadata (ADR-0020), kept out of facts so Config never
// binds or patches it.
type EntityMeta struct {
	CreatedAt time.Time
	Closing   Closing
	// Refs are the record's declared references (ADR-0022), one refValue per set
	// ref field. They follow the facts on every write. Clones share the slice, so
	// replace it, never append in place.
	Refs []string
}

// Closing is a record's closing stamp (ADR-0020). Instance names the Org stream
// instance that owns the record; At is when it closed. At stays zero while a
// carried entity's openWhile holds: owned, but still open.
type Closing struct {
	Instance string
	At       time.Time
}

// Closed reports whether the record has left the Open Domain.
func (c Closing) Closed() bool { return !c.At.IsZero() }

func (c Closing) isZero() bool { return c.Instance == "" && c.At.IsZero() }

func (c Closing) equal(o Closing) bool { return c.Instance == o.Instance && c.At.Equal(o.At) }

// Outcome is how somebody ended an Org stream instance with onSubmit.close: a key of
// stream.outcomes, why, and who. It sits on the anchor's Job instance alone. Zero on a closed one
// means that the work was finished.
type Outcome struct {
	Key      string
	Reason   string
	UserName string
}

func (o Outcome) isZero() bool { return o == Outcome{} }

func (m EntityMeta) isZero() bool {
	return m.CreatedAt.IsZero() && m.Closing.isZero() && len(m.Refs) == 0
}

type EntityMap map[string]map[string]any

// EntityTouch is one Domain entity this Submission minted or patched.
type EntityTouch struct {
	Op     string `json:"op"`     // "mint" | "patch"
	Entity string `json:"entity"` // kind, e.g. "lot"
	ID     string `json:"id"`
}

// Submission records a successful Task Commit on a Job instance.
type Submission struct {
	JobID         string `json:"jobId"`
	TaskID        string `json:"taskId"`
	JobInstanceID string `json:"jobInstanceId,omitempty"`
	Timestamp     string `json:"timestamp"`
	UserID        string `json:"userId"`
	// UserName is the human-facing actor label at Commit (email / display name).
	UserName string `json:"userName,omitempty"`
	// Role is the one role the person acted in, checked at Commit (ADR-0029).
	Role string `json:"role"`
	// ConfigVersion is the Config version the Commit was checked and applied under.
	ConfigVersion   string         `json:"configVersion"`
	Facts           map[string]any `json:"facts"`
	EntitiesTouched []EntityTouch  `json:"entitiesTouched"`
	// Files are the uploads this Submission took: the only record that a file is in use.
	Files []string `json:"files,omitempty"`
}

// JobInstance is one occurrence of a repeatable Job in the Domain.
type JobInstance struct {
	JobID   string  `json:"jobId"`
	ID      string  `json:"id"`
	Label   string  `json:"label"`
	Closing Closing `json:"-"`
	Outcome Outcome `json:"-"`
}

type jobKey struct{ jobID, id string }

type entityKey struct{ kind, id string }

func (j JobInstance) key() jobKey { return jobKey{j.JobID, j.ID} }

func EmptyDomain() Domain {
	return Domain{
		Entities:     map[string]EntityMap{},
		Submissions:  []Submission{},
		JobInstances: []JobInstance{},
	}
}

func (d Domain) EntityMaps() map[string]EntityMap {
	ensureEntities(&d)
	out := make(map[string]EntityMap, len(d.Entities))
	for kind, m := range d.Entities {
		out[kind] = nonNilEntityMap(m)
	}
	return out
}

func (d Domain) Kind(kind string) EntityMap {
	ensureEntities(&d)
	return nonNilEntityMap(d.Entities[kind])
}

func domainFromKinds(kinds map[string]EntityMap) Domain {
	d := EmptyDomain()
	for kind, m := range kinds {
		d.Entities[kind] = nonNilEntityMap(m)
	}
	return d
}

func nonNilEntityMap(m EntityMap) EntityMap {
	if m == nil {
		return EntityMap{}
	}
	return m
}

func putKind(d *Domain, kind string, m EntityMap) {
	ensureEntities(d)
	d.Entities[kind] = nonNilEntityMap(m)
}

func setCounter(d *Domain, kind, bucket string, n int64) {
	if d.Counters == nil {
		d.Counters = map[string]map[string]int64{}
	}
	if d.Counters[kind] == nil {
		d.Counters[kind] = map[string]int64{}
	}
	d.Counters[kind][bucket] = n
}

// setEntityMeta stores meta whole; a zero meta leaves no entry.
func setEntityMeta(d *Domain, kind, id string, meta EntityMeta) {
	if meta.isZero() {
		delete(d.EntityMeta[kind], id)
		return
	}
	if d.EntityMeta == nil {
		d.EntityMeta = map[string]map[string]EntityMeta{}
	}
	if d.EntityMeta[kind] == nil {
		d.EntityMeta[kind] = map[string]EntityMeta{}
	}
	d.EntityMeta[kind][id] = meta
}

func setEntityClosing(d *Domain, kind, id string, c Closing) {
	meta := d.EntityMeta[kind][id]
	meta.Closing = c
	setEntityMeta(d, kind, id, meta)
}

func setEntityRefs(d *Domain, kind, id string, refs []string) {
	meta := d.EntityMeta[kind][id]
	meta.Refs = refs
	setEntityMeta(d, kind, id, meta)
}

func ensureEntities(d *Domain) {
	if d.Entities == nil {
		d.Entities = map[string]EntityMap{}
	}
}
