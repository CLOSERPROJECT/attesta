package org

import (
	"fmt"
	"strings"
)

// ProvisionalStart is the Worklist's offer to start a Job's first Task before
// its Job instance exists: readyWhen holds with Seed as $instance.id. QR and
// CollectActionableTaskRefs match these; Commit still sends an empty
// JobInstanceID with startingNew.
type ProvisionalStart struct {
	TaskID           string            `json:"taskId"`
	Seed             map[string]string `json:"seed"`
	StreamInstanceID string            `json:"streamInstanceId,omitempty"`
}

// seedBinding is a Job's projection-seed law: which seed field carries an
// each-row id, and how each open (form, QR, row, startingNew Commit) turns into
// the $instance.id a provisional readyWhen and form projection see.
type seedBinding struct {
	job   Job
	field string // "" when the Job is not seed-bound
}

// seedBindingOf prefers the authored Job.SeedField (simple field name only).
// Omitted, it falls back only when InstanceID is literally $.field, never a
// derived expression ($lookup, $alias.id, ...); Config load rejects that omission
// for Jobs under stream each (validateJobSeedField).
func seedBindingOf(job Job) seedBinding {
	if authored := strings.TrimSpace(job.SeedField); authored != "" {
		if !simpleSeedField(authored) {
			return seedBinding{job: job}
		}
		return seedBinding{job: job, field: authored}
	}
	expr := strings.TrimSpace(job.InstanceID)
	if field := strings.TrimPrefix(expr, "$."); field != expr && simpleSeedField(field) {
		return seedBinding{job: job, field: field}
	}
	return seedBinding{job: job}
}

func seedBindingFor(cfg OrgConfig, jobID string) (seedBinding, bool) {
	jobVal, ok := cfg.Jobs.Get(strings.TrimSpace(jobID))
	if !ok {
		return seedBinding{}, false
	}
	job, ok := AsJob(jobVal)
	if !ok {
		return seedBinding{}, false
	}
	return seedBindingOf(job), true
}

// simpleSeedField is the shape a ?seed.<field>= key may take: a plain name, not a path or call.
func simpleSeedField(field string) bool {
	return field != "" && !strings.ContainsAny(field, ".([")
}

// validateJobSeedField fails closed when a Job under stream each cannot resolve
// a seed key: SeedField empty and InstanceID not a simple $.field, or SeedField
// authored but not a simple field name.
func validateJobSeedField(jobID string, job Job) error {
	if seedBindingOf(job).bound() {
		return nil
	}
	if seed := strings.TrimSpace(job.SeedField); seed != "" {
		return fmt.Errorf("org: jobs.%s: seedField %q must be a simple field name", jobID, seed)
	}
	if strings.TrimSpace(job.InstanceID) == "" {
		return nil
	}
	return fmt.Errorf("org: jobs.%s: seedField required when instanceId is not a simple $.field expression", jobID)
}

func (b seedBinding) bound() bool { return b.field != "" }

// projectionSeed prefers the Job instance id; Commit still uses the empty
// JobInstanceID of a provisional start, so the seed is projection-only.
func (b seedBinding) projectionSeed(jobInstanceID string, seed map[string]string) string {
	if id := strings.TrimSpace(jobInstanceID); id != "" {
		return id
	}
	if !b.bound() {
		return ""
	}
	return strings.TrimSpace(seed[b.field])
}

func (b seedBinding) qrProjectionSeed(seed map[string]any) string {
	if !b.bound() {
		return ""
	}
	v, _ := seed[b.field].(string)
	return strings.TrimSpace(v)
}

// startingNewSeed evaluates Job.InstanceID against the Commit value for a
// startingNew readyWhen whose wire JobInstanceID is still empty. Failures yield
// "" so readyWhen fails closed.
func (b seedBinding) startingNewSeed(ev *exprDomain, value map[string]any, stream *streamBinding) string {
	if strings.TrimSpace(b.job.InstanceID) == "" || ev == nil {
		return ""
	}
	idRaw, err := evaluateExpr(b.job.InstanceID, value, ev.bindings("", stream))
	if err != nil {
		return ""
	}
	s, ok := idRaw.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

// rowSeed is "" for an unbound Job: its readyWhen reads an empty $instance.id.
func (b seedBinding) rowSeed(rowID string) string {
	if !b.bound() {
		return ""
	}
	return strings.TrimSpace(rowID)
}

func (b seedBinding) startOn(taskID, rowID, streamInstanceID string) ProvisionalStart {
	return ProvisionalStart{
		TaskID:           taskID,
		Seed:             map[string]string{b.field: rowID},
		StreamInstanceID: streamInstanceID,
	}
}

// offers compares the binding's own field, so another field's value never matches.
func (b seedBinding) offers(p ProvisionalStart, projectionSeed string) bool {
	return b.bound() && strings.TrimSpace(p.Seed[b.field]) == projectionSeed
}
