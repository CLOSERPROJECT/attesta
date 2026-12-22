package org

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Cases both refuse, where the library does not name the same errors.
var knownDifferences = map[string]string{
	"several types 3":         "types are named in another order",
	"lists 2":                 "the two equal entries are named in another order",
	"lists 4":                 "blank entries count as equal too",
	"oneOf that fits twice 2": "nothing is said about the branches that did not fit",
}

// The expected errors are Ajv's, written by form-schema-parity.test.ts in /app: see there for how
// to refresh them.
func TestFormSchemaAgreesWithTheForm(t *testing.T) {
	raw, err := os.ReadFile("testdata/form_schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name          string
		Schema, Value map[string]any
		Errors        []SchemaError
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 100 {
		t.Fatalf("only %d cases", len(cases))
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			errs, err := checkFormValue(c.Schema, c.Value)
			if err != nil {
				t.Fatal(err)
			}
			got := viaJSON(t, errs)
			if why := knownDifferences[c.Name]; why != "" {
				if len(got) == 0 || len(c.Errors) == 0 {
					t.Fatalf("%s, but both must refuse", why)
				}
				return
			}
			// The library reports nothing more on a value of a wrong type, enum or const.
			enough := map[string]bool{}
			for _, e := range got {
				if !containsSchemaError(c.Errors, e) {
					t.Errorf("Ajv does not say %s", e)
				}
				if slices.Contains([]string{"type", "enum", "const"}, e.Keyword) {
					enough[pathKey(e)] = true
				}
			}
			for _, e := range c.Errors {
				if !containsSchemaError(got, e) && !enough[pathKey(e)] {
					t.Errorf("only Ajv says %s", e)
				}
			}
		})
	}
}

func viaJSON(t *testing.T, errs []SchemaError) []SchemaError {
	t.Helper()
	raw, err := json.Marshal(errs)
	if err != nil {
		t.Fatal(err)
	}
	var out []SchemaError
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func containsSchemaError(list []SchemaError, e SchemaError) bool {
	return slices.ContainsFunc(list, func(other SchemaError) bool { return reflect.DeepEqual(other, e) })
}

func pathKey(e SchemaError) string {
	raw, _ := json.Marshal(e.Path)
	return string(raw)
}

func TestFormSchemaThatCannotBeChecked(t *testing.T) {
	property := func(schema map[string]any) map[string]any {
		return map[string]any{"type": "object", "properties": map[string]any{"a": schema}}
	}
	data := func(pointer any) map[string]any { return map[string]any{"$data": pointer} }
	for name, c := range map[string]struct {
		schema map[string]any
		want   string
	}{
		"$data on a list":            {property(map[string]any{"enum": data("1/b")}), "schema.properties.a.enum: $data works on"},
		"$data on a const":           {property(map[string]any{"const": data("1/b")}), "schema.properties.a.const: $data works on"},
		"$data on a length":          {property(map[string]any{"minLength": data("1/b")}), "schema.properties.a.minLength: $data works on"},
		"$data that is no pointer":   {property(map[string]any{"minimum": data("b")}), "schema.properties.a.minimum: $data: b must be a pointer"},
		"$data on the value itself":  {property(map[string]any{"minimum": data("0")}), "must be a pointer"},
		"$data inside a branch":      {map[string]any{"anyOf": []any{property(map[string]any{"minimum": data(3.0)})}}, "schema.anyOf[0].properties.a.minimum"},
		"a keyword of a wrong type":  {property(map[string]any{"minimum": "3"}), "minimum"},
		"a pattern Go cannot read":   {property(map[string]any{"pattern": "(?=x)"}), "pattern"},
		"a $ref and a broken allOf":  {property(map[string]any{"$ref": "#", "allOf": map[string]any{"maximum": 5.0}}), "schema.properties.a.allOf"},
		"a reference to a file":      {property(map[string]any{"$ref": "file:///etc/hosts"}), "file"},
		"a reference to the network": {property(map[string]any{"$ref": "https://example.com/s.json"}), "https"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := checkFormValue(c.schema, map[string]any{"a": 1.0})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want %q", err, c.want)
			}
		})
	}
	// Names and values of the form are not keywords.
	schema := map[string]any{"type": "object", "properties": map[string]any{
		"minimum": map[string]any{"type": "number"},
		"format":  map[string]any{"enum": []any{map[string]any{"$data": "x"}}},
	}}
	errs, err := checkFormValue(schema, map[string]any{"minimum": "3", "format": map[string]any{"$data": "x"}})
	if err != nil || len(errs) != 1 || errs[0].Keyword != "type" {
		t.Fatalf("got %v, %v", errs, err)
	}
}
