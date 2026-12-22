package org

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func wantSchemaRefusal(t *testing.T, err error, want ...SchemaError) {
	t.Helper()
	var refusal *Refusal
	if !asRefusal(err, &refusal) || refusal.Code != CodeSchema || refusal.status != http.StatusBadRequest {
		t.Fatalf("err = %v, want a schema refusal", err)
	}
	if !reflect.DeepEqual(viaJSON(t, refusal.Fields), viaJSON(t, want)) {
		t.Fatalf("fields = %v, want %v", refusal.Fields, want)
	}
}

func TestCommitRefusesWhatTheFormWouldRefuse(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID := commitTruckArrive(t, c)
	register := func(change map[string]any) error {
		value := registerLotValue()
		for name, v := range change {
			if value[name] = v; v == nil {
				delete(value, name)
			}
		}
		_, err := c.Commit(t.Context(), FeragameScope(), adminOp(), CommitRequest{TaskPath: "intake/register", JobInstanceID: truckID, Value: value})
		return err
	}
	at := func(steps ...any) []any { return append([]any{}, steps...) }

	wantSchemaRefusal(t, register(map[string]any{"palletCount": -2.0, "numeroFir": nil}),
		SchemaError{at(), "required", map[string]any{"missingProperty": "numeroFir"}},
		SchemaError{at("palletCount"), "minimum", map[string]any{"comparison": ">=", "limit": 1}})
	// The peer of a $data limit is in what the browser sends, not in the facts.
	wantSchemaRefusal(t, register(map[string]any{"truckWeightAfter": 900.0, "truckWeightBeforeNumber": 800.0}),
		SchemaError{at("truckWeightAfter"), "exclusiveMaximum", map[string]any{"comparison": "<", "limit": 800}})
	if err := register(map[string]any{"client": "nobody"}); err == nil || !strings.Contains(err.Error(), "/client enum") {
		t.Fatalf("a value outside the catalog: %v", err)
	}
	if lots := mustDomain(t, c).Kind("lot"); len(lots) != 0 {
		t.Fatalf("a refused Commit stored %v", lots)
	}
	if err := register(map[string]any{"truckWeightBeforeNumber": 1000.0}); err != nil {
		t.Fatal(err)
	}
}

func TestCommitRefusesAChoiceThatIsGone(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	_, lotID := plantIntakeOneLot(t, c)
	plantCommitFirstWeigh(t, c, lotID)
	err := commitWeighErr(t, c, lotID, weighValue(lotID+".1", 400))
	wantSchemaRefusal(t, err, SchemaError{[]any{"palletId"}, "enum", map[string]any{"allowedValues": []any{lotID + ".2"}}})

	if err := commitWeighErr(t, c, lotID, weighValue(lotID+".2", 400)); err != nil {
		t.Fatal(err)
	}
	err = commitWeighErr(t, c, lotID, weighValue(lotID+".2", 500))
	wantSchemaRefusal(t, err, SchemaError{[]any{"palletId"}, "enum", map[string]any{"allowedValues": []any{}}})
}

func TestCommitRefusesAnyValueWhereNoChoiceIsLeft(t *testing.T) {
	text := map[string]any{"type": "string"}
	task := map[string]any{
		"reads":        map[string]any{"lots": map[string]any{"entity": "lot", "key": "id"}},
		"enumReads":    map[string]any{"lot": "lots", "nested": "lots"},
		"enumCatalogs": map[string]any{"client": "clients", "marks": "clients"},
		"schema": map[string]any{"type": "object", "properties": map[string]any{
			"lot": text, "client": text,
			"marks": map[string]any{"type": "object", "additionalProperties": text},
			"rows":  map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": map[string]any{"nested": text}}},
		}},
	}
	asked := taskCommit{task: task, cfg: OrgConfig{Catalogs: map[string]any{"clients": []any{}}}, value: map[string]any{
		"lot": "L1", "client": "", "marks": map[string]any{"a": "x"}, "rows": []any{map[string]any{}, map[string]any{"nested": "L1"}},
	}}
	none := map[string]any{"allowedValues": []any{}}
	wantSchemaRefusal(t, asked.checkValue(EmptyDomain()),
		SchemaError{[]any{"client"}, "enum", none},
		SchemaError{[]any{"lot"}, "enum", none},
		SchemaError{[]any{"marks", "a"}, "enum", none},
		SchemaError{[]any{"rows", 1, "nested"}, "enum", none})
	asked.value = map[string]any{"rows": []any{map[string]any{}}}
	if err := asked.checkValue(EmptyDomain()); err != nil {
		t.Fatalf("nothing was chosen: %v", err)
	}
}

func TestCommitChecksTheSchemaAfterRoleAndFiles(t *testing.T) {
	h := newFileHarness(t)
	job := h.open("J-1")
	bad := map[string]any{"note": 3.0, "panels": []any{map[string]any{}}}
	var refusal *Refusal
	if _, err := h.commit(fileInspect, "inspect", job, bad); !asRefusal(err, &refusal) || refusal.Code != CodeFileRequired {
		t.Fatalf("err = %v, want what the File field says", err)
	}
	bad = map[string]any{"note": 3.0, "photo": h.upload(fileInspect, "inspect", job, "photo", "a.png", pngHead)}
	if _, err := h.commit(fileOperator, "inspect", job, map[string]any{"note": 3.0, "photo": nil}); err == nil {
		t.Fatal("no refusal")
	}
	_, err := h.commit(fileInspect, "inspect", job, bad)
	wantSchemaRefusal(t, err, SchemaError{[]any{"note"}, "type", map[string]any{"type": "string"}})

	delete(bad, "note")
	if _, err := h.commit(fileInspect, "inspect", job, bad); err != nil {
		t.Fatal(err)
	}
}

func TestCommitIgnoresChromeInTheSchemaCheck(t *testing.T) {
	task := map[string]any{
		"chrome":   map[string]any{"hint": map[string]any{"kind": "readonly", "expr": "'x'"}},
		"schema":   map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{"a": map[string]any{"type": "string"}}},
		"onSubmit": map[string]any{"passport": map[string]any{}},
	}
	asked := taskCommit{task: task, value: map[string]any{"a": "x", "hint": "shown", DPPSnapshotChromeID: "shown"}}
	if err := asked.checkValue(EmptyDomain()); err != nil {
		t.Fatal(err)
	}
	asked.value["other"] = "x"
	wantSchemaRefusal(t, asked.checkValue(EmptyDomain()), SchemaError{[]any{}, "additionalProperties", map[string]any{"additionalProperty": "other"}})
}

func TestSchemaRefusalOnTheWire(t *testing.T) {
	list := make([]any, 80)
	for i := range list {
		list[i] = 1.0
	}
	task := map[string]any{"schema": map[string]any{"type": "object", "properties": map[string]any{
		"rows": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
	}}}
	err := taskCommit{task: task, value: map[string]any{"rows": list}}.checkValue(EmptyDomain())
	var refusal *Refusal
	if !asRefusal(err, &refusal) {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	writeRefusal(rec, refusal)
	var body struct {
		Code    string
		Message string
		Fields  []json.RawMessage
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusBadRequest || body.Code != "schema" || len(body.Fields) != maxSchemaErrors || !strings.HasSuffix(body.Message, "and many more") {
		t.Fatalf("%d %s %q with %d fields", rec.Code, body.Code, body.Message, len(body.Fields))
	}
	if got := string(body.Fields[0]); got != `{"path":["rows",0],"keyword":"type","params":{"type":"string"}}` {
		t.Fatalf("field = %s", got)
	}
}

// A megabyte of empty rows has two million problems. Naming them all kept the transaction open
// for seconds.
func TestSchemaErrorsAreCappedInAStableOrder(t *testing.T) {
	text := map[string]any{"type": "string"}
	row := map[string]any{"type": "object", "additionalProperties": false, "required": []any{"a", "b", "c"},
		"properties": map[string]any{"a": text, "b": text, "c": text, "d": text, "e": text}}
	schema := map[string]any{"type": "object", "properties": map[string]any{"rows": map[string]any{"type": "array", "items": row}}}
	list := make([]any, 330_000)
	for i := range list {
		list[i] = map[string]any{}
	}
	list[2] = map[string]any{"a": 1.0, "b": 1.0, "c": 1.0, "d": 1.0, "e": 1.0, "2": 1.0, "10": 1.0, "1a": 1.0}

	first, err := checkFormValue(schema, map[string]any{"rows": list})
	if err != nil || len(first) != maxSchemaErrors+1 {
		t.Fatalf("%d errors, %v", len(first), err)
	}
	if last := first[maxSchemaErrors].Path[1]; last != 15 {
		t.Errorf("the last error is on row %v, want the rows in their order", last)
	}
	for range 20 {
		again, err := checkFormValue(schema, map[string]any{"rows": list[:20]})
		if err != nil || !reflect.DeepEqual(again, first) {
			t.Fatalf("%v, then %v (%v)", first, again, err)
		}
	}
}

func TestConfigWithASchemaTheServerCannotCheckIsRefused(t *testing.T) {
	cfg := mustSecondStreamConfig(t)
	job, _ := AsJob(cfg.Jobs.Values["work"])
	schema := job.Tasks[0]["schema"].(map[string]any)
	schema["properties"].(map[string]any)["id"].(map[string]any)["enum"] = map[string]any{"$data": "1/ids"}
	if err := ValidateOrgConfig(cfg); err == nil || !strings.Contains(err.Error(), "schema.properties.id.enum: $data works on") {
		t.Fatalf("err = %v", err)
	}
}

func mustSecondStreamConfig(t *testing.T) OrgConfig {
	t.Helper()
	cfg, err := LoadSecondStreamConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// A form filled in completely must pass for every Task the seed ships, at every open instance.
func TestEveryFixtureTaskTakesAFilledForm(t *testing.T) {
	set, _, seeded := seedEmbeddedChainsWithFiles(t)
	forms := 0
	for _, cfg := range set.Configs {
		scope := configScope(cfg)
		domain, err := seeded.domains.GetOpen(t.Context(), scope)
		if err != nil {
			t.Fatal(err)
		}
		for _, jobID := range cfg.Jobs.Keys {
			job, _ := AsJob(cfg.Jobs.Values[jobID])
			instances := []string{""}
			for _, inst := range domain.JobInstances {
				if inst.JobID == jobID {
					instances = append(instances, inst.ID)
				}
			}
			for _, task := range job.Tasks {
				for _, instance := range instances {
					ref := ActionableTaskRef{JobID: jobID, TaskID: task.ID(), JobInstanceID: instance}
					bundle, err := BuildTaskFormBundle(cfg, domain, ref, "it")
					if err != nil {
						continue // As in /app, some forms need an instance to open.
					}
					forms++
					value, _ := filledIn(bundle.Schema).(map[string]any)
					for id := range nonSubmitFieldIDs(task) {
						delete(value, id)
					}
					asked := taskCommit{cfg: cfg, job: job, task: task, value: value, at: seedDemoClockDay,
						act: taskAct{Ref: TaskPathRef{JobID: jobID, TaskID: task.ID()}, JobInstanceID: instance}}
					err = asked.checkValue(domain)
					if name := withoutChoice(task, bundle.Schema); name != "" {
						wantSchemaRefusal(t, err, SchemaError{[]any{name}, "enum", map[string]any{"allowedValues": []any{}}})
					} else if err != nil {
						t.Errorf("%s/%s %s/%s %q: %v\nvalue %v", scope.Org, scope.Stream, jobID, task.ID(), instance, err, value)
					}
				}
			}
		}
	}
	if forms < 100 {
		t.Fatalf("only %d forms", forms)
	}
}

// withoutChoice names a property that offers nothing to choose from at the moment.
func withoutChoice(task map[string]any, schema map[string]any) string {
	reads, _ := task["enumReads"].(map[string]any)
	props, _ := schema["properties"].(map[string]any)
	for _, name := range sortedKeys(reads) {
		if prop, _ := props[name].(map[string]any); prop != nil && prop["enum"] == nil {
			return name
		}
	}
	return ""
}

func filledIn(schema map[string]any) any {
	if choices, ok := deepCloneJSON(schema["enum"]).([]any); ok {
		return choices[0]
	}
	switch {
	case schemaTypeIs(schema["type"], "object"):
		out := map[string]any{}
		props, _ := schema["properties"].(map[string]any)
		for name, prop := range props {
			out[name] = filledIn(prop.(map[string]any))
		}
		needed, _ := schema["dependencies"].(map[string]any)
		for _, raw := range needed {
			branch, _ := raw.(map[string]any)
			if branches, ok := branch["oneOf"].([]any); ok {
				branch = branches[0].(map[string]any)
			}
			props, _ := branch["properties"].(map[string]any)
			for name, prop := range props {
				if _, filled := out[name]; !filled {
					out[name] = filledIn(prop.(map[string]any))
				}
			}
		}
		return out
	case schemaTypeIs(schema["type"], "array"):
		items, _ := schema["items"].(map[string]any)
		return []any{filledIn(items)}
	case schemaTypeIs(schema["type"], "boolean"):
		return true
	case schemaTypeIncludesNumber(schema["type"]):
		if _, abovePeer := schema["exclusiveMinimum"].(map[string]any); abovePeer {
			return 1000.0
		}
		for _, n := range []float64{1, 10, 50, 0.5, 100, 1000} {
			if errs, err := checkFormValue(map[string]any{"properties": map[string]any{"n": schema}}, map[string]any{"n": n}); err == nil && len(errs) == 0 {
				return n
			}
		}
	case schemaTypeIncludesString(schema["type"]):
		pattern, _ := schema["pattern"].(string)
		for _, s := range []string{"2026-12-22", "2026-12-22 10:30", "10:30", "17 02 01", "A1", "123456789012"} {
			if regexp.MustCompile(pattern).MatchString(s) {
				return s
			}
		}
	}
	panic(fmt.Sprintf("no value for %v", schema))
}

func BenchmarkCheckValue(b *testing.B) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		b.Fatal(err)
	}
	job, _ := AsJob(cfg.Jobs.Values["intake"])
	task, _ := TaskByID(job.Tasks, "register")
	asked := taskCommit{cfg: cfg, job: job, task: task, value: registerLotValue(), act: taskAct{Ref: TaskPathRef{JobID: "intake", TaskID: "register"}, JobInstanceID: "1st"}}
	for b.Loop() {
		if err := asked.checkValue(EmptyDomain()); err != nil {
			b.Fatal(err)
		}
	}
}
