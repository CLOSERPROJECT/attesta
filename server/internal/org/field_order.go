package org

import (
	"cmp"
	"slices"

	"gopkg.in/yaml.v3"
)

const (
	uiOptionsKey = "ui:options"
	orderKey     = "order"
	// orderRest is where sjsf renders the properties an order does not list; it
	// refuses to render an order that omits one without it.
	orderRest = "*"
)

// stampFieldOrder records the authored property order in the Task's uiSchema.
// Decoding into maps loses it, so it has to be read from the YAML nodes. An
// authored order wins.
func stampFieldOrder(task *yaml.Node, payload map[string]any) {
	ui, _ := payload["uiSchema"].(map[string]any)
	if stamped := stampSchemaOrder(yamlValue(task, "schema"), ui); stamped != nil {
		payload["uiSchema"] = stamped
	}
}

// stampSchemaOrder returns ui, created when a stamp needs it, and nil when
// there is neither.
func stampSchemaOrder(schema *yaml.Node, ui map[string]any) map[string]any {
	set := func(key string, value any) {
		if ui == nil {
			ui = map[string]any{}
		}
		ui[key] = value
	}
	stampChild := func(key string, node *yaml.Node) {
		childUi, isMap := ui[key].(map[string]any)
		if !isMap && ui[key] != nil {
			return
		}
		if stamped := stampSchemaOrder(node, childUi); stamped != nil {
			set(key, stamped)
		}
	}

	if items := yamlValue(schema, "items"); items != nil {
		stampChild("items", items)
	}
	if template := yamlValue(schema, "additionalProperties"); template != nil {
		stampChild("additionalProperties", template)
	}

	var order []string
	for _, field := range schemaFields(schema) {
		if !slices.Contains(order, field.key) {
			order = append(order, field.key)
		}
		stampChild(field.key, field.value)
	}
	// A field a dependency reveals goes right after the one that reveals it.
	for _, dependency := range yamlEntries(yamlValue(schema, "dependencies")) {
		at := slices.Index(order, dependency.key)
		if at < 0 {
			continue
		}
		for _, field := range schemaFields(dependency.value) {
			if !slices.Contains(order, field.key) {
				at++
				order = slices.Insert(order, at, field.key)
			}
			stampChild(field.key, field.value)
		}
	}
	if len(order) == 0 {
		return ui
	}

	opts, isMap := ui[uiOptionsKey].(map[string]any)
	if (!isMap && ui[uiOptionsKey] != nil) || opts[orderKey] != nil {
		return ui
	}
	stamped := make([]any, 0, len(order)+1)
	for _, name := range order {
		stamped = append(stamped, name)
	}
	if opts == nil {
		opts = map[string]any{}
	}
	opts[orderKey] = append(stamped, orderRest)
	set(uiOptionsKey, opts)
	return ui
}

// schemaFields lists the properties schema declares, its own before those its
// combinators and conditionals add. A name can repeat.
func schemaFields(schema *yaml.Node) []yamlEntry {
	fields := yamlEntries(yamlValue(schema, "properties"))
	for _, key := range []string{"allOf", "anyOf", "oneOf"} {
		if branches := yamlResolve(yamlValue(schema, key)); branches != nil {
			for _, branch := range branches.Content {
				fields = append(fields, schemaFields(branch)...)
			}
		}
	}
	for _, key := range []string{"then", "else"} {
		if branch := yamlValue(schema, key); branch != nil {
			fields = append(fields, schemaFields(branch)...)
		}
	}
	return fields
}

type yamlEntry struct {
	key   string
	value *yaml.Node
}

func yamlResolve(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

// yamlEntries reads a mapping as it decodes: aliases followed and `<<` merges
// expanded where they are written. A key written out wins over a merged one, and
// an earlier merge source over a later one.
func yamlEntries(n *yaml.Node) []yamlEntry {
	m := mappingContent(yamlResolve(n))
	if m == nil {
		return nil
	}
	isMerge := func(key *yaml.Node) bool { return key.Tag == "!!merge" }
	seen := map[string]bool{}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if !isMerge(m.Content[i]) {
			seen[m.Content[i].Value] = true
		}
	}
	var out []yamlEntry
	for i := 0; i+1 < len(m.Content); i += 2 {
		key, value := m.Content[i], m.Content[i+1]
		if !isMerge(key) {
			out = append(out, yamlEntry{key.Value, value})
			continue
		}
		sources := []*yaml.Node{value}
		if list := yamlResolve(value); list != nil && list.Kind == yaml.SequenceNode {
			sources = list.Content
		}
		for _, source := range sources {
			for _, merged := range yamlEntries(source) {
				if !seen[merged.key] {
					seen[merged.key] = true
					out = append(out, merged)
				}
			}
		}
	}
	return out
}

func yamlValue(mapping *yaml.Node, key string) *yaml.Node {
	for _, entry := range yamlEntries(mapping) {
		if entry.key == key {
			return entry.value
		}
	}
	return nil
}

// sortByFieldOrder sorts names like the Task form shows them. Names the order
// does not list keep their relative position.
func sortByFieldOrder(names []string, payload map[string]any) {
	ui, _ := payload["uiSchema"].(map[string]any)
	opts, _ := ui[uiOptionsKey].(map[string]any)
	order, _ := opts[orderKey].([]any)
	rank := func(name string) int {
		if at := slices.Index(order, any(name)); at >= 0 {
			return at
		}
		if at := slices.Index(order, any(orderRest)); at >= 0 {
			return at
		}
		return len(order)
	}
	slices.SortStableFunc(names, func(a, b string) int { return cmp.Compare(rank(a), rank(b)) })
}
