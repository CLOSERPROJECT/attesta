package org

import (
	"fmt"
)

// Entity numbering (ADR-0021): Commit assigns via assignEntityNumber; chrome preview
// peeks the same bucket and next N without reserving. Bucket selection and next-id
// formatting live here so Commit and chrome prep share one tested law.

// resolveNumberBucket evaluates the kind's bucket expression over facts and $day.
// An empty Bucket means the kind's single counter ("" key).
func resolveNumberBucket(kind EntityType, spec EntityNumbering, facts map[string]any, day string) (string, error) {
	if spec.Bucket == "" {
		return "", nil
	}
	got, err := evaluateExpr(spec.Bucket, facts, ExprBindings{"day": day})
	if err != nil {
		return "", TransformError{Kind: "jsonata", Message: err.Error()}
	}
	return requireNonEmptyString(got, string(kind)+" number bucket")
}

// peekNextNumber returns the next N for kind/bucket without writing counters.
func peekNextNumber(counters map[string]map[string]int64, kind, bucket string) int64 {
	return counters[kind][bucket] + 1
}

// formatNumberedID evaluates the kind's id expression with $n, $day, and $yymmdd.
func formatNumberedID(kind EntityType, spec EntityNumbering, facts map[string]any, day string, n int64) (string, error) {
	yymmdd := compactDay(day)
	if yymmdd == "" {
		return "", TransformError{Kind: "type", Message: fmt.Sprintf("numbering %s needs a plant day (is the Config timezone usable?)", kind)}
	}
	got, err := evaluateExpr(spec.ID, facts, ExprBindings{"n": float64(n), "day": day, "yymmdd": yymmdd})
	if err != nil {
		return "", TransformError{Kind: "jsonata", Message: err.Error()}
	}
	return requireNonEmptyString(got, string(kind)+" number id")
}

// PreviewEntityNumber resolves the draft's bucket and peeks the next N. It never
// reserves a counter (ADR-0021: $next must not reserve).
func PreviewEntityNumber(counters map[string]map[string]int64, kind EntityType, spec EntityNumbering, facts map[string]any, day string) (EntityNumber, error) {
	if compactDay(day) == "" {
		return EntityNumber{}, TransformError{Kind: "type", Message: fmt.Sprintf("numbering %s needs a plant day (is the Config timezone usable?)", kind)}
	}
	bucket, err := resolveNumberBucket(kind, spec, facts, day)
	if err != nil {
		return EntityNumber{}, err
	}
	return EntityNumber{Bucket: bucket, N: peekNextNumber(counters, string(kind), bucket)}, nil
}

// assignEntityNumber takes the next number of the entity's bucket in working, writes
// it to the number field of facts when declared, formats the id, and reserves the
// counter. Callers must pass a working Domain they own.
func assignEntityNumber(working *Domain, kind EntityType, spec EntityNumbering, facts map[string]any, day string) (string, *EntityNumber, error) {
	preview, err := PreviewEntityNumber(working.Counters, kind, spec, facts, day)
	if err != nil {
		return "", nil, err
	}
	if spec.Field != "" {
		facts[spec.Field] = float64(preview.N)
	}
	id, err := formatNumberedID(kind, spec, facts, day, preview.N)
	if err != nil {
		return "", nil, err
	}
	setCounter(working, string(kind), preview.Bucket, preview.N)
	return id, &preview, nil
}

// numberingForChrome peeks $next.<kind> for readonly chrome over a draft snapshot.
// Wire: nil only when chrome has no $next refs; otherwise a non-nil map (possibly
// empty when every kind fails to resolve). Kinds that fail are omitted from the
// map, not the key. Does not reserve counters (ADR-0021).
func numberingForChrome(cfg OrgConfig, domain Domain, chrome []ChromeRule, draft map[string]any, day string) map[string]int64 {
	var out map[string]int64
	seen := map[string]struct{}{}
	hasNext := false
	for _, c := range chrome {
		if c.Kind != "readonly" {
			continue
		}
		for _, m := range nextKindRE.FindAllStringSubmatch(c.Expr, -1) {
			hasNext = true
			kind := m[1]
			if _, ok := seen[kind]; ok {
				continue
			}
			seen[kind] = struct{}{}
			spec := cfg.Domain.Entities[kind].Number
			if spec == nil {
				continue
			}
			preview, err := PreviewEntityNumber(domain.Counters, EntityType(kind), *spec, draft, day)
			if err != nil {
				continue
			}
			if out == nil {
				out = map[string]int64{}
			}
			out[kind] = preview.N
		}
	}
	if hasNext && out == nil {
		return map[string]int64{}
	}
	return out
}
