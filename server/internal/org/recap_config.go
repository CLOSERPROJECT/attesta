package org

import (
	"fmt"
	"slices"
)

// ValidateOrgConfig runs whole-config validators used at Config load and Commit prep.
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
	return validateNoSubmissionsBinding(cfg)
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

// validateTaskScope checks the optional Task scope against the Task schema,
// the catalog, and (when the Task has a recap) the recap entity's facts.
func validateTaskScope(t TaskConfig, prefix string, fieldsByKind map[string][]string, catalogs map[string]any) error {
	scope, err := taskScope(t)
	if err != nil {
		return fmt.Errorf("%s %q: %w", prefix, t.ID(), err)
	}
	if scope == nil {
		return nil
	}
	id := t.ID()
	if !taskSubmitMany(t) {
		return fmt.Errorf("%s %q: scope is not allowed when submit is once", prefix, id)
	}
	if _, _, err := resolveEnumCatalog(scope.From, catalogs); err != nil {
		return fmt.Errorf("%s %q: scope.from: %w", prefix, id, err)
	}
	schema, _ := taskPayload(t)["schema"].(map[string]any)
	props, _ := schema["properties"].(map[string]any)
	if _, ok := props[scope.Field]; !ok {
		return fmt.Errorf("%s %q: scope.field %q is not a property of schema", prefix, id, scope.Field)
	}
	if !schemaRequires(schema, scope.Field) {
		return fmt.Errorf("%s %q: scope.field %q must be listed in schema.required", prefix, id, scope.Field)
	}
	spec, err := taskRecap(t)
	if err != nil || spec == nil {
		return nil
	}
	if !slices.Contains(fieldsByKind[spec.Entity], scope.Field) {
		return fmt.Errorf("%s %q: scope.field %q not a fact of domain.entities.%s", prefix, id, scope.Field, spec.Entity)
	}
	for i, col := range spec.Columns {
		if col.Field == scope.Field {
			return fmt.Errorf("%s %q: recap.columns[%d].field %q duplicates scope.field", prefix, id, i, col.Field)
		}
	}
	return nil
}

func schemaRequires(schema map[string]any, field string) bool {
	switch req := schema["required"].(type) {
	case []any:
		for _, r := range req {
			if s, _ := r.(string); s == field {
				return true
			}
		}
	case []string:
		return slices.Contains(req, field)
	}
	return false
}
