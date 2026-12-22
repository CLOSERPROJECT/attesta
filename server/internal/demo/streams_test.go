package demo

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

const seedGlass = `streams:
  - final: b/s
    category: supply-chain/procurement
    published: true
    name: {en: Glass, it: Vetro}
    description: {en: About glass, it: Sul vetro}
`

// streamSeedBench has the stages a and b of one Stream, and c alone.
func streamSeedBench(t *testing.T, file string) SeedDeps {
	t.Helper()
	deps := SeedDeps{
		Store: seedBenchTaxonomy(t), OrgConfigs: org.NewMemoryConfigStore(), StreamRecords: streams.NewMemoryRecords(), ConfigDir: t.TempDir(),
	}
	putSeedStage(t, deps.OrgConfigs, "a", "")
	putSeedStage(t, deps.OrgConfigs, "b", "a")
	putSeedStage(t, deps.OrgConfigs, "c", "")
	writeStreamSeed(t, deps, file)
	return deps
}

func seedBenchTaxonomy(t *testing.T) taxonomy.Store {
	t.Helper()
	store := taxonomy.NewMemoryStore()
	name := func(en string) localized.Text { return localized.Text{"en": en} }
	err := store.Replace(t.Context(), []taxonomy.Category{
		{Slug: "supply-chain", Names: name("Supply Chain"), Icon: "batch-traceability", SortOrder: 1},
	}, []taxonomy.SubCategory{
		{CategorySlug: "supply-chain", Slug: "procurement", Names: name("Procurement"), Icon: "procurement-workflow", SortOrder: 1, Descriptions: name("PO management")},
		{CategorySlug: "supply-chain", Slug: "order-fulfillment", Names: name("Order Fulfillment"), Icon: "order-fulfillment", SortOrder: 2, Descriptions: name("Ship orders")},
	})
	if err != nil {
		t.Fatal(err)
	}
	return store
}

// putSeedStage activates the Org's Stage "s", which takes the Passports of source when one is named.
func putSeedStage(t *testing.T, configs org.ConfigStore, name, source string) {
	t.Helper()
	inputs := map[string]org.PassportInputSpec{}
	if source != "" {
		inputs[source] = org.PassportInputSpec{From: org.PassportSources{{Org: source, Stream: "s"}}}
	}
	cfg := org.OrgConfig{
		Org:      name,
		Timezone: "Europe/Rome",
		Jobs:     org.OrderedObject{Keys: []string{"work"}, Values: map[string]any{"work": org.Job{Repeatable: true}}},
		Stream: &org.StreamConfig{
			Key: "s", Title: strings.ToUpper(name),
			Instance: org.StreamInstance{Job: "work"}, Steps: []org.StreamStep{{Job: "work"}},
		},
		DPP: &org.DPPConfig{
			Subject:  org.DPPSubjectConfig{Entity: "item"},
			Identity: org.DPPIdentityConfig{GTIN: "09506000134352", Lot: "$.id", Serial: "$.id"},
			Snapshot: org.DPPSnapshotConfig{Expr: "{}"},
		},
		Domain: org.DomainConfig{Entities: map[string]org.EntityKindSpec{"item": {Inputs: inputs}}},
	}
	at := org.Scope{Org: name, Stream: "s"}
	if err := configs.Put(t.Context(), at, "1", cfg); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(t.Context(), at, "1"); err != nil {
		t.Fatal(err)
	}
}

type brokenSeedConfigs struct{ org.ConfigStore }

func (brokenSeedConfigs) ListActive(context.Context) ([]org.ActiveConfig, error) {
	return nil, errors.New("down")
}

type unreadableTaxonomy struct{ taxonomy.Store }

func (unreadableTaxonomy) ListCategories(context.Context) ([]taxonomy.Category, error) {
	return nil, errors.New("down")
}

func writeStreamSeed(t *testing.T, deps SeedDeps, file string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(deps.ConfigDir, "streams.yaml"), []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
}

func seededStreams(t *testing.T, deps SeedDeps) string {
	t.Helper()
	records, err := deps.StreamRecords.List(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range records {
		out = append(out, fmt.Sprintf("%s %s %s %d stages", r.Slug, r.Names["it"], r.Status, len(r.Confirmed.Stages)))
	}
	return strings.Join(out, ", ")
}

func TestSeedStreamsNamesAndPublishes(t *testing.T) {
	deps := streamSeedBench(t, seedGlass+`
  - final: c/s
    category: supply-chain/order-fulfillment
    name: {en: Paper, it: Carta}
    description: {en: About paper, it: Sulla carta}
`)
	if err := seedStreams(t.Context(), deps); err != nil {
		t.Fatal(err)
	}
	if got, want := seededStreams(t, deps), "glass Vetro published 2 stages, paper Carta draft 1 stages"; got != want {
		t.Errorf("seeded %q, want %q", got, want)
	}
}

func TestSeedStreamsKeepsWhatIsThereUnlessReplacing(t *testing.T) {
	deps := streamSeedBench(t, seedGlass)
	catalog := streams.NewCatalog(deps.OrgConfigs, deps.StreamRecords)
	if _, err := catalog.SaveText(t.Context(), "c--s", 0, streams.Text{Names: localized.Text{"en": "Mine", "it": "Mio"}}); err != nil {
		t.Fatal(err)
	}
	if err := seedStreams(t.Context(), deps); err != nil {
		t.Fatal(err)
	}
	if got, want := seededStreams(t, deps), "mine Mio draft 1 stages"; got != want {
		t.Errorf("after a plain seed %q, want %q", got, want)
	}
	deps.Replace = true
	for range 2 {
		if err := seedStreams(t.Context(), deps); err != nil {
			t.Fatal(err)
		}
		if got, want := seededStreams(t, deps), "glass Vetro published 2 stages"; got != want {
			t.Errorf("after --replace %q, want %q", got, want)
		}
	}
}

func TestSeedStreamsRefusesMistakesBeforeWriting(t *testing.T) {
	second := strings.TrimPrefix(seedGlass, "streams:\n")
	for name, tc := range map[string]struct{ file, want string }{
		"unknown stream":       {seedGlass + strings.Replace(second, "b/s", "x/s", 1), `no calculated stream ends at "x/s"`},
		"stage that goes on":   {seedGlass + strings.Replace(second, "b/s", "a/s", 1), `no calculated stream ends at "a/s"`},
		"unknown material":     {seedGlass + strings.Replace(second, "b/s", "c/s\n    material: sand", 1), `material "sand"`},
		"unknown sub-category": {seedGlass + strings.Replace(second, "b/s\n    category: supply-chain/procurement", "c/s\n    category: supply-chain/nope", 1), `unknown category "supply-chain/nope"`},
		"no sub-category":      {seedGlass + strings.Replace(second, "/procurement", "", 1), `unknown category "supply-chain"`},
		"same stream twice":    {seedGlass + second, "named twice"},
		"no Italian name":      {strings.Replace(seedGlass, ", it: Vetro", "", 1), `needed in "it"`},
		"no description":       {strings.Replace(seedGlass, "en: About glass, ", "", 1), `needed in "en"`},
		"unknown field":        {seedGlass + "    publish: true\n", "field publish not found"},
		"not yaml":             {"streams: [", "parse"},
	} {
		t.Run(name, func(t *testing.T) {
			deps := streamSeedBench(t, tc.file)
			err := seedStreams(t.Context(), deps)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
			if got := seededStreams(t, deps); got != "" {
				t.Errorf("wrote %q", got)
			}
		})
	}
}

func TestSeedStreamsReportsStoreErrors(t *testing.T) {
	missing := streamSeedBench(t, seedGlass)
	missing.ConfigDir = t.TempDir()
	configs := streamSeedBench(t, seedGlass)
	configs.OrgConfigs = brokenSeedConfigs{configs.OrgConfigs}
	broken := streamSeedBench(t, seedGlass)
	broken.Store = unreadableTaxonomy{broken.Store}
	for name, deps := range map[string]SeedDeps{"file": missing, "configs": configs, "taxonomy": broken} {
		if err := seedStreams(t.Context(), deps); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// The real files, against the Org Configs that the seed writes.
func TestSeedStreamsFileMatchesTheEmbeddedConfigs(t *testing.T) {
	store := taxonomy.NewMemoryStore()
	if err := taxonomy.New(store, page.Languages, nil).Seed(t.Context(), "../../config/categories.yaml", ""); err != nil {
		t.Fatal(err)
	}
	deps := SeedDeps{
		Store: store, ConfigDir: "../../config", Replace: true, StreamRecords: streams.NewMemoryRecords(),
		OrgConfigs: org.NewMemoryConfigStore(), OrgDomains: org.NewMemoryDomainStore(), OrgDPPs: org.NewMemoryDPPStore(), OrgFiles: org.NewMemoryFileStore(),
	}
	if err := seedOrgsAndStreams(t.Context(), deps); err != nil {
		t.Fatal(err)
	}
	published, err := streams.NewCatalog(deps.OrgConfigs, deps.StreamRecords).Published(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var stages []int
	categories := map[string]bool{}
	for _, p := range published {
		stages = append(stages, len(p.Stages))
		categories[p.SubCategory.Category] = true
	}
	if !slices.Contains(stages, 7) || !slices.Contains(stages, 1) || len(categories) < 3 {
		t.Errorf("the demo shows streams of %v stages in %v, want long and short ones in several categories", stages, categories)
	}
}

func TestSeedFeragameLeavesStreamNamesAlone(t *testing.T) {
	deps := SeedDeps{
		OrgTarget: org.SeedTargetFeragameConfig, Replace: true, StreamRecords: streams.NewMemoryRecords(), ConfigDir: t.TempDir(),
		OrgConfigs: org.NewMemoryConfigStore(), OrgDomains: org.NewMemoryDomainStore(),
	}
	if _, err := deps.StreamRecords.Save(t.Context(), streams.Record{ID: "1", Slug: "mine", Text: streams.Text{Names: localized.Text{"it": "Mio"}}}); err != nil {
		t.Fatal(err)
	}
	if err := seedFixtures(t.Context(), deps); err != nil {
		t.Fatal(err)
	}
	if got := seededStreams(t, deps); !strings.HasPrefix(got, "mine Mio") {
		t.Errorf("records = %q", got)
	}
}
