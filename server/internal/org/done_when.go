package org

import (
	"fmt"
	"strings"
)

// DoneWhenSet is the set-completion authoring shape for doneWhen (§2.5 B).
type DoneWhenSet struct {
	Entity string
	Where  string
	Each   string
}

// doneWhenFromTask returns the Task's optional doneWhen value.
func doneWhenFromTask(task map[string]any) any {
	if task == nil {
		return nil
	}
	return task["doneWhen"]
}

// parseDoneWhen decodes authored doneWhen into a boolean Domain expr or set form.
// Absent/nil → ( "", nil, nil ). Present but invalid → error.
func parseDoneWhen(raw any) (expr string, set *DoneWhenSet, err error) {
	if raw == nil {
		return "", nil, nil
	}
	switch v := raw.(type) {
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return "", nil, fmt.Errorf("doneWhen must be a non-empty expression or set object")
		}
		return s, nil, nil
	case map[string]any:
		entity, _ := v["entity"].(string)
		entity = strings.TrimSpace(entity)
		where, _ := v["where"].(string)
		where = strings.TrimSpace(where)
		each, _ := v["each"].(string)
		each = strings.TrimSpace(each)
		if entity == "" {
			return "", nil, fmt.Errorf("doneWhen.entity is required")
		}
		if where == "" {
			return "", nil, fmt.Errorf("doneWhen.where is required")
		}
		if each == "" {
			return "", nil, fmt.Errorf("doneWhen.each is required")
		}
		return "", &DoneWhenSet{Entity: entity, Where: where, Each: each}, nil
	default:
		return "", nil, fmt.Errorf("doneWhen must be a JSONata string or {entity, where, each} object")
	}
}

func validateTaskDoneWhen(t TaskConfig, prefix string) error {
	if t == nil {
		return nil
	}
	id := t.ID()
	raw, present := t["doneWhen"]
	many := taskSubmitMany(t)

	if !present || raw == nil {
		if many {
			return fmt.Errorf("%s %q: submit many requires doneWhen", prefix, id)
		}
		return nil
	}
	if !many {
		return fmt.Errorf("%s %q: doneWhen is only allowed on submit many", prefix, id)
	}

	expr, set, err := parseDoneWhen(raw)
	if err != nil {
		return fmt.Errorf("%s %q: %w", prefix, id, err)
	}
	path := fmt.Sprintf("%s %q: doneWhen", prefix, id)
	if set != nil {
		if err := compileCheckExpr(path+".where", set.Where); err != nil {
			return err
		}
		if err := compileCheckExpr(path+".each", set.Each); err != nil {
			return err
		}
		return nil
	}
	return compileCheckExpr(path, expr)
}

// ValidateDoneWhenConfig checks set-form doneWhen entity kinds against domain.entities.
func ValidateDoneWhenConfig(cfg OrgConfig) error {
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
			_, set, err := parseDoneWhen(doneWhenFromTask(taskPayload(t)))
			if err != nil || set == nil {
				continue
			}
			if kinds == nil {
				return fmt.Errorf("%s %q: doneWhen.entity %q not in domain.entities", prefix, t.ID(), set.Entity)
			}
			if _, ok := kinds[set.Entity]; !ok {
				return fmt.Errorf("%s %q: doneWhen.entity %q not in domain.entities", prefix, t.ID(), set.Entity)
			}
		}
	}
	return nil
}

// evaluateDoneWhen runs Task doneWhen over Domain. Omit/nil → false (not done).
// Boolean form uses the same bindings as readyWhen; set form is non-empty ∧ ∀ each.
func evaluateDoneWhen(domain Domain, expression any, jobInstanceID string, catalogs map[string]any, stream ...*streamBinding) (bool, error) {
	if expression == nil {
		return false, nil
	}
	expr, set, err := parseDoneWhen(expression)
	if err != nil {
		return false, exprError{Kind: "invalid-doneWhen", Message: err.Error()}
	}
	var streamRef *streamBinding
	if len(stream) > 0 {
		streamRef = stream[0]
	}
	if set != nil {
		return evaluateDoneWhenSet(domain, *set, jobInstanceID, catalogs, streamRef)
	}
	value, err := evaluateExpr(expr, nil, domainBindingsWith(domain, jobInstanceID, catalogs, "", streamRef))
	if err != nil {
		return false, err
	}
	return truthy(value), nil
}

func evaluateDoneWhenSet(domain Domain, set DoneWhenSet, jobInstanceID string, catalogs map[string]any, stream *streamBinding) (bool, error) {
	label := ""
	ids, err := ResolveRead(domain, ReadDef{
		Entity: EntityType(set.Entity),
		Where:  set.Where,
		Key:    "id",
	}, jobInstanceID, label, catalogs, stream)
	if err != nil {
		return false, err
	}
	if len(ids) == 0 {
		return false, nil
	}
	entities, err := listEntities(domain, EntityType(set.Entity))
	if err != nil {
		return false, err
	}
	bindings := domainBindingsWith(domain, jobInstanceID, catalogs, "", stream)
	for _, id := range ids {
		facts := entities[id]
		value, err := evaluateExpr(set.Each, facts, bindings)
		if err != nil {
			return false, err
		}
		if !truthy(value) {
			return false, nil
		}
	}
	return true, nil
}
