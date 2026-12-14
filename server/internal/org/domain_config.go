package org

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/blues/jsonata-go"
)

// DomainConfig is the typed `domain` block of an Org Config.
type DomainConfig struct {
	Entities map[string]EntityKindSpec `json:"entities,omitempty" yaml:"entities"`
}

// EntityKindSpec is one entity kind under `domain.entities`.
type EntityKindSpec struct {
	Fields []string         `json:"fields,omitempty" yaml:"fields"`
	Number *EntityNumbering `json:"number,omitempty" yaml:"number"`
	// OpenWhile keeps an entity open after the Org stream instance that minted it
	// closes, for as long as it holds over the entity's facts (`$`; no variables).
	OpenWhile string `json:"openWhile,omitempty" yaml:"openWhile"`
}

// EntityNumbering declares how Commit numbers a kind's mints (ADR-0021).
type EntityNumbering struct {
	Bucket string `json:"bucket,omitempty" yaml:"bucket"`
	Field  string `json:"field,omitempty" yaml:"field"`
	ID     string `json:"id" yaml:"id"`
}

// Variables each numbering expression may read. They are checked statically
// because an unbound variable evaluates to undefined, and `'C-' & $nn` would
// quietly mint the id `C-`. openWhile reads none.
var (
	numberBucketVars = []string{"day"}
	numberIDVars     = []string{"n", "day", "yymmdd"}
)

// nextKindRE finds `$next.<kind>` in chrome expressions.
var nextKindRE = regexp.MustCompile(`\$next\s*\.\s*([A-Za-z_]\w*)`)

var (
	quotedLiteralRE = regexp.MustCompile(`'(?:[^'\\]|\\.)*'|"(?:[^"\\]|\\.)*"|` + "`[^`]*`")
	variableRE      = regexp.MustCompile(`\$([A-Za-z_]\w*)(\s*\()?`)
)

// EntityKindsFromConfig returns domain.entities keys; nil means unrestricted.
func EntityKindsFromConfig(cfg OrgConfig) map[string]struct{} {
	if len(cfg.Domain.Entities) == 0 {
		return nil
	}
	out := make(map[string]struct{}, len(cfg.Domain.Entities))
	for kind := range cfg.Domain.Entities {
		out[kind] = struct{}{}
	}
	return out
}

// fieldsByKind returns each kind's declared field names. Kinds without a fields list are omitted.
func (d DomainConfig) fieldsByKind() map[string][]string {
	out := map[string][]string{}
	for kind, spec := range d.Entities {
		if spec.Fields == nil {
			continue
		}
		names := make([]string, len(spec.Fields))
		for i, name := range spec.Fields {
			names[i] = strings.TrimSpace(name)
		}
		out[kind] = names
	}
	return out
}

func (d DomainConfig) sortedKinds() []string {
	kinds := make([]string, 0, len(d.Entities))
	for kind := range d.Entities {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	return kinds
}

func validateDomainConfig(cfg OrgConfig) error {
	for _, kind := range cfg.Domain.sortedKinds() {
		spec := cfg.Domain.Entities[kind]
		for i, name := range spec.Fields {
			if strings.TrimSpace(name) == "" {
				return fmt.Errorf("org: domain.entities.%s.fields[%d] must be a non-empty string", kind, i)
			}
		}
		if spec.Number != nil {
			if err := validateNumbering(kind, spec); err != nil {
				return err
			}
		}
		if err := validateExprVariables("domain.entities."+kind+".openWhile", spec.OpenWhile, nil); err != nil {
			return err
		}
	}
	if err := validateTransformsAgainstDomain(cfg); err != nil {
		return err
	}
	return validateNextReferences(cfg)
}

func validateNumbering(kind string, spec EntityKindSpec) error {
	n := spec.Number
	path := "domain.entities." + kind + ".number"
	if strings.TrimSpace(n.ID) == "" {
		return fmt.Errorf("org: %s.id is required", path)
	}
	if n.Field != "" && !containsString(spec.Fields, n.Field) {
		return fmt.Errorf("org: %s.field %q is not in domain.entities.%s.fields", path, n.Field, kind)
	}
	for _, e := range []struct {
		name, expr string
		allowed    []string
	}{
		{"bucket", n.Bucket, numberBucketVars},
		{"id", n.ID, numberIDVars},
	} {
		if err := validateExprVariables(path+"."+e.name, e.expr, e.allowed); err != nil {
			return err
		}
	}
	return nil
}

// validateExprVariables compiles expr and rejects any variable outside allowed.
// A blank expression is absent, not an error.
func validateExprVariables(path, expr string, allowed []string) error {
	if strings.TrimSpace(expr) == "" {
		return nil
	}
	if _, err := jsonata.Compile(expr); err != nil {
		return fmt.Errorf("org: %s: %w", path, err)
	}
	for _, name := range exprVariables(expr) {
		if containsString(allowed, name) {
			continue
		}
		if len(allowed) == 0 {
			return fmt.Errorf("org: %s: $%s is not bound (no variables are)", path, name)
		}
		return fmt.Errorf("org: %s: $%s is not bound (allowed: $%s)", path, name, strings.Join(allowed, ", $"))
	}
	return nil
}

// exprVariables lists the variables an expression reads, minus function calls and
// anything inside a quoted literal.
func exprVariables(expr string) []string {
	stripped := quotedLiteralRE.ReplaceAllString(expr, "''")
	seen := map[string]struct{}{}
	var out []string
	for _, m := range variableRE.FindAllStringSubmatch(stripped, -1) {
		if m[2] != "" {
			continue
		}
		if _, dup := seen[m[1]]; dup {
			continue
		}
		seen[m[1]] = struct{}{}
		out = append(out, m[1])
	}
	return out
}

// validateTransformsAgainstDomain parses every Task transform at load so the
// numbering rules (no id on numbered mints, no writes to a number field) fail
// the Config rather than the first Commit.
func validateTransformsAgainstDomain(cfg OrgConfig) error {
	if cfg.Jobs.Values == nil {
		return nil
	}
	for _, jobID := range cfg.Jobs.Keys {
		job, ok := AsJob(cfg.Jobs.Values[jobID])
		if !ok {
			continue
		}
		for i, t := range job.Tasks {
			transform, ok := taskOnSubmitTransform(taskPayload(t))
			if !ok {
				continue
			}
			if _, err := parseTransformOps(transform, cfg.Domain.Entities); err != nil {
				return fmt.Errorf("org: jobs.%s.tasks[%d] %q: %w", jobID, i, t.ID(), err)
			}
		}
	}
	return nil
}

// validateNextReferences requires every `$next.<kind>` to name a numbered kind.
func validateNextReferences(cfg OrgConfig) error {
	return walkConfigStrings(cfg, func(path, s string) error {
		for _, m := range nextKindRE.FindAllStringSubmatch(s, -1) {
			if cfg.Domain.Entities[m[1]].Number == nil {
				return fmt.Errorf("%s: $next.%s names a kind with no domain.entities.%s.number", path, m[1], m[1])
			}
		}
		return nil
	})
}
