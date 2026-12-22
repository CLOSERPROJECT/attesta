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
	_ = plantCommitFirstWeigh(t, c, loadID) // opens lot + weighs .1
	palletID := loadID + ".2"
	before := mustDomain(t, c).Kind("pallet")[palletID]

	for _, caseVal := range []struct {
		name  string
		value map[string]any
		code  RefusalCode
		says  string
	}{
		{
			name: "industrial equal",
			// The form binds the weight to resolvedTareWeight, which the browser computes: when that
			// is not sent, only the transform refuses.
			code: CodeConfigRule, says: "maggiore della tara",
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
			code: CodeConfigRule, says: "maggiore della tara",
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
			code: CodeSchema, says: "/customTareWeight exclusiveMaximum",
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
		var ce *Refusal
		if err == nil || !asRefusal(err, &ce) || ce.Code != caseVal.code {
			t.Fatalf("%s: err = %v, want %s", caseVal.name, err, caseVal.code)
		}
		if !strings.Contains(ce.Message, caseVal.says) {
			t.Fatalf("%s: message = %q, want %q", caseVal.name, ce.Message, caseVal.says)
		}
		got := mustDomain(t, c).Kind("pallet")[palletID]
		if _, has := got["weight"]; has {
			t.Fatalf("%s: pallet must stay unweighted: %#v (before %#v)", caseVal.name, got, before)
		}
	}
}

func TestWeighAcceptsWeightAboveResolvedTare(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID, loadID := plantIntakeOneLot(t, c)
	palletID := loadID + ".1"

	// First pesa opens the lot and must clear the industrial tare floor (25).
	result, err := c.Commit(t.Context(), FeragameScope(), adminOp(), CommitRequest{
		TaskPath: "lot_processing/weigh",
		Value: map[string]any{
			"palletId":           palletID,
			"averagePanelWeight": 20.0,
			"tareKind":           "industrial",
			"weight":             26.0,
			"idoneita":           "NIR",
			"panelCount":         0.0,
		},
		Mint:             startingNewMint(),
		StreamInstanceID: truckID,
	})
	if err != nil {
		t.Fatal(err)
	}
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
	accepted, err := c.Commit(t.Context(), FeragameScope(), adminOp(), CommitRequest{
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
