package org

import (
	"fmt"
	"reflect"
	"regexp"
	"strconv"

	"github.com/blues/jsonata-go/jtypes"
)

const referencingBinding = "referencing"

// gateBindings are the Domain bindings plus `$referencing(kind, ref, id)`, for the
// expressions of a Task that every projection evaluates once per row: a filter over
// `$domain.<kind>.*` there reads every entity of the kind for every row.
func (e *exprDomain) gateBindings(jobInstanceID string, stream *streamBinding) ExprBindings {
	b := e.bindings(jobInstanceID, stream)
	b[referencingBinding] = referencing{e}
	return b
}

// referencing is `$referencing(kind, ref, id)`: the entities of kind whose ref field holds
// id, in id order, and an empty array when there are none or id is undefined. It
// implements the library's Callable itself because it then has no state an evaluation
// writes on, so evaluations running together can share it.
type referencing struct{ ev *exprDomain }

func (referencing) Name() string    { return referencingBinding }
func (referencing) ParamCount() int { return 3 }

func (r referencing) Call(args []reflect.Value) (reflect.Value, error) {
	if len(args) != r.ParamCount() {
		return reflect.Value{}, fmt.Errorf("$referencing takes a kind, a ref field and an id, got %d argument(s)", len(args))
	}
	kind, kindOK := jtypes.AsString(args[0])
	field, fieldOK := jtypes.AsString(args[1])
	if !kindOK || !fieldOK {
		return reflect.Value{}, fmt.Errorf("$referencing: the kind and the ref field must be strings")
	}
	found := []any{}
	if !args[2].IsValid() {
		return reflect.ValueOf(found), nil
	}
	id, ok := jtypes.AsString(args[2])
	if !ok {
		return reflect.Value{}, fmt.Errorf("$referencing(%q, %q): the id must be a string", kind, field)
	}
	for _, entityID := range r.ev.idsByEntityFieldValue(kind, field, id) {
		found = append(found, r.ev.Entities[kind][entityID])
	}
	return reflect.ValueOf(found), nil
}

var (
	referencingAnyRE = regexp.MustCompile(`\$referencing\b`)
	// Matches a masked expression (maskExprLiterals): backticks quote a name, not a string.
	referencingCallRE = regexp.MustCompile(`\$referencing\s*\(\s*(?:"(\d+)"|'(\d+)')\s*,\s*(?:"(\d+)"|'(\d+)')\s*,`)
	taskGatePathRE    = regexp.MustCompile(`^jobs\..+\.tasks\[\d+\]\.(readyWhen|doneWhen|blockedReason)$`)
)

// validateReferencing requires every `$referencing` to sit where it is bound and to name a
// declared ref: anywhere else it is undefined, and an undeclared field finds nothing.
func validateReferencing(cfg OrgConfig) error {
	return walkConfigStrings(cfg, func(path, s string) error {
		masked, literals := maskExprLiterals(s)
		reads := len(referencingAnyRE.FindAllString(masked, -1))
		if reads == 0 {
			return nil
		}
		if !taskGatePathRE.MatchString(path) {
			return fmt.Errorf("org: %s: $referencing is bound only in a Task's readyWhen, doneWhen expression and blockedReason", path)
		}
		calls := referencingCallRE.FindAllStringSubmatch(masked, -1)
		if len(calls) != reads {
			return fmt.Errorf(`org: %s: $referencing must be called with a quoted kind and ref field: $referencing("kind", "ref", id)`, path)
		}
		for _, c := range calls {
			literal := func(index string) string {
				i, _ := strconv.Atoi(index)
				return literals[i]
			}
			kind, field := literal(c[1]+c[2]), literal(c[3]+c[4])
			spec, ok := cfg.Domain.Entities[kind]
			if !ok {
				return fmt.Errorf("org: %s: $referencing: kind %q not in domain.entities", path, kind)
			}
			if _, ok := spec.Refs[field]; !ok {
				return fmt.Errorf("org: %s: $referencing: %q is not a ref of %q (domain.entities.%s.refs)", path, field, kind, kind)
			}
		}
		return nil
	})
}
