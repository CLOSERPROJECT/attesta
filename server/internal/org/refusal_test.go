package org

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestExplainDenial(t *testing.T) {
	open := TaskEligibility{StartsWhenOk: true, ReadyWhenOk: true}
	for _, tc := range []struct {
		name    string
		hasRole bool
		gates   TaskEligibility
		want    RefusalCode
	}{
		{"role comes first", false, TaskEligibility{Done: true}, CodeRoleNotAllowed},
		{"done before the gates", true, TaskEligibility{Done: true}, CodeTaskDone},
		{"start before readiness", true, TaskEligibility{}, CodeJobNotStarted},
		{"not ready", true, TaskEligibility{StartsWhenOk: true}, CodeNotReady},
		{"nothing to say", true, open, CodeForbidden},
	} {
		if got := explainDenial(tc.hasRole, tc.gates); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// Only a person with the role hears why the Task is not ready.
func TestCommitDenialDetails(t *testing.T) {
	cfg := rulesConfig(t)
	task, _ := TaskByID(cfg.Jobs.Values["visit"].(Job).Tasks, "ready")
	task["blockedReason"] = `"Seal the visit " & $instance.id`
	answer := func(roles []string) Refusal {
		h := newRulesHarness(t, cfg, roleAuthorizer{}, OperatorIdentity{UserID: "olga", Org: "acme", Roles: roles}, rulesDomain())
		rule := taskRule{job: "visit", task: "ready", instance: "V1", stream: "V1"}
		rec := h.serve(http.MethodPost, "/api/org/commit"+rule.query(false), "application/json", rule.commitBody(t))
		var got Refusal
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := answer(operatorOnly); got.Code != CodeNotReady || got.Detail != "Seal the visit V1" || got.Roles != nil {
		t.Errorf("operator: %#v", got)
	}
	got := answer(inspectorOnly)
	if got.Code != CodeRoleNotAllowed || got.Detail != "" || !reflect.DeepEqual(got.Roles, rolesAllowedForPath(cfg, TaskPathRef{JobID: "visit", TaskID: "ready"})) {
		t.Errorf("inspector: %#v", got)
	}

	stranger := OperatorIdentity{UserID: "gina", Org: "globex", Roles: operatorOnly}
	h := newRulesHarness(t, cfg, roleAuthorizer{}, stranger, rulesDomain())
	_, err := h.api.TaskCommitter.Commit(t.Context(), rulesScope, stranger, CommitRequest{
		TaskPath: "visit/ready", JobInstanceID: "V1", StreamInstanceID: "V1", Value: map[string]any{},
	})
	var refusal *Refusal
	if !asRefusal(err, &refusal) || refusal.Code != CodeForbidden || refusal.Detail != "" || refusal.Roles != nil {
		t.Errorf("another Organization: %#v", refusal)
	}
}

func TestRoleChoiceListsOnlyTheRolesThePersonHas(t *testing.T) {
	cfg := rulesConfig(t)
	task, _ := TaskByID(cfg.Jobs.Values["visit"].(Job).Tasks, "both")
	task["roles"] = []any{"inspector", "driver", "operator"}
	cfg.RoleDefs = append(cfg.RoleDefs, RoleDef{Slug: "driver", Name: "Driver"}, RoleDef{Slug: "guest", Name: "Guest"})
	op := OperatorIdentity{UserID: "olga", Org: "acme", Roles: []string{"operator", "guest", "driver"}}
	h := newRulesHarness(t, cfg, roleAuthorizer{}, op, rulesDomain())
	rule := taskRule{job: "visit", task: "both", instance: "V1", stream: "V1"}
	rec := h.serve(http.MethodPost, "/api/org/commit"+rule.query(false), "application/json", rule.commitBody(t))
	var got Refusal
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Code != CodeRoleChoiceNeeded || !reflect.DeepEqual(got.Roles, []string{"driver", "operator"}) {
		t.Errorf("refusal = %#v", got)
	}
}

// The text of $error is the author's, for the person. Any other failure of an expression stays
// in the log.
func TestExpressionRefusals(t *testing.T) {
	for _, tc := range []struct {
		expr, detail string
		code         RefusalCode
	}{
		{`$error("Weigh it again, " & "please")`, "Weigh it again, please", CodeConfigRule},
		{`true ? $error("In a branch")`, "In a branch", CodeConfigRule},
		{`$map([1], function($v) { $error("In a lambda") })`, "In a lambda", CodeConfigRule},
		{`$number("secret")`, "", CodeConfigError},
		{`$error(1)`, "", CodeConfigError},
	} {
		_, err := evaluateExpr(tc.expr, nil, nil)
		if err == nil {
			t.Fatalf("%s: no error", tc.expr)
		}
		for _, wrapped := range []error{
			TransformError{Kind: "jsonata", Message: err.Error(), Err: err},
			InstanceExprError{Kind: "jsonata", Message: err.Error(), Err: err},
		} {
			var got *Refusal
			if !errors.As(mapApplyCommitError(wrapped), &got) {
				t.Fatalf("%s: %v is no refusal", tc.expr, wrapped)
			}
			if got.Code != tc.code || got.Detail != tc.detail || got.status != http.StatusBadRequest || strings.Contains(got.Message, "secret") {
				t.Errorf("%s: %#v", tc.expr, got)
			}
		}
	}
}

func TestFileRefusalDetails(t *testing.T) {
	h := newFileHarness(t)
	job := h.open("J1")
	photo := h.upload(fileInspect, "inspect", job, "photo", "p.png", pngHead)
	_, err := h.commit(fileInspect, "inspect", job, map[string]any{"photo": photo, "panels": []any{map[string]any{"panelId": "P1"}}})
	var got *Refusal
	if !errors.As(err, &got) {
		t.Fatalf("err = %v", err)
	}
	if !reflect.DeepEqual(got.Field, []string{"panels", "thermography"}) || got.Label != "Thermography" || !reflect.DeepEqual(got.Row, []int{1}) {
		t.Errorf("refusal = %#v", got)
	}
}

func TestCommitRefusesABadRequestInJSON(t *testing.T) {
	h := newRulesHarness(t, rulesConfig(t), roleAuthorizer{}, OperatorIdentity{UserID: "olga", Org: "acme", Roles: operatorOnly}, rulesDomain())
	for _, tc := range []struct {
		method, query, body string
		status              int
		code                RefusalCode
	}{
		{http.MethodPost, "?stream=eligibility", "{", http.StatusBadRequest, CodeBadRequest},
		{http.MethodPost, "", "{}", http.StatusBadRequest, CodeBadRequest},
		{http.MethodPost, "?stream=nowhere", "{}", http.StatusNotFound, CodeStreamNotFound},
		{http.MethodPost, "?stream=eligibility", "{}", http.StatusBadRequest, CodeBadRequest},
		{http.MethodPost, "?stream=eligibility&instance=V7", "{}", http.StatusNotFound, CodeInstanceNotFound},
		{http.MethodPost, "?stream=eligibility", `{"value":"` + strings.Repeat("x", maxJSONBodyBytes) + `"}`, http.StatusRequestEntityTooLarge, CodeRequestTooLarge},
		{http.MethodGet, "?stream=eligibility", "", http.StatusMethodNotAllowed, CodeMethodNotAllowed},
	} {
		rec := h.serve(tc.method, "/api/org/commit"+tc.query, "application/json", []byte(tc.body))
		var got Refusal
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("%s: %q: %v", tc.query, rec.Body, err)
		}
		if rec.Code != tc.status || got.Code != tc.code {
			t.Errorf("%s %.40s: %d %q, want %d %q", tc.query, tc.body, rec.Code, got.Code, tc.status, tc.code)
		}
	}
}

type activeConfigDownStore struct {
	ConfigStore
	err error
}

func (s activeConfigDownStore) ActiveVersion(context.Context, Scope) (string, error) {
	return "", s.err
}

func TestCommitSaysNothingOfWhatBrokeWhileReading(t *testing.T) {
	down := errors.New("mongo at 10.0.0.7 is down")
	for name, tc := range map[string]struct {
		breakIt func(*API)
		code    RefusalCode
	}{
		"no Config store":  {func(api *API) { api.TaskCommitter.Configs = nil }, CodeNotConfigured},
		"Config store":     {func(api *API) { api.TaskCommitter.Configs = activeConfigDownStore{api.TaskCommitter.Configs, down} }, CodeFailed},
		"no Domain store":  {func(api *API) { api.DomainLoader.Domains = nil }, CodeNotConfigured},
		"the Domain store": {func(api *API) { api.DomainLoader.Domains = &errDomainStore{down} }, CodeFailed},
	} {
		t.Run(name, func(t *testing.T) {
			h := newRulesHarness(t, rulesConfig(t), roleAuthorizer{}, OperatorIdentity{UserID: "olga", Org: "acme", Roles: operatorOnly}, rulesDomain())
			tc.breakIt(h.api)
			logged := captureLog(t)
			rule := taskRule{job: "visit", task: "once", instance: "V1", stream: "V1"}
			rec := h.serve(http.MethodPost, "/api/org/commit"+rule.query(false), "application/json", rule.commitBody(t))
			wantRefusal(t, rec, http.StatusInternalServerError, string(tc.code))
			if strings.Contains(rec.Body.String(), "10.0.0.7") {
				t.Errorf("the answer shows the error: %s", rec.Body)
			}
			if tc.code == CodeFailed && !strings.Contains(logged.String(), "10.0.0.7") {
				t.Errorf("the log misses the error: %q", logged)
			}
		})
	}
}

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &logged
}
