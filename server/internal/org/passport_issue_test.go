package org

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

var chainBlend = Scope{Org: "lab-b", Stream: "chain-blend"}

const chainBlendFile = "testdata/chains/lab-b--chain-blend.yaml"

func (h *chainHarness) putConfig(scope Scope, yamlText string) OrgConfig {
	h.t.Helper()
	cfg, err := ParseOrgConfigYAML([]byte(yamlText))
	if err != nil {
		h.t.Fatal(err)
	}
	if err := h.committer.Configs.Put(h.t.Context(), scope, "1", cfg); err != nil {
		h.t.Fatal(err)
	}
	if err := h.committer.Configs.SetActiveVersion(h.t.Context(), scope, "1"); err != nil {
		h.t.Fatal(err)
	}
	return cfg
}

func (h *chainHarness) lock(scope Scope, taskPath, id string) error {
	_, err := h.commit(scope, CommitRequest{TaskPath: taskPath, JobInstanceID: id, Value: map[string]any{}})
	return err
}

func (h *chainHarness) upstream(id string) DPPRecord {
	h.t.Helper()
	rec, err := h.passports.Get(h.t.Context(), chainUpstream, id)
	if err != nil {
		h.t.Fatal(err)
	}
	return rec
}

// wantFrozen is the edge a downstream record must hold for an upstream batch.
func (h *chainHarness) wantFrozen(field, batch string) PassportInput {
	h.t.Helper()
	rec := h.upstream(batch)
	digest, err := passportDigest(rec)
	if err != nil {
		h.t.Fatal(err)
	}
	return PassportInput{
		Field: field, Org: "lab-a", Stream: "chain-collect", Kind: "batch", SubjectID: batch,
		DigitalLink: chainLink(batch), GTIN: chainUpstreamGTIN, Lot: batch, Serial: batch,
		ProductName: "Collected batch", IssuedAt: rec.IssuedAt, Digest: digest,
	}
}

func (h *chainHarness) lockPreview(scope Scope, jobID, id string) map[string]any {
	h.t.Helper()
	loader := &DomainLoader{Domains: h.domains, Configs: h.committer.Configs, DPPs: h.passports}
	op := OperatorIdentity{UserID: "ada", Org: scope.Org, Roles: []string{"operator", "analyst"}}
	bundle, err := loader.LoadTaskBundle(h.t.Context(), scope, op, jobID, "lock", id)
	if err != nil {
		h.t.Fatal(err)
	}
	display, _ := bundle.Bindings["chromeDisplay"].(map[string]any)
	snap, _ := display[DPPSnapshotChromeID].(map[string]any)
	if snap == nil {
		h.t.Fatalf("no passport snapshot chrome: %#v", bundle.Bindings["chromeDisplay"])
	}
	return snap
}

func TestLockFreezesPassportInputs(t *testing.T) {
	h := newChainHarness(t)
	h.issueBatch("B1")
	h.issueBatch("B2")
	if _, err := h.receive(map[string]any{"sampleId": "S1", "sourceBatch": chainLink("B1"), "references": []any{chainLink("B2")}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.commit(chainDownstream, CommitRequest{TaskPath: "sample/relink", JobInstanceID: "S1", Value: map[string]any{"result": "ok"}}); err != nil {
		t.Fatal(err)
	}

	preview := h.lockPreview(chainDownstream, "sample", "S1")
	if err := h.lock(chainDownstream, "sample/lock", "S1"); err != nil {
		t.Fatal(err)
	}
	rec, err := h.passports.Get(t.Context(), chainDownstream, "S1")
	if err != nil {
		t.Fatal(err)
	}
	want := []PassportInput{h.wantFrozen("references", "B2"), h.wantFrozen("sourceBatch", "B1")}
	if rec.Kind != "sample" || !reflect.DeepEqual(rec.Inputs, want) {
		t.Fatalf("kind %q inputs %#v, want %#v", rec.Kind, rec.Inputs, want)
	}
	if rec.Description != "Analysis of batch B1" {
		t.Fatalf("identity did not read $inputs: description %q", rec.Description)
	}
	if got, _ := json.Marshal(rec.Snapshot); string(got) != `{"references":1,"result":"ok","sample":"S1","sourceWeightKg":12.5}` {
		t.Fatalf("snapshot %s", got)
	}
	if !reflect.DeepEqual(preview, rec.Snapshot) {
		t.Fatalf("Lock preview %#v differs from frozen snapshot %#v", preview, rec.Snapshot)
	}
}

func TestLockEnforcesInputMin(t *testing.T) {
	h := newChainHarness(t)
	if _, err := h.receive(map[string]any{"sampleId": "S1"}); err != nil {
		t.Fatal(err)
	}
	before, _ := h.domains.Revision(t.Context(), chainDownstream)
	err := h.lock(chainDownstream, "sample/lock", "S1")
	var ce *Refusal
	if !asRefusal(err, &ce) || ce.Code != CodeInputTooFew || !strings.Contains(ce.Message, "sample.sourceBatch: holds 0 Passports, fewer than min 1 (sample S1)") {
		t.Fatalf("err = %v, want min error", err)
	}
	if after, _ := h.domains.Revision(t.Context(), chainDownstream); after != before {
		t.Fatalf("revision %d → %d: a refused Lock wrote the Domain", before, after)
	}
	if _, err := h.passports.Get(t.Context(), chainDownstream, "S1"); err == nil {
		t.Fatal("a Passport was issued without its required input")
	}
}

func TestLockPreviewShowsUnresolvedInputAsChromeError(t *testing.T) {
	h := newChainHarness(t)
	h.issueBatch("B1")
	if _, err := h.receive(map[string]any{"sampleId": "S1", "sourceBatch": chainLink("B1")}); err != nil {
		t.Fatal(err)
	}
	if err := h.passports.DeleteByScope(t.Context(), chainUpstream); err != nil {
		t.Fatal(err)
	}
	snap := h.lockPreview(chainDownstream, "sample", "S1")
	if msg, _ := snap["error"].(string); !strings.Contains(msg, "sample.sourceBatch: no issued Passport") {
		t.Fatalf("preview = %#v, want an unresolved-input error", snap)
	}
	var ce *Refusal
	if err := h.lock(chainDownstream, "sample/lock", "S1"); !asRefusal(err, &ce) || ce.Code != CodeInputNotFound {
		t.Fatalf("lock err = %v, want input error", err)
	}
}

func TestBlendCampaignFreezesManyInputs(t *testing.T) {
	h := newChainHarness(t)
	h.putConfig(chainBlend, readChainYAML(t, chainBlendFile))
	h.issueBatch("B1")
	h.issueBatch("B2")
	open := map[string]any{
		"campaignId": "C1", "line": "L2",
		"lots": []any{chainLink("B1"), chainLink("B2")},
		"allocations": []any{
			map[string]any{"lot": chainLink("B1"), "netKg": 5.0},
			map[string]any{"lot": chainLink("B2"), "netKg": 7.0},
		},
	}
	if _, err := h.commit(chainBlend, CommitRequest{TaskPath: "campaign/open", Mint: startingNewMint(), Value: open}); err != nil {
		t.Fatal(err)
	}
	preview := h.lockPreview(chainBlend, "campaign", "C1")
	if err := h.lock(chainBlend, "campaign/lock", "C1"); err != nil {
		t.Fatal(err)
	}
	rec, err := h.passports.Get(t.Context(), chainBlend, "C1")
	if err != nil {
		t.Fatal(err)
	}
	want := []PassportInput{h.wantFrozen("lots", "B1"), h.wantFrozen("lots", "B2")}
	if rec.Kind != "campaign" || !reflect.DeepEqual(rec.Inputs, want) {
		t.Fatalf("kind %q inputs %#v, want %#v", rec.Kind, rec.Inputs, want)
	}
	if rec.Description != "Blend of B1, B2" {
		t.Fatalf("description %q", rec.Description)
	}
	wantSnap := map[string]any{"campaign": "C1", "line": "L2", "lots": []any{"B1", "B2"}, "sourceKg": 25.0, "allocatedKg": 12.0}
	if !reflect.DeepEqual(rec.Snapshot, wantSnap) {
		t.Fatalf("snapshot %#v, want %#v", rec.Snapshot, wantSnap)
	}
	if !reflect.DeepEqual(preview, rec.Snapshot) {
		t.Fatalf("Lock preview %#v differs from frozen snapshot %#v", preview, rec.Snapshot)
	}
}

// Example D: dpp.inputs gathers the Passports bound on allocation rows, and min
// holds on each row that refs the campaign.
func TestDPPInputsGathersChildRowInputs(t *testing.T) {
	h := newChainHarness(t)
	base := readChainYAML(t, chainBlendFile)
	const anchor = "    snapshot:\n        expr: |-\n            (\n              $allocs"
	if !strings.Contains(base, anchor) {
		t.Fatal("fixture lacks the snapshot anchor")
	}
	h.putConfig(chainBlend, strings.Replace(base, anchor,
		"    inputs: '$domain.allocation.*[campaignId = $subjectId].lot'\n"+anchor, 1))
	h.issueBatch("B1")
	h.issueBatch("B2")
	openCampaign := func(id string, allocations ...any) {
		t.Helper()
		value := map[string]any{"campaignId": id, "lots": []any{chainLink("B1")}, "allocations": allocations}
		if _, err := h.commit(chainBlend, CommitRequest{TaskPath: "campaign/open", Mint: startingNewMint(), Value: value}); err != nil {
			t.Fatal(err)
		}
	}

	openCampaign("C1", map[string]any{"lot": chainLink("B2"), "netKg": 3.0})
	preview := h.lockPreview(chainBlend, "campaign", "C1")
	if err := h.lock(chainBlend, "campaign/lock", "C1"); err != nil {
		t.Fatal(err)
	}
	rec, err := h.passports.Get(t.Context(), chainBlend, "C1")
	if err != nil {
		t.Fatal(err)
	}
	if want := []PassportInput{h.wantFrozen("lot", "B2")}; !reflect.DeepEqual(rec.Inputs, want) {
		t.Fatalf("inputs %#v, want only the allocation's %#v", rec.Inputs, want)
	}
	if !reflect.DeepEqual(preview, rec.Snapshot) {
		t.Fatalf("Lock preview %#v differs from frozen snapshot %#v", preview, rec.Snapshot)
	}

	openCampaign("C2",
		map[string]any{"lot": chainLink("B1"), "netKg": 1.0},
		map[string]any{"lot": "", "netKg": 2.0},
	)
	err = h.lock(chainBlend, "campaign/lock", "C2")
	var ce *Refusal
	if !asRefusal(err, &ce) || ce.Code != CodeInputTooFew || !strings.Contains(ce.Message, "allocation.lot: holds 0 Passports, fewer than min 1 (allocation C2-A2)") {
		t.Fatalf("err = %v, want min error on the empty row", err)
	}
}

func TestDPPInputsRejectsUndeclaredSource(t *testing.T) {
	h := newChainHarness(t)
	base := readChainYAML(t, chainBlendFile)
	const anchor = "    snapshot:\n        expr: |-"
	h.putConfig(chainBlend, strings.Replace(base, anchor,
		"    inputs: '[\"/01/09506000999029/10/S9/21/S9\"]'\n"+anchor, 1))
	h.issueBatch("B1")
	value := map[string]any{"campaignId": "C1", "lots": []any{chainLink("B1")}, "allocations": []any{}}
	if _, err := h.commit(chainBlend, CommitRequest{TaskPath: "campaign/open", Mint: startingNewMint(), Value: value}); err != nil {
		t.Fatal(err)
	}
	var ce *Refusal
	if err := h.lock(chainBlend, "campaign/lock", "C1"); !asRefusal(err, &ce) || ce.Code != CodeInputNotFound || !strings.Contains(ce.Message, "passport.inputs: no issued Passport") {
		t.Fatalf("err = %v, want passport.inputs error", err)
	}
}

func TestPassportDigestIsStable(t *testing.T) {
	rec := DPPRecord{
		Org: "lab-a", Stream: "chain-collect", Kind: "batch", SubjectID: "B1",
		GTIN: chainUpstreamGTIN, Lot: "B1", Serial: "B1", DigitalLink: chainLink("B1"),
		ProductName: "Collected <batch> & co", IssuedAt: "2026-12-19T09:00:00Z", ConfigVersion: "1",
		Snapshot: map[string]any{"weightKg": 12.5, "z": []any{"a", map[string]any{"b": true, "a": nil}}},
	}
	got, err := passportDigest(rec)
	if err != nil {
		t.Fatal(err)
	}
	// Golden: a change here re-fingerprints every frozen input already stored.
	const golden = "uEiB9a2Tq2NWwexhI3yWbZ0gNEa28Ybq4jtkKmgFagSJXjQ"
	if got != golden {
		t.Fatalf("digest %s, want %s", got, golden)
	}

	// A record read back from a store hashes the same.
	raw, _ := json.Marshal(rec)
	var back DPPRecord
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if again, _ := passportDigest(back); again != got {
		t.Fatalf("round-tripped digest %s, want %s", again, got)
	}
	changed := clonePassportRecord(rec)
	changed.Snapshot["weightKg"] = 12.6
	if other, _ := passportDigest(changed); other == got {
		t.Fatal("digest ignores the snapshot")
	}
}
