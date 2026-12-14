package org

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"time"
)

// exprDomain is a Domain as expressions see it. Build one per projection call and
// never keep it: the bag is a snapshot, so a Domain changed afterwards needs a new one.
type exprDomain struct {
	Domain
	catalogs map[string]any
	today    string
	bag      map[string]any
}

// today is the plant day $today binds; "" leaves it unbound.
func newExprDomain(d Domain, catalogs map[string]any, today string) *exprDomain {
	return &exprDomain{Domain: d, catalogs: catalogs, today: today}
}

// configExprDomain is the entry for reads, which evaluate at request time: $today is the plant
// day of now. Commit evaluates against its own clock, so it uses newExprDomain with plantDay.
func configExprDomain(cfg OrgConfig, d Domain, now time.Time) *exprDomain {
	return newExprDomain(d, cfg.Catalogs, plantDay(cfg, now))
}

// bindings returns a fresh top-level map on every call: callers add $instance.label,
// $value and aliases. The shared $domain bag below it must stay untouched.
func (e *exprDomain) bindings(jobInstanceID string, stream *streamBinding) ExprBindings {
	if e.bag == nil {
		e.bag = domainBag(e.Domain)
	}
	b := ExprBindings{
		"domain":   e.bag,
		"catalogs": catalogsBag(e.catalogs),
	}
	if e.today != "" {
		b["today"] = e.today
	}
	if jobInstanceID != "" {
		b["instance"] = map[string]any{"id": jobInstanceID}
	}
	bindStream(b, stream)
	return b
}

// domainBag holds entity kinds only; Submissions are read by address in Go projections (ADR-0020).
func domainBag(d Domain) map[string]any {
	entityMaps := d.EntityMaps()
	bag := make(map[string]any, len(entityMaps))
	for kind, m := range entityMaps {
		bag[kind] = entityMapToAny(m)
	}
	return bag
}

var submissionsBindingRE = regexp.MustCompile(`\$domain\s*(\.\s*submissions\b|\[\s*["']submissions["']\s*\])`)

// validateNoSubmissionsBinding rejects Config strings that read $domain.submissions, which
// domainBag no longer binds.
func validateNoSubmissionsBinding(cfg OrgConfig) error {
	return walkConfigStrings(cfg, func(path, s string) error {
		if submissionsBindingRE.MatchString(s) {
			return fmt.Errorf("%s: $domain.submissions is not bound (ADR-0020)", path)
		}
		return nil
	})
}

// walkConfigStrings calls fn on every string of the Config's stored JSON encoding, so every
// expression is covered without a per-field walker. Keys are visited in sorted order.
func walkConfigStrings(cfg OrgConfig, fn func(path, s string) error) error {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	var tree any
	if err := json.Unmarshal(raw, &tree); err != nil {
		return err
	}
	return walkStrings(tree, "", fn)
}

func walkStrings(node any, path string, fn func(path, s string) error) error {
	switch v := node.(type) {
	case string:
		return fn(path, v)
	case []any:
		for i, item := range v {
			if err := walkStrings(item, fmt.Sprintf("%s[%d]", path, i), fn); err != nil {
				return err
			}
		}
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			child := k
			if path != "" {
				child = path + "." + k
			}
			if err := walkStrings(v[k], child, fn); err != nil {
				return err
			}
		}
	}
	return nil
}
