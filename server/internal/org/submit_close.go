package org

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// submitClose is onSubmit.close: when When holds, the Commit ends the Org stream instance with
// Outcome, finished or not, for the reason the person wrote in the form field Reason.
type submitClose struct {
	Outcome string
	When    string
	Reason  string
}

// taskOnSubmitClose is nil when the Task declares no close.
func taskOnSubmitClose(task map[string]any) (*submitClose, error) {
	onSubmit, _ := task["onSubmit"].(map[string]any)
	raw, declared := onSubmit["close"]
	if !declared {
		return nil, nil
	}
	fields, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("onSubmit.close must be {outcome, when, reason}")
	}
	var out submitClose
	into := map[string]*string{"outcome": &out.Outcome, "when": &out.When, "reason": &out.Reason}
	for _, key := range sortedKeys(fields) {
		if into[key] == nil {
			return nil, fmt.Errorf("onSubmit.close: unknown key %q", key)
		}
	}
	for _, key := range sortedKeys(into) {
		text, _ := fields[key].(string)
		if *into[key] = strings.TrimSpace(text); *into[key] == "" {
			return nil, fmt.Errorf("onSubmit.close.%s must be a non-empty string", key)
		}
	}
	return &out, nil
}

// declaredOutcome is zero unless the Task's onSubmit.close ends the instance now. A `when` that
// fails refuses the Commit: closing is final, so a guess either way would be permanent.
func (t taskCommit) declaredOutcome(applied appliedCommit) (Outcome, error) {
	declared, err := taskOnSubmitClose(t.task)
	if err != nil {
		return Outcome{}, refuseExpr(err)
	}
	if declared == nil {
		return Outcome{}, nil
	}
	holds, err := evaluateExpr(declared.When, applied.Facts, applied.Bindings)
	if err != nil {
		return Outcome{}, refuseExpr(fmt.Errorf("onSubmit.close.when of %s: %w", t.act.Ref, err))
	}
	if !truthy(holds) {
		return Outcome{}, nil
	}
	reason, _ := applied.Facts[declared.Reason].(string)
	if reason = strings.TrimSpace(reason); reason == "" {
		refusal := refuse(http.StatusBadRequest, CodeReasonRequired, "a reason is needed to close this work with this outcome")
		refusal.Field = []string{declared.Reason}
		schema, _ := t.task["schema"].(map[string]any)
		refusal.Label = schemaPropertyTitles(schema)[declared.Reason]
		return Outcome{}, refusal
	}
	return Outcome{Key: declared.Outcome, Reason: reason, UserName: t.userName()}, nil
}

func validateStreamOutcomes(outcomes map[string]StreamOutcome) error {
	for _, key := range sortedKeys(outcomes) {
		if strings.TrimSpace(key) == "" {
			return fmt.Errorf("org: stream.outcomes key is required")
		}
		if strings.TrimSpace(outcomes[key].Label) == "" {
			return fmt.Errorf("org: stream.outcomes.%s.label is required", key)
		}
	}
	return nil
}

func validateSubmitCloses(cfg OrgConfig) error {
	for _, jobID := range cfg.Jobs.Keys {
		job, ok := AsJob(cfg.Jobs.Values[jobID])
		if !ok {
			continue
		}
		for i, t := range job.Tasks {
			if err := validateSubmitClose(cfg, jobID, t); err != nil {
				return fmt.Errorf("jobs.%s.tasks[%d] %q: %w", jobID, i, t.ID(), err)
			}
		}
	}
	return nil
}

func validateSubmitClose(cfg OrgConfig, jobID string, task map[string]any) error {
	declared, err := taskOnSubmitClose(task)
	if err != nil || declared == nil {
		return err
	}
	if !isAnchorJob(cfg, jobID) {
		return fmt.Errorf("onSubmit.close is only allowed on a Task of stream.instance.job %q", cfg.Stream.Instance.Job)
	}
	if taskOnSubmitDPP(task) {
		return fmt.Errorf("onSubmit.close and onSubmit.passport exclude each other: work closed early has no Passport")
	}
	if needsRowProjection(task) {
		return fmt.Errorf("onSubmit.close is not allowed on a Task with dynamicProperties: its facts are the rows, without a reason")
	}
	if !hasKey(cfg.Stream.Outcomes, declared.Outcome) {
		return fmt.Errorf("onSubmit.close.outcome %q is not in stream.outcomes", declared.Outcome)
	}
	if err := compileCheckExpr("onSubmit.close.when", declared.When); err != nil {
		return err
	}
	if err := validateReasonField(task, declared.Reason); err != nil {
		return fmt.Errorf("onSubmit.close.reason %q %w", declared.Reason, err)
	}
	return nil
}

// withoutCloseReason keeps initialData from answering for the person who closes the work.
func withoutCloseReason(task, initial map[string]any) error {
	declared, err := taskOnSubmitClose(task)
	if err != nil || declared == nil {
		return err
	}
	delete(initial, declared.Reason)
	return nil
}

func validateReasonField(task map[string]any, name string) error {
	schema, _ := task["schema"].(map[string]any)
	node := schemaProperty(schema, name)
	if node == nil {
		return fmt.Errorf("is not a property of the schema")
	}
	// The keywords that point elsewhere could bring in a choice or a default.
	plain := node["type"] == "string" && node["format"] != fileFormat &&
		!slices.ContainsFunc([]string{"enum", "const", "oneOf", "anyOf", "allOf", "if", "$ref"}, func(keyword string) bool { return hasKey(node, keyword) })
	for _, choices := range []string{"enumCatalogs", "enumReads", "inputFields"} {
		byProperty, _ := task[choices].(map[string]any)
		plain = plain && !hasKey(byProperty, name)
	}
	if !plain {
		return fmt.Errorf("must be plain text: type string, not a file, a Passport or a choice")
	}
	if hasKey(node, "default") {
		return fmt.Errorf("must have no default: the person who closes the work says why")
	}
	if derived, _ := task["derived"].(map[string]any); hasKey(derived, name) {
		return fmt.Errorf("must not be derived: the person who closes the work says why")
	}
	if len(stripNonFactFields(task, map[string]any{name: true})) == 0 {
		return fmt.Errorf("is left out of the facts")
	}
	return nil
}
