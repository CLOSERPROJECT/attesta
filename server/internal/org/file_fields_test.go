package org

import (
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func fileFieldsConfig(t testing.TB) OrgConfig {
	t.Helper()
	raw, err := os.ReadFile("testdata/file-fields.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := ParseOrgConfigYAML(raw)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestTaskFileShapeFindsFieldsByPath(t *testing.T) {
	cfg := fileFieldsConfig(t)
	if err := ValidateOrgConfig(cfg); err != nil {
		t.Fatal(err)
	}
	_, task, err := lookupLeafTask(cfg, TaskPathRef{JobID: "job", TaskID: "inspect"})
	if err != nil {
		t.Fatal(err)
	}
	shape, err := taskFileShape(task)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]fileField{
		"photo":                 {Title: "Photo", Accept: []string{"image/*", "application/pdf"}, Min: 1, Max: 1},
		"reports":               {Title: "Reports", Many: true, Min: 1, Max: 2},
		"site.plan":             {Title: "Plan", Min: 1, Max: 1},
		"panels[].thermography": {Title: "Thermography", Accept: []string{"image/jpeg"}, Min: 1, Max: 1},
		"panels[].reports":      {Title: "Panel reports", Accept: []string{"application/pdf"}, Many: true},
	}
	for _, path := range slices.Sorted(maps.Keys(want)) {
		expect := want[path]
		expect.Path = path
		got, ok := shape.find(path)
		if !ok || !reflect.DeepEqual(got, expect) {
			t.Errorf("%s = %#v, %v; want %#v", path, got, ok, expect)
		}
	}
	for _, path := range []string{"", "note", "panels", "panels.thermography", "panels[]", "site", "plan"} {
		if f, ok := shape.find(path); ok {
			t.Errorf("%q found %#v", path, f)
		}
	}
}

func TestFileFieldAccepts(t *testing.T) {
	limited := fileField{Accept: []string{"image/*", "application/pdf"}}
	for mimeType, want := range map[string]bool{
		"image/png": true, "application/pdf": true, "application/zip": false, "text/html": false, "imagex/png": false,
	} {
		if got := limited.accepts(mimeType); got != want {
			t.Errorf("accepts(%s) = %v", mimeType, got)
		}
	}
	if !(fileField{}).accepts("application/octet-stream") {
		t.Error("a field without accept must take every type")
	}
}

func TestValidateRefusesMisplacedFileFields(t *testing.T) {
	const file = `{type: string, format: file}`
	for _, tc := range []struct{ name, task, want string }{
		{"wrong type", `schema: {properties: {photo: {type: object, format: file}}}`,
			"schema.properties.photo: format: file needs type: string"},
		{"nullable", `schema: {properties: {photo: {type: [string, "null"], format: file}}}`,
			"schema.properties.photo: format: file needs type: string"},
		{"on the list", `schema: {properties: {photos: {type: array, format: file}}}`,
			"schema.properties.photos: format: file needs type: string"},
		{"root", `schema: {type: string, format: file}`, "schema: a file field must be a property"},
		{"dynamic map", `schema: {properties: {rows: {type: object, additionalProperties: ` + file + `}}}`,
			"schema.properties.rows.additionalProperties: a file field must be a property"},
		{"property of a dynamic map", `schema: {properties: {rows: {type: object, additionalProperties: {type: object, properties: {photo: ` + file + `}}}}}`,
			"schema.properties.rows.additionalProperties.properties.photo: a file field"},
		{"pattern", `schema: {patternProperties: {'^x': ` + file + `}}`, "schema.patternProperties.^x: a file field"},
		{"if/then", `schema: {properties: {a: {type: string}}, then: {properties: {photo: ` + file + `}}}`,
			"schema.then.properties.photo: a file field"},
		{"oneOf", `schema: {properties: {a: {oneOf: [{type: string}, ` + file + `]}}}`, "schema.properties.a.oneOf[1]: a file field"},
		{"dependencies", `schema: {dependencies: {a: {properties: {photo: ` + file + `}}, b: [a]}}`,
			"schema.dependencies.a.properties.photo: a file field"},
		{"definitions", `schema: {$defs: {f: ` + file + `}}`, "schema.$defs.f: a file field"},
		{"tuple", `schema: {properties: {a: {type: array, items: [` + file + `]}}}`, "schema.properties.a.items[0]: a file field"},
		{"list of lists", `schema: {properties: {a: {type: array, items: {type: array, items: ` + file + `}}}}`,
			"schema.properties.a.items.items: a file field"},
		{"beside items", `schema: {properties: {a: {type: array, items: {type: string}, contains: ` + file + `}}}`,
			"schema.properties.a.contains: a file field"},
		{"inside a file field", `schema: {properties: {a: {type: string, format: file, anyOf: [` + file + `]}}}`,
			"schema.properties.a.anyOf[0]: a file field"},
		{"accept without a file", `schema: {properties: {a: {type: string, accept: [image/*]}}}`, "schema.properties.a.accept: accept belongs beside"},
		{"accept on the list", `schema: {properties: {a: {type: array, accept: [image/*], items: ` + file + `}}}`,
			"schema.properties.a.accept: accept belongs beside"},
		{"accept not a list", `schema: {properties: {a: {type: string, format: file, accept: image/*}}}`, "schema.properties.a.accept: must be a list"},
		{"accept empty", `schema: {properties: {a: {type: string, format: file, accept: []}}}`, "schema.properties.a.accept: must be a list"},
		{"accept anything", `schema: {properties: {a: {type: string, format: file, accept: ['*/*']}}}`, "schema.properties.a.accept[0]: */* is not a MIME type"},
		{"accept extension", `schema: {properties: {a: {type: string, format: file, accept: [application/pdf, .pdf]}}}`, "accept[1]: .pdf is not a MIME type"},
		{"accept a type the server never reports", `schema: {properties: {a: {type: string, format: file, accept: [image/*, model/*, image/jpg]}}}`,
			"schema.properties.a.accept[2]: the server never reports image/jpg"},
		{"accept in a list item", `schema: {properties: {a: {type: array, items: {type: string, format: file, accept: [1]}}}}`,
			"schema.properties.a.items.accept[0]: 1 is not a MIME type"},
		{"minItems", `schema: {properties: {a: {type: array, minItems: -1, items: ` + file + `}}}`, "schema.properties.a.minItems"},
		{"maxItems", `schema: {properties: {a: {type: array, minItems: 3, maxItems: 2, items: ` + file + `}}}`, "schema.properties.a.maxItems"},
		{"dotted name", `schema: {properties: {a.b: ` + file + `}}`, "schema.properties.a.b: the name of a file field"},
		{"dotted parent", `schema: {properties: {'a[]': {type: object, properties: {b: ` + file + `}}}}`, "schema.properties.a[]: the name of a file field"},
		{"reserved name", `schema: {properties: {fileId: {type: string}}}`, "schema.properties.fileId: fileId is reserved"},
		{"not submitted", "schema: {properties: {a: " + file + "}}\nuiSchema: {a: {ui:options: {submit: false}}}", "schema.properties.a: a file field must be submitted"},
		{"beside a dynamic map", "dynamicProperties: {rows: {read: r}}\nschema: {properties: {a: " + file + ", rows: {type: object}}}",
			"schema: a Task with dynamicProperties cannot have file fields"},
		{"in rows beside derived", "derived: {sum: {expr: '1'}}\nschema: {properties: {sum: {type: number}, site: {type: object, properties: {rows: {type: array, items: {type: object, properties: {photo: " + file + "}}}}}}}",
			"schema: a Task with derived cannot have a file field inside list items (site.rows[].photo)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var task map[string]any
			if err := yaml.Unmarshal([]byte(tc.task), &task); err != nil {
				t.Fatal(err)
			}
			cfg := fileFieldsConfig(t)
			job, _ := AsJob(cfg.Jobs.Values["job"])
			maps.Copy(task, map[string]any{"id": "bad", "roles": []any{"operator"}})
			job.Tasks = append(slices.Clone(job.Tasks), TaskConfig(task))
			cfg.Jobs.Values["job"] = job
			err := ValidateOrgConfig(cfg)
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), `jobs.job.tasks[5] "bad"`) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestFilesOutsideRowsMayStandBesideDerived(t *testing.T) {
	var task map[string]any
	if err := yaml.Unmarshal([]byte(`
derived: {sum: {expr: '1'}}
schema:
  properties:
    sum: {type: number}
    site: {type: object, properties: {photo: {type: string, format: file}}}
    photos: {type: array, items: {type: string, format: file}}
    rows: {type: array, items: {type: object, properties: {kg: {type: number}}}}
`), &task); err != nil {
		t.Fatal(err)
	}
	if _, err := taskFileShape(task); err != nil {
		t.Fatal(err)
	}
}

func TestFileKeywordsAsFormDataAreNotFileFields(t *testing.T) {
	var task map[string]any
	if err := yaml.Unmarshal([]byte(`
schema:
  properties:
    accept: {type: boolean}
    format: {type: string, enum: [file, link], default: file}
    source: {type: object, default: {format: file, accept: 1}, properties: {format: {type: string}}}
`), &task); err != nil {
		t.Fatal(err)
	}
	shape, err := taskFileShape(task)
	if err != nil || len(shape.props) != 0 {
		t.Fatalf("shape = %#v, %v", shape, err)
	}
}
