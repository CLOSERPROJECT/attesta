package org

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// RoleDef is one authored org role (Identity seed + timeline badge meta).
// Membership stays in Identity; this is catalog shape only (ADR-0002/0003).
type RoleDef struct {
	Slug    string `json:"slug"`
	Name    string `json:"name,omitempty"`
	Palette string `json:"palette,omitempty"`
}

// OrgConfig is one Config version of the org's authored operating picture.
type OrgConfig struct {
	ID      string `json:"id"`
	Org     string `json:"org,omitempty"`
	Version string `json:"version"`
	// Timezone is the IANA plant zone that defines the day `$today` binds.
	Timezone string         `json:"timezone"`
	Domain   DomainConfig   `json:"domain,omitzero"`
	Catalogs map[string]any `json:"catalogs,omitempty"`
	QR       *QrConfig      `json:"qr,omitempty"`
	DPP      *DPPConfig     `json:"dpp,omitempty"`
	Stream   *StreamConfig  `json:"stream,omitempty"`
	// RoleDefs is the authored slug/name/palette catalog when present.
	RoleDefs []RoleDef `json:"roleDefs,omitempty"`
	// Roles is the gate slug list (from RoleDefs and/or task roles:).
	Roles []string      `json:"roles,omitempty"`
	Jobs  OrderedObject `json:"jobs"`
}

// UnmarshalJSON decodes each Job from raw JSON so Jobs OrderedObject keeps
// authored key order and nested Tasks stay typed ([]TaskConfig).
func (c *OrgConfig) UnmarshalJSON(data []byte) error {
	var wire struct {
		ID       string          `json:"id"`
		Org      string          `json:"org,omitempty"`
		Version  string          `json:"version"`
		Timezone string          `json:"timezone"`
		Domain   DomainConfig    `json:"domain,omitzero"`
		Catalogs map[string]any  `json:"catalogs,omitempty"`
		QR       *QrConfig       `json:"qr,omitempty"`
		DPP      *DPPConfig      `json:"dpp,omitempty"`
		Stream   *StreamConfig   `json:"stream,omitempty"`
		RoleDefs []RoleDef       `json:"roleDefs,omitempty"`
		Roles    []string        `json:"roles,omitempty"`
		Jobs     json.RawMessage `json:"jobs"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	jobs, err := decodeOrderedJobs(wire.Jobs)
	if err != nil {
		return err
	}
	c.ID = wire.ID
	c.Org = wire.Org
	c.Version = wire.Version
	c.Timezone = wire.Timezone
	c.Domain = wire.Domain
	c.Catalogs = wire.Catalogs
	c.QR = wire.QR
	c.DPP = wire.DPP
	c.Stream = wire.Stream
	c.RoleDefs = append([]RoleDef(nil), wire.RoleDefs...)
	c.Roles = wire.Roles
	c.Jobs = jobs
	return nil
}

func decodeOrderedJobs(data json.RawMessage) (OrderedObject, error) {
	if len(data) == 0 || string(data) == "null" {
		return OrderedObject{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return OrderedObject{}, err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		return OrderedObject{}, fmt.Errorf("org config jobs: expected '{', got %v", tok)
	}
	out := newOrderedObject()
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return OrderedObject{}, err
		}
		key, ok := keyTok.(string)
		if !ok {
			return OrderedObject{}, fmt.Errorf("org config jobs: expected string key, got %T", keyTok)
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return OrderedObject{}, err
		}
		var job Job
		if err := json.Unmarshal(raw, &job); err != nil {
			return OrderedObject{}, fmt.Errorf("org config job %q: %w", key, err)
		}
		out.Set(key, job)
	}
	tok, err = dec.Token()
	if err != nil {
		return OrderedObject{}, err
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '}' {
		return OrderedObject{}, fmt.Errorf("org config jobs: expected '}', got %v", tok)
	}
	return out, nil
}

// AsJob returns a typed Job. OrgConfig JSON decode stores Job; callers still
// coerce in case a store left a raw message.
func AsJob(v any) (Job, bool) {
	if v == nil {
		return Job{}, false
	}
	if j, ok := v.(Job); ok {
		return j, true
	}
	if raw, ok := v.(json.RawMessage); ok {
		var out Job
		if err := json.Unmarshal(raw, &out); err != nil {
			return Job{}, false
		}
		return out, true
	}
	return Job{}, false
}

// normalizeOrgConfigJobs reifies any remaining non-Job values after Get.
// OrgConfig.UnmarshalJSON already stores typed Job; this covers RawMessage.
func normalizeOrgConfigJobs(cfg *OrgConfig) {
	if cfg == nil || cfg.Jobs.Values == nil {
		return
	}
	for _, key := range cfg.Jobs.Keys {
		v, ok := cfg.Jobs.Values[key]
		if !ok {
			continue
		}
		if _, ok := v.(Job); ok {
			continue
		}
		if job, ok := AsJob(v); ok {
			cfg.Jobs.Values[key] = job
		}
	}
}

// Job is a top-level authored chapter (intake, line, …).
type Job struct {
	Repeatable bool   `json:"repeatable"`
	InstanceID string `json:"instanceId"`
	Label      string `json:"label"`
	Title      string `json:"title,omitempty"`
	StartLabel string `json:"startLabel,omitempty"`
	// SeedField names the ?seed.<field>= query key for each-row provisional starts
	// (row entity id). That seed value binds as $instance.id for form projection
	// (ProjectionSeedID) and for provisional Worklist / timeline / QR
	// readyWhen when Commit JobInstanceID is empty. When empty, seedBindingOf
	// falls back only for a simple $.field InstanceID. Jobs under stream each
	// with a derived InstanceID must set SeedField — Config load rejects the gap.
	SeedField string `json:"seedField,omitempty"`
	// Color is optional board chrome (CSS color) for Job card left border.
	Color      string       `json:"color,omitempty"`
	StartsWhen *StartsWhen  `json:"startsWhen,omitempty"`
	Tasks      []TaskConfig `json:"tasks"`
}

// UnmarshalJSON validates unique non-empty Task ids after decode.
func (j *Job) UnmarshalJSON(data []byte) error {
	type wire Job
	var w wire
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	if err := validateTaskConfigs(w.Tasks); err != nil {
		return err
	}
	*j = Job(w)
	return nil
}

// StartsWhen is a Job-level start gate over Submissions of a named Task path.
type StartsWhen struct {
	Task       StartsWhenRef `json:"task"`
	Quantifier string        `json:"quantifier"`
}

// StartsWhenRef addresses a Task as jobId + taskId (Task path job/task).
type StartsWhenRef struct {
	JobID  string `json:"jobId"`
	TaskID string `json:"taskId"`
}

func ValidateOrgConfig(cfg OrgConfig) error {
	if err := validateTimezone(cfg); err != nil {
		return err
	}
	if err := validateDomainConfig(cfg); err != nil {
		return err
	}
	if err := validateCatalogColors(cfg.Catalogs); err != nil {
		return err
	}
	if err := ValidateStreamConfig(cfg); err != nil {
		return err
	}
	if err := validateTaskRoles(cfg); err != nil {
		return err
	}
	if err := validateTaskChrome(cfg); err != nil {
		return err
	}
	if err := ValidateDPPConfig(cfg); err != nil {
		return err
	}
	if err := ValidateRecapConfig(cfg); err != nil {
		return err
	}
	if err := ValidateDoneWhenConfig(cfg); err != nil {
		return err
	}
	if err := validateTaskInputFields(cfg); err != nil {
		return err
	}
	if err := validateTaskFileFields(cfg); err != nil {
		return err
	}
	if err := validateTaskSchemas(cfg); err != nil {
		return err
	}
	if err := validateOnSubmitKeys(cfg); err != nil {
		return err
	}
	if err := validateSubmitCloses(cfg); err != nil {
		return err
	}
	if err := validateReferencing(cfg); err != nil {
		return err
	}
	return validateNoSubmissionsBinding(cfg)
}

// Without a roles list the Tasks themselves define the roles, so there is
// nothing to check them against.
func validateTaskRoles(cfg OrgConfig) error {
	if len(cfg.RoleDefs) == 0 {
		return nil
	}
	known := make([]string, len(cfg.RoleDefs))
	for i, def := range cfg.RoleDefs {
		known[i] = def.Slug
	}
	for _, jobID := range cfg.Jobs.Keys {
		job, ok := AsJob(cfg.Jobs.Values[jobID])
		if !ok {
			continue
		}
		for _, t := range job.Tasks {
			// rolesFromTask drops what it cannot read, so a shorter result
			// means a malformed value.
			list, isList := t["roles"].([]any)
			roles := rolesFromTask(t)
			if t["roles"] != nil && !isList || len(roles) != len(list) {
				return fmt.Errorf("jobs.%s Task %q: roles must be a list of non-empty strings", jobID, t.ID())
			}
			if len(roles) == 0 {
				return fmt.Errorf("jobs.%s Task %q: roles is missing, so nobody could complete it", jobID, t.ID())
			}
			for _, role := range roles {
				if !slices.Contains(known, role) {
					return fmt.Errorf("jobs.%s Task %q: unknown role %q (known: %s)", jobID, t.ID(), role, strings.Join(known, ", "))
				}
			}
		}
	}
	return nil
}
