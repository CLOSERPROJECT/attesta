package org

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestOrgConfigDomainJSONShape(t *testing.T) {
	t.Parallel()
	in := `{"id":"x","timezone":"UTC","domain":{"entities":{"lot":{"fields":["a","b"]},"truck":{}}},"jobs":{}}`
	var cfg OrgConfig
	if err := json.Unmarshal([]byte(in), &cfg); err != nil {
		t.Fatal(err)
	}
	if got := cfg.Domain.Entities["lot"].Fields; len(got) != 2 || got[1] != "b" {
		t.Fatalf("lot fields = %#v", got)
	}
	out, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"domain":{"entities":{"lot":{"fields":["a","b"]},"truck":{}}}`) {
		t.Fatalf("domain JSON = %s", out)
	}
	out, err = json.Marshal(OrgConfig{ID: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), `"domain"`) {
		t.Fatalf("empty domain must be omitted: %s", out)
	}
}

func numberedCfg(number EntityNumbering, transform []any, chromeExpr string) OrgConfig {
	cfg := validStreamCfg()
	cfg.Domain = DomainConfig{Entities: map[string]EntityKindSpec{
		"truck": {},
		"lot":   {Fields: []string{"client", "seq"}, Refs: map[string]string{"truckId": "truck"}, Number: &number},
	}}
	task := TaskConfig{"id": "arrive"}
	if transform != nil {
		task["onSubmit"] = map[string]any{"transform": transform}
	}
	if chromeExpr != "" {
		task["chrome"] = map[string]any{"next": map[string]any{"kind": "readonly", "expr": chromeExpr}}
	}
	intake := cfg.Jobs.Values["intake"].(Job)
	intake.Tasks = []TaskConfig{task}
	cfg.Jobs.Values["intake"] = intake
	return cfg
}

func TestValidateOrgConfigNumbering(t *testing.T) {
	t.Parallel()
	ok := EntityNumbering{Bucket: "client & '/' & $day", Field: "seq", ID: "client & '-' & $yymmdd & '-' & $string($n)"}
	mintNoID := []any{map[string]any{"op": "mint", "entity": "lot", "set": map[string]any{"client": "$.client"}}}
	tests := []struct {
		name       string
		number     EntityNumbering
		transform  []any
		chromeExpr string
		want       string // "" = valid
	}{
		{"valid", ok, mintNoID, "$next.lot", ""},
		{"no bucket", EntityNumbering{ID: "'L-' & $string($n)"}, mintNoID, "", ""},
		{"id missing", EntityNumbering{Bucket: "$day"}, nil, "", "number.id is required"},
		{"field not in fields", EntityNumbering{Field: "nope", ID: "$string($n)"}, nil, "", `field "nope" is not in domain.entities.lot.fields`},
		{"id does not compile", EntityNumbering{ID: "$string($n"}, nil, "", "number.id"},
		{"bucket does not compile", EntityNumbering{Bucket: "client &", ID: "$string($n)"}, nil, "", "number.bucket"},
		{"$domain in id", EntityNumbering{ID: "$count($domain.lot.*) & $string($n)"}, nil, "", "$domain is not bound"},
		{"$today in id", EntityNumbering{ID: "$today & $string($n)"}, nil, "", "$today is not bound"},
		{"$n in bucket", EntityNumbering{Bucket: "$string($n)", ID: "$string($n)"}, nil, "", "number.bucket: $n is not bound"},
		{"$yymmdd in bucket", EntityNumbering{Bucket: "$yymmdd", ID: "$string($n)"}, nil, "", "number.bucket: $yymmdd is not bound"},
		{"local variable", EntityNumbering{ID: "($k := 'C-'; $k & $string($n))"}, nil, "", "$k is not bound"},
		{"typo that would mint a bare prefix", EntityNumbering{ID: "'C-' & $nn"}, nil, "", "$nn is not bound"},
		{"variable named inside a literal is fine", EntityNumbering{ID: "'$nn-' & $string($n)"}, nil, "", ""},
		{"mint carries id", ok, []any{map[string]any{"op": "mint", "entity": "lot", "id": "'x'", "set": map[string]any{}}}, "", "must not carry id"},
		{"mintMany carries id", ok, []any{map[string]any{"op": "mintMany", "entity": "lot", "count": "1", "id": "'x'", "set": map[string]any{}}}, "", "must not carry id"},
		{"mint sets the number field", ok, []any{map[string]any{"op": "mint", "entity": "lot", "set": map[string]any{"seq": "1"}}}, "", `must not set "seq"`},
		{"patch sets the number field", ok, []any{map[string]any{"op": "patch", "entity": "lot", "id": "'x'", "set": map[string]any{"seq": "1"}}}, "", `must not set "seq"`},
		{"patchEach sets the number field", ok, []any{map[string]any{"op": "patchEach", "entity": "lot", "set": map[string]any{"seq": "1"}}}, "", `must not set "seq"`},
		{"unnumbered mint needs id", ok, []any{map[string]any{"op": "mint", "entity": "pallet", "set": map[string]any{}}}, "", "requires id"},
		{"$next of a numbered kind", ok, nil, "$next.lot & '/' & $.x", ""},
		{"$next of an unknown kind", ok, nil, "$next.unknown", "$next.unknown names a kind with no"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := numberedCfg(tc.number, tc.transform, tc.chromeExpr)
			if tc.name == "unnumbered mint needs id" {
				cfg.Domain.Entities["pallet"] = EntityKindSpec{}
			}
			err := ValidateOrgConfig(cfg)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("ValidateOrgConfig = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ValidateOrgConfig = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestExprVariables(t *testing.T) {
	t.Parallel()
	got := exprVariables(`$a & '$b' & "$c" & $string($d) & $n & $n & ` + "`$e`" + ` & $.f`)
	// $string( is a call, so only its argument $d counts; literals and repeats drop out.
	if strings.Join(got, ",") != "a,d,n" {
		t.Fatalf("exprVariables = %v", got)
	}
}

func TestValidateOrgConfigOpenWhile(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		openWhile string
		want      string // "" = valid
	}{
		{"absent", "", ""},
		{"over facts", "incomplete = true", ""},
		{"context and function calls are fine", "$not($.done) and $exists($.x)", ""},
		{"does not compile", "incomplete =", "domain.entities.lot.openWhile"},
		{"$domain", "$count($domain.lot.*) > 0", "openWhile: $domain is not bound"},
		{"$today", "$today = 'x'", "openWhile: $today is not bound"},
		{"local variable", "($k := 1; $k = 1)", "openWhile: $k is not bound"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := validStreamCfg()
			cfg.Domain = DomainConfig{Entities: map[string]EntityKindSpec{
				"truck": {},
				"lot":   {Refs: map[string]string{"truckId": "truck"}, OpenWhile: tc.openWhile},
			}}
			err := ValidateOrgConfig(cfg)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("ValidateOrgConfig = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ValidateOrgConfig = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestOrgConfigOpenWhileJSONShape(t *testing.T) {
	t.Parallel()
	in := `{"id":"x","domain":{"entities":{"container":{"openWhile":"incomplete = true"}}},"jobs":{}}`
	var cfg OrgConfig
	if err := json.Unmarshal([]byte(in), &cfg); err != nil {
		t.Fatal(err)
	}
	if got := cfg.Domain.Entities["container"].OpenWhile; got != "incomplete = true" {
		t.Fatalf("openWhile = %q", got)
	}
}

func TestFeragameFixtureNumbersTruckLotAndContainer(t *testing.T) {
	t.Parallel()
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	for kind, want := range map[string]EntityNumbering{
		"truck":     {Bucket: "$day", ID: "$yymmdd & '-' & $string($n)"},
		"lot":       {Bucket: "client & '/' & $day", Field: "clientProgressive", ID: "client & '-' & $yymmdd & '-' & $string($n)"},
		"container": {ID: "'C-' & $string($n)"},
	} {
		got := cfg.Domain.Entities[kind].Number
		if got == nil || *got != want {
			t.Fatalf("%s number = %#v, want %#v", kind, got, want)
		}
	}
	if cfg.Domain.Entities["pallet"].Number != nil {
		t.Fatal("pallet ids come from their mintMany, not a counter")
	}
}

func TestEntityKindSpecFactNames(t *testing.T) {
	t.Parallel()
	got := EntityKindSpec{
		Fields: []string{" weight ", "material"},
		Refs:   map[string]string{"sourceLotId": "lot", "secondarySourceLotId": "lot"},
	}.factNames()
	if want := "weight,material,secondarySourceLotId,sourceLotId"; strings.Join(got, ",") != want {
		t.Fatalf("factNames = %v, want %s", got, want)
	}
}

func TestValidateOrgConfigRefsLabelsAndCatalogs(t *testing.T) {
	t.Parallel()
	catalogs := map[string]any{
		"materials": []any{
			map[string]any{"key": "glass", "label": "Glass", "color": "cyan"},
			map[string]any{"key": "other", "label": "Other"},
		},
		"plain":  []any{map[string]any{"key": "a", "label": "A"}},
		"broken": "not a list",
	}
	valid := func() map[string]EntityKindSpec {
		return map[string]EntityKindSpec{
			"truck": {Label: &EntityLabel{One: "Camion", Other: "Camion"}, Fields: []string{"truckWeight"}},
			"lot": {
				Refs:     map[string]string{"truckId": "truck"},
				Fields:   []string{"material", "netWeight"},
				Number:   &EntityNumbering{Field: "netWeight", ID: "$string($n)"},
				Catalogs: map[string]CatalogBinding{"material": {Catalog: "materials"}},
			},
		}
	}
	tests := []struct {
		name     string
		mutate   func(map[string]EntityKindSpec)
		catalogs map[string]any
		want     string // "" = valid
	}{
		{"valid", func(map[string]EntityKindSpec) {}, nil, ""},
		{"ref to unknown kind", func(e map[string]EntityKindSpec) {
			e["lot"] = EntityKindSpec{Refs: map[string]string{"truckId": "ghost"}}
		}, nil, `refs.truckId: target "ghost" not in domain.entities`},
		{"ref also a field", func(e map[string]EntityKindSpec) {
			e["lot"] = EntityKindSpec{Refs: map[string]string{"truckId": "truck"}, Fields: []string{"truckId"}}
		}, nil, "refs.truckId is also in domain.entities.lot.fields"},
		{"number field is a ref", func(e map[string]EntityKindSpec) {
			e["lot"] = EntityKindSpec{Refs: map[string]string{"truckId": "truck"}, Number: &EntityNumbering{Field: "truckId", ID: "$string($n)"}}
		}, nil, `number.field "truckId" is a ref`},
		{"ref field name is not an identifier", func(e map[string]EntityKindSpec) {
			e["lot"] = EntityKindSpec{Refs: map[string]string{"truck id": "truck"}}
		}, nil, "field name must be an identifier"},
		{"label without plural", func(e map[string]EntityKindSpec) {
			e["truck"] = EntityKindSpec{Label: &EntityLabel{One: "Camion"}}
		}, nil, "domain.entities.truck.label needs a non-empty one and other"},
		{"label without singular", func(e map[string]EntityKindSpec) {
			e["truck"] = EntityKindSpec{Label: &EntityLabel{Other: "Camion"}}
		}, nil, "domain.entities.truck.label needs a non-empty one and other"},
		{"catalog field unknown", func(e map[string]EntityKindSpec) {
			e["lot"] = EntityKindSpec{Fields: []string{"netWeight"}, Catalogs: map[string]CatalogBinding{"material": {Catalog: "materials"}}}
		}, nil, `catalogs.material: "material" is not in domain.entities.lot.fields`},
		{"catalog field is a ref", func(e map[string]EntityKindSpec) {
			e["lot"] = EntityKindSpec{Refs: map[string]string{"truckId": "truck"}, Catalogs: map[string]CatalogBinding{"truckId": {Catalog: "materials"}}}
		}, nil, "catalogs.truckId: a ref holds an entity id"},
		{"catalog missing", func(e map[string]EntityKindSpec) {
			e["lot"] = EntityKindSpec{Fields: []string{"material"}, Catalogs: map[string]CatalogBinding{"material": {Catalog: "nope"}}}
		}, nil, `catalog "nope" missing`},
		{"catalog is not key and label rows", func(e map[string]EntityKindSpec) {
			e["lot"] = EntityKindSpec{Fields: []string{"material"}, Catalogs: map[string]CatalogBinding{"material": {Catalog: "broken"}}}
		}, nil, `catalog "broken" must be a list of objects`},
		{"catalog binding label without plural", func(e map[string]EntityKindSpec) {
			e["lot"] = EntityKindSpec{Fields: []string{"material"}, Catalogs: map[string]CatalogBinding{"material": {Catalog: "materials", Label: &EntityLabel{One: "materiale"}}}}
		}, nil, "domain.entities.lot.catalogs.material.label needs a non-empty one and other"},
		{"catalog binding label passes", func(e map[string]EntityKindSpec) {
			e["lot"] = EntityKindSpec{Refs: map[string]string{"truckId": "truck"}, Fields: []string{"material"}, Catalogs: map[string]CatalogBinding{"material": {Catalog: "materials", Label: &EntityLabel{One: "materiale", Other: "materiali"}}}}
		}, nil, ""},
		{"color not in palette", nil, map[string]any{"materials": []any{map[string]any{"key": "glass", "label": "Glass", "color": "#00ffff"}}}, "catalogs.materials[0].color #00ffff is not a palette name"},
		{"fallback is not authorable", nil, map[string]any{"materials": []any{map[string]any{"key": "glass", "label": "Glass", "color": "fallback"}}}, "is not a palette name"},
		{"color not a string", nil, map[string]any{"materials": []any{map[string]any{"key": "glass", "label": "Glass", "color": 7}}}, "is not a palette name"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := validStreamCfg()
			cfg.Domain = DomainConfig{Entities: valid()}
			if tc.mutate != nil {
				tc.mutate(cfg.Domain.Entities)
			}
			cfg.Catalogs = catalogs
			if tc.catalogs != nil {
				cfg.Catalogs = tc.catalogs
			}
			err := ValidateOrgConfig(cfg)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("ValidateOrgConfig = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ValidateOrgConfig = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestOrgConfigRefsLabelsAndCatalogsJSONShape(t *testing.T) {
	t.Parallel()
	in := `{"id":"x","domain":{"entities":{"container":{"refs":{"sourceLotId":"lot"},"label":{"one":"contenitore","other":"contenitori"},"catalogs":{"material":"materials"}},"lot":{}}},"jobs":{}}`
	var cfg OrgConfig
	if err := json.Unmarshal([]byte(in), &cfg); err != nil {
		t.Fatal(err)
	}
	spec := cfg.Domain.Entities["container"]
	if spec.Refs["sourceLotId"] != "lot" || spec.Label == nil || spec.Label.Other != "contenitori" || spec.Catalogs["material"].Catalog != "materials" {
		t.Fatalf("container = %#v", spec)
	}
	out, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"container":{"refs":{"sourceLotId":"lot"},"label":{"one":"contenitore","other":"contenitori"},"catalogs":{"material":{"catalog":"materials"}}}`) {
		t.Fatalf("domain JSON = %s", out)
	}
}

func TestFeragameFixtureDeclaresRefsLabelsAndMaterialColors(t *testing.T) {
	t.Parallel()
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Domain.Entities["container"].Refs; got["sourceLotId"] != "lot" || got["secondarySourceLotId"] != "lot" {
		t.Fatalf("container refs = %v", got)
	}
	if got := cfg.Domain.Entities["lot"].Refs; got["truckId"] != "truck" || len(got) != 1 {
		t.Fatalf("lot refs = %v", got)
	}
	got := cfg.Domain.Entities["container"].Catalogs["material"]
	if got.Catalog != "materials" || got.Label == nil || got.Label.One != "materiale" || got.Label.Other != "materiali" {
		t.Fatalf("container catalogs = %v", cfg.Domain.Entities["container"].Catalogs)
	}
	for kind, spec := range cfg.Domain.Entities {
		if spec.Label == nil {
			t.Fatalf("%s has no label", kind)
		}
	}
	for i, row := range cfg.Catalogs["materials"].([]any) {
		if _, ok := row.(map[string]any)["color"].(string); !ok {
			t.Fatalf("materials[%d] has no color", i)
		}
	}
}

func TestEntityNouns(t *testing.T) {
	t.Parallel()
	cfg := OrgConfig{Domain: DomainConfig{Entities: map[string]EntityKindSpec{
		"truck": {Label: &EntityLabel{One: "Camion", Other: "Camion"}},
		"lot":   {Label: &EntityLabel{One: "lotto", Other: "lotti"}},
		"bare":  {},
		"oneSide": {Label: &EntityLabel{One: "  solo  ", Other: "  "}},
	}}}
	if got := EntityNouns(cfg, "truck"); got != (EntityLabel{One: "Camion", Other: "Camion"}) {
		t.Fatalf("truck = %#v", got)
	}
	if got := EntityNouns(cfg, "lot"); got != (EntityLabel{One: "lotto", Other: "lotti"}) {
		t.Fatalf("lot = %#v", got)
	}
	if got := EntityNouns(cfg, "bare"); got != (EntityLabel{One: "bare", Other: "bare"}) {
		t.Fatalf("nil label = %#v", got)
	}
	if got := EntityNouns(cfg, "oneSide"); got != (EntityLabel{One: "solo", Other: "oneSide"}) {
		t.Fatalf("one-side empty = %#v", got)
	}
	if got := EntityNouns(cfg, "unknown"); got != (EntityLabel{One: "unknown", Other: "unknown"}) {
		t.Fatalf("unknown = %#v", got)
	}
	if got := EntityNouns(cfg, "  "); got != (EntityLabel{}) {
		t.Fatalf("blank kind = %#v", got)
	}
	if got := EntityNounForCount(EntityNouns(cfg, "lot"), 0); got != "lotti" {
		t.Fatalf("count 0 = %q", got)
	}
	if got := EntityNounForCount(EntityNouns(cfg, "lot"), 1); got != "lotto" {
		t.Fatalf("count 1 = %q", got)
	}
	if got := EntityNounForCount(EntityNouns(cfg, "lot"), 3); got != "lotti" {
		t.Fatalf("count 3 = %q", got)
	}
	if got := formatEntityInstanceLabel("lotto", "L1"); got != "lotto L1" {
		t.Fatalf("format = %q", got)
	}
	if got := formatEntityInstanceLabel("", "L1"); got != "L1" {
		t.Fatalf("empty One = %q", got)
	}
}

func TestCatalogBreakdown(t *testing.T) {
	t.Parallel()
	cfg := OrgConfig{
		Domain: DomainConfig{Entities: map[string]EntityKindSpec{
			"box": {
				Fields:   []string{"material", "grade"},
				Catalogs: map[string]CatalogBinding{"material": {Catalog: "mats"}},
			},
		}},
		Catalogs: map[string]any{
			"mats": []any{
				map[string]any{"key": "a", "label": "Alpha", "color": "cyan"},
				map[string]any{"key": "", "label": "skip-me", "color": "red"},
				map[string]any{"label": "also-skip", "color": "blue"},
				map[string]any{"key": "b", "label": "Beta"},
				map[string]any{"key": "c", "label": "Gamma", "color": "fallback"},
				map[string]any{"key": "d", "label": "Delta", "color": "#ff0000"},
				map[string]any{"key": "e", "label": "Echo", "color": 1},
				map[string]any{"key": "f", "label": "Foxtrot", "color": "cyan"},
			},
		},
	}
	got := CatalogBreakdown(cfg, "box", "material")
	want := []CatalogBreakdownRow{
		{Key: "a", Label: "Alpha", Palette: "cyan"},
		{Key: "b", Label: "Beta", Palette: ""},
		{Key: "c", Label: "Gamma", Palette: ""},
		{Key: "d", Label: "Delta", Palette: ""},
		{Key: "e", Label: "Echo", Palette: ""},
		{Key: "f", Label: "Foxtrot", Palette: "cyan"},
	}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d; got %#v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("[%d] = %#v, want %#v", i, got[i], want[i])
		}
	}
	if CatalogBreakdown(cfg, "box", "grade") != nil {
		t.Fatalf("unbound field = %#v", CatalogBreakdown(cfg, "box", "grade"))
	}
	if CatalogBreakdown(cfg, "unknown", "material") != nil {
		t.Fatalf("unknown kind = %#v", CatalogBreakdown(cfg, "unknown", "material"))
	}
	if CatalogBreakdown(cfg, "  ", "material") != nil {
		t.Fatalf("blank kind = %#v", CatalogBreakdown(cfg, "  ", "material"))
	}
	if CatalogBreakdown(cfg, "box", "  ") != nil {
		t.Fatalf("blank field = %#v", CatalogBreakdown(cfg, "box", "  "))
	}
	missing := OrgConfig{
		Domain:   DomainConfig{Entities: map[string]EntityKindSpec{"box": {Catalogs: map[string]CatalogBinding{"material": {Catalog: "gone"}}}}},
		Catalogs: map[string]any{},
	}
	if CatalogBreakdown(missing, "box", "material") != nil {
		t.Fatalf("missing catalog = %#v", CatalogBreakdown(missing, "box", "material"))
	}
	nonList := OrgConfig{
		Domain:   DomainConfig{Entities: map[string]EntityKindSpec{"box": {Catalogs: map[string]CatalogBinding{"material": {Catalog: "mats"}}}}},
		Catalogs: map[string]any{"mats": "not-a-list"},
	}
	if CatalogBreakdown(nonList, "box", "material") != nil {
		t.Fatalf("non-list catalog = %#v", CatalogBreakdown(nonList, "box", "material"))
	}

	feragame, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	rows := CatalogBreakdown(feragame, "container", "material")
	wantKeys := []string{
		"polvereDiVetro", "granellaDiVetro", "granellaDiVetro2", "polvereDiSilicio", "plastica",
		"alluminio", "sopravaglio", "polvereDiAspirazione", "vetroGrosso", "cavi",
	}
	wantLabels := []string{
		"Polvere di vetro", "Granella di vetro", "Granella di vetro 2", "Polvere di silicio", "Plastica",
		"Alluminio", "Sopravaglio", "Polvere di aspirazione", "Vetro grosso", "Cavi",
	}
	wantPalettes := []string{"cyan", "blue", "indigo", "purple", "orange", "teal", "green", "amber", "sky", "rose"}
	if len(rows) != len(wantKeys) {
		t.Fatalf("feragame materials len = %d, want %d", len(rows), len(wantKeys))
	}
	for i := range wantKeys {
		if rows[i].Key != wantKeys[i] || rows[i].Label != wantLabels[i] || rows[i].Palette != wantPalettes[i] {
			t.Fatalf("feragame materials[%d] = %#v", i, rows[i])
		}
	}
}

func TestDomainConfigJoinVia(t *testing.T) {
	t.Parallel()
	d := DomainConfig{Entities: map[string]EntityKindSpec{
		"none": {Fields: []string{"x"}},
		"one":  {Refs: map[string]string{"truckId": "truck"}},
		"two":  {Refs: map[string]string{"truckId": "truck", "backTruckId": "truck", "lotId": "lot"}},
	}}
	if _, err := d.JoinVia("none", "truck", ""); err == nil || !strings.Contains(err.Error(), `declares no ref to "truck"`) {
		t.Fatalf("none: %v", err)
	}
	if got, err := d.JoinVia("one", "truck", ""); err != nil || got != "truckId" {
		t.Fatalf("one: %q %v", got, err)
	}
	if _, err := d.JoinVia("two", "truck", ""); err == nil || !strings.Contains(err.Error(), "backTruckId, truckId") {
		t.Fatalf("two: %v", err)
	}
	if got, err := d.JoinVia("two", "truck", "backTruckId"); err != nil || got != "backTruckId" {
		t.Fatalf("via set: %q %v", got, err)
	}
	if _, err := d.JoinVia("two", "truck", "weight"); err == nil || !strings.Contains(err.Error(), `via "weight" is not a ref`) {
		t.Fatalf("via not a ref: %v", err)
	}
	if _, err := d.JoinVia("two", "truck", "lotId"); err == nil || !strings.Contains(err.Error(), `refs "lot", not the stream instance entity "truck"`) {
		t.Fatalf("via wrong target: %v", err)
	}
}

func TestCatalogBindingUnmarshalShorthandAndObject(t *testing.T) {
	t.Parallel()
	want := map[string]CatalogBinding{
		"material": {Catalog: "materials", Label: &EntityLabel{One: "materiale", Other: "materiali"}},
		"grade":    {Catalog: "grades"},
	}
	var fromYAML EntityKindSpec
	yamlIn := "catalogs:\n  material: {catalog: materials, label: {one: materiale, other: materiali}}\n  grade: grades\n"
	if err := yaml.Unmarshal([]byte(yamlIn), &fromYAML); err != nil {
		t.Fatal(err)
	}
	var fromJSON EntityKindSpec
	jsonIn := `{"catalogs":{"material":{"catalog":"materials","label":{"one":"materiale","other":"materiali"}},"grade":"grades"}}`
	if err := json.Unmarshal([]byte(jsonIn), &fromJSON); err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string]EntityKindSpec{"yaml": fromYAML, "json": fromJSON} {
		if !reflect.DeepEqual(got.Catalogs, want) {
			t.Fatalf("%s catalogs = %#v, want %#v", name, got.Catalogs, want)
		}
	}
}

func TestValidateCatalogBindingRejectsUnknownKey(t *testing.T) {
	t.Parallel()
	var fromYAML EntityKindSpec
	err := yaml.Unmarshal([]byte("catalogs: {material: {catalog: materials, nouns: x}}"), &fromYAML)
	if err == nil || !strings.Contains(err.Error(), "catalogs.<field>.nouns is not a key") {
		t.Fatalf("yaml err = %v", err)
	}
	var fromJSON EntityKindSpec
	err = json.Unmarshal([]byte(`{"catalogs":{"material":{"catalog":"materials","nouns":"x"}}}`), &fromJSON)
	if err == nil || !strings.Contains(err.Error(), "catalogs.<field>.nouns is not a key") {
		t.Fatalf("json err = %v", err)
	}
	if err := json.Unmarshal([]byte(`{"catalogs":{"material":7}}`), &fromJSON); err == nil || !strings.Contains(err.Error(), "catalog binding is a catalog name") {
		t.Fatalf("shape err = %v", err)
	}
}

func TestCatalogNoun(t *testing.T) {
	t.Parallel()
	cfg := OrgConfig{Domain: DomainConfig{Entities: map[string]EntityKindSpec{
		"container": {Catalogs: map[string]CatalogBinding{
			"material": {Catalog: "materials", Label: &EntityLabel{One: " materiale ", Other: "materiali"}},
			"grade":    {Catalog: "grades"},
		}},
	}}}
	if got := CatalogNoun(cfg, "container", "material"); got == nil || got.One != "materiale" || got.Other != "materiali" {
		t.Fatalf("CatalogNoun = %+v", got)
	}
	for _, c := range [][2]string{{"container", "grade"}, {"container", "ghost"}, {"ghost", "material"}} {
		if got := CatalogNoun(cfg, c[0], c[1]); got != nil {
			t.Fatalf("CatalogNoun(%v) = %+v, want nil", c, got)
		}
	}
}
