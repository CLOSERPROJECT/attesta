package org

import (
	"strings"
	"testing"
)

func commitWeighErr(t *testing.T, c *TaskCommitter, lotID string, value map[string]any) error {
	t.Helper()
	_, err := c.Commit(t.Context(), FeragameScope(), adminOp(), CommitRequest{
		TaskPath:      "lot_processing/weigh",
		JobInstanceID: lotID,
		Value:         value,
	})
	return err
}

func TestWeighRejectsWeightAtOrBelowResolvedTare(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	_, loadID := plantIntakeOneLot(t, c)
	_ = plantCommitStartLot(t, c, loadID)
	palletID := loadID + ".1"
	before := mustDomain(t, c).Kind("pallet")[palletID]

	for _, caseVal := range []struct {
		name  string
		value map[string]any
	}{
		{
			name: "industrial equal",
			value: map[string]any{
				"palletId":           palletID,
				"averagePanelWeight": 20.0,
				"tareKind":           "industrial",
				"weight":             25.0,
				"idoneita":           "NIR",
				"panelCount":         0.0,
			},
		},
		{
			name: "industrial below",
			value: map[string]any{
				"palletId":           palletID,
				"averagePanelWeight": 20.0,
				"tareKind":           "industrial",
				"weight":             24.0,
				"idoneita":           "NIR",
				"panelCount":         0.0,
			},
		},
		{
			name: "custom equal",
			value: map[string]any{
				"palletId":           palletID,
				"averagePanelWeight": 20.0,
				"tareKind":           "custom",
				"customTareWeight":   15.0,
				"weight":             15.0,
				"idoneita":           "NIR",
				"panelCount":         0.0,
			},
		},
	} {
		err := commitWeighErr(t, c, loadID, caseVal.value)
		var ce *CommitError
		if err == nil || !asCommitError(err, &ce) || ce.Kind != "prep" {
			t.Fatalf("%s: err = %v, want prep CommitError", caseVal.name, err)
		}
		if !strings.Contains(ce.Message, "maggiore della tara") {
			t.Fatalf("%s: message = %q, want tare guard", caseVal.name, ce.Message)
		}
		got := mustDomain(t, c).Kind("pallet")[palletID]
		if _, has := got["weight"]; has {
			t.Fatalf("%s: pallet must stay unweighted: %#v (before %#v)", caseVal.name, got, before)
		}
	}
}

func TestWeighAcceptsWeightAboveResolvedTare(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	_, loadID := plantIntakeOneLot(t, c)
	_ = plantCommitStartLot(t, c, loadID)
	palletID := loadID + ".1"

	result := plantCommitWeigh(t, c, loadID, palletID, 26)
	if result.Domain.Kind("pallet")[palletID]["weight"] != 26.0 {
		t.Fatalf("weight = %#v, want 26", result.Domain.Kind("pallet")[palletID]["weight"])
	}

	custom := map[string]any{
		"palletId":           loadID + ".2",
		"averagePanelWeight": 20.0,
		"tareKind":           "custom",
		"customTareWeight":   15.0,
		"weight":             16.0,
		"idoneita":           "NIR",
		"panelCount":         0.0,
	}
	op := adminOp()
	accepted, err := c.Commit(t.Context(), FeragameScope(), op, CommitRequest{
		TaskPath:      "lot_processing/weigh",
		JobInstanceID: loadID,
		Value:         custom,
	})
	if err != nil {
		t.Fatal(err)
	}
	if accepted.Domain.Kind("pallet")[loadID+".2"]["weight"] != 16.0 {
		t.Fatalf("custom path weight = %#v, want 16", accepted.Domain.Kind("pallet")[loadID+".2"])
	}
}
