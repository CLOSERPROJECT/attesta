package streams

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

// scope reads "org", or "org:stream" for another stage of the same Organization.
func scope(name string) org.Scope {
	orgSlug, stream, ok := strings.Cut(name, ":")
	if !ok {
		stream = "s"
	}
	return org.Scope{Org: orgSlug, Stream: stream}
}

func scopeName(s org.Scope) string {
	return strings.TrimSuffix(s.Org+":"+s.Stream, ":s")
}

// stage is the Config of scope(name). Each source is "name", "name/kind" or, for a
// stage that is not in the test, any other name.
func stage(name string, materials []string, sources ...string) org.OrgConfig {
	inputs := map[string]org.PassportInputSpec{}
	for i, source := range sources {
		from, kind, _ := strings.Cut(source, "/")
		inputs[string(rune('a'+i))] = org.PassportInputSpec{From: org.PassportSources{{Org: scope(from).Org, Stream: scope(from).Stream, Kind: kind}}}
	}
	return org.OrgConfig{
		Org:      scope(name).Org,
		Timezone: "Europe/Rome",
		Stream: &org.StreamConfig{
			Key: scope(name).Stream, Title: strings.ToUpper(name), Materials: materials,
			Instance: org.StreamInstance{Job: "j"}, Steps: []org.StreamStep{{Job: "j"}},
		},
		DPP: &org.DPPConfig{
			Subject:  org.DPPSubjectConfig{Entity: "item"},
			Identity: org.DPPIdentityConfig{GTIN: "09520000000001", Lot: "1", Serial: "1"},
			Snapshot: org.DPPSnapshotConfig{Expr: "{}"},
		},
		Domain: org.DomainConfig{Entities: map[string]org.EntityKindSpec{"item": {Inputs: inputs}}},
		Jobs: org.OrderedObject{Keys: []string{"j"}, Values: map[string]any{"j": org.Job{
			Repeatable: true, InstanceID: "$.id", Label: "Job",
			Tasks: []org.TaskConfig{{"id": "j/a", "title": "A", "roles": []any{"op"}, "schema": map[string]any{"type": "object"}}},
		}}},
	}
}

func withoutPassports(cfg org.OrgConfig) org.OrgConfig {
	cfg.DPP = nil
	return cfg
}

func names(scopes []org.Scope) string {
	var out []string
	for _, s := range scopes {
		out = append(out, scopeName(s))
	}
	return strings.Join(out, " ")
}

func stageNames(stages []Stage) string {
	var out []string
	for _, s := range stages {
		out = append(out, scopeName(s.Scope))
	}
	return strings.Join(out, " ")
}

// describe writes a stream as "key: stages > finals | links".
func describe(s Stream) string {
	var links []string
	for _, l := range s.Links {
		links = append(links, l.From.Org+"-"+l.To.Org)
	}
	return s.Key() + ": " + stageNames(s.Stages) + " > " + names(s.Finals) + " | " + strings.Join(links, " ")
}

func TestCalculate(t *testing.T) {
	type configs = []org.OrgConfig
	cases := []struct {
		name     string
		configs  configs
		want     []string
		unplaced string
	}{
		{name: "no Configs"},
		{
			name:    "single stage",
			configs: configs{stage("a", nil)},
			want:    []string{"a--s: a > a | "},
		},
		{
			name:    "chain",
			configs: configs{stage("a", nil, "b"), stage("b", nil, "c"), stage("c", nil)},
			want:    []string{"a--s: c b a > a | b-a c-b"},
		},
		{
			name:    "two final products share an upstream stage",
			configs: configs{stage("up", nil), stage("x", nil, "up"), stage("y", nil, "up")},
			want:    []string{"x--s: up x > x | up-x", "y--s: up y > y | up-y"},
		},
		{
			name: "several materials, with a stage that lists none, one, only another",
			configs: configs{
				stage("final", []string{"indium", "gallium"}, "none", "one", "another"),
				stage("none", nil), stage("one", []string{"gallium"}), stage("another", []string{"indium"}),
			},
			want: []string{
				"final--s--gallium: none one final > final | none-final one-final",
				"final--s--indium: another none final > final | another-final none-final",
			},
		},
		{
			name: "one material only",
			configs: configs{
				stage("final", []string{"gallium"}, "fits", "skipped"),
				stage("fits", []string{"gallium", "tin"}),
				stage("skipped", []string{"tin"}, "behind"), stage("behind", nil),
			},
			want:     []string{"final--s--gallium: fits final > final | fits-final"},
			unplaced: "behind skipped",
		},
		{
			name:    "a final stage without materials takes every stage",
			configs: configs{stage("final", nil, "up"), stage("up", []string{"tin"})},
			want:    []string{"final--s: up final > final | up-final"},
		},
		{
			name:    "loop at the end",
			configs: configs{stage("up", nil), stage("x", nil, "up", "y"), stage("y", nil, "x")},
			want:    []string{"x--s: up x y > x y | up-x x-y y-x"},
		},
		{
			name:    "loop in the middle",
			configs: configs{stage("up", nil), stage("x", nil, "up", "y"), stage("y", nil, "x"), stage("a", nil, "y")},
			want:    []string{"a--s: up x y a > a | up-x x-y y-a y-x"},
		},
		{
			name:    "loop with nothing else",
			configs: configs{stage("x", nil, "y"), stage("y", nil, "x")},
			want:    []string{"x--s: x y > x y | x-y y-x"},
		},
		{
			name:    "loop at the end whose stages list different materials",
			configs: configs{stage("x", []string{"tin"}, "y"), stage("y", []string{"zinc"}, "x")},
			want:    []string{"x--s--tin: x > x | ", "y--s--zinc: y > y | "},
		},
		{
			name:    "self-link",
			configs: configs{stage("a", nil, "a", "b"), stage("b", nil)},
			want:    []string{"a--s: b a > a | b-a"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Calculate(tc.configs)
			var described []string
			for _, s := range got.Streams {
				described = append(described, describe(s))
			}
			if !slices.Equal(described, tc.want) {
				t.Errorf("streams =\n%s\nwant\n%s", strings.Join(described, "\n"), strings.Join(tc.want, "\n"))
			}
			if unplaced := stageNames(got.Unplaced); unplaced != tc.unplaced {
				t.Errorf("unplaced = %q, want %q", unplaced, tc.unplaced)
			}
			if len(got.Missing) != 0 {
				t.Errorf("missing = %+v", got.Missing)
			}
		})
	}
}

func TestCalculateBrokenSources(t *testing.T) {
	cases := map[string]struct {
		source string
		reason org.BrokenPassportReason
		// others are the streams of the stages that are left on their own.
		others []string
	}{
		"missing source":                  {"nobody", org.SourceMissing, nil},
		"source that issues no Passports": {"depot", org.SourceIssuesNoPassports, []string{"depot--s"}},
		"source that issues another kind": {"mine/slag", org.SourceIssuesOtherKind, []string{"mine--s"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			configs := []org.OrgConfig{stage("final", nil, "plant"), stage("plant", nil, tc.source)}
			switch tc.source {
			case "depot":
				configs = append(configs, withoutPassports(stage("depot", nil)))
			case "mine/slag":
				configs = append(configs, stage("mine", nil))
			}
			got := Calculate(configs)

			byKey := map[string]Stream{}
			for _, s := range got.Streams {
				byKey[s.Key()] = s
			}
			final := byKey["final--s"]
			if want := "final--s: plant final > final | plant-final"; describe(final) != want {
				t.Errorf("stream = %q, want %q", describe(final), want)
			}
			if len(final.Missing) != 1 || final.Missing[0].Reason != tc.reason || final.Missing[0].To.Org != "plant" {
				t.Errorf("missing = %+v, want %s declared by plant", final.Missing, tc.reason)
			}
			if !reflect.DeepEqual(got.Missing, final.Missing) {
				t.Errorf("result missing = %+v, want %+v", got.Missing, final.Missing)
			}
			if len(got.Streams) != 1+len(tc.others) {
				t.Errorf("streams = %d, want %d", len(got.Streams), 1+len(tc.others))
			}
			for _, key := range tc.others {
				if other, ok := byKey[key]; !ok || len(other.Missing) != 0 {
					t.Errorf("%s = %+v, want a stream of its own with nothing missing", key, other)
				}
			}
		})
	}
}

func TestCalculateReportsAMissingSourceOfAnUnplacedStage(t *testing.T) {
	got := Calculate([]org.OrgConfig{
		stage("final", []string{"tin"}, "other"),
		stage("other", []string{"zinc"}, "nobody"),
	})
	if stageNames(got.Unplaced) != "other" || len(got.Streams) != 1 || len(got.Streams[0].Missing) != 0 {
		t.Fatalf("result = %+v", got)
	}
	if len(got.Missing) != 1 || got.Missing[0].To.Org != "other" {
		t.Fatalf("missing = %+v, want the source other declares", got.Missing)
	}
}

func TestCalculateDescribesStages(t *testing.T) {
	cfg := stage("a", []string{"tin"})
	cfg.Stream.Description, cfg.Stream.CategorySlug, cfg.Stream.SubCategorySlug = "About a", "metals", "tin-cans"
	want := Stage{
		Scope: org.Scope{Org: "a", Stream: "s"}, Title: "A", Description: "About a",
		CategorySlug: "metals", SubCategorySlug: "tin-cans", Materials: []string{"tin"}, IssuesPassports: true,
	}
	if got := Calculate([]org.OrgConfig{cfg}).Streams[0].Stages[0]; !reflect.DeepEqual(got, want) {
		t.Fatalf("stage = %+v, want %+v", got, want)
	}
	if Calculate([]org.OrgConfig{withoutPassports(cfg)}).Streams[0].Stages[0].IssuesPassports {
		t.Fatal("a stage without a dpp block issues no Passports")
	}
}

func TestCalculateIgnoresInputOrder(t *testing.T) {
	set, err := org.EmbeddedConfigSet()
	if err != nil {
		t.Fatal(err)
	}
	configs := append(set.Configs,
		stage("x", []string{"tin", "zinc"}, "y", "up", "nobody"), stage("y", nil, "x"),
		stage("up", []string{"zinc"}, "gone"), stage("aside", nil, "y/none"),
	)
	want := Calculate(configs)
	for range 20 {
		rand.Shuffle(len(configs), func(i, j int) { configs[i], configs[j] = configs[j], configs[i] })
		if got := Calculate(configs); !reflect.DeepEqual(got, want) {
			t.Fatalf("result depends on the order of the Configs:\n%+v\n%+v", got, want)
		}
	}
}

func TestCalculateEmbeddedConfigSet(t *testing.T) {
	set, err := org.EmbeddedConfigSet()
	if err != nil {
		t.Fatal(err)
	}
	links, broken := org.PassportLinks(set.Configs)
	if len(set.Configs) != 45 || len(links) != 31 || len(broken) != 0 {
		t.Errorf("configs, links, broken = %d, %d, %d, want 45, 31, 0", len(set.Configs), len(links), len(broken))
	}
	got := Calculate(set.Configs)
	chains, singles := 0, 0
	for _, s := range got.Streams {
		if len(s.Stages) > 1 {
			chains++
		} else {
			singles++
		}
	}
	if len(got.Streams) != 16 || chains != 7 || singles != 9 {
		t.Errorf("streams, chains, single stages = %d, %d, %d, want 16, 7, 9", len(got.Streams), chains, singles)
	}
	if len(got.Unplaced) != 0 || len(got.Missing) != 0 {
		t.Errorf("unplaced = %+v, missing = %+v", got.Unplaced, got.Missing)
	}
}

func TestStageName(t *testing.T) {
	for title, want := range map[string]string{" Glass ": "Glass", "  ": "s", "": "s"} {
		if got := (Stage{Scope: org.Scope{Org: "a", Stream: "s"}, Title: title}).Name(); got != want {
			t.Errorf("title %q: name = %q, want %q", title, got, want)
		}
	}
}

func TestOrganizationsOfNamesEachOnce(t *testing.T) {
	var stages []Stage
	for _, slug := range []string{"b", "a", "b", "c", "a"} {
		stages = append(stages, Stage{Scope: org.Scope{Org: slug}})
	}
	if got, want := OrganizationsOf(stages), []string{"b", "a", "c"}; !slices.Equal(got, want) {
		t.Errorf("organizations = %v, want %v", got, want)
	}
}
