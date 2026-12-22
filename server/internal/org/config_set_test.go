package org

import (
	"context"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

func TestEmbeddedConfigSet(t *testing.T) {
	set, err := EmbeddedConfigSet()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateChainSet(set); err != nil {
		t.Fatalf("set lint:\n%v", err)
	}
	if !set.Builtin[FeragameScope()] {
		t.Fatalf("the Feragame fixture must be in the set: %v", set.Files)
	}
}

func chainTestSet(t *testing.T, mutate func(files map[string]string)) (ConfigSet, error) {
	t.Helper()
	files := map[string]string{
		"orgs.yaml":                   "orgs:\n  - {slug: lab-a, name: Lab A}\n  - {slug: lab-b, name: Lab B}\n",
		"c/lab-a--chain-collect.yaml": readTestFile(t, "testdata/chains/lab-a--chain-collect.yaml"),
		"c/lab-b--chain-analyse.yaml": readTestFile(t, "testdata/chains/lab-b--chain-analyse.yaml"),
	}
	if mutate != nil {
		mutate(files)
	}
	fsys := fstest.MapFS{}
	for name, body := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(body)}
	}
	return LoadOrgConfigSet(fsys)
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestValidateChainSetAcceptsTwoStreamChain(t *testing.T) {
	set, err := chainTestSet(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateChainSet(set); err != nil {
		t.Fatal(err)
	}
}

func TestValidateChainSetRejects(t *testing.T) {
	cases := map[string]struct {
		mutate func(map[string]string)
		want   string
	}{
		"missing upstream": {
			mutate: func(f map[string]string) { delete(f, "c/lab-a--chain-collect.yaml") },
			want:   "c/lab-b--chain-analyse.yaml (lab-b/chain-analyse): domain.entities.sample.inputs.sourceBatch.from lab-a/chain-collect/batch: no such Org stream in the set",
		},
		"upstream issues no Passports": {
			mutate: func(f map[string]string) {
				before, _, _ := strings.Cut(f["c/lab-a--chain-collect.yaml"], "\ndpp:")
				_, steps, _ := strings.Cut(f["c/lab-a--chain-collect.yaml"], "\nsteps:")
				f["c/lab-a--chain-collect.yaml"] = strings.Replace(before+"\nsteps:"+steps, "passport: {}", "", 1)
			},
			want: "c/lab-b--chain-analyse.yaml (lab-b/chain-analyse): domain.entities.sample.inputs.sourceBatch.from lab-a/chain-collect/batch: that stream issues no Passports (no dpp block)",
		},
		"wrong kind": {
			mutate: func(f map[string]string) {
				f["c/lab-b--chain-analyse.yaml"] = strings.Replace(f["c/lab-b--chain-analyse.yaml"], "lab-a/chain-collect/batch", "lab-a/chain-collect/sample", 1)
			},
			want: `c/lab-b--chain-analyse.yaml (lab-b/chain-analyse): domain.entities.sample.inputs.sourceBatch.from lab-a/chain-collect/sample: that stream's Passports are of kind "batch"`,
		},
		"bad check digit": {
			mutate: func(f map[string]string) {
				f["c/lab-a--chain-collect.yaml"] = strings.Replace(f["c/lab-a--chain-collect.yaml"], "09506000999012", "09506000999015", 1)
			},
			want: "expected 2",
		},
		"gtin reused": {
			mutate: func(f map[string]string) {
				f["c/lab-b--chain-analyse.yaml"] = strings.Replace(f["c/lab-b--chain-analyse.yaml"], "09506000999029", "09506000999012", 1)
			},
			want: "already used by",
		},
		"org not listed": {
			mutate: func(f map[string]string) { f["orgs.yaml"] = "orgs:\n  - {slug: lab-a, name: Lab A}\n" },
			want:   `org "lab-b" is missing from orgs.yaml`,
		},
		"unknown task key": {
			mutate: func(f map[string]string) {
				f["c/lab-a--chain-collect.yaml"] = strings.Replace(f["c/lab-a--chain-collect.yaml"], "- id: lock\n", "- id: lock\n              bogus: 1\n", 1)
			},
			want: `unknown key "bogus"`,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			set, err := chainTestSet(t, tc.mutate)
			if err == nil {
				err = ValidateChainSet(set)
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestSeedConfigSetRunsTheChainLint(t *testing.T) {
	set, err := chainTestSet(t, func(f map[string]string) { delete(f, "c/lab-a--chain-collect.yaml") })
	if err != nil {
		t.Fatal(err)
	}
	configs := NewMemoryConfigStore()
	err = SeedConfigSet(t.Context(), NewMemoryDomainStore(), configs, NewMemoryDPPStore(), set, ConfigSetSeedOptions{})
	if err == nil || !strings.Contains(err.Error(), "no such Org stream in the set") {
		t.Fatalf("err = %v, want the chain lint", err)
	}
	if streams, _ := configs.ListStreams(t.Context(), "lab-b"); len(streams) != 0 {
		t.Fatalf("nothing may be seeded from a set that fails the lint: %v", streams)
	}
}

func TestLoadOrgConfigSetChecksFileStemAndDuplicates(t *testing.T) {
	_, err := chainTestSet(t, func(f map[string]string) {
		f["c/renamed.yaml"] = f["c/lab-a--chain-collect.yaml"]
	})
	if err == nil || !strings.Contains(err.Error(), "file stem and id must both be") {
		t.Fatalf("err = %v", err)
	}
	_, err = chainTestSet(t, func(f map[string]string) {
		f["other/lab-a--chain-collect.yaml"] = f["c/lab-a--chain-collect.yaml"]
	})
	if err == nil || !strings.Contains(err.Error(), "both define lab-a/chain-collect") {
		t.Fatalf("err = %v", err)
	}
}

func TestGS1CheckDigit(t *testing.T) {
	for gtin, ok := range map[string]bool{
		"09506000003023": true,
		"9506000134352":  true,
		"09506000003020": false,
		"12345":          false,
	} {
		if err := checkGTIN(gtin); (err == nil) != ok {
			t.Errorf("checkGTIN(%s) = %v, want ok=%v", gtin, err, ok)
		}
	}
}

func TestOrgRolesUnionAndConflict(t *testing.T) {
	set, err := chainTestSet(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := set.OrgRoles("lab-a"); len(got) != 1 || got[0].Slug != "operator" || got[0].Palette != "blue" {
		t.Fatalf("lab-a roles = %+v", got)
	}
	cfg := set.Configs[0]
	second := cfg
	second.Stream = &StreamConfig{Key: "other"}
	second.RoleDefs = []RoleDef{{Slug: "operator", Name: "Operator", Palette: "red"}, {Slug: "auditor", Name: "Auditor", Palette: "pink"}}
	set.Configs = append(set.Configs, second)
	set.Files[configScope(second)] = "x.yaml"
	if err := ValidateChainSet(set); err == nil || !strings.Contains(err.Error(), `role "operator"`) {
		t.Fatalf("palette conflict not reported: %v", err)
	}
	second.RoleDefs = []RoleDef{{Slug: "auditor", Name: "Auditor", Palette: "pink"}}
	set.Configs[len(set.Configs)-1] = second
	if got := set.OrgRoles(cfg.Org); len(got) != 2 {
		t.Fatalf("roles not unioned: %+v", got)
	}
}

func TestSeedConfigSetKeepsSiblingStreamsAndWipesPerScope(t *testing.T) {
	ctx := context.Background()
	set, err := chainTestSet(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Two orgs x two streams: lab-a gains a second stream that the set will drop.
	configs, domains, dpps := NewMemoryConfigStore(), NewMemoryDomainStore(), NewMemoryDPPStore()
	stale := Scope{Org: "lab-a", Stream: "retired"}
	other := Scope{Org: "lab-c", Stream: "untouched"}
	staleCfg := set.Configs[0]
	staleStream, otherStream := *set.Configs[0].Stream, *set.Configs[0].Stream
	staleStream.Key, otherStream.Key = "retired", "untouched"
	staleCfg.Stream = &staleStream
	otherCfg := set.Configs[0]
	otherCfg.Org = "lab-c"
	otherCfg.Stream = &otherStream
	for scope, cfg := range map[Scope]OrgConfig{stale: staleCfg, other: otherCfg} {
		mustPutActive(t, configs, scope, cfg)
		if err := domains.Put(ctx, scope, EmptyDomain()); err != nil {
			t.Fatal(err)
		}
		if err := dpps.Create(ctx, DPPRecord{Org: scope.Org, Stream: scope.Stream, SubjectID: "s1", GTIN: "g" + scope.Org + scope.Stream, Lot: "l", Serial: "s"}); err != nil {
			t.Fatal(err)
		}
	}
	keep := Scope{Org: "lab-b", Stream: "chain-analyse"}
	if err := domains.Put(ctx, keep, EmptyDomain()); err != nil {
		t.Fatal(err)
	}
	if err := dpps.Create(ctx, DPPRecord{Org: keep.Org, Stream: keep.Stream, SubjectID: "s1", GTIN: "g" + keep.Org + keep.Stream, Lot: "l", Serial: "s"}); err != nil {
		t.Fatal(err)
	}

	if err := SeedConfigSet(ctx, domains, configs, dpps, set, ConfigSetSeedOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, s := range []Scope{{Org: "lab-a", Stream: "chain-collect"}, keep, other} {
		if _, err := configs.ActiveVersion(ctx, s); err != nil {
			t.Errorf("%v: active config missing: %v", s, err)
		}
	}
	if _, err := configs.ActiveVersion(ctx, stale); err == nil {
		t.Error("a stream of a set org that left the set must be pruned")
	}
	if _, err := domains.GetOpen(ctx, stale); err == nil {
		t.Error("pruned stream kept its Domain")
	}
	if rev, _ := domains.Revision(ctx, other); rev == 0 {
		t.Error("an org outside the set must be untouched")
	}
	if n := passportCount(t, dpps, stale); n != 0 {
		t.Errorf("pruned stream kept %d Passports", n)
	}
	if n := passportCount(t, dpps, other); n != 1 {
		t.Errorf("org outside the set lost Passports: %d", n)
	}
	if n := passportCount(t, dpps, keep); n != 1 {
		t.Errorf("a seed without Replace wiped Passports of a kept stream: %d", n)
	}

	if err := SeedConfigSet(ctx, domains, configs, dpps, set, ConfigSetSeedOptions{Replace: true}); err != nil {
		t.Fatal(err)
	}
	if n := passportCount(t, dpps, keep); n != 0 {
		t.Errorf("Replace left %d Passports on a set stream", n)
	}
	if n := passportCount(t, dpps, other); n != 1 {
		t.Errorf("Replace wiped an org outside the set: %d", n)
	}
}

func passportCount(t *testing.T, dpps DPPStore, scope Scope) int {
	t.Helper()
	page, err := dpps.List(context.Background(), PassportQuery{Sources: []PassportSource{{Org: scope.Org, Stream: scope.Stream}}})
	if err != nil {
		t.Fatal(err)
	}
	return len(page.Items)
}

func mustPutActive(t *testing.T, configs ConfigStore, scope Scope, cfg OrgConfig) {
	t.Helper()
	mustPutActiveVersion(t, configs, scope, "1", cfg)
}

func mustPutActiveVersion(t *testing.T, configs ConfigStore, scope Scope, version string, cfg OrgConfig) {
	t.Helper()
	if err := configs.Put(context.Background(), scope, version, cfg); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(context.Background(), scope, version); err != nil {
		t.Fatal(err)
	}
}
