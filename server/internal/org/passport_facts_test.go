package org

import (
	"bytes"
	"encoding/json"
	"log"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const factsConfig = `
id: lab-a--facts
org: lab-a
timezone: UTC
roles: [{slug: operator, name: Operator, palette: blue}]
stream: {key: facts, title: Facts, instance: {job: batch, entity: batch}, steps: [{job: batch}]}
catalogs:
    grades:
        - {key: g1, label: Prime}
        - {key: g2, label: Second choice}
domain:
    entities:
        batch: {fields: [weightKg]}
steps:
    batch:
        repeatable: true
        title: Batch
        instanceId: $batch.id
        label: $batch.id
        substeps:
            - id: weigh
              roles: [operator]
              title: Weigh
              enumCatalogs: {grade: grades, marks: grades}
              schema:
                  type: object
                  properties:
                      weightKg: {type: number, title: Net weight (kg)}
                      grade: {type: string, title: Quality}
                      state: {type: string, title: Legal state, enum: [waste, product]}
                      methods: {type: array, title: Test methods, items: {type: string, enum: [xrf, icpMs]}}
                      origin: {type: string, oneOf: [{const: it, title: Italy}, {const: fr, title: France}]}
                      marks: {type: object, title: Marks, additionalProperties: {type: string}}
                      panels:
                          type: array
                          title: Panels tested
                          items:
                              type: object
                              properties:
                                  result: {type: string, title: Outcome, enum: [ok, ko]}
                                  powerW: {type: number}
                  dependencies:
                      state:
                          oneOf:
                              - properties: {state: {enum: [waste]}, wasteCode: {type: string, title: Waste code}}
                              - properties: {state: {enum: [product]}}
              uiSchema:
                  state: {ui:options: {enumNames: [Waste, Product]}}
                  methods: {items: {ui:options: {enumNames: [X-ray, Plasma]}}}
                  panels: {items: {result: {ui:options: {enumNames: [Passed, Failed]}}}}
              onSubmit:
                  transform:
                      - {op: mint, entity: batch, as: batch, id: '"B1"', set: {weightKg: $.weightKg}}
            - id: again
              roles: [operator]
              title: Weigh again
              schema:
                  type: object
                  properties:
                      weightKg: {type: number, title: Another title}
                      remark: {type: string, title: Remark}
`

func TestPassportFacts(t *testing.T) {
	cfg, err := ParseOrgConfigYAML([]byte(factsConfig))
	if err != nil {
		t.Fatal(err)
	}
	file := map[string]any{"fileId": "f1", "name": "a.pdf", "type": "application/pdf", "size": 3, "sha256": "aa"}
	row := func(label, value any) map[string]any {
		return map[string]any{"label": label, "value": value, "error": nil, "tone": nil}
	}
	// writesRows is an expression that names the key; what it gives is each case's snapshot.
	const writesRows = `{"title": "t", "rows": $r}`
	cases := map[string]struct {
		expr     string
		snapshot map[string]any
		title    string
		facts    []PassportFact
		leftOut  []string
	}{
		"rows are the author's, and hide every other key": {
			expr: writesRows,
			snapshot: map[string]any{
				"title": " Batch passport ", "weightKg": 3, "lot": map[string]any{"notes": "x"},
				"rows": []any{row("Weight", 3), row("Result", " ok "), row("Nothing", nil)},
			},
			title: "Batch passport",
			facts: []PassportFact{{Label: "Weight", Value: 3.0}, {Label: "Result", Value: "ok"}},
		},
		"rows that came to nothing publish no other key": {
			expr:     writesRows,
			snapshot: map[string]any{"title": "Batch passport", "weightKg": 3},
			title:    "Batch passport",
			leftOut:  []string{"rows: the Config writes them and there are none"},
		},
		"rows that are empty": {
			expr:     writesRows,
			snapshot: map[string]any{"rows": []any{}, "weightKg": 3},
		},
		"rows that are data are a value like others": {
			expr:     `$merge([$lookup($domain.batch, $subjectId), {"kind": "rows"}])`,
			snapshot: map[string]any{"rows": []any{map[string]any{"net": 3}}, "kind": "rows"},
			facts:    []PassportFact{{Label: "Kind", Value: "rows"}, {Group: "Rows 1", Label: "Net", Value: 3.0}},
		},
		"one row alone, as an expression returns it": {
			expr:     writesRows,
			snapshot: map[string]any{"rows": row("Weight", "3 kg"), "secret": "x"},
			facts:    []PassportFact{{Label: "Weight", Value: "3 kg"}},
		},
		"a row that the author marks with an error": {
			expr: writesRows,
			snapshot: map[string]any{"rows": []any{
				map[string]any{"label": "Balance", "value": 3, "error": "Does not add up for ada@example.org"},
				map[string]any{"label": "Weight", "value": 3, "error": ""},
				map[string]any{"value": 3, "error": true},
			}},
			facts:   []PassportFact{{Label: "Weight", Value: 3.0}},
			leftOut: []string{"rows[1]: marked with an error", "rows[3]: marked with an error"},
		},
		"an error may be a list or an object that holds something": {
			expr: writesRows,
			snapshot: map[string]any{"rows": []any{
				map[string]any{"label": "List", "value": 3, "error": []any{"Too heavy"}},
				map[string]any{"label": "Object", "value": 3, "error": map[string]any{"code": 7}},
			}},
			leftOut: []string{"rows[1]: marked with an error", "rows[2]: marked with an error"},
		},
		"an error that says nothing is none": {
			expr: writesRows,
			snapshot: map[string]any{"rows": []any{
				map[string]any{"label": "Null", "value": 3, "error": nil},
				map[string]any{"label": "Blank", "value": 3, "error": " \t\n"},
				map[string]any{"label": "False", "value": 3, "error": false},
				map[string]any{"label": "Zero", "value": 3, "error": 0},
				map[string]any{"label": "Empty list", "value": 3, "error": []any{}},
				map[string]any{"label": "Empty object", "value": 3, "error": map[string]any{}},
			}},
			facts: []PassportFact{
				{Label: "Null", Value: 3.0}, {Label: "Blank", Value: 3.0}, {Label: "False", Value: 3.0},
				{Label: "Zero", Value: 3.0}, {Label: "Empty list", Value: 3.0}, {Label: "Empty object", Value: 3.0},
			},
		},
		"a row without a label": {
			expr:     writesRows,
			snapshot: map[string]any{"rows": []any{row(" ", "3 kg"), "loose"}},
			leftOut:  []string{"rows[1]: no label", "rows[2]: no label"},
		},
		"labels: the form's title, else the key in words": {
			snapshot: map[string]any{
				"weightKg": 12.5, "sourceBatchKg": 1, "raw_input": "a", "apiURL": "b", "lot-7": "c",
			},
			facts: []PassportFact{
				{Label: "Net weight (kg)", Value: 12.5},
				{Label: "Api URL", Value: "b"},
				{Label: "lot-7", Value: "c"},
				{Label: "Raw input", Value: "a"},
				{Label: "Source batch kg", Value: 1.0},
			},
		},
		"order: as the forms, then by name": {
			snapshot: map[string]any{"alpha": "1", "remark": "2", "wasteCode": "3", "weightKg": "4", "state": "5"},
			facts: []PassportFact{
				{Label: "Net weight (kg)", Value: "4"}, {Label: "Legal state", Value: "5"}, {Label: "Waste code", Value: "3"},
				{Label: "Remark", Value: "2"}, {Label: "Alpha", Value: "1"},
			},
		},
		"objects are groups, lists of objects are numbered, plain lists are joined": {
			snapshot: map[string]any{
				"qa":     map[string]any{"score": 9, "by": map[string]any{"method": "m"}},
				"panels": []any{map[string]any{"powerW": 5, "result": "ok"}, map[string]any{"result": "ko"}},
				"lots":   []any{"A", 2.5, nil, "B"},
			},
			facts: []PassportFact{
				{Group: "Panels tested 1", Label: "Outcome", Value: "Passed"},
				{Group: "Panels tested 1", Label: "Power w", Value: 5.0},
				{Group: "Panels tested 2", Label: "Outcome", Value: "Failed"},
				{Label: "Lots", Value: "A, 2.5, B"},
				{Group: "Qa · By", Label: "Method", Value: "m"},
				{Group: "Qa", Label: "Score", Value: 9.0},
			},
		},
		"codes are shown with the label of their list": {
			snapshot: map[string]any{
				"grade": "g2", "state": "product", "methods": []any{"xrf", "icpMs"}, "origin": "it",
				"marks": map[string]any{"P-1": "g1", "P-2": "other"},
			},
			facts: []PassportFact{
				{Label: "Quality", Value: "Second choice"},
				{Label: "Legal state", Value: "Product"},
				{Label: "Test methods", Value: "X-ray, Plasma"},
				{Label: "Origin", Value: "Italy"},
				{Group: "Marks", Label: "P-1", Value: "Prime"},
				{Group: "Marks", Label: "P-2", Value: "other"},
			},
		},
		"empty values are left out, zero and false are not": {
			snapshot: map[string]any{"a": nil, "b": " ", "c": []any{}, "d": map[string]any{}, "e": 0, "f": false, "g": []any{nil, ""}},
			facts:    []PassportFact{{Label: "E", Value: 0.0}, {Label: "F", Value: false}},
		},
		"an e-mail address is left out with its fact": {
			snapshot: map[string]any{
				"contact": "write to ada@example.org", "handle": "@ada", "price": "5@3.5",
				"people":  []any{"x", "ada@example.org"},
				"byOwner": map[string]any{"ada@example.org": 1, "ok": 2},
			},
			facts: []PassportFact{
				{Group: "By owner", Label: "Ok", Value: 2.0}, {Label: "Handle", Value: "@ada"}, {Label: "Price", Value: "5@3.5"},
			},
			leftOut: []string{"byOwner.*: an e-mail address", "contact: an e-mail address", "people: an e-mail address"},
		},
		"an e-mail address in rows and title": {
			expr: writesRows,
			snapshot: map[string]any{
				"title": "Of ada@example.org",
				"rows":  []any{row("Contact", "ada@example.org"), row("ada@example.org", 1), row("Kept", 1)},
			},
			facts:   []PassportFact{{Label: "Kept", Value: 1.0}},
			leftOut: []string{"title: an e-mail address", "rows[1]: an e-mail address", "rows[2]: an e-mail address"},
		},
		"a key that is empty": {
			snapshot: map[string]any{"": "x", "qa": map[string]any{" ": "y", "ok": true}, " ": map[string]any{"a": 1}},
			facts:    []PassportFact{{Group: "Qa", Label: "Ok", Value: true}},
			leftOut:  []string{"(empty): no label", "(empty): no label", "qa.(empty): no label"},
		},
		"a file is never a fact": {
			snapshot: map[string]any{"report": file, "photos": []any{file, file}, "qa": map[string]any{"evidence": file}},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			cfg.DPP = &DPPConfig{Snapshot: DPPSnapshotConfig{Expr: tc.expr}}
			got := passportFacts(cfg, tc.snapshot)
			if got.Title != tc.title || !reflect.DeepEqual(got.Facts, tc.facts) || !reflect.DeepEqual(got.LeftOut, tc.leftOut) {
				t.Fatalf("title %q\nfacts %#v\nleft out %#v", got.Title, got.Facts, got.LeftOut)
			}
		})
	}
}

func TestFactsOfFieldsThatAConditionAdds(t *testing.T) {
	cfg, err := ParseOrgConfigYAML([]byte(strings.Replace(factsConfig, "                  dependencies:\n", `                  if: {properties: {grade: {const: g1}}}
                  then: {properties: {seal: {type: string, title: Seal number, oneOf: [{const: a, title: First}]}}}
                  else: {properties: {defect: {type: string, title: Kind of defect}}}
                  dependencies:
`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	got := passportFacts(cfg, map[string]any{"seal": "a", "defect": "scratch"}).Facts
	want := []PassportFact{{Label: "Kind of defect", Value: "scratch"}, {Label: "Seal number", Value: "First"}}
	if slices.SortFunc(got, func(a, b PassportFact) int { return strings.Compare(a.Label, b.Label) }); !reflect.DeepEqual(got, want) {
		t.Errorf("facts %#v", got)
	}
}

// A store gives a number back in its own type, and fmt writes 1000000.0 as 1e+06.
func TestNumericCodesKeepTheirLabelInAStoredConfig(t *testing.T) {
	const written = `
type: object
properties:
    size: {type: integer, enum: [500, 1000000]}
    range: {type: number, oneOf: [{const: 2500000, title: Wide}, {const: 0.5, title: Narrow}]}
`
	var schema map[string]any
	if err := yaml.Unmarshal([]byte(written), &schema); err != nil {
		t.Fatal(err)
	}
	ui := map[string]any{"size": map[string]any{uiOptionsKey: map[string]any{"enumNames": []any{"Small", "Large"}}}}
	for name, schema := range map[string]map[string]any{"as written": schema, "as stored": cloneMapJSON(schema)} {
		labels := map[string]string{}
		for _, field := range formFields(schema, ui) {
			value := map[string]any{"size": 1000000.0, "range": 2500000.0}[field.name]
			labels[field.name] = field.choiceLabel(value)
		}
		if labels["size"] != "Large" || labels["range"] != "Wide" {
			t.Errorf("%s: %q", name, labels)
		}
	}
}

func TestEmailAddressesInOtherSpellings(t *testing.T) {
	for text, want := range map[string]bool{
		"ada@example.org":              true,
		"ada%40example.org":            true,
		"/people/ada%40example.org":    true,
		"ada＠example.org":              true,
		"ada﹫example.org":              true,
		"ada@my_lab.example.org":       true,
		"ada@_mail.example.org":        true,
		"ada%40my_lab.example.org":     true,
		"5@3.50":                       false,
		"5%403.50":                     false,
		"40%":                          false,
		"@ada":                         false,
		"ada@my_lab":                   false,
		"https://example.org/@ada.org": false,
	} {
		if got := holdsEmail(text); got != want {
			t.Errorf("holdsEmail(%q) = %v", text, got)
		}
	}
}

func TestIssueFreezesTheFacts(t *testing.T) {
	h := newChainHarness(t)
	h.issueBatch("B1")
	want := []PassportFact{{Label: "Weight kg", Value: 12.5}, {Label: "Batch", Value: "B1"}}
	if rec := h.upstream("B1"); !reflect.DeepEqual(rec.Facts, want) {
		t.Fatalf("facts %#v, want %#v", rec.Facts, want)
	}
}

func TestIssueLeavesAnAddressOutAndLogsItsKeyOnly(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	rec, err := freezeDPP(widgetPassportConfig(func(cfg *OrgConfig) {
		cfg.DPP.Snapshot.Expr = `{"contact": "ada@example.org", "color": "blue"}`
	}), widgetDomain("LOT-9"), "W-1", nil, "t", nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []PassportFact{{Label: "Color", Value: "blue"}}; !reflect.DeepEqual(rec.Facts, want) {
		t.Fatalf("facts %#v, want %#v", rec.Facts, want)
	}
	if got := logged.String(); !strings.Contains(got, "contact: an e-mail address") || strings.Contains(got, "ada@") {
		t.Fatalf("log = %q", got)
	}
}

func TestIssueRefusesAnIdentityNobodyShouldSeeOrCanOpen(t *testing.T) {
	const address = `"ada@example.org"`
	set := func(change func(id *DPPIdentityConfig)) func(*OrgConfig) {
		return func(cfg *OrgConfig) { change(&cfg.DPP.Identity) }
	}
	cases := map[string]struct {
		change func(*OrgConfig)
		code   RefusalCode
	}{
		"address in lot":         {set(func(id *DPPIdentityConfig) { id.Lot = address }), CodePassportEmail},
		"address in serial":      {set(func(id *DPPIdentityConfig) { id.Serial = address }), CodePassportEmail},
		"address in name":        {set(func(id *DPPIdentityConfig) { id.ProductName = address }), CodePassportEmail},
		"address in description": {set(func(id *DPPIdentityConfig) { id.Description = address }), CodePassportEmail},
		"one dot as lot":         {set(func(id *DPPIdentityConfig) { id.Lot = `"."` }), CodePassportDots},
		"two dots as serial":     {set(func(id *DPPIdentityConfig) { id.Serial = `" .. "` }), CodePassportDots},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := freezeDPP(widgetPassportConfig(tc.change), widgetDomain("LOT-9"), "W-1", nil, "t", nil)
			wantCommitErr(t, err, tc.code, "")
			if strings.Contains(err.Error(), "ada@") {
				t.Fatalf("the refusal repeats the address: %v", err)
			}
		})
	}
	t.Run("address as subject id", func(t *testing.T) {
		domain := EmptyDomain()
		putKind(&domain, "widget", EntityMap{"ada@example.org": {"lot": "L"}})
		cfg := widgetPassportConfig(func(cfg *OrgConfig) { cfg.DPP.Identity.Serial = `"1"` })
		_, err := freezeDPP(cfg, newExprDomain(domain, nil, ""), "ada@example.org", nil, "t", nil)
		wantCommitErr(t, err, CodePassportEmail, "")
	})
	t.Run("three dots are a name like any other", func(t *testing.T) {
		if _, err := freezeDPP(widgetPassportConfig(nil), widgetDomain("..."), "W-1", nil, "t", nil); err != nil {
			t.Fatal(err)
		}
	})
}

func widgetPassportConfig(change func(*OrgConfig)) OrgConfig {
	cfg := syntheticDPPConfig()
	if change != nil {
		change(&cfg)
	}
	return cfg
}

func widgetDomain(lot string) *exprDomain {
	domain := EmptyDomain()
	putKind(&domain, "widget", EntityMap{"W-1": {"lot": lot, "color": "blue"}})
	return newExprDomain(domain, nil, "")
}

// personalKey finds the names under which the shipped forms ask for people and for free text.
var personalKey = regexp.MustCompile(`"(\w*[iI]nspector|\w*[oO]perator|\w*[nN]otes|comments|contactEmail|storageUnitId)":`)

func TestEmbeddedDemoPassportsReadWell(t *testing.T) {
	set, dpps := seedEmbeddedChains(t)
	seen := 0
	for _, cfg := range set.Configs {
		page, err := dpps.List(t.Context(), PassportQuery{Sources: []PassportSource{{Org: cfg.Org, Stream: cfg.Stream.Key}}, Limit: maxPassportPageLimit})
		if err != nil {
			t.Fatal(err)
		}
		for _, rec := range page.Items {
			seen++
			at := rec.Org + "/" + rec.Stream + " " + rec.SubjectID
			if len(rec.Facts) == 0 {
				t.Errorf("%s: no facts", at)
			}
			for _, fact := range rec.Facts {
				if strings.TrimSpace(fact.Label) == "" {
					t.Errorf("%s: a fact without a label: %#v", at, fact)
				}
			}
			raw, err := json.Marshal(rec)
			if err != nil {
				t.Fatal(err)
			}
			if holdsEmail(string(raw)) {
				t.Errorf("%s: an e-mail address in %s", at, raw)
			}
			if key := personalKey.FindString(string(raw)); key != "" {
				t.Errorf("%s: the Passport holds %s of a Task, which stays in the Domain", at, key)
			}
		}
	}
	if seen == 0 {
		t.Fatal("no Passports seeded")
	}
}
