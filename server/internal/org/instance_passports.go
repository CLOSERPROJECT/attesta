package org

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"
)

// InstancePassportDTO is one issued Passport for the Org instance board aside.
type InstancePassportDTO struct {
	SubjectID   string `json:"subjectId"`
	Label       string `json:"label"`
	IssuedAt    string `json:"issuedAt,omitempty"`
	DigitalLink string `json:"digitalLink"`
	// Inputs are the frozen upstream Passports (public). UsedIn lists the direct
	// consumers; this endpoint is scoped to the caller's own Org, which is exactly
	// who may see them (ADR-0025).
	Inputs []LinkedPassportDTO `json:"inputs"`
	UsedIn []LinkedPassportDTO `json:"usedIn"`
}

// LinkedPassportDTO is one neighbour of a Passport in the chain.
type LinkedPassportDTO struct {
	Field       string `json:"field,omitempty"`
	Org         string `json:"org"`
	Stream      string `json:"stream"`
	Kind        string `json:"kind,omitempty"`
	SubjectID   string `json:"subjectId"`
	Label       string `json:"label"`
	IssuedAt    string `json:"issuedAt,omitempty"`
	DigitalLink string `json:"digitalLink"`
}

// InstancePassportsView is GET /api/org/passports for one stream instance.
type InstancePassportsView struct {
	Passports []InstancePassportDTO `json:"passports"`
}

// CollectInstancePassports lists Passports for subjects whose onSubmit.passport
// Task is done on a Job instance belonging to focus. Config-driven: no plant
// entity branches. Boot focus or missing passport block → empty.
func CollectInstancePassports(
	ctx context.Context,
	cfg OrgConfig,
	domain Domain,
	focus TimelineFocus,
	store DPPStore,
) ([]InstancePassportDTO, error) {
	if store == nil || cfg.DPP == nil || focus.IsBoot() {
		return nil, nil
	}
	instanceID, ok := focus.InstanceID()
	if !ok {
		return nil, nil
	}
	scope, err := ScopeFromConfig(cfg)
	if err != nil {
		return nil, err
	}

	ev := configExprDomain(cfg, domain, time.Now())
	members := resolveStreamMembers(cfg, ev, instanceID)
	seen := map[string]struct{}{}
	out := make([]InstancePassportDTO, 0)
	for _, ref := range passportOptInTaskRefs(cfg) {
		_, task, err := lookupLeafTask(cfg, ref)
		if err != nil {
			continue
		}
		for _, ji := range domain.JobInstances {
			if ji.JobID != ref.JobID {
				continue
			}
			subjectID := strings.TrimSpace(ji.ID)
			if subjectID == "" {
				continue
			}
			if !members.has(ref.JobID, subjectID) {
				continue
			}
			if !taskDone(ev, ref.JobID, task, subjectID) {
				continue
			}
			if _, dup := seen[subjectID]; dup {
				continue
			}
			rec, getErr := store.Get(ctx, scope, subjectID)
			if errors.Is(getErr, ErrNotFound) {
				continue
			}
			if getErr != nil {
				return nil, getErr
			}
			consumers, consumersErr := store.ListConsumers(ctx, PassportKey{Org: rec.Org, Stream: rec.Stream, SubjectID: rec.SubjectID})
			if consumersErr != nil {
				return nil, consumersErr
			}
			seen[subjectID] = struct{}{}
			out = append(out, instancePassportDTO(rec, consumers))
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].IssuedAt != out[j].IssuedAt {
			return out[i].IssuedAt > out[j].IssuedAt
		}
		return out[i].SubjectID < out[j].SubjectID
	})
	return out, nil
}

func passportOptInTaskRefs(cfg OrgConfig) []TaskPathRef {
	var out []TaskPathRef
	for _, jobID := range cfg.Jobs.Keys {
		jobVal, ok := cfg.Jobs.Get(jobID)
		if !ok {
			continue
		}
		job, ok := AsJob(jobVal)
		if !ok {
			continue
		}
		for _, taskID := range OrderedTaskIDs(job.Tasks) {
			tc, ok := TaskByID(job.Tasks, taskID)
			if !ok || !taskOnSubmitDPP(map[string]any(tc)) {
				continue
			}
			out = append(out, TaskPathRef{JobID: jobID, TaskID: taskID})
		}
	}
	return out
}

func instancePassportDTO(rec DPPRecord, consumers []DPPRecord) InstancePassportDTO {
	key := PassportKey{Org: rec.Org, Stream: rec.Stream, SubjectID: rec.SubjectID}
	inputs := make([]LinkedPassportDTO, 0, len(rec.Inputs))
	for _, in := range rec.Inputs {
		inputs = append(inputs, linkedPassportDTO(in.Field, summarizeInput(in)))
	}
	usedIn := make([]LinkedPassportDTO, 0, len(consumers))
	for _, c := range consumers {
		field := ""
		for _, in := range c.Inputs {
			if in.names(key) {
				field = in.Field
				break
			}
		}
		usedIn = append(usedIn, linkedPassportDTO(field, summarizePassport(c, "")))
	}
	return InstancePassportDTO{
		SubjectID:   strings.TrimSpace(rec.SubjectID),
		Label:       summarizePassport(rec, "").Label(),
		IssuedAt:    strings.TrimSpace(rec.IssuedAt),
		DigitalLink: strings.TrimSpace(rec.DigitalLink),
		Inputs:      inputs,
		UsedIn:      usedIn,
	}
}

func linkedPassportDTO(field string, s PassportSummary) LinkedPassportDTO {
	return LinkedPassportDTO{
		Field: field, Org: s.Org, Stream: s.Stream, Kind: s.Kind, SubjectID: s.SubjectID,
		Label: s.Label(), IssuedAt: s.IssuedAt, DigitalLink: s.DigitalLink,
	}
}
