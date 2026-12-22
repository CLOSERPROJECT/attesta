package streams

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

// record is published and confirmed as its stream is in configs. Its ID is the
// name of the final stage, with the material when there is one.
func publishedRecord(t *testing.T, configs []org.OrgConfig, name string) Record {
	t.Helper()
	final, material, _ := strings.Cut(name, "/")
	for _, s := range Calculate(configs).Streams {
		if slices.Contains(s.Finals, scope(final)) && s.Material == material {
			return Record{ID: name, Status: Published, Confirmed: s.confirmed()}
		}
	}
	t.Fatalf("no stream ends at %s", name)
	return Record{}
}

// describeReview writes a review as
// "record: state [stream keys] replaced +added ?hidden -lost | public stages > products | public links".
func describeReview(r Review) string {
	id := r.Record.ID
	if id == "" {
		id = "(none)"
	}
	var keys []string
	for _, s := range r.Streams {
		keys = append(keys, s.Key())
	}
	out := fmt.Sprintf("%s: %s [%s]", id, r.State, strings.Join(keys, " "))
	if r.Replaced {
		out += " replaced"
	}
	for _, s := range r.Added {
		out += " +" + scopeName(s.Scope)
	}
	for _, s := range r.Hidden {
		out += " ?" + scopeName(s.Scope)
	}
	for _, s := range r.Lost {
		out += " -" + scopeName(s)
	}
	if p, ok := r.Public(); ok {
		out += " | " + stageNames(p.Stages) + " >"
		if len(p.Products) > 0 {
			out += " " + names(p.Products)
		}
		out += " |"
		for _, l := range p.Links {
			out += " " + scopeName(l.From) + "-" + scopeName(l.To)
		}
	}
	return out
}

func TestCompare(t *testing.T) {
	type configs = []org.OrgConfig
	chain := configs{stage("a", nil), stage("b", nil, "a")}
	three := configs{stage("a", nil), stage("m", nil, "a"), stage("x", nil, "m")}
	shared := configs{stage("up", nil), stage("x", nil, "up"), stage("y", nil, "up")}
	apart := configs{stage("a", nil), stage("x", nil, "a"), stage("b", nil), stage("y", nil, "b")}
	siblings := configs{stage("a", nil), stage("p", nil, "a"), stage("p:2", nil, "a")}
	twoMaterials := configs{stage("f", []string{"tin", "zinc"}, "t", "z"), stage("t", []string{"tin"}), stage("z", []string{"zinc"})}

	cases := []struct {
		name    string
		before  configs
		records []string // streams of before that have a published record
		after   configs
		want    []string
	}{
		// The rows of the table in ADR-0026.
		{
			name: "new", after: chain,
			want: []string{"(none): new [b--s]"},
		},
		{
			name: "unchanged", before: chain, records: []string{"b"}, after: chain,
			want: []string{"b: matched [b--s] | a b > b | a-b"},
		},
		{
			name: "grows, same Organizations", before: chain, records: []string{"b"},
			after: configs{stage("a", nil), stage("a:2", nil), stage("b", nil, "a", "a:2")},
			want:  []string{"b: matched [b--s] +a:2 | a:2 a b > b | a:2-b a-b"},
		},
		{
			name: "grows after the final product, same Organizations", before: chain, records: []string{"b"},
			after: append(slices.Clone(chain), stage("a:2", nil, "b")),
			want:  []string{"b: matched [a--2] +a:2 | a b a:2 > a:2 | a-b b-a:2"},
		},
		{
			name: "grows with a new Organization", before: chain, records: []string{"b"},
			after: configs{stage("a", nil, "new"), stage("b", nil, "a"), stage("new", nil)},
			want:  []string{"b: matched [b--s] ?new | a b > b | a-b"},
		},
		{
			name: "splits when a link is removed", before: chain, records: []string{"b"},
			after: configs{stage("a", nil), stage("b", nil)},
			want:  []string{"b: split [a--s b--s] | a b > b | a-b"},
		},
		{
			name: "merges", before: apart, records: []string{"x", "y"},
			after: append(slices.Clone(apart), stage("z", nil, "x", "y")),
			want: []string{
				"x: merged [z--s] ?b ?y ?z | a x > x | a-x",
				"y: merged [z--s] ?a ?x ?z | b y > y | b-y",
			},
		},
		{
			name: "loses a stage", before: chain, records: []string{"b"},
			after: configs{stage("b", nil, "a")},
			want:  []string{"b: matched [b--s] -a | b > b |"},
		},
		{
			name: "disappears", before: chain, records: []string{"b"},
			after: configs{stage("c", nil)},
			want:  []string{"b: gone [] -a -b", "(none): new [c--s]"},
		},

		// Grows.
		{
			name: "grows after the final product, new Organization", before: chain, records: []string{"b"},
			after: append(slices.Clone(chain), stage("new", nil, "b")),
			want:  []string{"b: matched [new--s] ?new | a b > b | a-b"},
		},
		{
			name: "grows with a known and a new Organization at once", before: chain, records: []string{"b"},
			after: configs{stage("a", nil), stage("a:2", nil), stage("new", nil), stage("b", nil, "a", "a:2", "new")},
			want:  []string{"b: matched [b--s] +a:2 ?new | a:2 a b > b | a:2-b a-b"},
		},
		{
			name: "loses a stage and grows with a new Organization at once", before: chain, records: []string{"b"},
			after: configs{stage("new", nil), stage("b", nil, "new")},
			want:  []string{"b: matched [b--s] ?new -a | b > b |"},
		},
		{
			name: "a hidden middle stage does not make its supplier a finished product", before: chain, records: []string{"b"},
			after: configs{stage("a", nil), stage("a:2", nil), stage("new", nil, "a:2"), stage("b", nil, "a", "new")},
			want:  []string{"b: matched [b--s] +a:2 ?new | a:2 a b > b | a-b"},
		},
		{
			name: "nor when the final stage is hidden too", before: chain, records: []string{"b"},
			after: configs{stage("a", nil), stage("a:2", nil), stage("new", nil, "a:2"), stage("b", nil, "a"), stage("last", nil, "b", "new")},
			want:  []string{"b: matched [last--s] +a:2 ?new ?last | a:2 a b > b | a-b"},
		},

		// Loses stages.
		{
			name: "loses its final stage", before: chain, records: []string{"b"},
			after: configs{stage("a", nil)},
			want:  []string{"b: matched [a--s] -b | a > a |"},
		},
		{
			name: "the final stage is replaced", before: chain, records: []string{"b"},
			after: configs{stage("a", nil), stage("new", nil, "a")},
			want:  []string{"b: matched [new--s] replaced ?new -b | a > |"},
		},
		{
			name: "the final stage is replaced by the same Organization", before: configs{stage("a", nil), stage("p", nil, "a")}, records: []string{"p"},
			after: configs{stage("a", nil), stage("p:2", nil, "a")},
			want:  []string{"p: matched [p--2] replaced +p:2 -p | a > |"},
		},
		{
			name: "a stream that nobody named stays out of sight when its neighbour ends", before: siblings, records: []string{"p"},
			after: configs{stage("a", nil), stage("p:2", nil, "a")},
			want:  []string{"p: matched [p--2] replaced +p:2 -p | a > |"},
		},
		{
			name: "the final stage is replaced and a known Organization adds a source", before: chain, records: []string{"b"},
			after: configs{stage("a", nil), stage("a:2", nil), stage("a:3", nil, "a", "a:2")},
			want:  []string{"b: matched [a--3] replaced +a:2 +a:3 -b | a > |"},
		},
		{
			name: "loses its final stage while a known Organization adds a source", before: three, records: []string{"x"},
			after: configs{stage("a", nil), stage("a:2", nil), stage("m", nil, "a", "a:2")},
			want:  []string{"x: matched [m--s] +a:2 -x | a:2 a m > m | a:2-m a-m"},
		},
		{
			name: "the final stage is gone and its supplier ends in a loop with a new stage", before: chain, records: []string{"b"},
			after: configs{stage("a", nil, "a:2"), stage("a:2", nil, "a")},
			want:  []string{"b: matched [a--2] replaced +a:2 -b | a > a |"},
		},
		{
			name: "loses a middle stage that is bypassed", before: three, records: []string{"x"},
			after: configs{stage("a", nil), stage("x", nil, "a")},
			want:  []string{"x: matched [x--s] -m | a x > x | a-x"},
		},
		{
			name: "loses a middle stage, which leaves two streams", before: three, records: []string{"x"},
			after: configs{stage("a", nil), stage("x", nil, "m")},
			want:  []string{"x: split [a--s x--s] -m | a x > x |"},
		},
		{
			name: "loses a final stage that joined two others", records: []string{"x"},
			before: configs{stage("a", nil), stage("b", nil), stage("x", nil, "a", "b")},
			after:  configs{stage("a", nil), stage("b", nil)},
			want:   []string{"x: split [a--s b--s] -x | a b > a b |"},
		},
		{
			name: "a lost final stage does not merge its record into a stream that shares a supplier", before: shared, records: []string{"x", "y"},
			after: configs{stage("up", nil), stage("y", nil, "up")},
			want:  []string{"x: gone [] -up -x", "y: matched [y--s] | up y > y | up-y"},
		},

		{
			name: "a stage about another material takes the final product", records: []string{"b/tin"},
			before: configs{stage("a", nil), stage("b", []string{"tin"}, "a")},
			after:  configs{stage("a", nil), stage("b", []string{"tin"}, "a"), stage("c", []string{"zinc"}, "b")},
			want:   []string{"b/tin: gone [] -a -b", "(none): new [c--s--zinc]"},
		},

		// Splits.
		{
			name: "splits when two final products take the old one", before: chain, records: []string{"b"},
			after: append(slices.Clone(chain), stage("p", nil, "b"), stage("q", nil, "b")),
			want:  []string{"b: split [p--s q--s] ?p ?q | a b > b | a-b"},
		},
		{
			name: "splits after the final product was replaced by two", before: chain, records: []string{"b"},
			after: configs{stage("a", nil), stage("p", nil, "a"), stage("q", nil, "a")},
			want:  []string{"b: split [p--s q--s] ?p ?q -b | a > |"},
		},
		{
			name: "splits after the final product is gone, and one part ends at a confirmed stage", records: []string{"x"},
			before: configs{stage("a", nil), stage("b", nil), stage("x", nil, "a", "b")},
			after:  configs{stage("a", nil), stage("b", nil), stage("p", nil, "b")},
			want:   []string{"x: split [a--s p--s] ?p -x | a b > a |"},
		},
		{
			name: "splits by materials", before: chain, records: []string{"b"},
			after: configs{stage("a", nil), stage("b", []string{"tin", "zinc"}, "a")},
			want:  []string{"b: split [b--s--tin b--s--zinc] | a b > b | a-b"},
		},
		{
			name: "a gone stage leaves the public page of a split", before: three, records: []string{"x"},
			after: configs{stage("m", nil), stage("x", nil)},
			want:  []string{"x: split [m--s x--s] -a | m x > x | m-x"},
		},

		// Merges.
		{
			name: "a gone stage leaves the public page of a merge", before: apart, records: []string{"x", "y"},
			after: configs{stage("x", nil), stage("b", nil), stage("y", nil, "b"), stage("z", nil, "x", "y")},
			want: []string{
				"x: merged [z--s] ?b ?y ?z -a | x > x |",
				"y: merged [z--s] ?x ?z | b y > y | b-y",
			},
		},
		{
			name: "merges when one final product takes the other", before: apart, records: []string{"x", "y"},
			after: configs{stage("a", nil), stage("x", nil, "a", "y"), stage("b", nil), stage("y", nil, "b")},
			want: []string{
				"x: merged [x--s] ?b ?y | a x > x | a-x",
				"y: merged [x--s] ?a ?x | b y > y | b-y",
			},
		},
		{
			name: "merges when both final stages are replaced by one", before: apart, records: []string{"x", "y"},
			after: configs{stage("a", nil), stage("b", nil), stage("z", nil, "a", "b")},
			want: []string{
				"x: merged [z--s] ?b ?z -x | a > |",
				"y: merged [z--s] ?a ?z -y | b > |",
			},
		},
		{
			name: "merges when a loop joins two final products", before: apart, records: []string{"x", "y"},
			after: configs{stage("a", nil), stage("x", nil, "a", "y"), stage("b", nil), stage("y", nil, "b", "x")},
			want: []string{
				"x: merged [x--s] ?b ?y | a x > x | a-x",
				"y: merged [x--s] ?a ?x | b y > y | b-y",
			},
		},

		// Neither.
		{
			name: "two records that share an upstream stage are not a merge", before: shared, records: []string{"x", "y"}, after: shared,
			want: []string{
				"x: matched [x--s] | up x > x | up-x",
				"y: matched [y--s] | up y > y | up-y",
			},
		},
		{
			name: "a confirmed stage joins another stream", before: apart, records: []string{"x", "y"},
			after: configs{stage("a", nil), stage("x", nil), stage("b", nil), stage("y", nil, "b", "a")},
			want: []string{
				"x: matched [x--s] -a | x > x |",
				"y: matched [y--s] ?a | b y > y | b-y",
			},
		},
		{
			name: "two materials of one final product", before: twoMaterials, records: []string{"f/tin", "f/zinc"}, after: twoMaterials,
			want: []string{
				"f/tin: matched [f--s--tin] | t f > f | t-f",
				"f/zinc: matched [f--s--zinc] | z f > f | z-f",
			},
		},
		{
			name: "two materials stay apart when the final product grows", before: twoMaterials, records: []string{"f/tin", "f/zinc"},
			after: append(slices.Clone(twoMaterials), stage("f:2", []string{"tin", "zinc"}, "f")),
			want: []string{
				"f/tin: matched [f--2--tin] +f:2 | t f f:2 > f:2 | f-f:2 t-f",
				"f/zinc: matched [f--2--zinc] +f:2 | z f f:2 > f:2 | f-f:2 z-f",
			},
		},
		{
			name: "a material without a record is new", before: twoMaterials, records: []string{"f/tin"}, after: twoMaterials,
			want: []string{"f/tin: matched [f--s--tin] | t f > f | t-f", "(none): new [f--s--zinc]"},
		},
		{
			name: "a material that is no longer declared", before: twoMaterials, records: []string{"f/tin", "f/zinc"},
			after: configs{stage("f", []string{"tin"}, "t", "z"), stage("t", []string{"tin"}), stage("z", []string{"zinc"})},
			want:  []string{"f/tin: matched [f--s--tin] | t f > f | t-f", "f/zinc: gone [] -z -f"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var records []Record
			for _, name := range tc.records {
				records = append(records, publishedRecord(t, tc.before, name))
			}
			var got []string
			for _, r := range Compare(Calculate(tc.after), records) {
				got = append(got, describeReview(r))
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}

func TestReviewPublicOnlyWhenPublished(t *testing.T) {
	configs := []org.OrgConfig{stage("a", nil)}
	record := publishedRecord(t, configs, "a")
	record.Slug, record.Names = "glass", localized.Text{"en": "Glass"}
	record.SubCategory = SubCategory{Category: "metals", Slug: "glass"}

	p, ok := Compare(Calculate(configs), []Record{record})[0].Public()
	if !ok || p.Slug != "glass" || p.Names["en"] != "Glass" || p.SubCategory != record.SubCategory || p.Stages[0].Title != "A" {
		t.Fatalf("public = %+v, %v", p, ok)
	}

	record.Status = Draft
	if p, ok := Compare(Calculate(configs), []Record{record})[0].Public(); ok || len(p.Stages) != 0 {
		t.Fatalf("a draft is public: %+v", p)
	}
}

func TestReviewNeedsReview(t *testing.T) {
	chain := []org.OrgConfig{stage("a", nil), stage("b", nil, "a")}
	cases := []struct {
		name   string
		status Status
		after  []org.OrgConfig
		want   bool
	}{
		{"unchanged", Published, chain, false},
		{"grown", Published, append(slices.Clone(chain), stage("a:2", nil, "b")), true},
		{"grown with a new Organization", Published, append(slices.Clone(chain), stage("c", nil, "b")), true},
		{"lost a stage", Published, []org.OrgConfig{stage("b", nil)}, true},
		{"split", Published, []org.OrgConfig{stage("a", nil), stage("b", nil)}, true},
		{"gone", Published, nil, true},
		{"gone draft", Draft, nil, false},
		{"grown draft", Draft, append(slices.Clone(chain), stage("c", nil, "b")), false},
		{"split draft", Draft, []org.OrgConfig{stage("a", nil), stage("b", nil)}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			record := publishedRecord(t, chain, "b")
			record.Status = tc.status
			if got := Compare(Calculate(tc.after), []Record{record})[0].NeedsReview(); got != tc.want {
				t.Errorf("NeedsReview() = %v, want %v", got, tc.want)
			}
		})
	}
	if Compare(Calculate(chain), nil)[0].NeedsReview() {
		t.Error("a stream without a record is not named yet, it does not need a review")
	}
}

func TestReviewSeenFollowsWhatTheAdminConfirms(t *testing.T) {
	chain := []org.OrgConfig{stage("a", nil), stage("b", nil, "a")}
	record := publishedRecord(t, chain, "b")
	record.Revision = 3
	seen := func(configs []org.OrgConfig, records ...Record) Seen {
		return Compare(Calculate(configs), append([]Record{record}, records...))[0].Seen()
	}
	first := seen(chain)

	retitled := stage("a", nil)
	retitled.Stream.Title = "Other"
	if got := seen([]org.OrgConfig{retitled, stage("b", nil, "a")}); got != first || got.Revision != 3 {
		t.Errorf("seen = %+v, want %+v: a title is not confirmed", got, first)
	}
	if got := seen([]org.OrgConfig{stage("b", nil, "a"), stage("a", nil)}); got != first {
		t.Error("seen depends on the order of the Configs")
	}

	rival := record
	rival.ID = "rival"
	for name, other := range map[string]Seen{
		"stage added":    seen(append(slices.Clone(chain), stage("c", nil, "b"))),
		"stage lost":     seen([]org.OrgConfig{stage("b", nil)}),
		"link added":     seen([]org.OrgConfig{stage("a", nil, "b"), stage("b", nil, "a")}),
		"material added": seen([]org.OrgConfig{stage("a", nil), stage("b", []string{"tin"}, "a")}),
		"split":          seen([]org.OrgConfig{stage("a", nil), stage("b", nil)}),
		"record merged":  seen(chain, rival),
	} {
		if other.Fingerprint == first.Fingerprint {
			t.Errorf("%s: fingerprint did not change", name)
		}
	}
}

// randomConfigs often keeps most of base, as a real change does.
func randomConfigs(random *rand.Rand, base []org.OrgConfig) []org.OrgConfig {
	stageNames := []string{"a", "a:s2", "b", "b:s2", "c", "d", "e"}
	few := random.IntN(2) == 0
	var out []org.OrgConfig
	for _, name := range stageNames {
		if few && random.IntN(5) > 0 {
			out = append(out, keep(base, func(c org.OrgConfig) bool { return c.Org == scope(name).Org && c.Stream.Key == scope(name).Stream })...)
			continue
		}
		if random.IntN(5) == 0 {
			continue
		}
		var materials, sources []string
		for _, m := range []string{"tin", "zinc"} {
			if random.IntN(4) == 0 {
				materials = append(materials, m)
			}
		}
		for _, source := range stageNames {
			if random.IntN(6) == 0 {
				sources = append(sources, source)
			}
		}
		out = append(out, stage(name, materials, sources...))
	}
	return out
}

// Any change of the Configs must keep the promises to Organizations, leave streams
// that did not change alone, and let a confirmed stream lead back to its record
// alone, or settling never ends.
func TestCompareRandomChanges(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	var configs []org.OrgConfig
	unchanged := 0
	for range 5000 {
		before := Calculate(configs)
		configs = randomConfigs(random, configs)
		after := Calculate(configs)

		var records []Record
		for _, s := range before.Streams {
			records = append(records, Record{ID: s.Key(), Status: Published, Confirmed: s.confirmed()})
		}
		for i, r := range Compare(before, records) {
			if r.State != Matched || r.NeedsReview() || r.Streams[0].Key() != records[i].ID {
				t.Fatalf("a stream just confirmed does not lead back to its record: %s\n%+v", describeReview(r), before)
			}
			if p, _ := r.Public(); !slices.Equal(p.Products, r.Streams[0].Finals) {
				t.Fatalf("products = %s, want the final stages %s", names(p.Products), names(r.Streams[0].Finals))
			}
		}

		live := after.stages()
		for i, r := range Compare(after, records)[:len(records)] {
			if slices.ContainsFunc(after.Streams, func(s Stream) bool { return reflect.DeepEqual(s.confirmed(), records[i].Confirmed) }) {
				unchanged++
				if r.State != Matched || r.NeedsReview() {
					t.Fatalf("a stream that did not change is disturbed: %s\n%+v", describeReview(r), after)
				}
			}
			p, ok := r.Public()
			if !ok {
				continue
			}
			for _, s := range p.Stages {
				if _, exists := live[s.Scope]; !exists || !records[i].Confirmed.agreed(s) {
					t.Fatalf("%s shows %s", describeReview(r), scopeName(s.Scope))
				}
			}
			if len(p.Stages) == 0 {
				t.Fatalf("public page without stages: %s", describeReview(r))
			}
			confirmed := records[i].Confirmed
			if slices.ContainsFunc(confirmed.ends(anyStage), func(s org.Scope) bool { _, exists := live[s]; return exists }) {
				if len(p.Products) == 0 {
					t.Fatalf("public page without the confirmed product: %s", describeReview(r))
				}
			} else if !containsAll(confirmed.Stages, p.Products) {
				t.Fatalf("another product took the place of the confirmed one: %s", describeReview(r))
			}
		}
	}
	if unchanged == 0 {
		t.Fatal("no stream stayed the same: the test checks nothing")
	}
}
