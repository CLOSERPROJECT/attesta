package org

import (
	"encoding/json"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func validStreamCfg() OrgConfig {
	return OrgConfig{
		ID:       "stream-synth",
		Timezone: "UTC",
		Org:      "synth",
		Version:  "v1",
		Domain: DomainConfig{Entities: map[string]EntityKindSpec{
			"truck": {Fields: []string{"weight"}},
			"lot":   {Refs: map[string]string{"truckId": "truck"}},
		}},
		Stream: &StreamConfig{
			Key:   "pv-recovery",
			Title: "Recupero materiali da pannelli fotovoltaici",
			Instance: StreamInstance{
				Job:    "intake",
				Entity: "truck",
			},
			Steps: []StreamStep{
				{Job: "intake"},
				{
					Job:  "lot_processing",
					Each: &StreamEach{Kind: "lot"},
				},
			},
		},
		Jobs: OrderedObject{
			Keys: []string{"intake", "lot_processing"},
			Values: map[string]any{
				"intake": Job{
					Repeatable: true,
					InstanceID: "$truck.id",
					Label:      "$truck.id",
					Tasks:      []TaskConfig{{"id": "arrive"}},
				},
				"lot_processing": Job{
					Repeatable: true,
					InstanceID: "$.lotId",
					Label:      "$.lotId",
					Tasks:      []TaskConfig{{"id": "start"}},
				},
			},
		},
	}
}

func TestValidateStreamConfigAcceptsValid(t *testing.T) {
	if err := ValidateStreamConfig(validStreamCfg()); err != nil {
		t.Fatal(err)
	}
}

func TestValidateStreamConfigRequiresStream(t *testing.T) {
	cfg := validStreamCfg()
	cfg.Stream = nil
	err := ValidateStreamConfig(cfg)
	if err == nil || !strings.Contains(err.Error(), "stream") {
		t.Fatalf("err=%v, want stream required", err)
	}
}

func TestValidateStreamConfigRejectsReservedKeys(t *testing.T) {
	for _, key := range []string{"i", "new"} {
		cfg := validStreamCfg()
		cfg.Stream.Key = key
		err := ValidateStreamConfig(cfg)
		if err == nil || !strings.Contains(err.Error(), key) {
			t.Fatalf("key=%q err=%v, want reserved rejection", key, err)
		}
	}
}

func TestValidateStreamConfigRejectsNonSlugKey(t *testing.T) {
	cfg := validStreamCfg()
	cfg.Stream.Key = "Bad Key"
	err := ValidateStreamConfig(cfg)
	if err == nil || !strings.Contains(err.Error(), "slug") {
		t.Fatalf("err=%v, want slug rejection", err)
	}
}

func TestValidateStreamConfigRequiresRepeatableAnchorInSteps(t *testing.T) {
	cfg := validStreamCfg()
	intake := cfg.Jobs.Values["intake"].(Job)
	intake.Repeatable = false
	cfg.Jobs.Values["intake"] = intake
	err := ValidateStreamConfig(cfg)
	if err == nil || !strings.Contains(err.Error(), "repeatable") {
		t.Fatalf("err=%v, want repeatable anchor", err)
	}

	cfg = validStreamCfg()
	cfg.Stream.Steps = []StreamStep{{Job: "lot_processing", Each: &StreamEach{Kind: "lot"}}}
	err = ValidateStreamConfig(cfg)
	if err == nil || !strings.Contains(err.Error(), "steps") {
		t.Fatalf("err=%v, want anchor listed in steps", err)
	}
}

func TestValidateStreamConfigRejectsUnknownStepJob(t *testing.T) {
	cfg := validStreamCfg()
	cfg.Stream.Steps = append(cfg.Stream.Steps, StreamStep{Job: "missing"})
	err := ValidateStreamConfig(cfg)
	if err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("err=%v, want unknown step job", err)
	}
}

func TestValidateStreamConfigEachRefs(t *testing.T) {
	twoRefs := map[string]EntityKindSpec{
		"truck":  {Fields: []string{"weight"}},
		"vessel": {Fields: []string{"weight"}},
		"lot":    {Refs: map[string]string{"truckId": "truck", "returnTruckId": "truck", "vesselId": "vessel"}},
	}
	cases := []struct {
		name    string
		mutate  func(cfg *OrgConfig)
		wantErr string
	}{
		{"valid via passes", func(cfg *OrgConfig) {
			cfg.Domain.Entities = twoRefs
			cfg.Stream.Steps[1].Each.Via = "returnTruckId"
		}, ""},
		{"each kind undeclared", func(cfg *OrgConfig) { cfg.Stream.Steps[1].Each.Kind = "pallet" }, `"pallet" not in domain.entities`},
		{"each kind empty", func(cfg *OrgConfig) { cfg.Stream.Steps[1].Each.Kind = "" }, "each.kind is required"},
		{"instance entity missing", func(cfg *OrgConfig) { cfg.Stream.Instance.Entity = "" }, "stream.instance.entity is required"},
		{"instance entity undeclared", func(cfg *OrgConfig) { cfg.Stream.Instance.Entity = "ghost" }, `"ghost" not in domain.entities`},
		{"kind has no ref to the anchor", func(cfg *OrgConfig) {
			cfg.Domain.Entities["lot"] = EntityKindSpec{Fields: []string{"truckId"}}
		}, `"lot" declares no ref to "truck"`},
		{"two refs without via name both", func(cfg *OrgConfig) {
			cfg.Domain.Entities = twoRefs
		}, "returnTruckId, truckId): name one with via"},
		{"via is not a ref", func(cfg *OrgConfig) { cfg.Stream.Steps[1].Each.Via = "weight" }, `via "weight" is not a ref`},
		{"via refs another kind", func(cfg *OrgConfig) {
			cfg.Domain.Entities = twoRefs
			cfg.Stream.Steps[1].Each.Via = "vesselId"
		}, `refs "vessel", not the stream instance entity "truck"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validStreamCfg()
			tc.mutate(&cfg)
			err := ValidateStreamConfig(cfg)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err=%v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestStreamEachDecodesKindOrObjectAndRejectsOldKeys(t *testing.T) {
	for name, decode := range map[string]func(src string, out *StreamStep) error{
		"yaml": func(src string, out *StreamStep) error { return yaml.Unmarshal([]byte(src), out) },
		"json": func(src string, out *StreamStep) error { return json.Unmarshal([]byte(src), out) },
	} {
		t.Run(name, func(t *testing.T) {
			srcs := map[string][2]string{
				"scalar": {`{job: lot_processing, each: lot}`, `{"job":"lot_processing","each":"lot"}`},
				"object": {`{job: lot_processing, each: {kind: lot, via: truckId}}`, `{"job":"lot_processing","each":{"kind":"lot","via":"truckId"}}`},
				"old":    {`{job: lot_processing, each: {entity: lot, where: "truckId = $stream.id"}}`, `{"job":"lot_processing","each":{"entity":"lot","where":"x"}}`},
			}
			pick := func(key string) string {
				if name == "yaml" {
					return srcs[key][0]
				}
				return srcs[key][1]
			}
			var step StreamStep
			if err := decode(pick("scalar"), &step); err != nil || step.Each == nil || *step.Each != (StreamEach{Kind: "lot"}) {
				t.Fatalf("scalar: %#v err=%v", step.Each, err)
			}
			step = StreamStep{}
			if err := decode(pick("object"), &step); err != nil || step.Each == nil || *step.Each != (StreamEach{Kind: "lot", Via: "truckId"}) {
				t.Fatalf("object: %#v err=%v", step.Each, err)
			}
			err := decode(pick("old"), &StreamStep{})
			if err == nil || !strings.Contains(err.Error(), "is not a key: each is a kind or {kind, via} (ADR-0022)") {
				t.Fatalf("old form err=%v, want rejection", err)
			}
		})
	}
}

func TestStreamEachJSONRoundTrip(t *testing.T) {
	in := StreamStep{Job: "lot_processing", Each: &StreamEach{Kind: "lot", Via: "truckId"}}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out StreamStep
	if err := json.Unmarshal(raw, &out); err != nil || out.Each == nil || *out.Each != *in.Each {
		t.Fatalf("round trip %s -> %#v err=%v", raw, out.Each, err)
	}
}

func TestValidateStreamConfigRejectsEachJobDerivedInstanceIDWithoutSeedField(t *testing.T) {
	cfg := validStreamCfg()
	lp := cfg.Jobs.Values["lot_processing"].(Job)
	lp.InstanceID = `$lookup($domain.pallet, $.palletId).lotId`
	lp.SeedField = ""
	cfg.Jobs.Values["lot_processing"] = lp
	err := ValidateStreamConfig(cfg)
	if err == nil || !strings.Contains(err.Error(), "seedField required") {
		t.Fatalf("err=%v, want seedField required for derived instanceId", err)
	}
}

func TestValidateStreamConfigAcceptsEachJobDerivedInstanceIDWithSeedField(t *testing.T) {
	cfg := validStreamCfg()
	lp := cfg.Jobs.Values["lot_processing"].(Job)
	lp.InstanceID = `$lookup($domain.pallet, $.palletId).lotId`
	lp.SeedField = "lotId"
	cfg.Jobs.Values["lot_processing"] = lp
	if err := ValidateStreamConfig(cfg); err != nil {
		t.Fatal(err)
	}
}

func TestValidateStreamConfigAcceptsEachJobSimpleInstanceIDWithoutSeedField(t *testing.T) {
	cfg := validStreamCfg()
	lp := cfg.Jobs.Values["lot_processing"].(Job)
	lp.InstanceID = "$.lotId"
	lp.SeedField = ""
	cfg.Jobs.Values["lot_processing"] = lp
	if err := ValidateStreamConfig(cfg); err != nil {
		t.Fatal(err)
	}
}

func TestValidateStreamConfigRejectsInvalidAuthoredSeedField(t *testing.T) {
	cfg := validStreamCfg()
	lp := cfg.Jobs.Values["lot_processing"].(Job)
	lp.SeedField = "lot.nested"
	cfg.Jobs.Values["lot_processing"] = lp
	err := ValidateStreamConfig(cfg)
	if err == nil || !strings.Contains(err.Error(), "simple field name") {
		t.Fatalf("err=%v, want simple field name rejection", err)
	}
}

func TestValidateStreamConfigAllowsNonEachDerivedInstanceIDWithoutSeedField(t *testing.T) {
	cfg := validStreamCfg()
	intake := cfg.Jobs.Values["intake"].(Job)
	intake.InstanceID = "$truck.id"
	intake.SeedField = ""
	cfg.Jobs.Values["intake"] = intake
	if err := ValidateStreamConfig(cfg); err != nil {
		t.Fatal(err)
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

func TestValidateTaskConfigsRejectsBadBlockedReason(t *testing.T) {
	err := validateTaskConfigs([]TaskConfig{
		{"id": "open", "blockedReason": "1 + ("},
	})
	if err == nil || !strings.Contains(err.Error(), "blockedReason") {
		t.Fatalf("bad blockedReason = %v", err)
	}
}

func TestValidateTaskConfigsAcceptsBlockedReason(t *testing.T) {
	if err := validateTaskConfigs([]TaskConfig{
		{"id": "open", "blockedReason": `'busy: ' & $id`},
	}); err != nil {
		t.Fatalf("valid blockedReason: %v", err)
	}
}

func validHistoryCfg() OrgConfig {
	cfg := validStreamCfg()
	cfg.Domain.Entities = map[string]EntityKindSpec{
		"lot": {
			Refs:   map[string]string{"truckId": "truck"},
			Fields: []string{"locked", "netWeight", "palletCount"},
		},
		"pallet": {Refs: map[string]string{"lotId": "lot"}, Fields: []string{"weight"}},
		"container": {
			Refs:     map[string]string{"sourceLotId": "lot", "secondarySourceLotId": "lot"},
			Fields:   []string{"weight", "material"},
			Catalogs: map[string]CatalogBinding{"material": {Catalog: "materials"}},
		},
		"truck": {Fields: []string{}},
	}
	cfg.Catalogs = map[string]any{
		"materials": []any{
			map[string]any{"key": "glass", "label": "Glass", "color": "cyan"},
			map[string]any{"key": "alu", "label": "Aluminium", "color": "teal"},
		},
	}
	cfg.Stream.Measures = map[string]StreamMeasure{
		"netto":      {Label: "Netto", Sum: "lot.netWeight", Unit: "kg"},
		"bancali":    {Label: "bancali", Count: "pallet", Where: "$exists(weight)"},
		"recuperato": {Label: "Recuperato", Sum: "container.weight", Via: "sourceLotId", By: "material", Unit: "kg"},
		"resa":       {Label: "Resa", Ratio: "recuperato / netto"},
	}
	cfg.Stream.Card = &StreamCard{
		Show: []string{"netto"},
		Items: &StreamCardItems{
			Step:     "lot_processing",
			Progress: "bancali / palletCount",
		},
	}
	cfg.Stream.History = &StreamHistory{
		Entity:     "lot",
		ClosedWhen: "$.locked = true",
		Show:       []string{"netto", "recuperato", "resa"},
		Views: &HistoryViews{
			Rows:   &HistoryView{Label: "Lotto"},
			Totals: &HistoryView{Label: "Periodo"},
		},
	}
	return cfg
}

func validNamedMeasuresCfg() OrgConfig {
	return validHistoryCfg()
}

func TestValidateStreamHistoryAcceptsValid(t *testing.T) {
	if err := ValidateStreamConfig(validHistoryCfg()); err != nil {
		t.Fatal(err)
	}
}

func TestValidateStreamMeasureOfRestAccepted(t *testing.T) {
	cfg := validHistoryCfg()
	m := cfg.Stream.Measures["recuperato"]
	m.Of, m.Rest = "netto", &StreamMeasureRest{Label: "Non recuperato"}
	cfg.Stream.Measures["recuperato"] = m
	if err := ValidateStreamConfig(cfg); err != nil {
		t.Fatal(err)
	}
}

func TestValidateStreamHistoryAbsentOK(t *testing.T) {
	cfg := validStreamCfg()
	cfg.Stream.History = nil
	if err := ValidateStreamConfig(cfg); err != nil {
		t.Fatal(err)
	}
}

func TestValidateStreamHistoryRejects(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*OrgConfig)
		want string
	}{
		{
			name: "unknown entity",
			mut:  func(c *OrgConfig) { c.Stream.History.Entity = "missing" },
			want: "entity",
		},
		{
			name: "closedWhen with domain",
			mut:  func(c *OrgConfig) { c.Stream.History.ClosedWhen = "$domain.lot.*" },
			want: "closedWhen",
		},
		{
			name: "retired related",
			mut:  func(c *OrgConfig) { c.Stream.History.Related = []string{"pallet"} },
			want: "stream.history.related is retired",
		},
		{
			name: "retired list measures",
			mut: func(c *OrgConfig) {
				c.Stream.History.Measures = []HistoryMeasure{{Label: "X", Expr: "1"}}
			},
			want: "stream.history.measures is retired",
		},
		{
			name: "retired ratios",
			mut: func(c *OrgConfig) {
				c.Stream.History.Ratios = []HistoryRatio{{Label: "R", Of: "a", Over: "b"}}
			},
			want: "stream.history.ratios is retired",
		},
		{
			name: "retired zoom",
			mut: func(c *OrgConfig) {
				c.Stream.History.Zoom = []HistoryZoom{{Key: "lot", By: "entity"}}
			},
			want: "stream.history.zoom is retired",
		},
		{
			name: "history without show",
			mut:  func(c *OrgConfig) { c.Stream.History.Show = nil },
			want: "stream.history.show is required",
		},
		{
			name: "history without views",
			mut:  func(c *OrgConfig) { c.Stream.History.Views = nil },
			want: "stream.history.views must set rows and/or totals",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validHistoryCfg()
			tc.mut(&cfg)
			err := ValidateStreamConfig(cfg)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err=%v, want containing %q", err, tc.want)
			}
		})
	}
}

func TestFeragameStreamHistoryRoundTrip(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Stream == nil || cfg.Stream.History == nil {
		t.Fatal("feragame fixture missing stream.history")
	}
	h := cfg.Stream.History
	if h.Entity != "lot" || h.ClosedWhen == "" {
		t.Fatalf("history = %#v", h)
	}
	if len(h.Related) != 0 || len(h.Measures) != 0 || len(h.Ratios) != 0 || len(h.Zoom) != 0 {
		t.Fatalf("retired History keys still present: related=%v measures=%v ratios=%v zoom=%v",
			h.Related, h.Measures, h.Ratios, h.Zoom)
	}
	if len(cfg.Stream.Measures) != 7 || cfg.Stream.Card == nil || len(h.Show) != 3 || h.Views == nil {
		t.Fatalf("ADR-0022 History missing: measures=%d card=%v show=%v views=%v",
			len(cfg.Stream.Measures), cfg.Stream.Card != nil, h.Show, h.Views)
	}
	if err := ValidateStreamConfig(cfg); err != nil {
		t.Fatal(err)
	}
}

func TestValidateStreamNamedMeasuresAcceptsValid(t *testing.T) {
	if err := ValidateStreamConfig(validNamedMeasuresCfg()); err != nil {
		t.Fatal(err)
	}
}

func TestValidateStreamNamedMeasuresRejects(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*OrgConfig)
		want string
	}{
		{
			name: "root kind mismatch",
			mut:  func(c *OrgConfig) { c.Stream.History.Entity = "truck" },
			want: "root kind mismatch",
		},
		{
			name: "missing via on multi-ref",
			mut: func(c *OrgConfig) {
				m := c.Stream.Measures["recuperato"]
				m.Via = ""
				c.Stream.Measures["recuperato"] = m
			},
			want: "name one with via",
		},
		{
			name: "bad JoinVia field",
			mut: func(c *OrgConfig) {
				m := c.Stream.Measures["recuperato"]
				m.Via = "weight"
				c.Stream.Measures["recuperato"] = m
			},
			want: `via "weight" is not a ref`,
		},
		{
			name: "unbound by",
			mut: func(c *OrgConfig) {
				m := c.Stream.Measures["recuperato"]
				m.By = "color"
				c.Stream.Measures["recuperato"] = m
			},
			want: "not catalog-bound",
		},
		{
			name: "bad ratio key",
			mut: func(c *OrgConfig) {
				m := c.Stream.Measures["resa"]
				m.Ratio = "recuperato / missing"
				c.Stream.Measures["resa"] = m
			},
			want: "not a measure key or root fact",
		},
		{
			name: "ratio to ratio",
			mut: func(c *OrgConfig) {
				c.Stream.Measures["other"] = StreamMeasure{Label: "Other", Ratio: "netto / bancali"}
				m := c.Stream.Measures["resa"]
				m.Ratio = "other / netto"
				c.Stream.Measures["resa"] = m
			},
			want: "must not be a ratio measure",
		},
		{
			name: "dual mode",
			mut: func(c *OrgConfig) {
				m := c.Stream.Measures["netto"]
				m.Count = "lot"
				c.Stream.Measures["netto"] = m
			},
			want: "exactly one of sum, count, ratio, expr",
		},
		{
			name: "domain in expr",
			mut: func(c *OrgConfig) {
				c.Stream.Measures["custom"] = StreamMeasure{Label: "Custom", Expr: "$count($domain.pallet.*)"}
			},
			want: "$domain is not bound",
		},
		{
			name: "history without show views",
			mut: func(c *OrgConfig) {
				c.Stream.History.Show = nil
				c.Stream.History.Views = nil
			},
			want: "stream.history.show is required",
		},
		{
			name: "via on root kind",
			mut: func(c *OrgConfig) {
				m := c.Stream.Measures["netto"]
				m.Via = "truckId"
				c.Stream.Measures["netto"] = m
			},
			want: "via is forbidden when measure kind is the root",
		},
		{
			name: "bare refs in expr",
			mut: func(c *OrgConfig) {
				c.Stream.Measures["custom"] = StreamMeasure{Label: "Custom", Expr: "$count($refs)"}
			},
			want: "$refs must be read as $refs.<kind>",
		},
		{
			name: "refs kind without a ref to the root",
			mut: func(c *OrgConfig) {
				c.Stream.Measures["custom"] = StreamMeasure{Label: "Custom", Expr: "$count($refs.truck)"}
			},
			want: `"truck" declares no ref to "lot"`,
		},
		{
			name: "refs kind not in domain",
			mut: func(c *OrgConfig) {
				c.Stream.Measures["custom"] = StreamMeasure{Label: "Custom", Expr: "$count($refs.ghost)"}
			},
			want: `kind "ghost" not in domain.entities`,
		},
		{
			name: "card progress operand is a ratio",
			mut: func(c *OrgConfig) {
				c.Stream.Card.Items.Progress = "bancali / resa"
			},
			want: "must not be a ratio measure",
		},
		{
			name: "by with expr",
			mut: func(c *OrgConfig) {
				c.Stream.Measures["custom"] = StreamMeasure{Label: "Custom", Expr: "$id", By: "material"}
			},
			want: "by is forbidden with expr",
		},
		{
			name: "of without by",
			mut: func(c *OrgConfig) {
				c.Stream.Measures["custom"] = StreamMeasure{Label: "C", Sum: "lot.netWeight", Unit: "kg", Of: "netto"}
			},
			want: `custom.of requires by`,
		},
		{
			name: "of unknown key",
			mut: func(c *OrgConfig) {
				m := c.Stream.Measures["recuperato"]
				m.Of = "ghost"
				c.Stream.Measures["recuperato"] = m
			},
			want: `is not a stream.measures key`,
		},
		{
			name: "of a ratio",
			mut: func(c *OrgConfig) {
				m := c.Stream.Measures["recuperato"]
				m.Of = "resa"
				c.Stream.Measures["recuperato"] = m
			},
			want: `must not be a ratio or split measure`,
		},
		{
			name: "of itself",
			mut: func(c *OrgConfig) {
				m := c.Stream.Measures["recuperato"]
				m.Of = "recuperato"
				c.Stream.Measures["recuperato"] = m
			},
			want: `must not be a ratio or split measure`,
		},
		{
			name: "of a split measure",
			mut: func(c *OrgConfig) {
				m := c.Stream.Measures["recuperato"]
				c.Stream.Measures["other"] = StreamMeasure{Label: "O", Sum: "container.weight", Via: "sourceLotId", By: "material", Unit: "kg"}
				m.Of = "other"
				c.Stream.Measures["recuperato"] = m
			},
			want: `must not be a ratio or split measure`,
		},
		{
			name: "of unit differs",
			mut: func(c *OrgConfig) {
				m := c.Stream.Measures["recuperato"]
				m.Of = "bancali"
				c.Stream.Measures["recuperato"] = m
			},
			want: `must have the same unit`,
		},
		{
			name: "rest without of",
			mut: func(c *OrgConfig) {
				m := c.Stream.Measures["recuperato"]
				m.Rest = &StreamMeasureRest{Label: "Rest"}
				c.Stream.Measures["recuperato"] = m
			},
			want: `rest requires`,
		},
		{
			name: "rest without label",
			mut: func(c *OrgConfig) {
				m := c.Stream.Measures["recuperato"]
				m.Of = "netto"
				m.Rest = &StreamMeasureRest{}
				c.Stream.Measures["recuperato"] = m
			},
			want: `rest.label is required`,
		},
		{
			name: "of on a ratio",
			mut: func(c *OrgConfig) {
				c.Stream.Measures["resa"] = StreamMeasure{Label: "Resa", Ratio: "recuperato / netto", Of: "netto"}
			},
			want: `need a sum or count measure with by`,
		},
		{
			name: "measures without root source",
			mut: func(c *OrgConfig) {
				c.Stream.History = nil
				c.Stream.Card = &StreamCard{Show: []string{"netto"}}
			},
			want: "require history.entity or card.items.step",
		},
		{
			name: "views without show",
			mut: func(c *OrgConfig) {
				c.Stream.History.Show = nil
			},
			want: "stream.history.show is required",
		},
		{
			name: "show without views",
			mut: func(c *OrgConfig) {
				c.Stream.History.Views = nil
			},
			want: "views must set rows and/or totals",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validNamedMeasuresCfg()
			tc.mut(&cfg)
			err := ValidateStreamConfig(cfg)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err=%v, want containing %q", err, tc.want)
			}
		})
	}
}

func TestValidateStreamADRHistoryAccepts(t *testing.T) {
	if err := ValidateStreamConfig(validNamedMeasuresCfg()); err != nil {
		t.Fatal(err)
	}
}
