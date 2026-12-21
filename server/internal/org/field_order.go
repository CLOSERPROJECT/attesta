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
	if stamped := stampSchemaOrder(child(task, "schema"), ui); stamped != nil {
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

	if items := child(schema, "items"); items != nil {
		stampChild("items", items)
	}
	if template := child(schema, "additionalProperties"); template != nil {
		stampChild("additionalProperties", template)
	}

	props := mappingContent(child(schema, "properties"))
	if props == nil || len(props.Content) == 0 {
		return ui
	}
	var order []string
	for i := 0; i+1 < len(props.Content); i += 2 {
		order = append(order, props.Content[i].Value)
		stampChild(props.Content[i].Value, props.Content[i+1])
	}

	opts, isMap := ui[uiOptionsKey].(map[string]any)
	if (!isMap && ui[uiOptionsKey] != nil) || opts[orderKey] != nil {
		return ui
	}
	order = placeDependentFields(order, child(schema, "dependencies"))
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

// placeDependentFields puts the properties a dependency reveals right after the
// property that reveals them.
func placeDependentFields(order []string, dependencies *yaml.Node) []string {
	deps := mappingContent(dependencies)
	if deps == nil {
		return order
	}
	for i := 0; i+1 < len(deps.Content); i += 2 {
		at := slices.Index(order, deps.Content[i].Value)
		if at < 0 {
			continue
		}
		dependency := deps.Content[i+1]
		branches := []*yaml.Node{dependency}
		if oneOf := child(dependency, "oneOf"); oneOf != nil {
			branches = append(branches, oneOf.Content...)
		}
		for _, branch := range branches {
			props := mappingContent(child(branch, "properties"))
			if props == nil {
				continue
			}
			for j := 0; j+1 < len(props.Content); j += 2 {
				if name := props.Content[j].Value; !slices.Contains(order, name) {
					at++
					order = slices.Insert(order, at, name)
				}
			}
		}
	}
	return order
}
