package org

import (
	"encoding/json"
	"reflect"
	"testing"
)

// JSON/Mongo OrgConfig decode must yield typed Jobs with authored Task order
// so lookupTask and mint.startingNew see register first.
func TestLookupTaskAfterJSONRoundTrip(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var decoded OrgConfig
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}

	intakeVal, ok := decoded.Jobs.Get("intake")
	if !ok {
		t.Fatal("missing intake after JSON decode")
	}
	job, typed := intakeVal.(Job)
	if !typed {
		t.Fatalf("JSON decode should store typed Job, got %T", intakeVal)
	}
	ids := OrderedTaskIDs(job.Tasks)
	if len(ids) == 0 || ids[0] != "truckArrive" {
		t.Fatalf("firstTaskId after JSON = %v, want truckArrive first", ids)
	}

	_, task, err := lookupLeafTask(decoded, TaskPathRef{JobID: "intake", TaskID: "truckArrive"})
	if err != nil {
		t.Fatalf("lookupLeafTask after JSON round-trip: %v", err)
	}
	if task == nil {
		t.Fatal("truckArrive task nil")
	}

	normalizeOrgConfigJobs(&decoded)
	intakeVal, ok = decoded.Jobs.Get("intake")
	if !ok {
		t.Fatal("missing intake after normalize")
	}
	if _, typed := intakeVal.(Job); !typed {
		t.Fatalf("normalizeOrgConfigJobs should keep Job, got %T", intakeVal)
	}
	_, _, err = lookupLeafTask(decoded, TaskPathRef{JobID: "intake", TaskID: "truckArrive"})
	if err != nil {
		t.Fatalf("lookupLeafTask after normalize: %v", err)
	}

	if decoded.Stream == nil || decoded.Stream.Key != "pv-recovery" {
		t.Fatalf("stream after JSON = %#v, want pv-recovery", decoded.Stream)
	}
	if len(decoded.Stream.Steps) != 2 || decoded.Stream.Steps[1].Each == nil {
		t.Fatalf("stream.steps after JSON = %#v", decoded.Stream.Steps)
	}
	if err := ValidateStreamConfig(decoded); err != nil {
		t.Fatalf("ValidateStreamConfig after JSON: %v", err)
	}
}

func TestAsJobRejectsNil(t *testing.T) {
	if _, ok := AsJob(nil); ok {
		t.Fatal("AsJob(nil) should fail")
	}
}

func TestAsJobRejectsUnorderedMap(t *testing.T) {
	if _, ok := AsJob(map[string]any{"instanceId": "$lot.id", "tasks": map[string]any{}}); ok {
		t.Fatal("AsJob(map) must not remarshal nested tasks")
	}
}

func TestDomainRefsLabelsAndCatalogsSurviveJSONRoundTrip(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var decoded OrgConfig
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	for kind, want := range cfg.Domain.Entities {
		got := decoded.Domain.Entities[kind]
		if !reflect.DeepEqual(got.Refs, want.Refs) || !reflect.DeepEqual(got.Label, want.Label) || !reflect.DeepEqual(got.Catalogs, want.Catalogs) {
			t.Fatalf("%s after JSON = %#v, want %#v", kind, got, want)
		}
	}
	if err := ValidateOrgConfig(decoded); err != nil {
		t.Fatalf("ValidateOrgConfig after JSON: %v", err)
	}
}
