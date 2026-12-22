package org

// compileFileShape turns the File fields of a compiled form, still in their authored shape,
// into the value the client holds (ADR-0027), and puts the upload control on them.
func compileFileShape(shape *fileShape, schema, ui map[string]any, maxBytes int64) {
	props, _ := schema["properties"].(map[string]any)
	for name, child := range shape.props {
		node, _ := props[name].(map[string]any)
		childUi := childUiNode(ui, name)
		switch {
		case child.field != nil:
			props[name] = fileValueSchema(node, child.field.Many)
			putFileUpload(childUi, *child.field, maxBytes)
		case child.items != nil:
			items, _ := node["items"].(map[string]any)
			compileFileShape(child.items, items, childUiNode(childUi, "items"), maxBytes)
		default:
			compileFileShape(child, node, childUi, maxBytes)
		}
	}
}

func fileValueSchema(authored map[string]any, many bool) map[string]any {
	text := map[string]any{"type": "string"}
	value := map[string]any{
		"type":     "object",
		"required": []any{fileIDKey},
		"properties": map[string]any{
			fileIDKey: text, "name": text, "type": text, "sha256": text,
			"size": map[string]any{"type": "integer"},
		},
	}
	out := cloneFacts(authored)
	delete(out, "format")
	delete(out, "accept")
	if many {
		out["items"] = value
	} else {
		for key, v := range value {
			out[key] = v
		}
	}
	// The form library fills a required object with {} and a list up to minItems with {},
	// so an untouched field would report a missing fileId, or send one. It invents nothing
	// for a branch that is a bare true, and a branch that is true changes no validation.
	out["anyOf"] = []any{true}
	return out
}

func putFileUpload(node map[string]any, field fileField, maxBytes int64) {
	upload := map[string]any{"field": field.Path, "many": field.Many}
	if len(field.Accept) > 0 {
		upload["accept"] = field.Accept
	}
	if field.Many && field.Max > 0 {
		upload["max"] = field.Max
	}
	if maxBytes > 0 {
		upload["maxBytes"] = maxBytes
	}
	childUiNode(node, "ui:options")["fileUpload"] = upload
	// The slot is the one of an anyOf schema, see fileValueSchema.
	childUiNode(node, "ui:components")["anyOfField"] = "fileUploadField"
}

// fitFileValues gives every File field of v the shape its form expects: JSONata turns a list
// of one file into that file, and an untouched field must be missing, not empty.
func fitFileValues(shape *fileShape, v any) any {
	list, isList := v.([]any)
	switch {
	case shape.field != nil && shape.field.Many:
		if !isList && v != nil {
			return []any{v}
		}
		if len(list) == 0 {
			return nil
		}
		return list
	case shape.field != nil:
		if !isList {
			return v
		}
		if len(list) == 0 {
			return nil
		}
		return list[0]
	case shape.items != nil:
		if !isList && v != nil {
			list = []any{v}
		}
		rows := make([]any, len(list))
		for i, row := range list {
			rows[i] = fitFileValues(shape.items, row)
		}
		return rows
	}
	facts, ok := v.(map[string]any)
	if !ok {
		return v
	}
	out := cloneFacts(facts)
	for name, child := range shape.props {
		if _, present := out[name]; !present {
			continue
		}
		if out[name] = fitFileValues(child, out[name]); out[name] == nil {
			delete(out, name)
		}
	}
	return out
}
