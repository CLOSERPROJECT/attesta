package org

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"golang.org/x/text/message"
)

// SchemaError is one place where a value breaks the form's schema, in the words of Ajv, the
// validator of /app, which has a translation for them. As in Ajv, a missing or surplus property
// is an error of the object: its name is in Params.
type SchemaError struct {
	// Path holds property names and 0-based list positions.
	Path    []any          `json:"path"`
	Keyword string         `json:"keyword"`
	Params  map[string]any `json:"params"`
}

func (e SchemaError) String() string {
	at := "/"
	for i, step := range e.Path {
		if i > 0 {
			at += "/"
		}
		at += fmt.Sprint(step)
	}
	params := make([]string, 0, len(e.Params))
	for _, name := range sortedKeys(e.Params) {
		params = append(params, fmt.Sprintf("%s %v", name, e.Params[name]))
	}
	return strings.TrimSpace(at + " " + e.Keyword + " " + strings.Join(params, " "))
}

// checkFormValue decides as the form does (ajv-form-validator.ts), which testdata/form_schema.json
// holds both to: the same values pass, and the errors differ only as knownDifferences in the test
// says. An error means that the schema itself is broken. A nonsense value has millions of
// problems: only the first maxSchemaErrors are returned, and one more to show that there were more.
func checkFormValue(schema, value map[string]any) ([]SchemaError, error) {
	value = cloneMapJSON(value)
	compiled, err := compileFormSchema(schema, value)
	if err != nil {
		return nil, err
	}
	broken, _ := compiled.Validate(value).(*jsonschema.ValidationError)
	if broken == nil {
		return nil, nil
	}
	found := schemaErrors{form: value, max: maxSchemaErrors + 1}
	found.collect(broken)
	return found.list, nil
}

// validateTaskSchemas refuses a schema the server cannot check, which would refuse every Commit.
func validateTaskSchemas(cfg OrgConfig) error {
	for _, jobID := range cfg.Jobs.Keys {
		job, ok := AsJob(cfg.Jobs.Values[jobID])
		if !ok {
			continue
		}
		for i, t := range job.Tasks {
			schema, ok := t["schema"].(map[string]any)
			if !ok {
				continue
			}
			if _, err := compileFormSchema(schema, nil); err != nil {
				return fmt.Errorf("jobs.%s.tasks[%d] %q: %w", jobID, i, t.ID(), err)
			}
		}
	}
	return nil
}

// limitsKeyword holds the limits the library cannot check as Ajv does.
const limitsKeyword = "attesta:limits"

// compileFormSchema serves one value only: $data limits are read from it.
func compileFormSchema(schema, value map[string]any) (*jsonschema.Schema, error) {
	doc := cloneMapJSON(schema)
	if err := adaptSchema(doc, "schema"); err != nil {
		return nil, err
	}
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft7)
	// The default loader opens files that a $ref names.
	compiler.UseLoader(jsonschema.SchemeURLLoader{})
	compiler.RegisterVocabulary(&jsonschema.Vocabulary{
		URL: limitsKeyword,
		Compile: func(_ *jsonschema.CompilerContext, node map[string]any) (jsonschema.SchemaExt, error) {
			limits, _ := node[limitsKeyword].(map[string]any)
			if limits == nil {
				return nil, nil
			}
			return formLimits{limits: limits, form: value}, nil
		},
	})
	compiler.RegisterVocabulary(&jsonschema.Vocabulary{
		URL: noChoicesKeyword,
		Compile: func(_ *jsonschema.CompilerContext, node map[string]any) (jsonschema.SchemaExt, error) {
			if node[noChoicesKeyword] != true {
				return nil, nil
			}
			return noChoices{}, nil
		},
	})
	const form = "urn:attesta:form"
	if err := compiler.AddResource(form, doc); err != nil {
		return nil, err
	}
	compiled, err := compiler.Compile(form)
	if err != nil {
		return nil, fmt.Errorf("schema: %w", err)
	}
	return compiled, nil
}

// adaptSchema changes a copy of an authored schema where the library and Ajv disagree.
func adaptSchema(node map[string]any, at string) error {
	// Ajv knows no formats without a plug-in, which /app does not have, and then ignores them.
	delete(node, "format")
	// In draft 7 the library ignores what stands beside a $ref; Ajv checks it. The $ref moves, so
	// that pointers to the other keywords still hold.
	if ref, ok := node["$ref"]; ok && len(node) > 1 {
		all, isList := node["allOf"].([]any)
		if !isList && hasKey(node, "allOf") {
			return fmt.Errorf("%s.allOf must be a list", at)
		}
		node["allOf"] = append(all, map[string]any{"$ref": ref})
		delete(node, "$ref")
	}
	limits := map[string]any{}
	for _, keyword := range sortedKeys(node) {
		keywordAt := at + "." + keyword
		switch v := node[keyword].(type) {
		case map[string]any:
			if slices.Contains(schemaNameMaps, keyword) {
				for _, name := range sortedKeys(v) {
					if sub, ok := v[name].(map[string]any); ok {
						if err := adaptSchema(sub, keywordAt+"."+name); err != nil {
							return err
						}
					}
				}
				continue
			}
			if pointer, ok := v["$data"]; ok && keyword != "default" {
				if numberLimits[keyword].breaks == nil {
					return fmt.Errorf("%s: $data works on %s only", keywordAt, strings.Join(sortedKeys(numberLimits), ", "))
				}
				peer, err := parsePeer(pointer)
				if err != nil {
					return fmt.Errorf("%s: %w", keywordAt, err)
				}
				limits[keyword] = peer
				continue
			}
			if slices.Contains(schemaDataKeywords, keyword) {
				continue
			}
			if err := adaptSchema(v, keywordAt); err != nil {
				return err
			}
		case []any:
			if slices.Contains(schemaDataKeywords, keyword) {
				continue
			}
			for i, item := range v {
				if sub, ok := item.(map[string]any); ok {
					if err := adaptSchema(sub, fmt.Sprintf("%s[%d]", keywordAt, i)); err != nil {
						return err
					}
				}
			}
		case float64:
			if keyword == "multipleOf" {
				limits[keyword] = v
			}
		}
	}
	for keyword := range limits {
		delete(node, keyword)
	}
	if len(limits) > 0 {
		node[limitsKeyword] = limits
	}
	return nil
}

type numberLimit struct {
	// comparison is Ajv's; multipleOf has none.
	comparison string
	breaks     func(value, limit float64) bool
}

var numberLimits = map[string]numberLimit{
	"minimum":          {">=", func(v, limit float64) bool { return v < limit }},
	"maximum":          {"<=", func(v, limit float64) bool { return v > limit }},
	"exclusiveMinimum": {">", func(v, limit float64) bool { return v <= limit }},
	"exclusiveMaximum": {"<", func(v, limit float64) bool { return v >= limit }},
	// With the tolerance of /app: a sum such as 0.1 + 0.2 is a multiple of 0.1 there.
	"multipleOf": {"", func(v, limit float64) bool {
		times := v / limit
		return limit == 0 || math.Abs(math.Round(times)-times) > 1e-8
	}},
}

// peer is a $data pointer: a place in the form, from its root or up steps above the value.
type peer struct {
	fromRoot bool
	up       int
	path     []string
}

func parsePeer(raw any) (peer, error) {
	text, _ := raw.(string)
	start, path, ok := strings.Cut(text, "/")
	up, err := strconv.Atoi(start)
	if !ok || path == "" || start != "" && (err != nil || up < 0) {
		return peer{}, fmt.Errorf("$data: %v must be a pointer such as 1/weight", raw)
	}
	out := peer{fromRoot: start == "", up: up}
	for _, step := range strings.Split(path, "/") {
		out.path = append(out.path, strings.NewReplacer("~1", "/", "~0", "~").Replace(step))
	}
	return out, nil
}

func (p peer) in(form any, at []string) (any, bool) {
	from := at[:0]
	if !p.fromRoot {
		from = at[:max(0, len(at)-p.up)]
	}
	return valueAt(form, slices.Concat(from, p.path))
}

func valueAt(v any, path []string) (any, bool) {
	for _, step := range path {
		switch node := v.(type) {
		case map[string]any:
			child, ok := node[step]
			if !ok {
				return nil, false
			}
			v = child
		case []any:
			i, err := strconv.Atoi(step)
			if err != nil || i < 0 || i >= len(node) {
				return nil, false
			}
			v = node[i]
		default:
			return nil, false
		}
	}
	return v, true
}

type formLimits struct {
	limits map[string]any
	form   map[string]any
}

func (l formLimits) Validate(ctx *jsonschema.ValidatorContext, v any) {
	number, ok := v.(float64)
	if !ok {
		return
	}
	for _, keyword := range sortedKeys(l.limits) {
		limit := l.limits[keyword]
		if from, ok := limit.(peer); ok {
			if limit, ok = from.in(l.form, ctx.ValueLocation()); !ok {
				continue
			}
		}
		// A peer that is there but is no number refuses every value, as in Ajv.
		if n, isNumber := limit.(float64); !isNumber || numberLimits[keyword].breaks(number, n) {
			ctx.AddError(&brokenLimit{keyword: keyword, limit: limit})
		}
	}
}

type noChoices struct{}

func (noChoices) Validate(ctx *jsonschema.ValidatorContext, v any) {
	ctx.AddError(&kind.Enum{Got: v, Want: []any{}})
}

type brokenLimit struct {
	keyword string
	limit   any
}

func (b *brokenLimit) KeywordPath() []string { return []string{b.keyword} }

func (b *brokenLimit) LocalizedString(*message.Printer) string {
	return fmt.Sprintf("%s %v", b.keyword, b.limit)
}

func (b *brokenLimit) params() map[string]any {
	if b.keyword == "multipleOf" {
		return map[string]any{b.keyword: b.limit}
	}
	return map[string]any{"comparison": numberLimits[b.keyword].comparison, "limit": b.limit}
}

type schemaErrors struct {
	form any
	max  int
	list []SchemaError
}

func (s *schemaErrors) collect(e *jsonschema.ValidationError) {
	// The library walks properties in random order.
	slices.SortStableFunc(e.Causes, compareValidationErrors)
	first := len(s.list)
	for _, cause := range e.Causes {
		if len(s.list) >= s.max {
			return
		}
		s.collect(cause)
	}
	path := formPath(s.form, e.InstanceLocation)
	add := func(keyword string, params map[string]any) {
		if len(s.list) < s.max {
			s.list = append(s.list, SchemaError{Path: path, Keyword: keyword, Params: params})
		}
	}
	limit := func(keyword string, want int) { add(keyword, map[string]any{"limit": want}) }
	bound := func(keyword string, want interface{ Float64() (float64, bool) }) {
		n, _ := want.Float64()
		add(keyword, (&brokenLimit{keyword: keyword, limit: n}).params())
	}
	switch k := e.ErrorKind.(type) {
	case *kind.Schema, *kind.Group, *kind.AllOf, *kind.Reference:
		// Their causes say it all.
	case *brokenLimit:
		add(k.keyword, k.params())
	case *kind.Minimum:
		bound("minimum", k.Want)
	case *kind.Maximum:
		bound("maximum", k.Want)
	case *kind.ExclusiveMinimum:
		bound("exclusiveMinimum", k.Want)
	case *kind.ExclusiveMaximum:
		bound("exclusiveMaximum", k.Want)
	case *kind.MinLength:
		limit("minLength", k.Want)
	case *kind.MaxLength:
		limit("maxLength", k.Want)
	case *kind.MinItems:
		limit("minItems", k.Want)
	case *kind.MaxItems:
		limit("maxItems", k.Want)
	case *kind.AdditionalItems:
		list, _ := valueAt(s.form, e.InstanceLocation)
		items, _ := list.([]any)
		limit("additionalItems", len(items)-k.Count)
	case *kind.MinProperties:
		limit("minProperties", k.Want)
	case *kind.MaxProperties:
		limit("maxProperties", k.Want)
	case *kind.Type:
		if len(k.Want) == 1 {
			add("type", map[string]any{"type": k.Want[0]})
		} else {
			add("type", map[string]any{"type": k.Want})
		}
	case *kind.Enum:
		add("enum", map[string]any{"allowedValues": k.Want})
	case *kind.Const:
		add("const", map[string]any{"allowedValue": k.Want})
	case *kind.Pattern:
		add("pattern", map[string]any{"pattern": k.Want})
	case *kind.UniqueItems:
		add("uniqueItems", map[string]any{"i": max(k.Duplicates[0], k.Duplicates[1]), "j": min(k.Duplicates[0], k.Duplicates[1])})
	case *kind.Required:
		for _, name := range k.Missing {
			add("required", map[string]any{"missingProperty": name})
		}
	case *kind.Dependency:
		for _, name := range k.Missing {
			add("dependencies", map[string]any{
				"property": k.Prop, "missingProperty": name,
				"depsCount": len(k.Missing), "deps": strings.Join(k.Missing, ", "),
			})
		}
	case *kind.AdditionalProperties:
		slices.Sort(k.Properties)
		for _, name := range k.Properties {
			add("additionalProperties", map[string]any{"additionalProperty": name})
		}
	case *kind.PropertyNames:
		// A name is no place in the form.
		for i := range s.list[first:] {
			s.list[first+i].Path = path
		}
		add("propertyNames", map[string]any{"propertyName": k.Property})
	case *kind.OneOf:
		var passing any
		if k.Subschemas != nil {
			passing = k.Subschemas
		}
		add("oneOf", map[string]any{"passingSchemas": passing})
	case *kind.Contains:
		add("contains", map[string]any{"minContains": 1})
	case *kind.FalseSchema:
		add("false schema", map[string]any{})
	case *kind.Not:
		add("not", map[string]any{})
	default:
		add(strings.Join(e.ErrorKind.KeywordPath(), "/"), map[string]any{})
	}
}

func compareValidationErrors(a, b *jsonschema.ValidationError) int {
	if at := slices.CompareFunc(a.InstanceLocation, b.InstanceLocation, compareSteps); at != 0 {
		return at
	}
	if at := strings.Compare(a.SchemaURL, b.SchemaURL); at != 0 {
		return at
	}
	if at := slices.Compare(a.ErrorKind.KeywordPath(), b.ErrorKind.KeywordPath()); at != 0 {
		return at
	}
	nameA, _ := a.ErrorKind.(*kind.PropertyNames)
	nameB, _ := b.ErrorKind.(*kind.PropertyNames)
	if nameA == nil || nameB == nil {
		return 0
	}
	return strings.Compare(nameA.Property, nameB.Property)
}

// compareSteps puts entry 2 of a list before entry 10, and positions before names: mixed names
// such as 2, 10 and 1a have no order otherwise.
func compareSteps(a, b string) int {
	i, errA := strconv.Atoi(a)
	j, errB := strconv.Atoi(b)
	switch {
	case errA == nil && errB == nil && i != j:
		return cmp.Compare(i, j)
	case errA == nil && errB != nil:
		return -1
	case errA != nil && errB == nil:
		return 1
	}
	return strings.Compare(a, b)
}

func formPath(form any, location []string) []any {
	path := make([]any, len(location))
	for i, step := range location {
		path[i] = step
		if parent, _ := valueAt(form, location[:i]); parent != nil {
			if _, isList := parent.([]any); isList {
				path[i], _ = strconv.Atoi(step)
			}
		}
	}
	return path
}
