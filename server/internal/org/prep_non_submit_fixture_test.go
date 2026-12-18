package org

import (
	"testing"
)

func TestFeragameBoundPeersMarkedNonSubmit(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		job, task, field string
	}{
		{"lot_processing", "containerReg", "priorBinWeight"},
		{"intake", "register", "truckWeightBeforeNumber"},
		{"lot_processing", "weigh", "resolvedTareWeight"},
	}
	for _, tc := range cases {
		job, ok := cfg.Jobs.Values[tc.job].(Job)
		if !ok {
			t.Fatalf("%s job missing", tc.job)
		}
		task, ok := TaskByID(job.Tasks, tc.task)
		if !ok {
			t.Fatalf("%s/%s missing", tc.job, tc.task)
		}
		ids := nonSubmitFieldIDs(task)
		if _, ok := ids[tc.field]; !ok {
			t.Fatalf("%s/%s: %s missing from non-submit set %#v", tc.job, tc.task, tc.field, ids)
		}
	}
	reg, _ := TaskByID(cfg.Jobs.Values["lot_processing"].(Job).Tasks, "containerReg")
	if _, ok := nonSubmitFieldIDs(reg)["continuesContainerId"]; ok {
		t.Fatal("continuesContainerId must stay submit=true (transform input)")
	}
}
