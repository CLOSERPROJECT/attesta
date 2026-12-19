package org

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/palette"
	"github.com/blues/jsonata-go"
	"gopkg.in/yaml.v3"
)

// DomainConfig is the typed `domain` block of an Org Config.
type DomainConfig struct {
	Entities map[string]EntityKindSpec `json:"entities,omitempty" yaml:"entities"`
}

// EntityKindSpec is one entity kind under `domain.entities`.
type EntityKindSpec struct {
	Fields []string `json:"fields,omitempty" yaml:"fields"`
	// Refs maps a fact to the kind whose entity ids it holds (ADR-0022). A ref is an
	// ordinary fact that is listed here instead of in Fields.
	Refs map[string]string `json:"refs,omitempty" yaml:"refs"`
	// Label names the kind's entities for the page, so plant nouns stay in Config.
	Label *EntityLabel `json:"label,omitempty" yaml:"label"`
	// Catalogs binds a field to the Org catalog its values draw from.
	Catalogs map[string]CatalogBinding `json:"catalogs,omitempty" yaml:"catalogs"`
	Number   *EntityNumbering          `json:"number,omitempty" yaml:"number"`
	// OpenWhile keeps an entity open after the Org stream instance that minted it
	// closes, for as long as it holds over the entity's facts (`$`; no variables).
	OpenWhile string `json:"openWhile,omitempty" yaml:"openWhile"`
	// Inputs are facts that hold issued upstream Passports by Digital Link path
	// (ADR-0025). Like refs, an input is listed here instead of in Fields.
	Inputs map[string]PassportInputSpec `json:"inputs,omitempty" yaml:"inputs"`
}

// EntityLabel is a kind's singular and plural noun.
type EntityLabel struct {
	One   string `json:"one" yaml:"one"`
	Other string `json:"other" yaml:"other"`
}

// CatalogBinding names the Org catalog a field's values draw from and, optionally,
// what one of those values is called on the page.
type CatalogBinding struct {
	Catalog string       `json:"catalog" yaml:"catalog"`
	Label   *EntityLabel `json:"label,omitempty" yaml:"label,omitempty"`
}

const catalogBindingShape = "a catalog binding is a catalog name or {catalog, label}"

func catalogBindingKeyError(key string) error {
	return fmt.Errorf("catalogs.<field>.%s is not a key: %s", key, catalogBindingShape)
}

// UnmarshalYAML accepts `material: materials` or `material: {catalog, label}`.
func (b *CatalogBinding) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		*b = CatalogBinding{Catalog: n.Value}
		return nil
	case yaml.MappingNode:
		var out CatalogBinding
		for i := 0; i+1 < len(n.Content); i += 2 {
			key, val := n.Content[i].Value, n.Content[i+1]
			switch key {
			case "catalog":
				out.Catalog = val.Value
			case "label":
				out.Label = &EntityLabel{}
				if err := val.Decode(out.Label); err != nil {
					return err
				}
			default:
				return catalogBindingKeyError(key)
			}
		}
		*b = out
		return nil
	}
	return fmt.Errorf("%s", catalogBindingShape)
}

// UnmarshalJSON accepts the same two forms as UnmarshalYAML.
func (b *CatalogBinding) UnmarshalJSON(data []byte) error {
	var name string
	if err := json.Unmarshal(data, &name); err == nil {
		*b = CatalogBinding{Catalog: name}
		return nil
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("%s", catalogBindingShape)
	}
	for key := range raw {
		if key != "catalog" && key != "label" {
			return catalogBindingKeyError(key)
		}
	}
	type plain CatalogBinding
	var out plain
	if err := json.Unmarshal(data, &out); err != nil {
		return err
	}
	*b = CatalogBinding(out)
	return nil
}

// EntityNouns returns the kind's singular and plural nouns from Config.
// Missing or blank sides fall back to the trimmed kind id; never invents plurals.
func EntityNouns(cfg OrgConfig, kind string) EntityLabel {
	kind = strings.TrimSpace(kind)
	one, other := kind, kind
	if spec, ok := cfg.Domain.Entities[kind]; ok && spec.Label != nil {
		if s := strings.TrimSpace(spec.Label.One); s != "" {
			one = s
		}
		if s := strings.TrimSpace(spec.Label.Other); s != "" {
			other = s
		}
	}
	return EntityLabel{One: one, Other: other}
}

// CatalogBreakdownRow is one catalog vocabulary entry for a bound entity field.
type CatalogBreakdownRow struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Palette string `json:"palette"`
}

// CatalogBreakdown returns ordered catalog rows for an entity kind's field binding.
// Unknown kind, unbound field, missing/non-list catalog, or blank kind/field → nil.
// YAML row "color" becomes Palette when palette.Valid; otherwise Palette is empty.
func CatalogBreakdown(cfg OrgConfig, kind, field string) []CatalogBreakdownRow {
	kind = strings.TrimSpace(kind)
	field = strings.TrimSpace(field)
	if kind == "" || field == "" {
		return nil
	}
	spec, ok := cfg.Domain.Entities[kind]
	if !ok {
		return nil
	}
	name := strings.TrimSpace(spec.Catalogs[field].Catalog)
	if name == "" {
		return nil
	}
	rows, ok := cfg.Catalogs[name].([]any)
	if !ok {
		return nil
	}
	out := make([]CatalogBreakdownRow, 0, len(rows))
	for _, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		key, _ := row["key"].(string)
		if key == "" {
			continue
		}
		label, _ := row["label"].(string)
		pal := ""
		if color, ok := row["color"].(string); ok && palette.Valid(color) {
			pal = color
		}
		out = append(out, CatalogBreakdownRow{Key: key, Label: label, Palette: pal})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// CatalogNoun is what one value of kind's catalog-bound field is called, or nil when
// the binding names none.
func CatalogNoun(cfg OrgConfig, kind, field string) *EntityLabel {
	l := cfg.Domain.Entities[strings.TrimSpace(kind)].Catalogs[strings.TrimSpace(field)].Label
	if l == nil {
		return nil
	}
	return &EntityLabel{One: strings.TrimSpace(l.One), Other: strings.TrimSpace(l.Other)}
}

// EntityNounForCount picks One when n == 1, otherwise Other (including 0).
func EntityNounForCount(l EntityLabel, n int) string {
	if n == 1 {
		return l.One
	}
	return l.Other
}

// formatEntityInstanceLabel is One + id for display rows; empty One → id alone.
func formatEntityInstanceLabel(one, id string) string {
	one = strings.TrimSpace(one)
	if one == "" {
		return id
	}
	return one + " " + id
}

// EntityNumbering declares how Commit numbers a kind's mints (ADR-0021).
type EntityNumbering struct {
	Bucket string `json:"bucket,omitempty" yaml:"bucket"`
	Field  string `json:"field,omitempty" yaml:"field"`
	ID     string `json:"id" yaml:"id"`
}

// Variables each numbering expression may read. They are checked statically
// because an unbound variable evaluates to undefined, and `'C-' & $nn` would
// quietly mint the id `C-`. openWhile reads none.
var (
	numberBucketVars = []string{"day"}
	numberIDVars     = []string{"n", "day", "yymmdd"}
)

// nextKindRE finds `$next.<kind>` in chrome expressions.
var nextKindRE = regexp.MustCompile(`\$next\s*\.\s*([A-Za-z_]\w*)`)

// refFieldRE keeps a ref field a plain identifier; stored refs split on a separator
// that no identifier holds.
var refFieldRE = regexp.MustCompile(`^[A-Za-z_]\w*$`)

var (
	quotedLiteralRE = regexp.MustCompile(`'(?:[^'\\]|\\.)*'|"(?:[^"\\]|\\.)*"|` + "`[^`]*`")
	variableRE      = regexp.MustCompile(`\$([A-Za-z_]\w*)(\s*\()?`)
)

// EntityKindsFromConfig returns domain.entities keys; nil means unrestricted.
func EntityKindsFromConfig(cfg OrgConfig) map[string]struct{} {
	if len(cfg.Domain.Entities) == 0 {
		return nil
	}
	out := make(map[string]struct{}, len(cfg.Domain.Entities))
	for kind := range cfg.Domain.Entities {
		out[kind] = struct{}{}
	}
	return out
}

// refSep joins a ref field and the id it holds in a stored ref. Ref fields are
// identifiers, so the first separator splits them.
const refSep = "\x1f"

func refValue(field, id string) string { return field + refSep + id }

// refID is the id a ref field holds in facts (Open Domain membership / $ reads).
// A non-string value references nothing. Store encoding is refValue on Meta.Refs.
func refID(facts map[string]any, field string) string {
	id, _ := facts[field].(string)
	return id
}

// refValues is the stored refs for facts: one per ref field holding a non-empty
// string, in field order. A non-string value references nothing.
func (s EntityKindSpec) refValues(facts map[string]any) []string {
	var out []string
	for _, field := range sortedKeys(s.Refs) {
		if id := refID(facts, field); id != "" {
			out = append(out, refValue(field, id))
		}
	}
	return out
}

// refsTo lists the ref fields that name target, sorted.
func (s EntityKindSpec) refsTo(target string) []string {
	var out []string
	for _, field := range sortedKeys(s.Refs) {
		if s.Refs[field] == target {
			out = append(out, field)
		}
	}
	return out
}

// JoinVia is kind's ref field to target. Empty via requires exactly one; set via
// must be a declared ref of kind whose target matches.
func (d DomainConfig) JoinVia(kind, target, via string) (string, error) {
	kind, target, via = strings.TrimSpace(kind), strings.TrimSpace(target), strings.TrimSpace(via)
	if via != "" {
		refTarget, ok := d.Entities[kind].Refs[via]
		switch {
		case !ok:
			return "", fmt.Errorf("via %q is not a ref of %q (domain.entities.%s.refs)", via, kind, kind)
		case refTarget != target:
			return "", fmt.Errorf("via %q refs %q, not the stream instance entity %q", via, refTarget, target)
		}
		return via, nil
	}
	refs := d.Entities[kind].refsTo(target)
	switch len(refs) {
	case 0:
		return "", fmt.Errorf("%q declares no ref to %q (domain.entities.%s.refs)", kind, target, kind)
	case 1:
		return refs[0], nil
	}
	return "", fmt.Errorf("%q has several refs to %q (%s): name one with via", kind, target, strings.Join(refs, ", "))
}

// factNames lists the facts a kind declares: its fields, then its ref fields
// sorted, then its input fields sorted.
func (s EntityKindSpec) factNames() []string {
	names := make([]string, 0, len(s.Fields)+len(s.Refs)+len(s.Inputs))
	for _, name := range s.Fields {
		names = append(names, strings.TrimSpace(name))
	}
	for _, name := range sortedKeys(s.Refs) {
		names = append(names, strings.TrimSpace(name))
	}
	for _, name := range sortedKeys(s.Inputs) {
		names = append(names, strings.TrimSpace(name))
	}
	return names
}

// fieldsByKind returns each kind's declared fact names. Kinds declaring no facts are omitted.
func (d DomainConfig) fieldsByKind() map[string][]string {
	out := map[string][]string{}
	for kind, spec := range d.Entities {
		if spec.Fields == nil && len(spec.Refs) == 0 && len(spec.Inputs) == 0 {
			continue
		}
		out[kind] = spec.factNames()
	}
	return out
}

func (d DomainConfig) sortedKinds() []string {
	kinds := make([]string, 0, len(d.Entities))
	for kind := range d.Entities {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	return kinds
}

func validateDomainConfig(cfg OrgConfig) error {
	for _, kind := range cfg.Domain.sortedKinds() {
		spec := cfg.Domain.Entities[kind]
		for i, name := range spec.Fields {
			if strings.TrimSpace(name) == "" {
				return fmt.Errorf("org: domain.entities.%s.fields[%d] must be a non-empty string", kind, i)
			}
		}
		if err := validateRefs(cfg.Domain, kind, spec); err != nil {
			return err
		}
		if err := validateInputs(kind, spec); err != nil {
			return err
		}
		if err := validateEntityLabel("domain.entities."+kind+".label", spec.Label); err != nil {
			return err
		}
		if err := validateCatalogBindings(cfg.Catalogs, kind, spec); err != nil {
			return err
		}
		if spec.Number != nil {
			if err := validateNumbering(kind, spec); err != nil {
				return err
			}
		}
		if err := validateExprVariables("domain.entities."+kind+".openWhile", spec.OpenWhile, nil); err != nil {
			return err
		}
	}
	if err := validateTransformsAgainstDomain(cfg); err != nil {
		return err
	}
	return validateNextReferences(cfg)
}

func validateRefs(d DomainConfig, kind string, spec EntityKindSpec) error {
	for _, field := range sortedKeys(spec.Refs) {
		path := "domain.entities." + kind + ".refs." + field
		if !refFieldRE.MatchString(field) {
			return fmt.Errorf("org: %s: field name must be an identifier", path)
		}
		if _, ok := d.Entities[spec.Refs[field]]; !ok {
			return fmt.Errorf("org: %s: target %q not in domain.entities", path, spec.Refs[field])
		}
		if containsString(spec.Fields, field) {
			return fmt.Errorf("org: %s is also in domain.entities.%s.fields; a ref is listed once", path, kind)
		}
	}
	return nil
}

// PassportInputSpec declares one input fact of a kind (ADR-0025). Min is enforced
// when the Passport is issued, because a field is usually filled over several
// Tasks; Max on every write.
type PassportInputSpec struct {
	From PassportSources `json:"from" yaml:"from"`
	Many bool            `json:"many,omitempty" yaml:"many"`
	Min  int             `json:"min,omitempty" yaml:"min"`
	// Max bounds a many input; 0 is unbounded.
	Max   int          `json:"max,omitempty" yaml:"max"`
	Label *EntityLabel `json:"label,omitempty" yaml:"label"`
}

var passportInputKeys = []string{"from", "many", "min", "max", "label"}

// UnmarshalYAML rejects unknown keys: the domain block decodes leniently, and a
// misspelt `many` would otherwise turn a list input into a single one.
func (p *PassportInputSpec) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: a Passport input is a mapping {from, many, min, max, label}", n.Line)
	}
	if err := rejectUnknownKeys(n, passportInputKeys, "Passport input"); err != nil {
		return err
	}
	type plain PassportInputSpec
	var out plain
	if err := n.Decode(&out); err != nil {
		return err
	}
	*p = PassportInputSpec(out)
	return nil
}

// PassportSources is `from`: one source path or a list of them.
type PassportSources []PassportSource

func (s *PassportSources) UnmarshalYAML(n *yaml.Node) error {
	var raw []string
	switch n.Kind {
	case yaml.ScalarNode:
		raw = []string{n.Value}
	case yaml.SequenceNode:
		if err := n.Decode(&raw); err != nil {
			return err
		}
	default:
		return fmt.Errorf("line %d: from is a source path or a list of them", n.Line)
	}
	out, err := parsePassportSources(raw)
	if err != nil {
		return fmt.Errorf("line %d: %w", n.Line, err)
	}
	*s = out
	return nil
}

func (s *PassportSources) UnmarshalJSON(data []byte) error {
	var raw []string
	if err := json.Unmarshal(data, &raw); err != nil {
		var one string
		if json.Unmarshal(data, &one) != nil {
			return fmt.Errorf("from is a source path or a list of them")
		}
		raw = []string{one}
	}
	out, err := parsePassportSources(raw)
	if err != nil {
		return err
	}
	*s = out
	return nil
}

func parsePassportSources(raw []string) (PassportSources, error) {
	out := make(PassportSources, 0, len(raw))
	for _, r := range raw {
		src, err := ParsePassportSource(r)
		if err != nil {
			return nil, err
		}
		out = append(out, src)
	}
	return out, nil
}

var (
	passportSourceOrgRE  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	passportInputFieldRE = regexp.MustCompile(`^[a-z][A-Za-z0-9]*$`)
)

// ParsePassportSource parses a source path `org/stream[/kind]`.
func ParsePassportSource(raw string) (PassportSource, error) {
	parts := strings.Split(strings.TrimSpace(raw), "/")
	if len(parts) < 2 || len(parts) > 3 {
		return PassportSource{}, fmt.Errorf("source %q is not org/stream[/kind]", raw)
	}
	src := PassportSource{Org: parts[0], Stream: parts[1]}
	if len(parts) == 3 {
		src.Kind = parts[2]
	}
	return src, src.validate()
}

func (s PassportSource) validate() error {
	switch {
	case !passportSourceOrgRE.MatchString(s.Org):
		return fmt.Errorf("source %q: org must be a slug", s.String())
	case !streamKeySlug.MatchString(s.Stream):
		return fmt.Errorf("source %q: stream must be a stream key", s.String())
	case s.Kind != "" && !refFieldRE.MatchString(s.Kind):
		return fmt.Errorf("source %q: kind must be an identifier", s.String())
	}
	return nil
}

func (s PassportSource) String() string {
	if s.Kind == "" {
		return s.Org + "/" + s.Stream
	}
	return s.Org + "/" + s.Stream + "/" + s.Kind
}

// MarshalText writes the source path, so stored Configs read like authored ones.
func (s PassportSource) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

func (s *PassportSource) UnmarshalText(text []byte) error {
	src, err := ParsePassportSource(string(text))
	if err != nil {
		return err
	}
	*s = src
	return nil
}

// validateInputs checks input declarations on their own. It never looks at the
// named streams: Configs load in any order, so a missing upstream is caught by
// the set lint and by Commit, not here (ADR-0025).
func validateInputs(kind string, spec EntityKindSpec) error {
	for _, field := range sortedKeys(spec.Inputs) {
		path := "domain.entities." + kind + ".inputs." + field
		in := spec.Inputs[field]
		switch {
		// Mongo encodes `.` in fact keys; a plain camelCase name keeps the stored
		// key equal to the authored one.
		case !passportInputFieldRE.MatchString(field):
			return fmt.Errorf("org: %s: field name must be camelCase letters and digits", path)
		case containsString(spec.Fields, field):
			return fmt.Errorf("org: %s is also in domain.entities.%s.fields; an input is listed once", path, kind)
		case hasKey(spec.Refs, field):
			return fmt.Errorf("org: %s is also a ref of %s; an input is listed once", path, kind)
		case len(in.From) == 0:
			return fmt.Errorf("org: %s.from needs at least one source", path)
		case in.Min < 0 || in.Max < 0:
			return fmt.Errorf("org: %s: min and max must not be negative", path)
		case !in.Many && in.Min > 1:
			return fmt.Errorf("org: %s: min %d needs many: true", path, in.Min)
		case !in.Many && in.Max != 0:
			return fmt.Errorf("org: %s: max needs many: true", path)
		case in.Max > 0 && in.Min > in.Max:
			return fmt.Errorf("org: %s: min %d is above max %d", path, in.Min, in.Max)
		}
		seen := map[PassportSource]struct{}{}
		for _, src := range in.From {
			if err := src.validate(); err != nil {
				return fmt.Errorf("org: %s.from: %w", path, err)
			}
			if _, dup := seen[src]; dup {
				return fmt.Errorf("org: %s.from: %s is listed twice", path, src)
			}
			seen[src] = struct{}{}
		}
		if err := validateEntityLabel(path+".label", in.Label); err != nil {
			return err
		}
	}
	return nil
}

func hasKey[V any](m map[string]V, key string) bool {
	_, ok := m[key]
	return ok
}

func validateEntityLabel(path string, l *EntityLabel) error {
	if l == nil {
		return nil
	}
	if strings.TrimSpace(l.One) == "" || strings.TrimSpace(l.Other) == "" {
		return fmt.Errorf("org: %s needs a non-empty one and other", path)
	}
	return nil
}

func validateCatalogBindings(catalogs map[string]any, kind string, spec EntityKindSpec) error {
	for _, field := range sortedKeys(spec.Catalogs) {
		path := "domain.entities." + kind + ".catalogs." + field
		if _, isRef := spec.Refs[field]; isRef {
			return fmt.Errorf("org: %s: a ref holds an entity id, not a catalog key", path)
		}
		if !containsString(spec.Fields, field) {
			return fmt.Errorf("org: %s: %q is not in domain.entities.%s.fields", path, field, kind)
		}
		binding := spec.Catalogs[field]
		if _, _, err := resolveEnumCatalog(binding.Catalog, catalogs); err != nil {
			return fmt.Errorf("org: %s: %w", path, err)
		}
		if err := validateEntityLabel(path+".label", binding.Label); err != nil {
			return err
		}
	}
	return nil
}

// validateCatalogColors checks every catalog row's optional color against the
// platform palette; the page never receives a hex or an unknown name.
func validateCatalogColors(catalogs map[string]any) error {
	for _, name := range sortedKeys(catalogs) {
		rows, _ := catalogs[name].([]any)
		for i, raw := range rows {
			row, _ := raw.(map[string]any)
			color, ok := row["color"]
			if !ok {
				continue
			}
			if s, isString := color.(string); !isString || !palette.Valid(s) {
				return fmt.Errorf("org: catalogs.%s[%d].color %v is not a palette name", name, i, color)
			}
		}
	}
	return nil
}

func validateNumbering(kind string, spec EntityKindSpec) error {
	n := spec.Number
	path := "domain.entities." + kind + ".number"
	if strings.TrimSpace(n.ID) == "" {
		return fmt.Errorf("org: %s.id is required", path)
	}
	if _, isRef := spec.Refs[n.Field]; isRef {
		return fmt.Errorf("org: %s.field %q is a ref, not a field of domain.entities.%s", path, n.Field, kind)
	}
	if n.Field != "" && !containsString(spec.Fields, n.Field) {
		return fmt.Errorf("org: %s.field %q is not in domain.entities.%s.fields", path, n.Field, kind)
	}
	for _, e := range []struct {
		name, expr string
		allowed    []string
	}{
		{"bucket", n.Bucket, numberBucketVars},
		{"id", n.ID, numberIDVars},
	} {
		if err := validateExprVariables(path+"."+e.name, e.expr, e.allowed); err != nil {
			return err
		}
	}
	return nil
}

// validateExprVariables compiles expr and rejects any variable outside allowed.
// A blank expression is absent, not an error.
func validateExprVariables(path, expr string, allowed []string) error {
	if strings.TrimSpace(expr) == "" {
		return nil
	}
	if _, err := jsonata.Compile(expr); err != nil {
		return fmt.Errorf("org: %s: %w", path, err)
	}
	for _, name := range exprVariables(expr) {
		if containsString(allowed, name) {
			continue
		}
		if len(allowed) == 0 {
			return fmt.Errorf("org: %s: $%s is not bound (no variables are)", path, name)
		}
		return fmt.Errorf("org: %s: $%s is not bound (allowed: $%s)", path, name, strings.Join(allowed, ", $"))
	}
	return nil
}

// exprVariables lists the variables an expression reads, minus function calls and
// anything inside a quoted literal.
func exprVariables(expr string) []string {
	stripped := quotedLiteralRE.ReplaceAllString(expr, "''")
	seen := map[string]struct{}{}
	var out []string
	for _, m := range variableRE.FindAllStringSubmatch(stripped, -1) {
		if m[2] != "" {
			continue
		}
		if _, dup := seen[m[1]]; dup {
			continue
		}
		seen[m[1]] = struct{}{}
		out = append(out, m[1])
	}
	return out
}

// validateTransformsAgainstDomain parses every Task transform at load so the
// numbering rules (no id on numbered mints, no writes to a number field) fail
// the Config rather than the first Commit.
func validateTransformsAgainstDomain(cfg OrgConfig) error {
	if cfg.Jobs.Values == nil {
		return nil
	}
	for _, jobID := range cfg.Jobs.Keys {
		job, ok := AsJob(cfg.Jobs.Values[jobID])
		if !ok {
			continue
		}
		for i, t := range job.Tasks {
			transform, ok := taskOnSubmitTransform(taskPayload(t))
			if !ok {
				continue
			}
			if _, err := parseTransformOps(transform, cfg.Domain.Entities); err != nil {
				return fmt.Errorf("org: jobs.%s.tasks[%d] %q: %w", jobID, i, t.ID(), err)
			}
		}
	}
	return nil
}

// validateNextReferences requires every `$next.<kind>` to name a numbered kind.
func validateNextReferences(cfg OrgConfig) error {
	return walkConfigStrings(cfg, func(path, s string) error {
		for _, m := range nextKindRE.FindAllStringSubmatch(s, -1) {
			if cfg.Domain.Entities[m[1]].Number == nil {
				return fmt.Errorf("%s: $next.%s names a kind with no domain.entities.%s.number", path, m[1], m[1])
			}
		}
		return nil
	})
}
