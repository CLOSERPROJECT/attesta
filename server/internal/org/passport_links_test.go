package org

import (
	"reflect"
	"testing"
)

func linkTestConfig(org, stream string, issues string, inputs map[string]PassportSources) OrgConfig {
	cfg := OrgConfig{Org: org, Stream: &StreamConfig{Key: stream}}
	if issues != "" {
		cfg.DPP = &DPPConfig{Subject: DPPSubjectConfig{Entity: issues}}
	}
	spec := EntityKindSpec{Inputs: map[string]PassportInputSpec{}}
	for field, from := range inputs {
		spec.Inputs[field] = PassportInputSpec{From: from}
	}
	cfg.Domain.Entities = map[string]EntityKindSpec{"item": spec}
	return cfg
}

func TestPassportLinks(t *testing.T) {
	configs := []OrgConfig{
		linkTestConfig("mine", "extract", "ore", nil),
		linkTestConfig("depot", "store", "", nil),
		linkTestConfig("plant", "refine", "metal", map[string]PassportSources{
			"anyOre":  {{Org: "mine", Stream: "extract"}},
			"ore":     {{Org: "mine", Stream: "extract", Kind: "ore"}},
			"own":     {{Org: "plant", Stream: "refine"}},
			"unknown": {{Org: "nobody", Stream: "nothing"}},
			"stored":  {{Org: "depot", Stream: "store"}},
			"slag":    {{Org: "mine", Stream: "extract", Kind: "slag"}},
		}),
	}
	links, broken := PassportLinks(configs)

	mine, plant := Scope{Org: "mine", Stream: "extract"}, Scope{Org: "plant", Stream: "refine"}
	if want := []PassportLink{{From: mine, To: plant}, {From: plant, To: plant}}; !reflect.DeepEqual(links, want) {
		t.Errorf("links = %+v, want %+v", links, want)
	}
	wantBroken := []BrokenPassportLink{
		{Source: PassportSource{Org: "mine", Stream: "extract", Kind: "slag"}, To: plant, Kind: "item", Field: "slag", Reason: SourceIssuesOtherKind, IssuedKind: "ore"},
		{Source: PassportSource{Org: "depot", Stream: "store"}, To: plant, Kind: "item", Field: "stored", Reason: SourceIssuesNoPassports},
		{Source: PassportSource{Org: "nobody", Stream: "nothing"}, To: plant, Kind: "item", Field: "unknown", Reason: SourceMissing},
	}
	if !reflect.DeepEqual(broken, wantBroken) {
		t.Errorf("broken = %+v, want %+v", broken, wantBroken)
	}
}
