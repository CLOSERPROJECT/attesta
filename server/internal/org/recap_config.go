package org

import (
	"fmt"
	"slices"
	"strings"
)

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

// validateOnSubmitKeys refuses a misspelled effect, which would never run.
func validateOnSubmitKeys(cfg OrgConfig) error {
	known := []string{"transform", "http", "passport", "close"}
	for _, jobID := range cfg.Jobs.Keys {
		job, _ := AsJob(cfg.Jobs.Values[jobID])
		for i, t := range job.Tasks {
			onSubmit, _ := t["onSubmit"].(map[string]any)
			for _, key := range sortedKeys(onSubmit) {
				if !slices.Contains(known, key) {
					return fmt.Errorf("jobs.%s.tasks[%d] %q: onSubmit: unknown key %q (known: %s)", jobID, i, t.ID(), key, strings.Join(known, ", "))
				}
			}
		}
	}
	return nil
}

// Reserved recap column field: entity map key (TaskRecapRow.key), not a Domain field.
const taskRecapFieldID = "id"

func validRecapFormat(format string) bool {
	return format == taskRecapFormatCheck
}

// ValidateRecapConfig walks Jobs/Tasks and checks optional Task recap blocks
// against the kind's facts: domain.entities.<kind>.fields plus its refs (names only). Reserved field "id" is allowed.
func ValidateRecapConfig(cfg OrgConfig) error {
	fieldsByKind := cfg.Domain.fieldsByKind()
	kinds := EntityKindsFromConfig(cfg)

	if cfg.Jobs.Values == nil {
		return nil
	}
	for _, jobID := range cfg.Jobs.Keys {
		job, ok := AsJob(cfg.Jobs.Values[jobID])
		if !ok {
			continue
		}
		for i, t := range job.Tasks {
			prefix := fmt.Sprintf("jobs.%s.tasks[%d]", jobID, i)
			if err := validateTaskRecap(t, prefix, kinds, fieldsByKind, cfg.Catalogs); err != nil {
				return err
			}
			if err := validateTaskScope(t, prefix, fieldsByKind, cfg.Catalogs); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateTaskRecap(
	t TaskConfig,
	prefix string,
	kinds map[string]struct{},
	fieldsByKind map[string][]string,
	catalogs map[string]any,
) error {
	spec, err := taskRecap(t)
	if err != nil {
		return fmt.Errorf("%s %q: %w", prefix, t.ID(), err)
	}
	if spec == nil {
		return nil
	}
	id := t.ID()
	if spec.Entity == "" {
		return fmt.Errorf("%s %q: recap.entity is required", prefix, id)
	}
	if kinds == nil {
		return fmt.Errorf("%s %q: recap.entity %q not in domain.entities", prefix, id, spec.Entity)
	}
	if _, ok := kinds[spec.Entity]; !ok {
		return fmt.Errorf("%s %q: recap.entity %q not in domain.entities", prefix, id, spec.Entity)
	}
	allowed, ok := fieldsByKind[spec.Entity]
	if !ok {
		return fmt.Errorf("%s %q: domain.entities.%s must declare fields for recap", prefix, id, spec.Entity)
	}
	if len(spec.Columns) == 0 {
		return fmt.Errorf("%s %q: recap.columns requires at least one column", prefix, id)
	}
	allowedSet := make(map[string]struct{}, len(allowed))
	for _, f := range allowed {
		allowedSet[f] = struct{}{}
	}
	seen := make(map[string]struct{}, len(spec.Columns))
	for i, col := range spec.Columns {
		if _, dup := seen[col.Field]; dup {
			return fmt.Errorf("%s %q: recap.columns[%d].field %q is duplicate", prefix, id, i, col.Field)
		}
		seen[col.Field] = struct{}{}
		if col.Format != "" {
			if !validRecapFormat(col.Format) {
				return fmt.Errorf("%s %q: recap.columns[%d].format %q is not supported (want %q)", prefix, id, i, col.Format, taskRecapFormatCheck)
			}
			if col.LabelsFrom != "" {
				return fmt.Errorf("%s %q: recap.columns[%d].format %q cannot combine with labelsFrom", prefix, id, i, col.Format)
			}
			if col.Field == taskRecapFieldID {
				return fmt.Errorf("%s %q: recap.columns[%d].format not allowed on reserved field %q", prefix, id, i, taskRecapFieldID)
			}
		}
		if col.Field == taskRecapFieldID {
			if col.LabelsFrom != "" {
				return fmt.Errorf("%s %q: recap.columns[%d].labelsFrom not allowed on reserved field %q", prefix, id, i, taskRecapFieldID)
			}
			continue
		}
		if _, ok := allowedSet[col.Field]; !ok {
			return fmt.Errorf("%s %q: recap.columns[%d].field %q not a fact of domain.entities.%s", prefix, id, i, col.Field, spec.Entity)
		}
		if col.LabelsFrom == "" {
			continue
		}
		if _, _, err := resolveEnumCatalog(col.LabelsFrom, catalogs); err != nil {
			return fmt.Errorf("%s %q: recap.columns[%d].labelsFrom: %w", prefix, id, i, err)
		}
	}
	return nil
}
