package org

import (
	"strings"
	"testing"
)

func validStreamCfg() OrgConfig {
	return OrgConfig{
		ID:       "stream-synth",
		Timezone: "UTC",
		Org:      "synth",
		Version:  "v1",
		Domain:   DomainConfig{Entities: map[string]EntityKindSpec{"lot": {Fields: []string{"truckId"}}}},
		Stream: &StreamConfig{
			Key:   "pv-recovery",
			Title: "Recupero materiali da pannelli fotovoltaici",
			Instance: StreamInstance{
				Job: "intake",
			},
			Steps: []StreamStep{
				{Job: "intake"},
				{
					Job: "lot_processing",
					Each: &StreamEach{
						Entity: "lot",
						Where:  "truckId = $stream.id",
					},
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
	cfg.Stream.Steps = []StreamStep{{Job: "lot_processing", Each: &StreamEach{Entity: "lot", Where: "true"}}}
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

func TestValidateStreamConfigRejectsUndeclaredEachEntity(t *testing.T) {
	cfg := validStreamCfg()
	cfg.Stream.Steps[1].Each.Entity = "pallet"
	err := ValidateStreamConfig(cfg)
	if err == nil || !strings.Contains(err.Error(), "pallet") {
		t.Fatalf("err=%v, want undeclared entity", err)
	}
}

func TestValidateStreamConfigRejectsBadEachWhere(t *testing.T) {
	cfg := validStreamCfg()
	cfg.Stream.Steps[1].Each.Where = "(("
	err := ValidateStreamConfig(cfg)
	if err == nil || !strings.Contains(err.Error(), "where") {
		t.Fatalf("err=%v, want where compile failure", err)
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
		"lot":       {Refs: map[string]string{"truckId": "truck"}, Fields: []string{"locked", "netWeight"}},
		"pallet":    {Refs: map[string]string{"lotId": "lot"}},
		"container": {Refs: map[string]string{"sourceLotId": "lot", "secondarySourceLotId": "lot"}, Fields: []string{"weight", "material"}},
		"truck":     {Fields: []string{}},
	}
	cfg.Stream.History = &StreamHistory{
		Entity:     "lot",
		ClosedWhen: "$.locked = true",
		Related:    []string{"pallet", "container"},
		Measures: []HistoryMeasure{
			{Label: "Netto", Expr: "$.netWeight", Unit: "kg"},
			{Label: "Bancali", Expr: "$count($domain.pallet.*[lotId = $id])"},
			{Label: "Recuperato", Over: "$domain.container.*[sourceLotId = $id]", Expr: "$.weight", By: "$.material", Unit: "kg"},
		},
		Ratios: []HistoryRatio{
			{Label: "Resa", Of: "Recuperato", Over: "Netto"},
		},
		Zoom: []HistoryZoom{
			{Key: "lot", By: HistoryZoomByEntity, Title: "'Lotto ' & $id"},
			{Key: "truck", GroupBy: "$.truckId", Drill: "lot", Title: "'Camion ' & $id"},
			{Key: "day", By: HistoryZoomByDay, Drill: "truck", Title: "$day"},
			{Key: "range", By: HistoryZoomByRange, Drill: "day", Title: "'Periodo'"},
		},
	}
	return cfg
}

func TestValidateStreamHistoryAcceptsValid(t *testing.T) {
	if err := ValidateStreamConfig(validHistoryCfg()); err != nil {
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
			name: "by without over",
			mut: func(c *OrgConfig) {
				c.Stream.History.Measures = []HistoryMeasure{
					{Label: "X", Expr: "$.weight", By: "$.material"},
				}
				c.Stream.History.Ratios = nil
			},
			want: "over",
		},
		{
			name: "ratio label miss",
			mut: func(c *OrgConfig) {
				c.Stream.History.Ratios = []HistoryRatio{{Label: "R", Of: "Missing", Over: "Netto"}}
			},
			want: "measure label",
		},
		{
			name: "bad zoom by",
			mut: func(c *OrgConfig) {
				c.Stream.History.Zoom = []HistoryZoom{{Key: "week", By: "week"}}
			},
			want: "entity, day, or range",
		},
		{
			name: "unknown drill",
			mut: func(c *OrgConfig) {
				c.Stream.History.Zoom = []HistoryZoom{
					{Key: "lot", By: HistoryZoomByEntity, Drill: "missing"},
				}
			},
			want: "drill",
		},
		{
			name: "by with groupBy",
			mut: func(c *OrgConfig) {
				c.Stream.History.Zoom = []HistoryZoom{
					{Key: "truck", By: HistoryZoomByEntity, GroupBy: "$.truckId"},
				}
			},
			want: "by is forbidden",
		},
		{
			name: "related kind without a ref to the entity",
			mut: func(c *OrgConfig) {
				c.Domain.Entities["pallet"] = EntityKindSpec{Fields: []string{"lotId"}}
			},
			want: `related[0] "pallet" declares no ref to "lot"`,
		},
		{
			name: "related kind whose ref names another kind",
			mut: func(c *OrgConfig) {
				c.Domain.Entities["pallet"] = EntityKindSpec{Refs: map[string]string{"lotId": "truck"}}
			},
			want: `related[0] "pallet" declares no ref to "lot"`,
		},
		{
			name: "duplicate measure labels",
			mut: func(c *OrgConfig) {
				c.Stream.History.Measures = []HistoryMeasure{
					{Label: "Netto", Expr: "$.netWeight"},
					{Label: "Netto", Expr: "1"},
				}
				c.Stream.History.Ratios = nil
			},
			want: "duplicated",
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
	if h.Entity != "lot" || h.ClosedWhen == "" || len(h.Zoom) != 4 {
		t.Fatalf("history = %#v", h)
	}
	if err := ValidateStreamConfig(cfg); err != nil {
		t.Fatal(err)
	}
}
