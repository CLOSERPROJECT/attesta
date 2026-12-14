package org

import (
	"fmt"
	"sort"
	"strings"
)

type transformMintOp struct {
	Entity EntityType
	As     string
	ID     any
	Set    map[string]any
}

type transformMintManyOp struct {
	Entity EntityType
	Count  any
	ID     any
	Set    map[string]any
}

type transformPatchEachOp struct {
	Entity EntityType
	Set    map[string]any
}

type transformPatchOp struct {
	Entity EntityType
	ID     any
	Set    map[string]any
}

// bind replaces `$` for later ops; it does not emit a MutateOp.
type transformBindOp struct {
	Expr string
}

type transformOp interface {
	transformOpTag()
}

func (transformMintOp) transformOpTag()      {}
func (transformMintManyOp) transformOpTag()  {}
func (transformPatchEachOp) transformOpTag() {}
func (transformPatchOp) transformOpTag()     {}
func (transformBindOp) transformOpTag()      {}

type TransformError struct {
	Kind    string
	Message string
	Op      string
}

func (e TransformError) Error() string {
	if e.Kind == "unsupported-op" {
		return "unsupported op: " + e.Op
	}
	if e.Message == "" {
		return "org: transform " + e.Kind
	}
	return "org: transform " + e.Kind + ": " + e.Message
}

type RunTransformInput struct {
	JobID         string
	TaskID        string
	JobInstanceID string
	UserID        string
	Facts         map[string]any
	Transform     any
	Entities      map[string]EntityKindSpec // config domain.entities; empty = unrestricted
	Catalogs      map[string]any
	// Today is calendar YYYY-MM-DD ($today) for plant date-stamp mint exprs.
	Today string
	// Stream binds $stream for transform exprs (nil ⇒ unbound).
	Stream *streamBinding
}

type RunTransformResult struct {
	Request  MutateRequest
	Bindings ExprBindings
}

func parseTransformOps(transform any, entities map[string]EntityKindSpec) ([]transformOp, error) {
	rawList, ok := transform.([]any)
	if !ok {
		return nil, TransformError{Kind: "invalid-transform", Message: "transform must be an array of ops"}
	}
	ops := make([]transformOp, 0, len(rawList))
	for _, raw := range rawList {
		m, ok := raw.(map[string]any)
		if !ok {
			return nil, TransformError{Kind: "invalid-transform", Message: "each op needs a string op field"}
		}
		opName, _ := m["op"].(string)
		if opName == "" {
			return nil, TransformError{Kind: "invalid-transform", Message: "each op needs a string op field"}
		}
		switch opName {
		case "mint":
			entity, set, err := requireEntitySet(m, entities, "mint")
			if err != nil {
				return nil, err
			}
			as, _ := m["as"].(string)
			ops = append(ops, transformMintOp{Entity: entity, As: as, ID: m["id"], Set: set})
		case "mintMany":
			entity, set, err := requireEntitySet(m, entities, "mintMany")
			if err != nil {
				return nil, err
			}
			ops = append(ops, transformMintManyOp{Entity: entity, Count: m["count"], ID: m["id"], Set: set})
		case "patchEach":
			entity, set, err := requireEntitySet(m, entities, "patchEach")
			if err != nil {
				return nil, err
			}
			ops = append(ops, transformPatchEachOp{Entity: entity, Set: set})
		case "patch":
			entity, set, err := requireEntitySet(m, entities, "patch")
			if err != nil {
				return nil, err
			}
			if _, has := m["id"]; !has {
				return nil, TransformError{Kind: "invalid-transform", Message: "patch requires entity + id + set"}
			}
			ops = append(ops, transformPatchOp{Entity: entity, ID: m["id"], Set: set})
		case "bind":
			expr, _ := m["expr"].(string)
			if strings.TrimSpace(expr) == "" {
				return nil, TransformError{Kind: "invalid-transform", Message: "bind requires expr"}
			}
			ops = append(ops, transformBindOp{Expr: expr})
		default:
			return nil, TransformError{Kind: "unsupported-op", Op: opName}
		}
	}
	return ops, nil
}

func requireEntitySet(m map[string]any, entities map[string]EntityKindSpec, op string) (EntityType, map[string]any, error) {
	entityRaw, _ := m["entity"].(string)
	if entityRaw == "" {
		return "", nil, TransformError{Kind: "invalid-transform", Message: op + " requires entity + set"}
	}
	if len(entities) > 0 {
		if _, ok := entities[entityRaw]; !ok {
			return "", nil, TransformError{
				Kind:    "invalid-transform",
				Message: fmt.Sprintf("%s entity %q not in domain.entities", op, entityRaw),
			}
		}
	}
	set, ok := m["set"].(map[string]any)
	if !ok {
		return "", nil, TransformError{Kind: "invalid-transform", Message: op + " requires entity + set"}
	}
	if err := checkNumberedOp(m, entities[entityRaw]); err != nil {
		return "", nil, err
	}
	return EntityType(entityRaw), set, nil
}

// checkNumberedOp holds a transform op to its kind's numbering (ADR-0021): a numbered
// mint takes its id from the counter, so it carries none, and no op writes the number field.
func checkNumberedOp(m map[string]any, spec EntityKindSpec) error {
	op, _ := m["op"].(string)
	entity, _ := m["entity"].(string)
	if op == "mint" || op == "mintMany" {
		_, hasID := m["id"]
		switch {
		case spec.Number != nil && hasID:
			return TransformError{Kind: "invalid-transform", Message: fmt.Sprintf("%s of numbered entity %q must not carry id", op, entity)}
		case spec.Number == nil && !hasID:
			return TransformError{Kind: "invalid-transform", Message: fmt.Sprintf("%s of entity %q requires id", op, entity)}
		}
	}
	if spec.Number != nil && spec.Number.Field != "" {
		set, _ := m["set"].(map[string]any)
		if _, writes := set[spec.Number.Field]; writes {
			return TransformError{Kind: "invalid-transform", Message: fmt.Sprintf("%s of entity %q must not set %q, which numbering assigns", op, entity, spec.Number.Field)}
		}
	}
	return nil
}

// streamBinding is the Org stream evaluation context ($stream.key / $stream.id).
// Nil or empty Key leaves $stream unbound. Empty ID omits id (Play / pre-instance).
type streamBinding struct {
	Key string
	ID  string
}

func domainBindingsWith(domain Domain, jobInstanceID string, catalogs map[string]any, today string, stream *streamBinding) ExprBindings {
	return newExprDomain(domain, catalogs, today).bindings(jobInstanceID, stream)
}

func bindStream(bindings ExprBindings, stream *streamBinding) {
	if stream == nil || stream.Key == "" {
		return
	}
	s := map[string]any{"key": stream.Key}
	if stream.ID != "" {
		s["id"] = stream.ID
	}
	bindings["stream"] = s
}

func catalogsBag(catalogs map[string]any) map[string]any {
	if catalogs == nil {
		return map[string]any{}
	}
	return catalogs
}

func entityMapToAny(m EntityMap) map[string]any {
	out := make(map[string]any, len(m))
	for id, facts := range m {
		out[id] = facts
	}
	return out
}

// evalScalarResult distinguishes JSONata undefined (omit) from JSON null (unset patch).
type evalScalarResult struct {
	Value   any
	Defined bool
}

func evalScalar(raw any, input any, bindings ExprBindings) (evalScalarResult, error) {
	s, ok := raw.(string)
	if !ok {
		return evalScalarResult{Value: raw, Defined: true}, nil
	}
	// jsonata-go treats a nil $value binding as ErrUndefined; keep null for patch-unset.
	if s == "$value" {
		if v, ok := bindings["value"]; ok {
			return evalScalarResult{Value: v, Defined: true}, nil
		}
		return evalScalarResult{}, nil
	}
	value, err := evaluateExpr(s, input, bindings)
	if err != nil {
		return evalScalarResult{}, err
	}
	if value == nil {
		// evaluateExpr maps ErrUndefined → (nil, nil); also literal null.
		// Re-check: missing path is undefined (omit). We cannot tell apart here when
		// the library collapsed both — omit only when the var path is $value.* on nil.
		return evalScalarResult{}, nil
	}
	return evalScalarResult{Value: value, Defined: true}, nil
}

func evalSet(set map[string]any, input any, bindings ExprBindings) (map[string]any, error) {
	out := make(map[string]any, len(set))
	for key, raw := range set {
		got, err := evalScalar(raw, input, bindings)
		if err != nil {
			return nil, TransformError{Kind: "jsonata", Message: err.Error()}
		}
		if !got.Defined {
			continue
		}
		out[key] = got.Value
	}
	return out, nil
}

func requireNonEmptyString(value any, label string) (string, error) {
	s, ok := value.(string)
	if !ok || s == "" {
		return "", TransformError{Kind: "type", Message: label + " must evaluate to a non-empty string"}
	}
	return s, nil
}

func requireCount(value any) (int, error) {
	n, ok := intFromAny(value)
	if !ok || n < 0 {
		return 0, TransformError{Kind: "type", Message: "mintMany count must evaluate to a non-negative integer"}
	}
	return n, nil
}

// mintEntity evaluates one mint's facts and id. A numbered kind takes its id from its counter,
// after its facts, because the bucket and the id read them; any other kind evaluates the op's id first.
func mintEntity(working *Domain, input RunTransformInput, entity EntityType, idExpr any, setExprs map[string]any, facts any, bindings ExprBindings, idLabel string) (string, map[string]any, *EntityNumber, error) {
	if numbering := input.Entities[string(entity)].Number; numbering != nil {
		set, err := evalSet(setExprs, facts, bindings)
		if err != nil {
			return "", nil, nil, err
		}
		id, number, err := numberEntity(working, entity, *numbering, set, input.Today)
		if err != nil {
			return "", nil, nil, err
		}
		return id, set, number, nil
	}
	idGot, err := evalScalar(idExpr, facts, bindings)
	if err != nil {
		return "", nil, nil, TransformError{Kind: "jsonata", Message: err.Error()}
	}
	id, err := requireNonEmptyString(idGot.Value, idLabel)
	if err != nil {
		return "", nil, nil, err
	}
	set, err := evalSet(setExprs, facts, bindings)
	if err != nil {
		return "", nil, nil, err
	}
	return id, set, nil, nil
}

// numberEntity takes the next number of the entity's bucket in working, writes it to the
// number field of facts, and returns the id the kind's id expression gives it.
func numberEntity(working *Domain, kind EntityType, spec EntityNumbering, facts map[string]any, day string) (string, *EntityNumber, error) {
	yymmdd := compactDay(day)
	if yymmdd == "" {
		return "", nil, TransformError{Kind: "type", Message: fmt.Sprintf("numbering %s needs a plant day (is the Config timezone usable?)", kind)}
	}
	bucket := ""
	if spec.Bucket != "" {
		got, err := evaluateExpr(spec.Bucket, facts, ExprBindings{"day": day})
		if err != nil {
			return "", nil, TransformError{Kind: "jsonata", Message: err.Error()}
		}
		bucket, err = requireNonEmptyString(got, string(kind)+" number bucket")
		if err != nil {
			return "", nil, err
		}
	}
	n := working.Counters[string(kind)][bucket] + 1
	if spec.Field != "" {
		facts[spec.Field] = float64(n)
	}
	got, err := evaluateExpr(spec.ID, facts, ExprBindings{"n": float64(n), "day": day, "yymmdd": yymmdd})
	if err != nil {
		return "", nil, TransformError{Kind: "jsonata", Message: err.Error()}
	}
	id, err := requireNonEmptyString(got, string(kind)+" number id")
	if err != nil {
		return "", nil, err
	}
	setCounter(working, string(kind), bucket, n)
	return id, &EntityNumber{Bucket: bucket, N: n}, nil
}

func applyMintLocally(working *Domain, entity EntityType, id string, set map[string]any) {
	m, err := entityMap(working, entity)
	if err != nil {
		return
	}
	(*m)[id] = cloneFacts(set)
}

func applyPatchLocally(working *Domain, entity EntityType, id string, set map[string]any) {
	m, err := entityMap(working, entity)
	if err != nil {
		return
	}
	existing, ok := (*m)[id]
	if !ok {
		return
	}
	(*m)[id] = applyFactsPatch(existing, set)
}

// RunTransform evaluates authored bind/mint/mintMany/patch/patchEach ops into a MutateRequest.
func RunTransform(domain Domain, input RunTransformInput) (RunTransformResult, error) {
	parsed, err := parseTransformOps(input.Transform, input.Entities)
	if err != nil {
		return RunTransformResult{}, err
	}

	working := cloneDomain(domain)
	aliases := ExprBindings{}
	ops := make([]MutateOp, 0)
	// Bind replaces this `$` for later ops; MutateRequest.Facts stays the prep input.
	workingFacts := any(input.Facts)

	for _, op := range parsed {
		bindings := mergeBindings(domainBindingsWith(working, input.JobInstanceID, input.Catalogs, input.Today, input.Stream), aliases)

		switch o := op.(type) {
		case transformBindOp:
			value, err := evaluateExpr(o.Expr, workingFacts, bindings)
			if err != nil {
				return RunTransformResult{}, TransformError{Kind: "jsonata", Message: err.Error()}
			}
			if value == nil {
				return RunTransformResult{}, TransformError{Kind: "type", Message: "bind expr must evaluate to a defined value"}
			}
			workingFacts = value
		case transformPatchEachOp:
			cells, ok := workingFacts.(map[string]any)
			if !ok {
				return RunTransformResult{}, TransformError{Kind: "type", Message: "patchEach requires $ to be an object"}
			}
			ids := make([]string, 0, len(cells))
			for id := range cells {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			for _, id := range ids {
				cellBindings := mergeBindings(bindings, ExprBindings{"value": cells[id]})
				set, err := evalSet(o.Set, workingFacts, cellBindings)
				if err != nil {
					return RunTransformResult{}, err
				}
				ops = append(ops, PatchOp{Entity: o.Entity, ID: id, Set: set})
				applyPatchLocally(&working, o.Entity, id, set)
			}
		case transformPatchOp:
			idGot, err := evalScalar(o.ID, workingFacts, bindings)
			if err != nil {
				return RunTransformResult{}, TransformError{Kind: "jsonata", Message: err.Error()}
			}
			id, err := requireNonEmptyString(idGot.Value, "patch id")
			if err != nil {
				return RunTransformResult{}, err
			}
			set, err := evalSet(o.Set, workingFacts, bindings)
			if err != nil {
				return RunTransformResult{}, err
			}
			ops = append(ops, PatchOp{Entity: o.Entity, ID: id, Set: set})
			applyPatchLocally(&working, o.Entity, id, set)
		case transformMintOp:
			id, set, number, err := mintEntity(&working, input, o.Entity, o.ID, o.Set, workingFacts, bindings, "mint id")
			if err != nil {
				return RunTransformResult{}, err
			}
			ops = append(ops, MintOp{Entity: o.Entity, ID: id, Set: set, Number: number})
			applyMintLocally(&working, o.Entity, id, set)
			if o.As != "" {
				alias := cloneFacts(set)
				alias["id"] = id
				aliases[o.As] = alias
			}
		case transformMintManyOp:
			countGot, err := evalScalar(o.Count, workingFacts, bindings)
			if err != nil {
				return RunTransformResult{}, TransformError{Kind: "jsonata", Message: err.Error()}
			}
			count, err := requireCount(countGot.Value)
			if err != nil {
				return RunTransformResult{}, err
			}
			for index := 0; index < count; index++ {
				// Refresh $domain each iteration so count/id exprs see prior mints.
				loopBindings := mergeBindings(domainBindingsWith(working, input.JobInstanceID, input.Catalogs, input.Today, input.Stream), aliases)
				loopBindings["index"] = index
				id, set, number, err := mintEntity(&working, input, o.Entity, o.ID, o.Set, workingFacts, loopBindings, "mintMany id")
				if err != nil {
					return RunTransformResult{}, err
				}
				ops = append(ops, MintOp{Entity: o.Entity, ID: id, Set: set, Number: number})
				applyMintLocally(&working, o.Entity, id, set)
			}
		default:
			return RunTransformResult{}, fmt.Errorf("org: unknown transform op %T", op)
		}
	}

	return RunTransformResult{
		Request: MutateRequest{
			JobID:         input.JobID,
			TaskID:        input.TaskID,
			JobInstanceID: input.JobInstanceID,
			Facts:         cloneFacts(input.Facts),
			Ops:           ops,
			UserID:        input.UserID,
		},
		Bindings: mergeBindings(domainBindingsWith(working, input.JobInstanceID, input.Catalogs, input.Today, input.Stream), aliases),
	}, nil
}

func mergeBindings(base, extra ExprBindings) ExprBindings {
	out := make(ExprBindings, len(base)+len(extra))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}
