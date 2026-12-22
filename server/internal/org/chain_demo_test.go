package org

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func replayTestSet(t *testing.T, mutate func(files map[string]string)) ConfigSet {
	t.Helper()
	set, err := chainTestSet(t, func(files map[string]string) {
		files["c/demo.yaml"] = readTestFile(t, "testdata/chains/demo.yaml")
		if mutate != nil {
			mutate(files)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func TestReplayChainDemosIssuesAndLinksPassports(t *testing.T) {
	ctx := context.Background()
	set := replayTestSet(t, nil)
	if len(set.Demos) != 1 {
		t.Fatalf("demo.yaml must load as a script, not a Config: %d demos", len(set.Demos))
	}
	configs, domains, dpps := NewMemoryConfigStore(), NewMemoryDomainStore(), NewMemoryDPPStore()
	if err := SeedConfigSet(ctx, domains, configs, dpps, set, ConfigSetSeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := ReplayChainDemos(ctx, domains, configs, dpps, NewMemoryFileStore(), set); err != nil {
		t.Fatal(err)
	}
	up, err := dpps.Get(ctx, Scope{Org: "lab-a", Stream: "chain-collect"}, "B-1")
	if err != nil {
		t.Fatalf("upstream Passport: %v", err)
	}
	down, err := dpps.Get(ctx, Scope{Org: "lab-b", Stream: "chain-analyse"}, "S-1")
	if err != nil {
		t.Fatalf("downstream Passport: %v", err)
	}
	if !issuedAfter(t, down.IssuedAt, up.IssuedAt) {
		t.Fatalf("consumer issuedAt %s is not after its input's %s", down.IssuedAt, up.IssuedAt)
	}
	if len(down.Inputs) != 1 || down.Inputs[0].DigitalLink != up.DigitalLink || down.Inputs[0].Field != "sourceBatch" {
		t.Fatalf("downstream frozen Inputs = %+v, want the upstream link %s", down.Inputs, up.DigitalLink)
	}
	consumers, err := dpps.ListConsumers(ctx, PassportKey{Org: "lab-a", Stream: "chain-collect", SubjectID: "B-1"})
	if err != nil || len(consumers) != 1 || consumers[0].SubjectID != "S-1" {
		t.Fatalf("consumers of upstream = %+v, %v", consumers, err)
	}

	// A re-seed that keeps Domain must not replay (the Passports would clash).
	if err := SeedConfigSet(ctx, domains, configs, dpps, set, ConfigSetSeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := ReplayChainDemos(ctx, domains, configs, dpps, NewMemoryFileStore(), set); err != nil {
		t.Fatalf("re-seed replayed: %v", err)
	}
	// Replace wipes and replays.
	if err := SeedConfigSet(ctx, domains, configs, dpps, set, ConfigSetSeedOptions{Replace: true}); err != nil {
		t.Fatal(err)
	}
	if n := passportCount(t, dpps, Scope{Org: "lab-a", Stream: "chain-collect"}); n != 0 {
		t.Fatalf("replace left %d Passports", n)
	}
	if err := ReplayChainDemos(ctx, domains, configs, dpps, NewMemoryFileStore(), set); err != nil {
		t.Fatal(err)
	}
	if n := passportCount(t, dpps, Scope{Org: "lab-b", Stream: "chain-analyse"}); n != 1 {
		t.Fatalf("replace then replay left %d downstream Passports", n)
	}
}

func TestReplayChainDemosNamesTheFailingStep(t *testing.T) {
	ctx := context.Background()
	set := replayTestSet(t, func(files map[string]string) {
		files["c/demo.yaml"] = strings.Replace(files["c/demo.yaml"], "{passportOf: b1}, result", "{passportOf: nope}, result", 1)
	})
	configs, domains, dpps := NewMemoryConfigStore(), NewMemoryDomainStore(), NewMemoryDPPStore()
	if err := SeedConfigSet(ctx, domains, configs, dpps, set, ConfigSetSeedOptions{}); err != nil {
		t.Fatal(err)
	}
	err := ReplayChainDemos(ctx, domains, configs, dpps, NewMemoryFileStore(), set)
	if err == nil || !strings.Contains(err.Error(), "step 4") || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("want an error naming step 4 and the bad reference, got %v", err)
	}
}

func TestReplayRefusesWhatNobodyCouldDo(t *testing.T) {
	const collect, start = "c/lab-a--chain-collect.yaml", "        startLabel: Register batch\n"
	const lock = "            - id: lock\n"
	for name, tc := range map[string]struct {
		file, old, new string
		want           []string
	}{
		"not ready":       {collect, lock, lock + "              readyWhen: $lookup($domain.batch, $instance.id).weightKg > 1000\n", []string{"step 2", "not-ready"}},
		"not to be begun": {collect, start, start + "        startsWhen: {substep: batch/lock, quantifier: some}\n", []string{"step 1", "job-not-started"}},
		"done already": {"c/demo.yaml", "steps:\n", "steps:\n" +
			"    - {id: b0, org: lab-a, stream: chain-collect, task: batch/register, start: true, values: {batchId: B-0, weightKg: 1}}\n" +
			"    - {org: lab-a, stream: chain-collect, task: batch/register, of: b0, values: {batchId: B-0, weightKg: 1}}\n", []string{"step 2", "task-done"}},
	} {
		t.Run(name, func(t *testing.T) {
			set := replayTestSet(t, func(files map[string]string) {
				edited := strings.Replace(files[tc.file], tc.old, tc.new, 1)
				if edited == files[tc.file] {
					t.Fatalf("%s has no %q", tc.file, tc.old)
				}
				files[tc.file] = edited
			})
			configs, domains, dpps := NewMemoryConfigStore(), NewMemoryDomainStore(), NewMemoryDPPStore()
			if err := SeedConfigSet(t.Context(), domains, configs, dpps, set, ConfigSetSeedOptions{}); err != nil {
				t.Fatal(err)
			}
			err := ReplayChainDemos(t.Context(), domains, configs, dpps, NewMemoryFileStore(), set)
			for _, want := range tc.want {
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("err = %v, want %q", err, want)
				}
			}
		})
	}
}

const twoBatchDemo = `steps:
  - {id: b1, org: lab-a, stream: chain-collect, task: batch/register, role: operator, start: true, values: {batchId: B-1, weightKg: 1}}
  - {org: lab-a, stream: chain-collect, task: batch/lock, role: operator, of: b1}
  - {id: b2, org: lab-a, stream: chain-collect, task: batch/register, role: operator, start: true, values: {batchId: B-2, weightKg: 2}}
  - {org: lab-a, stream: chain-collect, task: batch/lock, role: operator, of: b2}
`

func downstreamDemo(source string) string {
	return `steps:
  - {id: s1, org: lab-b, stream: chain-analyse, task: sample/receive, role: analyst, start: true, values: {sampleId: S-1, sourceBatch: ` + source + `}}
  - {org: lab-b, stream: chain-analyse, task: sample/lock, role: analyst, of: s1}
`
}

func TestReplayPassportFromResolvesNewestAndNth(t *testing.T) {
	for _, tc := range []struct{ ref, wantSubject string }{
		{`{passportFrom: "lab-a/chain-collect"}`, "B-2"},
		{`{passportFrom: "lab-a/chain-collect/batch", nth: 1}`, "B-1"},
	} {
		ctx := context.Background()
		set := replayTestSet(t, func(files map[string]string) {
			delete(files, "c/demo.yaml")
			files["a/demo.yaml"] = twoBatchDemo
			files["b/demo.yaml"] = downstreamDemo(tc.ref)
		})
		configs, domains, dpps := NewMemoryConfigStore(), NewMemoryDomainStore(), NewMemoryDPPStore()
		if err := SeedConfigSet(ctx, domains, configs, dpps, set, ConfigSetSeedOptions{}); err != nil {
			t.Fatal(err)
		}
		if err := ReplayChainDemos(ctx, domains, configs, dpps, NewMemoryFileStore(), set); err != nil {
			t.Fatalf("%s: %v", tc.ref, err)
		}
		want, err := dpps.Get(ctx, Scope{Org: "lab-a", Stream: "chain-collect"}, tc.wantSubject)
		if err != nil {
			t.Fatal(err)
		}
		got, err := dpps.Get(ctx, Scope{Org: "lab-b", Stream: "chain-analyse"}, "S-1")
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Inputs) != 1 || got.Inputs[0].DigitalLink != want.DigitalLink {
			t.Fatalf("%s: inputs %+v, want %s", tc.ref, got.Inputs, want.DigitalLink)
		}
	}
}

func TestReplayPassportFromErrorsNameTheStep(t *testing.T) {
	for _, ref := range []string{
		`{passportFrom: "lab-a/chain-collect", nth: 9}`,
		`{passportFrom: "lab-a"}`,
	} {
		ctx := context.Background()
		set := replayTestSet(t, func(files map[string]string) {
			files["c/demo.yaml"] = downstreamDemo(ref)
		})
		configs, domains, dpps := NewMemoryConfigStore(), NewMemoryDomainStore(), NewMemoryDPPStore()
		if err := SeedConfigSet(ctx, domains, configs, dpps, set, ConfigSetSeedOptions{}); err != nil {
			t.Fatal(err)
		}
		err := ReplayChainDemos(ctx, domains, configs, dpps, NewMemoryFileStore(), set)
		if err == nil || !strings.Contains(err.Error(), "step 1") || !strings.Contains(err.Error(), "passportFrom") {
			t.Fatalf("%s: want an error naming step 1 and passportFrom, got %v", ref, err)
		}
	}
}

func TestReplaySkipMissingUpstreamSkipsOnlyThatDemo(t *testing.T) {
	ctx := context.Background()
	set := replayTestSet(t, func(files map[string]string) {
		files["c/demo.yaml"] = downstreamDemo(`{passportFrom: "lab-a/chain-collect"}`)
	})
	configs, domains, dpps := NewMemoryConfigStore(), NewMemoryDomainStore(), NewMemoryDPPStore()
	if err := SeedConfigSet(ctx, domains, configs, dpps, set, ConfigSetSeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := ReplayChainDemosWith(ctx, domains, configs, dpps, NewMemoryFileStore(), set, ReplayOptions{SkipMissingUpstream: true}); err != nil {
		t.Fatalf("skip option must not fail: %v", err)
	}
	page, err := dpps.List(ctx, PassportQuery{Sources: []PassportSource{{Org: "lab-b", Stream: "chain-analyse"}}, Limit: 1})
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("skipped demo issued Passports: %+v, %v", page.Items, err)
	}
	if err := ReplayChainDemos(ctx, domains, configs, dpps, NewMemoryFileStore(), set); err == nil || !strings.Contains(err.Error(), "passportFrom") {
		t.Fatalf("default replay must still fail on the missing upstream, got %v", err)
	}
}

func TestReplayWaitsForUpstreamDemoAndIgnoresReferencedStreams(t *testing.T) {
	ctx := context.Background()
	// "a/" sorts before "b/" but consumes b's streams, so b must replay first.
	set := replayTestSet(t, func(files map[string]string) {
		delete(files, "c/demo.yaml")
		files["a/demo.yaml"] = downstreamDemo(`{passportFrom: "lab-a/chain-collect"}`)
		files["b/demo.yaml"] = twoBatchDemo
	})
	ordered, err := orderChainDemos(set)
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, d := range ordered {
		files = append(files, d.File)
	}
	if !slices.Equal(files, []string{"b/demo.yaml", "a/demo.yaml"}) {
		t.Fatalf("order = %v", files)
	}

	configs, domains, dpps := NewMemoryConfigStore(), NewMemoryDomainStore(), NewMemoryDPPStore()
	if err := SeedConfigSet(ctx, domains, configs, dpps, set, ConfigSetSeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := ReplayChainDemos(ctx, domains, configs, dpps, NewMemoryFileStore(), set); err != nil {
		t.Fatal(err)
	}
	// Wipe only the downstream stream: its demo replays although the upstream
	// stream it references is still full.
	if err := SeedConfigSet(ctx, domains, configs, dpps, set, ConfigSetSeedOptions{}); err != nil {
		t.Fatal(err)
	}
	down := Scope{Org: "lab-b", Stream: "chain-analyse"}
	if err := dpps.DeleteByScope(ctx, down); err != nil {
		t.Fatal(err)
	}
	if err := domains.Put(ctx, down, EmptyDomain()); err != nil {
		t.Fatal(err)
	}
	if err := ReplayChainDemos(ctx, domains, configs, dpps, NewMemoryFileStore(), set); err != nil {
		t.Fatalf("downstream demo skipped or failed: %v", err)
	}
	if n := passportCount(t, dpps, down); n != 1 {
		t.Fatalf("downstream Passports = %d, want 1", n)
	}
}

func TestOrderChainDemosRejectsCycle(t *testing.T) {
	cfg := func(org, from string) OrgConfig {
		return OrgConfig{Org: org, Stream: &StreamConfig{Key: "s"}, DPP: &DPPConfig{Subject: DPPSubjectConfig{Entity: "e"}}, Domain: DomainConfig{Entities: map[string]EntityKindSpec{
			"e": {Inputs: map[string]PassportInputSpec{"in": {From: PassportSources{{Org: from, Stream: "s"}}}}},
		}}}
	}
	step := func(org string) []DemoStep { return []DemoStep{{Org: org, Stream: "s", Task: "j/t", Start: true}} }
	set := ConfigSet{
		Configs: []OrgConfig{cfg("a", "b"), cfg("b", "a")},
		Demos:   []ChainDemo{{File: "x/demo.yaml", Steps: step("a")}, {File: "y/demo.yaml", Steps: step("b")}},
	}
	if _, err := orderChainDemos(set); err == nil || !strings.Contains(err.Error(), "cycle") || !strings.Contains(err.Error(), "x/demo.yaml") {
		t.Fatalf("want a cycle error naming the demos, got %v", err)
	}
}

// seedEmbeddedChains seeds the shipped set and replays every demo into memory stores.
func seedEmbeddedChains(t *testing.T) (ConfigSet, DPPStore) {
	t.Helper()
	set, dpps, _ := seedEmbeddedChainsWithFiles(t)
	return set, dpps
}

type seededFiles struct {
	configs ConfigStore
	domains DomainStore
	files   *MemoryFileStore
}

func seedEmbeddedChainsWithFiles(t *testing.T) (ConfigSet, DPPStore, seededFiles) {
	t.Helper()
	ctx := context.Background()
	set, err := EmbeddedConfigSet()
	if err != nil {
		t.Fatal(err)
	}
	configs, domains, dpps := NewMemoryConfigStore(), NewMemoryDomainStore(), NewMemoryDPPStore()
	files := NewMemoryFileStore()
	// A short window may lock no lot; five days issue the pv-recovery
	// lot Passports that demos reference with passportFrom.
	staging, err := PlannedSeedStaging(5, seedDemoClockDay, DefaultSeedRNG)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SeedDemo(ctx, domains, configs, SeedOptions{DPPs: dpps, Files: files, ConfigSet: &set, Staging: staging}); err != nil {
		t.Fatalf("seed and replay: %v", err)
	}
	return set, dpps, seededFiles{configs: configs, domains: domains, files: files}
}

// TestEmbeddedChainDemos is the gate a converted chain's demo.yaml must pass:
// the whole shipped set seeds into memory, every demo replays, and each chain
// ends on an issued Passport.
func TestEmbeddedChainDemos(t *testing.T) {
	ctx := context.Background()
	set, dpps, seeded := seedEmbeddedChainsWithFiles(t)
	for _, cfg := range set.Configs {
		assertRecordedRoles(t, seeded.domains, seeded.configs, Scope{Org: cfg.Org, Stream: cfg.Stream.Key})
	}
	for _, demo := range set.Demos {
		if len(demo.Steps) == 0 {
			t.Errorf("%s: no steps", demo.File)
			continue
		}
		last := demo.Steps[len(demo.Steps)-1]
		page, err := dpps.List(ctx, PassportQuery{Sources: []PassportSource{{Org: last.Org, Stream: last.Stream}}, Limit: 1})
		if err != nil || len(page.Items) == 0 {
			t.Errorf("%s: last step's stream %s/%s issued no Passport (%v)", demo.File, last.Org, last.Stream, err)
		}
	}
}

// assertRecordedRoles holds what a seed stores to what a Commit by a person stores.
func assertRecordedRoles(t *testing.T, domains DomainStore, configs ConfigStore, scope Scope) {
	t.Helper()
	cfg, err := LoadActiveConfig(t.Context(), configs, scope)
	if err != nil {
		t.Fatal(err)
	}
	// Closed records too, which GetOpen leaves out.
	for _, sub := range domains.(*MemoryDomainStore).byKey[scopeKey(scope)].Submissions {
		if !slices.Contains(rolesAllowedForTask(cfg, sub.JobID, sub.TaskID), sub.Role) || sub.ConfigVersion != cfg.Version || cfg.Version == "" {
			t.Errorf("%s/%s %s/%s: recorded role %q under Config version %q", scope.Org, scope.Stream, sub.JobID, sub.TaskID, sub.Role, sub.ConfigVersion)
		}
	}
}

// Every file a demo uploads must be listed by a Submission of its instance and open there.
func TestEmbeddedChainDemoFilesOpen(t *testing.T) {
	ctx := context.Background()
	_, dpps, seeded := seedEmbeddedChainsWithFiles(t)
	uploads, err := seeded.files.ListUploadedBefore(ctx, time.Now().Add(time.Hour), UploadCursor{}, 1000)
	if err != nil || len(uploads) == 0 {
		t.Fatalf("uploads = %d, %v", len(uploads), err)
	}
	access := &FileAccess{Configs: seeded.configs, Domains: seeded.domains, Files: seeded.files}
	opened := map[string]bool{}
	read := map[Scope]bool{}
	for _, u := range uploads {
		if read[u.scope()] {
			continue
		}
		read[u.scope()] = true
		page, err := dpps.List(ctx, PassportQuery{Sources: []PassportSource{{Org: u.Org, Stream: u.Stream}}, Limit: maxPassportPageLimit})
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := LoadActiveConfig(ctx, seeded.configs, u.scope())
		if err != nil {
			t.Fatal(err)
		}
		for _, passport := range page.Items {
			// A Passport's subject is its stream instance, or an entity of the instance its lot names.
			for _, instance := range []string{passport.SubjectID, passport.Lot} {
				domain, err := ReadStreamInstanceDomain(ctx, seeded.domains, cfg, u.scope(), instance)
				if errors.Is(err, ErrNotFound) {
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				for _, sub := range domain.Submissions {
					for _, id := range sub.Files {
						if _, err := access.shownFile(ctx, u.Org, u.Stream, instance, id); err != nil {
							t.Errorf("%s/%s %s: file %s does not open: %v", u.Org, u.Stream, instance, id, err)
						}
						opened[id] = true
					}
				}
			}
		}
	}
	for _, u := range uploads {
		if !opened[u.ID] {
			t.Errorf("%s/%s %s/%s: no Submission of an issued Passport lists %s (%s)", u.Org, u.Stream, u.JobID, u.TaskID, u.Name, u.Field)
		}
	}
	t.Logf("%d files", len(uploads))
}

func issuedAfter(t *testing.T, later, earlier string) bool {
	t.Helper()
	a, err := time.Parse(time.RFC3339, later)
	if err != nil {
		t.Fatal(err)
	}
	b, err := time.Parse(time.RFC3339, earlier)
	if err != nil {
		t.Fatal(err)
	}
	return a.After(b)
}

func TestReplayClockStartsAfterExistingPassports(t *testing.T) {
	ctx := context.Background()
	set := replayTestSet(t, nil)
	configs, domains, dpps := NewMemoryConfigStore(), NewMemoryDomainStore(), NewMemoryDPPStore()
	if err := SeedConfigSet(ctx, domains, configs, dpps, set, ConfigSetSeedOptions{}); err != nil {
		t.Fatal(err)
	}
	late := replayClockBase.AddDate(0, 10, 0).Format(time.RFC3339)
	if err := dpps.Create(ctx, DPPRecord{Org: "lab-a", Stream: "chain-collect", SubjectID: "OLD", GTIN: "1", Lot: "o", Serial: "o", IssuedAt: late, Kind: "batch"}); err != nil {
		t.Fatal(err)
	}
	if err := domains.Put(ctx, Scope{Org: "lab-a", Stream: "chain-collect"}, EmptyDomain()); err != nil {
		t.Fatal(err)
	}
	start, err := replayClockStart(ctx, dpps, set)
	if err != nil {
		t.Fatal(err)
	}
	if got := start.Format(time.RFC3339); got != late {
		t.Fatalf("clock start = %s, want %s", got, late)
	}
}

func TestReplayEntityOfResolvesMintedIds(t *testing.T) {
	ctx := context.Background()
	set := replayTestSet(t, func(files map[string]string) {
		files["c/demo.yaml"] = readTestFile(t, "testdata/chains/demo.yaml")
	})
	// B-1 is the batch step's own entity; the ref must yield the same id as the form value.
	set.Demos[0].Steps[2].Values["sampleId"] = map[string]any{"entityOf": "b1", "kind": "batch"}
	configs, domains, dpps := NewMemoryConfigStore(), NewMemoryDomainStore(), NewMemoryDPPStore()
	if err := SeedConfigSet(ctx, domains, configs, dpps, set, ConfigSetSeedOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := ReplayChainDemos(ctx, domains, configs, dpps, NewMemoryFileStore(), set); err != nil {
		t.Fatal(err)
	}
	if _, err := dpps.Get(ctx, Scope{Org: "lab-b", Stream: "chain-analyse"}, "B-1"); err != nil {
		t.Fatalf("sample keyed by the minted batch id: %v", err)
	}
}

func TestEntityRefErrorsNameTheStep(t *testing.T) {
	done := map[string]replayedStep{"b1": {minted: []EntityTouch{{Op: "mint", Entity: "batch", ID: "B-1"}, {Op: "mint", Entity: "batch", ID: "B-2"}}}}
	if id, err := (entityRef{Step: "b1", Kind: "batch", Nth: 1}).resolve(done); err != nil || id != "B-2" {
		t.Fatalf("nth 1 = %q, %v", id, err)
	}
	for _, ref := range []entityRef{{Step: "zz", Kind: "batch"}, {Step: "b1", Kind: "sample"}, {Step: "b1", Kind: "batch", Nth: 2}} {
		if _, err := ref.resolve(done); err == nil || !strings.Contains(err.Error(), `"`+ref.Step+`"`) {
			t.Fatalf("%+v: want an error naming the step, got %v", ref, err)
		}
	}
	if _, err := parseChainDemo("d.yaml", []byte("steps:\n  - {org: o, stream: s, task: j/t, instance: {entityOf: a, kind: k, nth: 1}}\n")); err != nil {
		t.Fatalf("instance ref: %v", err)
	}
	if _, err := parseChainDemo("d.yaml", []byte("steps:\n  - {org: o, stream: s, task: j/t, instance: {kind: k}}\n")); err == nil {
		t.Fatal("instance map without entityOf must fail")
	}
}

// The replay clock starts after the newest Passport, so ids that embed the plant
// day move with it; a demo that spelled them literally broke on a real seed.
func TestEmbeddedChainDemosSurviveAnotherReplayDay(t *testing.T) {
	old := replayClockBase
	replayClockBase = old.AddDate(0, 0, 300)
	t.Cleanup(func() { replayClockBase = old })
	TestEmbeddedChainDemos(t)
}

// A closed instance takes no uploads, so what a decision rests on is uploaded before it.
func TestEmbeddedChainsUploadEvidenceBeforeTheDecision(t *testing.T) {
	set, err := EmbeddedConfigSet()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ stream, evidence, decision string }{
		{"ecosistem-raee-intake", "evidence", "accept"},
		{"ecosistem-raee-output", "compliance", "release"},
		{"pv-output", "evidence", "qualify"},
	} {
		var order []string
		for _, cfg := range set.Configs {
			if cfg.Stream.Key != tc.stream {
				continue
			}
			job, _ := cfg.Jobs.Get(cfg.Stream.Instance.Job)
			parsed, _ := AsJob(job)
			for _, task := range parsed.Tasks {
				order = append(order, task.ID())
			}
		}
		evidence, decision := slices.Index(order, tc.evidence), slices.Index(order, tc.decision)
		if evidence < 0 || decision < 0 || evidence > decision {
			t.Errorf("%s: %q must come before %q in %v", tc.stream, tc.evidence, tc.decision, order)
		}
	}
}

func TestEmbeddedRejectedLoadKeepsNoAcceptedBatch(t *testing.T) {
	ctx := context.Background()
	set, err := EmbeddedConfigSet()
	if err != nil {
		t.Fatal(err)
	}
	set.Demos = slices.DeleteFunc(set.Demos, func(d ChainDemo) bool { return !strings.Contains(d.File, "ecosistem-raee/") })
	if len(set.Demos) != 1 {
		t.Fatalf("raee demos = %d", len(set.Demos))
	}
	rejected := 0
	for _, step := range set.Demos[0].Steps {
		if step.Values["acceptanceOutcome"] == "REJECTED" {
			rejected++
			step.Values["incomingBatches"] = []any{map[string]any{"incomingBatchId": "IB-X", "physicalUnitId": "U-1", "raeeGroup": "R4", "declaredEerCode": "20 01 36", "hazardous": false, "acceptedWeightKg": 10}}
		}
	}
	if rejected != 1 {
		t.Fatalf("rejected steps = %d", rejected)
	}
	configs, domains, dpps := NewMemoryConfigStore(), NewMemoryDomainStore(), NewMemoryDPPStore()
	if err := SeedConfigSet(ctx, domains, configs, dpps, set, ConfigSetSeedOptions{}); err != nil {
		t.Fatal(err)
	}
	err = ReplayChainDemos(ctx, domains, configs, dpps, NewMemoryFileStore(), set)
	if err == nil || !strings.Contains(err.Error(), "Un carico respinto non può avere lotti accettati") {
		t.Fatalf("replay = %v", err)
	}
}
