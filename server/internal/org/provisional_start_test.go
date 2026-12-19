package org

import (
	"strings"
	"testing"
	"time"
)

func TestSeedBindingOfField(t *testing.T) {
	cases := []struct {
		name string
		job  Job
		want string
	}{
		{"empty job", Job{}, ""},
		{"simple $.field", Job{InstanceID: "$.lotId"}, "lotId"},
		{"non-$ instanceId", Job{InstanceID: "lotId"}, ""},
		{"empty field", Job{InstanceID: "$."}, ""},
		{"nested instanceId", Job{InstanceID: "$.lot.nested"}, ""},
		{"authored SeedField wins", Job{InstanceID: `$lookup($domain.pallet, $.palletId).lotId`, SeedField: "lotId"}, "lotId"},
		{"nested SeedField", Job{SeedField: "lot.nested"}, ""},
		{"nested SeedField does not fall back", Job{SeedField: "a.b", InstanceID: "$.lotId"}, ""},
	}
	for _, tc := range cases {
		b := seedBindingOf(tc.job)
		if b.field != tc.want || b.bound() != (tc.want != "") {
			t.Errorf("%s: field %q bound %v, want %q", tc.name, b.field, b.bound(), tc.want)
		}
	}
}

func TestSeedBindingFor(t *testing.T) {
	cfg := OrgConfig{Jobs: OrderedObject{Keys: []string{"bad", "lot"}, Values: map[string]any{
		"bad": "nope",
		"lot": Job{SeedField: "lotId"},
	}}}
	if _, ok := seedBindingFor(cfg, "missing"); ok {
		t.Fatal("missing job")
	}
	if _, ok := seedBindingFor(cfg, "bad"); ok {
		t.Fatal("non-job value")
	}
	b, ok := seedBindingFor(cfg, " lot ")
	if !ok || b.field != "lotId" {
		t.Fatalf("lot binding = %#v, %v", b, ok)
	}
}

func TestSeedBindingProjectionSeed(t *testing.T) {
	b := seedBindingOf(Job{SeedField: "lotId"})
	cases := []struct {
		name string
		b    seedBinding
		id   string
		seed map[string]string
		want string
	}{
		{"instance id wins", b, " J1 ", map[string]string{"lotId": "L1"}, "J1"},
		{"seed field", b, "", map[string]string{"lotId": "L1"}, "L1"},
		{"seed trimmed", b, "", map[string]string{"lotId": " L1 "}, "L1"},
		{"other field ignored", b, "", map[string]string{"palletId": "P1"}, ""},
		{"nil seed", b, "", nil, ""},
		{"unbound job", seedBindingOf(Job{}), "", map[string]string{"lotId": "L1"}, ""},
		{"unbound job keeps instance id", seedBindingOf(Job{}), "J1", nil, "J1"},
	}
	for _, tc := range cases {
		if got := tc.b.projectionSeed(tc.id, tc.seed); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestSeedBindingQRProjectionSeed(t *testing.T) {
	b := seedBindingOf(Job{SeedField: "lotId"})
	if b.qrProjectionSeed(nil) != "" || b.qrProjectionSeed(map[string]any{"lotId": 1}) != "" {
		t.Fatal("nil and non-string seed must be empty")
	}
	if b.qrProjectionSeed(map[string]any{"x": "y"}) != "" {
		t.Fatal("other field must be empty")
	}
	if got := b.qrProjectionSeed(map[string]any{"lotId": " L1 "}); got != "L1" {
		t.Fatalf("got %q", got)
	}
	if seedBindingOf(Job{}).qrProjectionSeed(map[string]any{"lotId": "L1"}) != "" {
		t.Fatal("unbound job must be empty")
	}
}

func TestSeedBindingOffers(t *testing.T) {
	b := seedBindingOf(Job{SeedField: "lotId"})
	if b.offers(ProvisionalStart{}, "L1") {
		t.Fatal("empty seed must not match")
	}
	if b.offers(ProvisionalStart{Seed: map[string]string{"lotId": "L2"}}, "L1") {
		t.Fatal("mismatched seed must not match")
	}
	if b.offers(ProvisionalStart{Seed: map[string]string{"palletId": "L1"}}, "L1") {
		t.Fatal("another field's value must not match")
	}
	if !b.offers(ProvisionalStart{Seed: map[string]string{"lotId": "L1"}}, "L1") {
		t.Fatal("matching seed")
	}
	if seedBindingOf(Job{}).offers(ProvisionalStart{Seed: map[string]string{"lotId": "L1"}}, "L1") {
		t.Fatal("unbound job offers nothing")
	}
}

func TestSeedBindingStartOnIsSingleFieldAndOffered(t *testing.T) {
	b := seedBindingOf(Job{SeedField: "lotId"})
	p := b.startOn("weigh", "L1", "T1")
	if p.TaskID != "weigh" || p.StreamInstanceID != "T1" || len(p.Seed) != 1 || p.Seed["lotId"] != "L1" {
		t.Fatalf("startOn = %#v", p)
	}
	if !b.offers(p, "L1") {
		t.Fatal("a start offers its own row seed")
	}
}

func TestSeedBindingRowSeed(t *testing.T) {
	if got := seedBindingOf(Job{SeedField: "lotId"}).rowSeed(" L1 "); got != "L1" {
		t.Fatalf("bound = %q", got)
	}
	if got := seedBindingOf(Job{}).rowSeed("L1"); got != "" {
		t.Fatalf("unbound = %q", got)
	}
}

func TestSeedBindingStartingNewSeed(t *testing.T) {
	ev := configExprDomain(OrgConfig{}, EmptyDomain(), time.Now())
	seed := func(job Job, ev *exprDomain) string {
		return seedBindingOf(job).startingNewSeed(ev, map[string]any{}, nil)
	}
	if seed(Job{}, ev) != "" {
		t.Fatal("empty instanceId")
	}
	if seed(Job{InstanceID: `"X"`}, nil) != "" {
		t.Fatal("nil ev")
	}
	if seed(Job{InstanceID: "1+"}, ev) != "" {
		t.Fatal("bad expr")
	}
	if seed(Job{InstanceID: "1"}, ev) != "" {
		t.Fatal("non-string")
	}
	if got := seed(Job{InstanceID: `"P1"`}, ev); got != "P1" {
		t.Fatalf("got %q", got)
	}
}

func TestValidateJobSeedField(t *testing.T) {
	if err := validateJobSeedField("j", Job{InstanceID: "$.lotId"}); err != nil {
		t.Fatalf("simple $.field: %v", err)
	}
	if err := validateJobSeedField("j", Job{InstanceID: `$lookup($domain.pallet, $.palletId).lotId`, SeedField: "lotId"}); err != nil {
		t.Fatalf("authored seedField: %v", err)
	}
	err := validateJobSeedField("j", Job{InstanceID: `$lookup($domain.pallet, $.palletId).lotId`})
	if err == nil || !strings.Contains(err.Error(), "seedField required") {
		t.Fatalf("derived without seedField = %v", err)
	}
	err = validateJobSeedField("j", Job{SeedField: "a.b", InstanceID: "$.lotId"})
	if err == nil || !strings.Contains(err.Error(), "simple field name") {
		t.Fatalf("nested seedField = %v", err)
	}
	if err := validateJobSeedField("j", Job{}); err != nil {
		t.Fatalf("empty job: %v", err)
	}
}
