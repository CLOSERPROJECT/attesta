package org

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
)

func TestTaskFormOffersActingRoles(t *testing.T) {
	both := []ActingRole{{Slug: "inspector", Name: "Inspector"}, {Slug: "operator", Name: "Operator"}}
	for _, tc := range []struct {
		name, task string
		held       []string
		want       []ActingRole
	}{
		{"several match, in the Task's order", "both", []string{"operator", "inspector"}, both},
		{"one of the Task's roles held", "both", []string{"operator"}, nil},
		{"the Task allows one of the two held", "once", []string{"operator", "inspector"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op := OperatorIdentity{UserID: "olga", Org: "acme", Roles: tc.held}
			h := newRulesHarness(t, rulesConfig(t), roleAuthorizer{}, op, rulesDomain())
			rule := taskRule{job: "visit", task: tc.task, instance: "V1", stream: "V1"}
			rec := h.serve(http.MethodGet, "/api/org/task-form"+rule.query(true), "", nil)
			var bundle TaskFormBundle
			if err := json.Unmarshal(rec.Body.Bytes(), &bundle); err != nil {
				t.Fatalf("%d %s: %v", rec.Code, rec.Body, err)
			}
			if !slices.Equal(bundle.ActingRoles, tc.want) {
				t.Errorf("actingRoles = %v, want %v", bundle.ActingRoles, tc.want)
			}
		})
	}
}

// The form that follows a Commit is mounted without another fetch.
func TestNextTaskFormOffersActingRoles(t *testing.T) {
	domain := rulesDomain()
	for _, change := range []func(*Domain){
		alreadySubmitted("visit", "ready", "V1"), alreadySubmitted("visit", "broken", "V1"),
		setFact("visit", "V1", "ready", true), setFact("visit", "V1", "sealed", true),
	} {
		change(&domain)
	}
	op := OperatorIdentity{UserID: "olga", Org: "acme", Roles: []string{"operator", "inspector"}}
	h := newRulesHarness(t, rulesConfig(t), roleAuthorizer{}, op, domain)
	result, err := h.api.TaskCommitter.Commit(t.Context(), rulesScope, op, CommitRequest{
		TaskPath: "visit/once", JobInstanceID: "V1", StreamInstanceID: "V1", Value: map[string]any{},
	})
	if err != nil {
		t.Fatal(err)
	}
	next := result.NextTaskFormBundle
	if next == nil || next.TaskID != "both" || len(next.ActingRoles) != 2 {
		t.Fatalf("next form = %+v, want both with two acting roles", next)
	}
}
