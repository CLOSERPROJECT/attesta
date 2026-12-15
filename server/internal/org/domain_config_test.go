package org

import (
	"encoding/json"
	"strings"
	"testing"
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
		"lot": {Fields: []string{"truckId", "client", "seq"}, Number: &number},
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
			cfg.Domain = DomainConfig{Entities: map[string]EntityKindSpec{"lot": {OpenWhile: tc.openWhile}}}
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
