package org

import (
	"strings"
	"testing"
)

func TestRegisterRejectsTruckWeightAfterAtOrAbovePrior(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID := commitTruckArrive(t, c)
	lotsBefore := len(mustDomain(t, c).Kind("lot"))

	for _, after := range []float64{1000.0, 1001.0} {
		val := registerLotValue()
		val["truckWeightAfter"] = after
		op := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"administration", "logistic", "line"}}
		_, err := c.Commit(t.Context(), FeragameScope(), op, CommitRequest{
			TaskPath:      "intake/register",
			JobInstanceID: truckID,
			Value:         val,
		})
		var ce *CommitError
		if err == nil || !asCommitError(err, &ce) || ce.Kind != "prep" {
			t.Fatalf("after %#v: err = %v, want prep CommitError", after, err)
		}
		if !strings.Contains(ce.Message, "inferiore al peso precedente") {
			t.Fatalf("after %#v: message = %q, want after-weight guard", after, ce.Message)
		}
		domain := mustDomain(t, c)
		if len(domain.Kind("lot")) != lotsBefore {
			t.Fatalf("after %#v: Domain lots = %d, want unchanged %d", after, len(domain.Kind("lot")), lotsBefore)
		}
		if domain.Kind("truck")[truckID]["lastScaleReading"] != 1000.0 {
			t.Fatalf("after %#v: truck lastScaleReading must stay 1000: %#v", after, domain.Kind("truck")[truckID])
		}
	}
}

func TestRegisterAcceptsTruckWeightAfterBelowPrior(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID := commitTruckArrive(t, c)
	val := registerLotValue()
	val["truckWeightAfter"] = 900.0
	result := commitLotRegister(t, c, truckID, val)
	loadID := firstLoadID(result.Domain)
	if result.Domain.Kind("lot")[loadID]["netWeight"] != 100.0 {
		t.Fatalf("netWeight = %#v, want 100", result.Domain.Kind("lot")[loadID]["netWeight"])
	}
	if result.Domain.Kind("truck")[truckID]["lastScaleReading"] != 900.0 {
		t.Fatalf("lastScaleReading = %#v, want 900", result.Domain.Kind("truck")[truckID]["lastScaleReading"])
	}
}

func TestRegisterSchemaExclusiveMaximumFromPriorScale(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	job, ok := cfg.Jobs.Values["intake"].(Job)
	if !ok {
		t.Fatal("intake job missing")
	}
	task, ok := TaskByID(job.Tasks, "register")
	if !ok {
		t.Fatal("register missing")
	}
	derived, _ := task["derived"].(map[string]any)
	beforeNum, _ := derived["truckWeightBeforeNumber"].(map[string]any)
	if beforeNum == nil {
		t.Fatal("derived.truckWeightBeforeNumber missing")
	}
	schema, _ := task["schema"].(map[string]any)
	props, _ := schema["properties"].(map[string]any)
	after, _ := props["truckWeightAfter"].(map[string]any)
	exMax, ok := after["exclusiveMaximum"].(map[string]any)
	if !ok || exMax["$data"] != "1/truckWeightBeforeNumber" {
		t.Fatalf("truckWeightAfter.exclusiveMaximum = %#v, want {$data: 1/truckWeightBeforeNumber}", after["exclusiveMaximum"])
	}
	ui, _ := task["uiSchema"].(map[string]any)
	hidden, _ := ui["truckWeightBeforeNumber"].(map[string]any)
	comps, _ := hidden["ui:components"].(map[string]any)
	if comps["numberField"] != "hiddenField" {
		t.Fatalf("truckWeightBeforeNumber ui:components = %#v", hidden)
	}
}
