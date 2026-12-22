package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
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
	b := newAdminStreamsBench(t, "a", "b<a", "c")
	b.server.ensureOrgStores()
	deps := SeedDeps{
		Store: b.store, OrgConfigs: b.server.orgConfigs, StreamRecords: streams.NewMemoryRecords(), ConfigDir: t.TempDir(),
	}
	writeStreamSeed(t, deps, file)
	return deps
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
	configs.OrgConfigs = brokenConfigStore{configs.OrgConfigs}
	broken := streamSeedBench(t, seedGlass)
	broken.Store = &failingListCategoriesStore{MemoryStore: broken.Store.(*taxonomy.MemoryStore), err: errors.New("down")}
	for name, deps := range map[string]SeedDeps{"file": missing, "configs": configs, "taxonomy": broken} {
		if err := seedStreams(t.Context(), deps); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// The real files, against the Org Configs that the seed writes.
func TestSeedStreamsFileMatchesTheEmbeddedConfigs(t *testing.T) {
	store := taxonomy.NewMemoryStore()
	if err := taxonomy.SeedFromFile(t.Context(), store, "../../config/categories.yaml", supportedLocales); err != nil {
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
	if err := Seed(t.Context(), deps); err != nil {
		t.Fatal(err)
	}
	if got := seededStreams(t, deps); !strings.HasPrefix(got, "mine Mio") {
		t.Errorf("records = %q", got)
	}
}
