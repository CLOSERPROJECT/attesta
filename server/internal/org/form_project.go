package org

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

type projectedForm struct {
	Schema   map[string]any
	UiSchema map[string]any
	RowIDs   []string
	Columns  *FormColumns
}

// projectTaskInput is the form a person fills in, without its Chrome. Commit checks what was
// sent against the same schema, so whatever changes that schema belongs in here.
func projectTaskInput(ev *exprDomain, task map[string]any, jobInstanceID, jobInstanceLabel string, stream *streamBinding, maxFileBytes int64) (projectedForm, *fileShape, error) {
	projected, err := projectTaskForm(ev, task, jobInstanceID, jobInstanceLabel, stream)
	if err != nil {
		return projectedForm{}, nil, err
	}
	files, err := taskFileShape(task)
	if err != nil {
		return projectedForm{}, nil, err
	}
	// Before the File fields are compiled: afterwards their parts look like fields to type in.
	projected.UiSchema = withDefaultPlaceholders(projected.UiSchema, projected.Schema)
	compileFileShape(files, projected.Schema, projected.UiSchema, maxFileBytes)
	return projected, files, nil
}

func projectTaskForm(ev *exprDomain, task map[string]any, jobInstanceID, jobInstanceLabel string, streamRef *streamBinding) (projectedForm, error) {
	schemaRaw, _ := task["schema"].(map[string]any)
	if schemaRaw == nil {
		schemaRaw = map[string]any{"type": "object", "properties": map[string]any{}}
	}
	schema := cloneMapJSON(schemaRaw)
	props, _ := schema["properties"].(map[string]any)
	if props == nil {
		props = map[string]any{}
		schema["properties"] = props
	} else {
		props = cloneMapJSON(props)
		schema["properties"] = props
	}

	uiRaw, _ := task["uiSchema"].(map[string]any)
	uiSchema := cloneMapJSON(uiRaw)

	rowIDs := []string{}
	var columns *FormColumns
	primary, hasPrimary := primaryDynamicProperty(task)
	mutated := false

	enumCatalogs, _ := task["enumCatalogs"].(map[string]any)
	if len(enumCatalogs) > 0 {
		for _, property := range sortedStringKeys(enumCatalogs) {
			keys, labels, err := resolveEnumCatalog(enumCatalogs[property], ev.catalogs)
			if err != nil {
				return projectedForm{}, fmt.Errorf("enumCatalogs.%s: %w", property, err)
			}
			if !injectCatalogEnumOnProperty(props, uiSchema, property, keys, labels) {
				return projectedForm{}, fmt.Errorf("enumCatalogs.%s requires schema.properties.%s or additionalProperties template", property, property)
			}
			mutated = true
		}
	}

	dyn, _ := task["dynamicProperties"].(map[string]any)
	if len(dyn) > 0 {
		reads, _ := task["reads"].(map[string]any)
		if reads == nil {
			return projectedForm{}, fmt.Errorf("dynamicProperties requires reads")
		}
		keys := sortedStringKeys(dyn)
		for _, property := range keys {
			def, ok := dynamicPropertyDef(task, property)
			if !ok || def.Read == "" {
				return projectedForm{}, fmt.Errorf("dynamicProperties.%s is invalid", property)
			}
			raw, ok := reads[def.Read]
			if !ok {
				return projectedForm{}, fmt.Errorf("reads.%s missing", def.Read)
			}
			read, err := parseReadDef(raw)
			if err != nil {
				return projectedForm{}, err
			}
			ids, err := ev.resolveRead(read, jobInstanceID, jobInstanceLabel, streamRef)
			if err != nil {
				return projectedForm{}, err
			}
			propSchema, _ := props[property].(map[string]any)
			if propSchema == nil {
				return projectedForm{}, fmt.Errorf("dynamicProperties.%s requires schema.properties.%s", property, property)
			}
			propSchema, err = materializeDynamicMapSchema(propSchema, ids, schemaRequiresProperty(task, property))
			if err != nil {
				return projectedForm{}, fmt.Errorf("dynamicProperties.%s: %w", property, err)
			}
			props[property] = propSchema
			mutated = true

			propUi, _ := uiSchema[property].(map[string]any)
			if propUi == nil {
				propUi = map[string]any{}
			}
			uiSchema[property] = stampConcreteMapUi(paintAuthoredFieldMarkers(propUi), ids)

			if hasPrimary && property == primary {
				rowIDs = ids
				columns = readFormColumns(uiSchema[property])
			}
		}
	}

	enumReads, _ := task["enumReads"].(map[string]any)
	if len(enumReads) > 0 {
		reads, _ := task["reads"].(map[string]any)
		if reads == nil {
			return projectedForm{}, fmt.Errorf("enumReads requires reads")
		}
		for _, property := range sortedStringKeys(enumReads) {
			readName, _ := enumReads[property].(string)
			if readName == "" {
				return projectedForm{}, fmt.Errorf("enumReads.%s must be a non-empty read name", property)
			}
			raw, ok := reads[readName]
			if !ok {
				return projectedForm{}, fmt.Errorf("reads.%s missing", readName)
			}
			read, err := parseReadDef(raw)
			if err != nil {
				return projectedForm{}, err
			}
			ids, err := ev.resolveRead(read, jobInstanceID, jobInstanceLabel, streamRef)
			if err != nil {
				return projectedForm{}, err
			}
			if !injectEnumOnSchemaProperty(props, property, ids) {
				return projectedForm{}, fmt.Errorf("enumReads.%s requires schema.properties.%s or array items.properties.%s", property, property, property)
			}
			mutated = true
		}
	}

	_ = mutated
	rootOpts, _ := uiSchema["ui:options"].(map[string]any)
	if rootOpts == nil {
		rootOpts = map[string]any{}
	} else {
		rootOpts = cloneMapJSON(rootOpts)
	}
	rootOpts["expandable"] = false
	uiSchema["ui:options"] = rootOpts

	return projectedForm{
		Schema:   schema,
		UiSchema: uiSchema,
		RowIDs:   rowIDs,
		Columns:  columns,
	}, nil
}

// injectPassportPickers marks the properties a Task's `inputFields` name so the
// SPA renders the Passport picker there. The declarations come from the Config's
// entity kinds, not from the projection's Domain.
func injectPassportPickers(entities map[string]EntityKindSpec, task map[string]any, uiSchema map[string]any) error {
	fields, _ := task["inputFields"].(map[string]any)
	for _, path := range sortedStringKeys(fields) {
		target, _ := fields[path].(string)
		if err := injectPassportPicker(entities, uiSchema, path, target); err != nil {
			return fmt.Errorf("inputFields.%s: %w", path, err)
		}
	}
	return nil
}

// injectPassportPicker puts the picker on one property. No enum is injected: the
// candidate list is open-ended and Commit enforces validity.
func injectPassportPicker(entities map[string]EntityKindSpec, uiSchema map[string]any, path, target string) error {
	kind, field, _ := strings.Cut(target, ".")
	in, ok := entities[kind].Inputs[field]
	if !ok {
		return fmt.Errorf("%q is not a declared Passport input", target)
	}
	m := inputFieldPathRE.FindStringSubmatch(path)
	if m == nil {
		return fmt.Errorf("path must be <property> or <arrayProperty>[].<property>")
	}
	node := uiSchema
	if m[2] != "" {
		node = childUiNode(node, m[1])
		node = childUiNode(node, "items")
		node = childUiNode(node, m[2])
	} else {
		node = childUiNode(node, m[1])
	}

	slot := "stringField"
	if in.Many {
		slot = "arrayField"
	}
	components, _ := node["ui:components"].(map[string]any)
	if components == nil {
		components = map[string]any{}
	}
	components[slot] = "passportInputField"
	node["ui:components"] = components

	sources := make([]any, len(in.From))
	for i, src := range in.From {
		sources[i] = src.String()
	}
	picker := map[string]any{
		"kind": kind, "field": field, "many": in.Many, "sources": sources,
	}
	if in.Max > 0 {
		picker["max"] = in.Max
	}
	if in.Label != nil {
		picker["label"] = map[string]any{"one": in.Label.One, "other": in.Label.Other}
	}
	opts, _ := node["ui:options"].(map[string]any)
	if opts == nil {
		opts = map[string]any{}
	}
	opts["passportInput"] = picker
	node["ui:options"] = opts
	return nil
}

// childUiNode returns parent[key] as a map, creating it when absent. The parent
// is already a clone, so writes do not reach the Config.
func childUiNode(parent map[string]any, key string) map[string]any {
	child, _ := parent[key].(map[string]any)
	if child == nil {
		child = map[string]any{}
		parent[key] = child
	}
	return child
}

// Authored additionalProperties is the per-id template; projection turns read
// ids into real properties so Ajv (and mapTable) see schema.properties rows.
func materializeDynamicMapSchema(propSchema map[string]any, ids []string, fullMap bool) (map[string]any, error) {
	next := cloneMapJSON(propSchema)
	template, ok := next["additionalProperties"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("requires additionalProperties schema template")
	}
	concrete := make(map[string]any, len(ids))
	for _, id := range ids {
		concrete[id] = cloneMapJSON(template)
	}
	next["properties"] = concrete
	next["additionalProperties"] = false
	delete(next, "propertyNames")
	if fullMap {
		next["required"] = ids
	}
	return next, nil
}

func stampConcreteMapUi(propUi map[string]any, ids []string) map[string]any {
	next := cloneMapJSON(propUi)
	addUi, _ := next["additionalProperties"].(map[string]any)
	delete(next, "additionalProperties")
	if addUi == nil {
		return next
	}
	for _, id := range ids {
		next[id] = cloneMapJSON(addUi)
	}
	return next
}

func readFormColumns(propUi any) *FormColumns {
	cols := &FormColumns{ID: "Id", Value: "Value"}
	m, _ := propUi.(map[string]any)
	if m == nil {
		return cols
	}
	opts, _ := m["ui:options"].(map[string]any)
	if opts == nil {
		return cols
	}
	raw, _ := opts["columns"].(map[string]any)
	if raw == nil {
		return cols
	}
	if id, ok := raw["id"].(string); ok && id != "" {
		cols.ID = id
	}
	if value, ok := raw["value"].(string); ok && value != "" {
		cols.Value = value
	}
	return cols
}

// resolveEnumCatalog turns enumCatalogs.<prop> into ordered keys/labels.
// Spec is either a catalog name string, or {from: name, append: [{key,label}…]}.
func resolveEnumCatalog(spec any, catalogs map[string]any) (keys, labels []string, err error) {
	catalogName := ""
	var appendRows []any
	switch v := spec.(type) {
	case string:
		if v == "" {
			return nil, nil, fmt.Errorf("catalog name must be non-empty")
		}
		catalogName = v
	case map[string]any:
		from, _ := v["from"].(string)
		if from == "" {
			return nil, nil, fmt.Errorf("from must be a non-empty catalog name")
		}
		catalogName = from
		if raw, ok := v["append"]; ok && raw != nil {
			rows, ok := raw.([]any)
			if !ok {
				return nil, nil, fmt.Errorf("append must be a list of {key,label} objects")
			}
			appendRows = rows
		}
	default:
		return nil, nil, fmt.Errorf("must be a catalog name or {from, append}")
	}
	raw, ok := catalogs[catalogName]
	if !ok {
		return nil, nil, fmt.Errorf("catalog %q missing", catalogName)
	}
	rows, ok := raw.([]any)
	if !ok {
		return nil, nil, fmt.Errorf("catalog %q must be a list of objects", catalogName)
	}
	keys, labels, err = catalogEnumPairs(rows)
	if err != nil {
		return nil, nil, err
	}
	if len(appendRows) == 0 {
		return keys, labels, nil
	}
	extraKeys, extraLabels, err := catalogEnumPairs(appendRows)
	if err != nil {
		return nil, nil, fmt.Errorf("append: %w", err)
	}
	return append(keys, extraKeys...), append(labels, extraLabels...), nil
}

func catalogEnumPairs(rows []any) (keys, labels []string, err error) {
	keys = make([]string, 0, len(rows))
	labels = make([]string, 0, len(rows))
	for i, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok {
			return nil, nil, fmt.Errorf("row %d must be an object", i)
		}
		key, _ := row["key"].(string)
		if key == "" {
			return nil, nil, fmt.Errorf("row %d missing key", i)
		}
		label, _ := row["label"].(string)
		if label == "" {
			return nil, nil, fmt.Errorf("row %d missing label", i)
		}
		keys = append(keys, key)
		labels = append(labels, label)
	}
	return keys, labels, nil
}

// noChoicesKeyword marks a property whose read or catalog gave nothing to choose from. Ajv
// crashes on an empty enum, so the form gets neither; a Commit refuses any value there.
const noChoicesKeyword = "attesta:noChoices"

func stampSchemaEnum(prop map[string]any, keys []string) map[string]any {
	next := cloneMapJSON(prop)
	if len(keys) == 0 {
		delete(next, "enum")
		next[noChoicesKeyword] = true
		return next
	}
	next["enum"] = slices.Clone(keys)
	return next
}

// withoutNoChoices serves the form, for which a Commit's own keyword means nothing.
func withoutNoChoices(schema any) {
	switch node := schema.(type) {
	case map[string]any:
		if node[noChoicesKeyword] == true {
			delete(node, noChoicesKeyword)
		}
		for _, sub := range node {
			withoutNoChoices(sub)
		}
	case []any:
		for _, sub := range node {
			withoutNoChoices(sub)
		}
	}
}

func stampUiEnumNames(node map[string]any, labels []string) map[string]any {
	next := cloneMapJSON(node)
	opts, _ := next["ui:options"].(map[string]any)
	if opts == nil {
		opts = map[string]any{}
	} else {
		opts = cloneMapJSON(opts)
	}
	if len(labels) == 0 {
		delete(opts, "enumNames")
	} else {
		names := make([]any, len(labels))
		for i, label := range labels {
			names[i] = label
		}
		opts["enumNames"] = names
	}
	next["ui:options"] = opts
	return next
}

func injectCatalogEnumOnProperty(schemaProperties, uiSchema map[string]any, property string, keys, labels []string) bool {
	prop, ok := schemaProperties[property].(map[string]any)
	if !ok {
		return false
	}
	propUi, _ := uiSchema[property].(map[string]any)
	if propUi == nil {
		propUi = map[string]any{}
	} else {
		propUi = cloneMapJSON(propUi)
	}

	// Dynamic map cell template (e.g. markProgress progress).
	if template, ok := prop["additionalProperties"].(map[string]any); ok {
		nextObj := cloneMapJSON(prop)
		nextObj["additionalProperties"] = stampSchemaEnum(template, keys)
		schemaProperties[property] = nextObj
		addUi, _ := propUi["additionalProperties"].(map[string]any)
		if addUi == nil {
			addUi = map[string]any{}
		}
		propUi["additionalProperties"] = stampUiEnumNames(addUi, labels)
		uiSchema[property] = propUi
		return true
	}

	schemaProperties[property] = stampSchemaEnum(prop, keys)
	uiSchema[property] = stampUiEnumNames(propUi, labels)
	return true
}

func injectEnumOnSchemaProperty(schemaProperties map[string]any, property string, ids []string) bool {
	if prop, ok := schemaProperties[property].(map[string]any); ok {
		schemaProperties[property] = stampSchemaEnum(prop, ids)
		return true
	}
	found := false
	for key, raw := range schemaProperties {
		arr, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if arr["type"] != "array" {
			continue
		}
		items, _ := arr["items"].(map[string]any)
		if items == nil {
			continue
		}
		itemProps, _ := items["properties"].(map[string]any)
		if itemProps == nil {
			continue
		}
		nested, ok := itemProps[property].(map[string]any)
		if !ok {
			continue
		}
		nextArr := cloneMapJSON(arr)
		nextItems := cloneMapJSON(items)
		nextProps := cloneMapJSON(itemProps)
		nextProps[property] = stampSchemaEnum(nested, ids)
		nextItems["properties"] = nextProps
		nextArr["items"] = nextItems
		schemaProperties[key] = nextArr
		found = true
	}
	return found
}

// Authored ui:field → sjsf ui:components (generic; not fixture Task ids).
var authoredFieldRegistry = map[string]struct {
	componentKey string
	slot         string
}{
	"mapTable":      {"mapTableField", "objectField"},
	"derivedLeaf":   {"derivedLeafField", "numberField"},
	"checkbox-only": {"checkboxOnlyField", "booleanField"},
}

func paintAuthoredFieldMarkers(uiNode map[string]any) map[string]any {
	next := cloneMapJSON(uiNode)
	if field, ok := next["ui:field"].(string); ok {
		if row, hit := authoredFieldRegistry[field]; hit {
			delete(next, "ui:field")
			existing, _ := next["ui:components"].(map[string]any)
			if existing == nil {
				existing = map[string]any{}
			} else {
				existing = cloneMapJSON(existing)
			}
			existing[row.slot] = row.componentKey
			next["ui:components"] = existing
		}
	}
	if additional, ok := next["additionalProperties"].(map[string]any); ok {
		painted := map[string]any{}
		for k, child := range additional {
			if childMap, ok := child.(map[string]any); ok {
				painted[k] = paintAuthoredFieldMarkers(childMap)
			} else {
				painted[k] = child
			}
		}
		next["additionalProperties"] = painted
	}
	opts, _ := next["ui:options"].(map[string]any)
	if opts == nil {
		opts = map[string]any{}
	} else {
		opts = cloneMapJSON(opts)
	}
	opts["expandable"] = false
	next["ui:options"] = opts
	return next
}

func sortedStringKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
