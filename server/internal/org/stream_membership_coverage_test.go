package org

import "testing"

func TestStreamInstanceExistsEdgeCases(t *testing.T) {
	cfg := OrgConfig{Stream: &StreamConfig{Key: "pv", Instance: StreamInstance{Job: "truck"}}}
	domain := Domain{JobInstances: []JobInstance{{JobID: "truck", ID: "T1", Label: "One"}}}

	if StreamInstanceExists(OrgConfig{}, domain, "T1") {
		t.Fatal("nil stream must be false")
	}
	if StreamInstanceExists(cfg, domain, "") {
		t.Fatal("empty instance id must be false")
	}
	if StreamInstanceExists(cfg, domain, "missing") {
		t.Fatal("missing instance must be false")
	}
	if !StreamInstanceExists(cfg, domain, "T1") {
		t.Fatal("matching anchor instance must be true")
	}
}

func TestIsAnchorStartTaskEdgeCases(t *testing.T) {
	cfg := OrgConfig{
		Stream: &StreamConfig{Key: "pv", Instance: StreamInstance{Job: "truck"}},
		Jobs: OrderedObject{
			Keys: []string{"truck"},
			Values: map[string]any{
				"truck": Job{Tasks: []TaskConfig{
					{"id": "start"},
					{"id": "next"},
				}},
			},
		},
	}

	if IsAnchorStartTask(OrgConfig{}, "truck", "start") {
		t.Fatal("nil stream must be false")
	}
	if IsAnchorStartTask(cfg, "", "start") || IsAnchorStartTask(cfg, "truck", "") {
		t.Fatal("blank ids must be false")
	}
	if IsAnchorStartTask(cfg, "other", "start") {
		t.Fatal("non-anchor job must be false")
	}
	if IsAnchorStartTask(cfg, "truck", "next") {
		t.Fatal("non-first task must be false")
	}
	if !IsAnchorStartTask(cfg, "truck", "start") {
		t.Fatal("first anchor task must be true")
	}

	missingJob := OrgConfig{
		Stream: &StreamConfig{Key: "pv", Instance: StreamInstance{Job: "truck"}},
		Jobs:   OrderedObject{},
	}
	if IsAnchorStartTask(missingJob, "truck", "start") {
		t.Fatal("missing job must be false")
	}
	wrongType := OrgConfig{
		Stream: &StreamConfig{Key: "pv", Instance: StreamInstance{Job: "truck"}},
		Jobs: OrderedObject{
			Keys:   []string{"truck"},
			Values: map[string]any{"truck": "nope"},
		},
	}
	if IsAnchorStartTask(wrongType, "truck", "start") {
		t.Fatal("non-job value must be false")
	}
}
