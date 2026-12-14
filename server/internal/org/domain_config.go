package org

import (
	"fmt"
	"strings"
)

// DomainConfig is the typed `domain` block of an Org Config.
type DomainConfig struct {
	Entities map[string]EntityKindSpec `json:"entities,omitempty" yaml:"entities"`
}

// EntityKindSpec is one entity kind under `domain.entities`.
type EntityKindSpec struct {
	Fields []string `json:"fields,omitempty" yaml:"fields"`
}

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

func validateDomainConfig(cfg OrgConfig) error {
	for kind, spec := range cfg.Domain.Entities {
		for i, name := range spec.Fields {
			if strings.TrimSpace(name) == "" {
				return fmt.Errorf("org: domain.entities.%s.fields[%d] must be a non-empty string", kind, i)
			}
		}
	}
	return nil
}
