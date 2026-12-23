package org

import (
	"cmp"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// PassportFact is one line of a Passport as people read it, frozen at issue.
type PassportFact struct {
	// Group is the heading of facts that belong together. Facts of one group follow each other.
	Group string `json:"group,omitempty" bson:"group,omitempty"`
	Label string `json:"label" bson:"label"`
	// Value is a string, a float64 or a bool.
	Value any `json:"value" bson:"value"`
}

type readablePassport struct {
	Title string
	Facts []PassportFact
	// LeftOut says where in the snapshot something was kept off the Passport, and why. It never
	// repeats a value, so it may be logged.
	LeftOut []string
	// EmailLeftOut names, for the operator, what an e-mail address kept off. A name is empty when
	// it would repeat the address.
	EmailLeftOut []string
}

const (
	passportRowsKey = "rows"
	groupSeparator  = " · "

	leftOutEmail   = "an e-mail address"
	leftOutNoLabel = "no label"
	leftOutError   = "marked with an error"
	leftOutNoRows  = "the Config writes them and there are none"
)

// passportFacts turns a snapshot into what people read. Rows written by the author are taken as
// they are, and are then the only thing published. Otherwise every value of the snapshot is a
// fact, named by the Task form that asks for it.
func passportFacts(cfg OrgConfig, snapshot map[string]any) readablePassport {
	// Values read from Mongo hold its own types; as plain JSON they compare and store alike.
	snapshot = cloneMapJSON(snapshot)
	var out readablePassport
	rows, authored := authoredRows(cfg.DPP, snapshot)
	if !authored {
		out.addObject("", "", snapshot, formScope{fields: configFormFields(cfg)})
		return out
	}
	if title, _ := snapshot["title"].(string); holdsEmail(title) {
		out.leaveOutEmail("title", "")
	} else {
		out.Title = strings.TrimSpace(title)
	}
	if rows == nil {
		out.leaveOut(passportRowsKey, leftOutNoRows)
	}
	for i, row := range rows {
		out.addRow(i, row)
	}
	return out
}

func (p *readablePassport) addRow(i int, raw any) {
	at := fmt.Sprintf("%s[%d]", passportRowsKey, i+1)
	row, _ := raw.(map[string]any)
	if rowHasError(row) {
		p.leaveOut(at, leftOutError)
		return
	}
	label, _ := row["label"].(string)
	if label = strings.TrimSpace(label); label == "" {
		p.leaveOut(at, leftOutNoLabel)
		return
	}
	p.add(at, PassportFact{Label: label, Value: row["value"]}, nil)
}

// rowHasError goes by what an expression gives when it finds nothing wrong: a blank text, false, 0,
// or an empty list or object.
func rowHasError(row map[string]any) bool {
	switch found := row["error"].(type) {
	case string:
		return strings.TrimSpace(found) != ""
	case bool:
		return found
	case []any:
		return len(found) > 0
	case map[string]any:
		return len(found) > 0
	default:
		return false
	}
}

// passportPreview is what the Task that issues a Passport shows: the facts as they will be
// frozen, with the tones that the author put on rows. A row with an error gives no fact, but it
// stays here, because the operator has to see it.
func passportPreview(cfg OrgConfig, snapshot map[string]any) map[string]any {
	readable := passportFacts(cfg, snapshot)
	rows, errorsLeftOut := []any{}, false
	show := func(facts []PassportFact, tone any) {
		for _, fact := range facts {
			rows = append(rows, map[string]any{
				"label": joinGroup(fact.Group, fact.Label), "value": fact.Value, "error": nil, "tone": tone,
			})
		}
	}
	if written, authored := authoredRows(cfg.DPP, cloneMapJSON(snapshot)); authored {
		for i, raw := range written {
			row, _ := raw.(map[string]any)
			if rowHasError(row) {
				errorsLeftOut = true
				rows = append(rows, row)
				continue
			}
			var one readablePassport
			one.addRow(i, row)
			show(one.Facts, row["tone"])
		}
	} else {
		show(readable.Facts, nil)
	}
	preview := map[string]any{"rows": rows}
	if errorsLeftOut {
		preview["errorsLeftOut"] = true
	}
	if readable.Title != "" {
		preview["title"] = readable.Title
	}
	if len(readable.EmailLeftOut) > 0 {
		preview["emailLeftOut"] = readable.EmailLeftOut
	}
	return preview
}

// rowsKeyRE finds the key where a JSONata object is written.
var rowsKeyRE = regexp.MustCompile(`["']` + passportRowsKey + `["']\s*:`)

// authoredRows says whether the Config writes rows. That is read from its expression: the value
// can lack them, when they come to nothing, or hold rows that are data. Rows are nil when the
// value has none.
func authoredRows(dpp *DPPConfig, snapshot map[string]any) (rows []any, authored bool) {
	if dpp == nil || !rowsKeyRE.MatchString(dpp.Snapshot.Expr) {
		return nil, false
	}
	switch rows := snapshot[passportRowsKey].(type) {
	case []any:
		return rows, true
	case map[string]any:
		// JSONata returns a list of one as its only element.
		return []any{rows}, true
	}
	return nil, true
}

func (p *readablePassport) leaveOut(at, reason string) {
	p.LeftOut = append(p.LeftOut, at+": "+reason)
}

func (p *readablePassport) leaveOutEmail(at, name string) {
	p.leaveOut(at, leftOutEmail)
	p.EmailLeftOut = append(p.EmailLeftOut, name)
}

// add takes a fact whose value may still be an object or a list. fields are the form fields it
// may come from.
func (p *readablePassport) add(at string, fact PassportFact, fields []formField) {
	if holdsEmail(fact.Label) {
		p.leaveOutEmail(at, fact.Group)
		return
	}
	switch value := fact.Value.(type) {
	case nil:
	case map[string]any:
		if _, isFile := value[fileIDKey]; !isFile {
			p.addObject(at, joinGroup(fact.Group, fact.Label), value, scopeInside(fields))
		}
	case []any:
		p.addList(at, fact, value, fields)
	default:
		if fact.Value = readableValue(value, fields); fact.Value == "" {
			return
		}
		if text, isText := fact.Value.(string); isText && holdsEmail(text) {
			p.leaveOutEmail(at, joinGroup(fact.Group, fact.Label))
			return
		}
		p.Facts = append(p.Facts, fact)
	}
}

func (p *readablePassport) addObject(at, group string, object map[string]any, scope formScope) {
	names := slices.Sorted(maps.Keys(object))
	slices.SortStableFunc(names, func(a, b string) int { return cmp.Compare(scope.rank(a), scope.rank(b)) })
	for _, name := range names {
		if holdsEmail(name) {
			p.leaveOutEmail(joinPath(at, "*"), group)
			continue
		}
		if strings.TrimSpace(name) == "" {
			p.leaveOut(joinPath(at, "(empty)"), leftOutNoLabel)
			continue
		}
		label, fields := scope.find(name)
		p.add(joinPath(at, name), PassportFact{Group: group, Label: label, Value: object[name]}, fields)
	}
}

func (p *readablePassport) addList(at string, fact PassportFact, list []any, fields []formField) {
	var items []any
	var texts []string
	plain := true
	for _, item := range list {
		switch v := item.(type) {
		case nil:
			continue
		case map[string]any:
			if _, isFile := v[fileIDKey]; isFile {
				continue
			}
			plain = false
		case []any:
			plain = false
		default:
			if text := plainText(readableValue(item, fields)); text != "" {
				texts = append(texts, text)
			}
		}
		items = append(items, item)
	}
	if plain {
		fact.Value = strings.Join(texts, ", ")
		p.add(at, fact, nil)
		return
	}
	for i, item := range items {
		numbered := PassportFact{Group: fact.Group, Label: fmt.Sprintf("%s %d", fact.Label, i+1), Value: item}
		p.add(at, numbered, fields)
	}
}

func joinGroup(group, label string) string {
	if group == "" {
		return label
	}
	return group + groupSeparator + label
}

func readableValue(value any, fields []formField) any {
	for _, field := range fields {
		if label := field.choiceLabel(value); label != "" {
			return label
		}
	}
	if text, isText := value.(string); isText {
		return strings.TrimSpace(text)
	}
	return value
}

func plainText(value any) string {
	if number, isNumber := value.(float64); isNumber {
		return strconv.FormatFloat(number, 'f', -1, 64)
	}
	return fmt.Sprint(value)
}

// formField is what a Task form says about one property.
type formField struct {
	name       string
	schema, ui map[string]any
	// codes and labels are the catalog that the Task binds to the property.
	codes, labels []string
}

// configFormFields lists the fields of every Task form, in the order people meet them. Two Tasks
// may ask for the same name.
func configFormFields(cfg OrgConfig) []formField {
	var out []formField
	for _, jobID := range cfg.Jobs.Keys {
		job, _ := AsJob(cfg.Jobs.Values[jobID])
		for _, task := range job.Tasks {
			schema, _ := task["schema"].(map[string]any)
			ui, _ := task["uiSchema"].(map[string]any)
			catalogs, _ := task["enumCatalogs"].(map[string]any)
			fields := formFields(schema, ui)
			for i, field := range fields {
				if spec := catalogs[field.name]; spec != nil {
					// The form cannot open on a broken catalog, so there is nothing to report here.
					fields[i].codes, fields[i].labels, _ = resolveEnumCatalog(spec, cfg.Catalogs)
				}
			}
			out = append(out, fields...)
		}
	}
	return out
}

// formFields lists the properties of an object schema like the form shows them, those that its
// combinators and conditions add included. A name can repeat.
func formFields(schema, ui map[string]any) []formField {
	var fields []formField
	var collect func(node map[string]any)
	collectAll := func(nodes ...any) {
		for _, node := range nodes {
			if branch, ok := node.(map[string]any); ok {
				collect(branch)
			}
		}
	}
	collect = func(node map[string]any) {
		props, _ := node["properties"].(map[string]any)
		for _, name := range sortedKeys(props) {
			prop, _ := props[name].(map[string]any)
			propUi, _ := ui[name].(map[string]any)
			fields = append(fields, formField{name: name, schema: prop, ui: propUi})
		}
		for _, key := range []string{"allOf", "anyOf", "oneOf"} {
			branches, _ := node[key].([]any)
			collectAll(branches...)
		}
		collectAll(node["then"], node["else"])
		dependencies, _ := node["dependencies"].(map[string]any)
		for _, name := range sortedKeys(dependencies) {
			collectAll(dependencies[name])
		}
	}
	collect(schema)

	names := make([]string, len(fields))
	for i, field := range fields {
		names[i] = field.name
	}
	sortByFieldOrder(names, ui)
	slices.SortStableFunc(fields, func(a, b formField) int {
		return cmp.Compare(slices.Index(names, a.name), slices.Index(names, b.name))
	})
	return fields
}

// choiceLabel is the label of value in the field's list of choices, or "".
func (f formField) choiceLabel(value any) string {
	code := plainText(value)
	if at := slices.Index(f.codes, code); at >= 0 {
		return f.labels[at]
	}
	items, _ := f.schema["items"].(map[string]any)
	itemsUi, _ := f.ui["items"].(map[string]any)
	names := slices.Concat(enumNames(f.ui), enumNames(itemsUi))
	for _, node := range []map[string]any{f.schema, items} {
		codes, _ := node["enum"].([]any)
		at := slices.IndexFunc(codes, func(c any) bool { return plainText(c) == code })
		if at >= 0 && at < len(names) {
			label, _ := names[at].(string)
			return label
		}
		choices, _ := node["oneOf"].([]any)
		for _, raw := range choices {
			choice, _ := raw.(map[string]any)
			if constant, has := choice["const"]; has && plainText(constant) == code {
				label, _ := choice["title"].(string)
				return label
			}
		}
	}
	return ""
}

func enumNames(ui map[string]any) []any {
	opts, _ := ui[uiOptionsKey].(map[string]any)
	names, _ := opts["enumNames"].([]any)
	return names
}

// formScope is what the forms know about the keys of one object.
type formScope struct {
	fields []formField
	// rows are the fields whose keys are data, such as the ids of a table, and not properties.
	rows []formField
}

func scopeInside(parents []formField) formScope {
	var scope formScope
	for _, parent := range parents {
		schema, ui := parent.schema, parent.ui
		if items, isList := schema["items"].(map[string]any); isList {
			schema = items
			ui, _ = ui["items"].(map[string]any)
		}
		scope.fields = append(scope.fields, formFields(schema, ui)...)
		if template, isMap := schema["additionalProperties"].(map[string]any); isMap {
			row := parent
			row.schema = template
			row.ui, _ = ui["additionalProperties"].(map[string]any)
			scope.rows = append(scope.rows, row)
		}
	}
	return scope
}

func (s formScope) rank(name string) int {
	if at := slices.IndexFunc(s.fields, func(f formField) bool { return f.name == name }); at >= 0 {
		return at
	}
	return len(s.fields)
}

func (s formScope) find(name string) (label string, fields []formField) {
	for _, field := range s.fields {
		if field.name != name {
			continue
		}
		fields = append(fields, field)
		if title, _ := field.schema["title"].(string); label == "" {
			label = strings.TrimSpace(title)
		}
	}
	if len(fields) == 0 && len(s.rows) > 0 {
		return name, s.rows
	}
	return cmp.Or(label, inWords(name)), fields
}

var (
	identifierRE = regexp.MustCompile(`^[a-z][A-Za-z0-9_]*$`)
	wordRE       = regexp.MustCompile(`[A-Z]{2,}[0-9]*$|[A-Z]?[a-z0-9]+|[A-Z]+`)
)

// inWords spells out a key: sourceBatchKg is "Source batch kg". A key that is not written like a
// name of the Config, such as an id, stays as it is.
func inWords(key string) string {
	if !identifierRE.MatchString(key) {
		return key
	}
	words := wordRE.FindAllString(key, -1)
	for i, word := range words {
		if len(word) == 1 || word != strings.ToUpper(word) {
			words[i] = strings.ToLower(word)
		}
	}
	text := strings.Join(words, " ")
	return strings.ToUpper(text[:1]) + text[1:]
}

// The last part of the domain must hold letters, or a price such as "5@3.50" would match.
// Beside the plain sign: %40, as links write it, and the full-width and small forms of Unicode.
var emailRE = regexp.MustCompile(`[^\s@/](?:[@＠﹫]|%40)(?:[\p{L}\p{M}\p{N}_-]+\.)+\p{L}{2,}`)

func holdsEmail(text string) bool {
	return emailRE.MatchString(text)
}

// refusePassportIdentity refuses what cannot be left out like a fact: every Passport shows its
// identity, and it makes the address.
func refusePassportIdentity(subjectID string, id passportIdentityValues) error {
	if slices.ContainsFunc([]string{subjectID, id.lot, id.serial, id.productName, id.description}, holdsEmail) {
		return refuse(http.StatusBadRequest, CodePassportEmail,
			"the id, lot, serial, product name or description of the Passport holds an e-mail address")
	}
	// Browsers resolve "." and ".." away, however they are encoded, so the page could never open.
	if slices.ContainsFunc([]string{id.lot, id.serial}, func(s string) bool { return s == "." || s == ".." }) {
		return refuse(http.StatusBadRequest, CodePassportDots, `the lot or serial of the Passport is only "." or ".."`)
	}
	return nil
}
