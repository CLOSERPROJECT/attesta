package org

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

type EntityType string

type MintOp struct {
	Entity EntityType
	ID     string
	Set    map[string]any
	// Number is the counter value this mint took; Mutate refuses it when the bucket has moved.
	Number *EntityNumber
}

// EntityNumber is one number taken from a kind's counter bucket (ADR-0021).
type EntityNumber struct {
	Bucket string
	N      int64
}

// PatchOp merges facts; null values unset keys.
type PatchOp struct {
	Entity EntityType
	ID     string
	Set    map[string]any
}

type MutateOp interface {
	mutateOp()
}

func (MintOp) mutateOp()  {}
func (PatchOp) mutateOp() {}

type MutateRequest struct {
	JobID         string
	TaskID        string
	JobInstanceID string
	Facts         map[string]any
	// Files are the uploads the Submission takes.
	Files []string
	Ops   []MutateOp
	// Entities is the Config's kind declarations; a mint or patch stamps the
	// refs they declare. Nil stamps none.
	Entities  map[string]EntityKindSpec
	Timestamp string
	// CreatedAt stamps entities this request mints; zero leaves them unstamped.
	CreatedAt        time.Time
	UserID           string
	UserName         string
	Role             string
	ConfigVersion    string
	AppendSubmission *bool
	NewJobInstance   *JobInstance
}

type MutateError struct {
	Kind   string
	Entity EntityType
	ID     string
}

func (e MutateError) Error() string {
	return fmt.Sprintf("org: mutate %s %s/%s", e.Kind, e.Entity, e.ID)
}

func Mutate(domain Domain, req MutateRequest) (Domain, error) {
	next := cloneDomain(domain)
	entitiesTouched := make([]EntityTouch, 0, len(req.Ops))

	for _, op := range req.Ops {
		switch o := op.(type) {
		case MintOp:
			m, err := entityMap(&next, o.Entity)
			if err != nil {
				return Domain{}, err
			}
			if _, exists := (*m)[o.ID]; exists {
				return Domain{}, MutateError{Kind: "duplicate-id", Entity: o.Entity, ID: o.ID}
			}
			if o.Number != nil {
				kind := string(o.Entity)
				if o.Number.N != next.Counters[kind][o.Number.Bucket]+1 {
					return Domain{}, MutateError{Kind: "number-taken", Entity: o.Entity, ID: o.ID}
				}
				setCounter(&next, kind, o.Number.Bucket, o.Number.N)
			}
			(*m)[o.ID] = cloneFacts(o.Set)
			stampEntity(&next, string(o.Entity), o.ID, req.CreatedAt, req.Entities[string(o.Entity)].refValues(o.Set))
			entitiesTouched = append(entitiesTouched, EntityTouch{Op: "mint", Entity: string(o.Entity), ID: o.ID})
		case PatchOp:
			m, err := entityMap(&next, o.Entity)
			if err != nil {
				return Domain{}, err
			}
			existing, exists := (*m)[o.ID]
			if !exists {
				return Domain{}, MutateError{Kind: "missing-id", Entity: o.Entity, ID: o.ID}
			}
			merged := applyFactsPatch(existing, o.Set)
			(*m)[o.ID] = merged
			setEntityRefs(&next, string(o.Entity), o.ID, req.Entities[string(o.Entity)].refValues(merged))
			entitiesTouched = append(entitiesTouched, EntityTouch{Op: "patch", Entity: string(o.Entity), ID: o.ID})
		default:
			return Domain{}, fmt.Errorf("org: unknown mutate op %T", op)
		}
	}

	appendSubmission := true
	if req.AppendSubmission != nil {
		appendSubmission = *req.AppendSubmission
	}
	if appendSubmission {
		if strings.TrimSpace(req.UserID) == "" {
			return Domain{}, fmt.Errorf("org: userId required when appending a Submission")
		}
		sub := Submission{
			JobID:           req.JobID,
			TaskID:          req.TaskID,
			JobInstanceID:   req.JobInstanceID,
			Timestamp:       req.Timestamp,
			UserID:          req.UserID,
			UserName:        strings.TrimSpace(req.UserName),
			Role:            req.Role,
			ConfigVersion:   req.ConfigVersion,
			Facts:           cloneFacts(req.Facts),
			EntitiesTouched: entitiesTouched,
			Files:           slices.Clone(req.Files),
		}
		next.Submissions = append(next.Submissions, sub)
	}

	if req.NewJobInstance != nil {
		inst := *req.NewJobInstance
		if hasJobInstance(next, inst.JobID, inst.ID) {
			return Domain{}, MutateError{Kind: "duplicate-job-instance", ID: inst.ID}
		}
		next.JobInstances = append(next.JobInstances, inst)
	}

	return next, nil
}

func stampEntity(d *Domain, kind, id string, createdAt time.Time, refs []string) {
	setEntityMeta(d, kind, id, EntityMeta{CreatedAt: createdAt, Refs: refs})
}

func entityMap(d *Domain, entity EntityType) (*EntityMap, error) {
	kind := string(entity)
	if kind == "" {
		return nil, fmt.Errorf("org: empty entity kind")
	}
	ensureEntities(d)
	m, ok := d.Entities[kind]
	if !ok || m == nil {
		m = EntityMap{}
		d.Entities[kind] = m
	}
	// Map header copy; content mutations share the Entities backing store.
	return &m, nil
}

func cloneFacts(facts map[string]any) map[string]any {
	if facts == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(facts))
	for k, v := range facts {
		out[k] = v
	}
	return out
}

func applyFactsPatch(existing map[string]any, set map[string]any) map[string]any {
	next := cloneFacts(existing)
	for k, v := range set {
		if v == nil {
			delete(next, k)
			continue
		}
		next[k] = v
	}
	return next
}
