package org

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const (
	fileFormat = "file"
	// fileIDKey marks a map as a file reference. Only the server writes one into facts,
	// so opening a file may trust every map that carries it.
	fileIDKey = "fileId"
)

// fileField is one File field of a Task form (ADR-0027).
type fileField struct {
	// Path names the field without list positions: "photo", "site.photo", "panels[].reports".
	// Every row of a list shares it, and so do the files of a Many field.
	Path  string
	Title string
	// Untitled fields have the name of the property as Title.
	Untitled bool
	// Accept holds MIME types and "type/*" patterns; empty accepts every type.
	Accept []string
	Many   bool
	Min    int
	// Max 0 is no limit.
	Max int
}

func (f fileField) accepts(mimeType string) bool {
	if len(f.Accept) == 0 {
		return true
	}
	major, _, _ := strings.Cut(mimeType, "/")
	return slices.Contains(f.Accept, mimeType) || slices.Contains(f.Accept, major+"/*")
}

// fileShape is the part of a form schema that leads to its File fields: an object (props), a
// list of objects (items) or a field. The root is an object, empty when the Task has none.
type fileShape struct {
	props    map[string]*fileShape
	items    *fileShape
	field    *fileField
	required bool
}

func (s *fileShape) find(path string) (fileField, bool) {
	if s == nil {
		return fileField{}, false
	}
	if s.field != nil {
		return *s.field, s.field.Path == path
	}
	if s.items != nil {
		return s.items.find(path)
	}
	for _, child := range s.props {
		if f, ok := child.find(path); ok {
			return f, true
		}
	}
	return fileField{}, false
}

// pathInRow returns the path of a File field inside list items, or "".
func (s *fileShape) pathInRow() string {
	if s.field != nil {
		if strings.Contains(s.field.Path, "[]") {
			return s.field.Path
		}
		return ""
	}
	if s.items != nil {
		return s.items.pathInRow()
	}
	for _, name := range sortedKeys(s.props) {
		if path := s.props[name].pathInRow(); path != "" {
			return path
		}
	}
	return ""
}

// taskFileShape fails when the schema declares a file where an upload could not be tied to
// one field, or where the Commit would drop it from the facts.
func taskFileShape(task map[string]any) (*fileShape, error) {
	schema, _ := task["schema"].(map[string]any)
	shape, err := fileObject(schema, "schema", "")
	if err != nil {
		return nil, err
	}
	if shape == nil {
		return &fileShape{}, nil
	}
	if needsRowProjection(task) {
		return nil, fmt.Errorf("schema: a Task with dynamicProperties cannot have file fields")
	}
	if derived, _ := task["derived"].(map[string]any); len(derived) > 0 {
		// Each new derived value replaces the value of the whole form. That builds the rows of a
		// list again, and an upload still running in one of them is lost.
		if path := shape.pathInRow(); path != "" {
			return nil, fmt.Errorf("schema: a Task with derived cannot have a file field inside list items (%s)", path)
		}
	}
	for _, name := range sortedKeys(shape.props) {
		if kept := stripNonFactFields(task, map[string]any{name: true}); len(kept) == 0 {
			return nil, fmt.Errorf("schema.properties.%s: a file field must be submitted, and this property is left out of the facts", name)
		}
	}
	return shape, nil
}

func validateTaskFileFields(cfg OrgConfig) error {
	for _, jobID := range cfg.Jobs.Keys {
		job, ok := AsJob(cfg.Jobs.Values[jobID])
		if !ok {
			continue
		}
		for i, t := range job.Tasks {
			if _, err := taskFileShape(t); err != nil {
				return fmt.Errorf("jobs.%s.tasks[%d] %q: %w", jobID, i, t.ID(), err)
			}
		}
	}
	return nil
}

// fileObject returns nil when nothing below schema is a file.
func fileObject(schema map[string]any, at, path string) (*fileShape, error) {
	if err := refuseFileKeywords(schema, at, "properties"); err != nil {
		return nil, err
	}
	required := schemaStringList(schema["required"])
	props, _ := schema["properties"].(map[string]any)
	var out *fileShape
	for _, name := range sortedKeys(props) {
		node, ok := props[name].(map[string]any)
		if !ok {
			continue
		}
		nodeAt := at + ".properties." + name
		if name == fileIDKey {
			return nil, fmt.Errorf("%s: %s is reserved for file references", nodeAt, fileIDKey)
		}
		child, err := fileProperty(node, nodeAt, name, joinPath(path, name))
		if err != nil {
			return nil, err
		}
		if child == nil {
			continue
		}
		if strings.ContainsAny(name, ".[]") {
			return nil, fmt.Errorf("%s: the name of a file field, or of a property that holds one, cannot contain a dot or brackets", nodeAt)
		}
		child.required = slices.Contains(required, name)
		if out == nil {
			out = &fileShape{props: map[string]*fileShape{}}
		}
		out.props[name] = child
	}
	return out, nil
}

func fileProperty(node map[string]any, at, name, path string) (*fileShape, error) {
	title, _ := node["title"].(string)
	title = strings.TrimSpace(title)
	untitled := title == ""
	if untitled {
		title = name
	}
	if node["format"] == fileFormat {
		accept, err := fileLeaf(node, at)
		if err != nil {
			return nil, err
		}
		return &fileShape{field: &fileField{Path: path, Title: title, Untitled: untitled, Accept: accept, Min: 1, Max: 1}}, nil
	}
	if _, isObject := node["properties"].(map[string]any); isObject {
		return fileObject(node, at, path)
	}
	items, isList := node["items"].(map[string]any)
	if !isList || node["type"] != "array" {
		return nil, refuseFileKeywords(node, at)
	}
	if err := refuseFileKeywords(node, at, "items"); err != nil {
		return nil, err
	}
	if items["format"] == fileFormat {
		accept, err := fileLeaf(items, at+".items")
		if err != nil {
			return nil, err
		}
		field := &fileField{Path: path, Title: title, Untitled: untitled, Accept: accept, Many: true}
		if field.Min, field.Max, err = fileCounts(node, at); err != nil {
			return nil, err
		}
		return &fileShape{field: field}, nil
	}
	row, err := fileObject(items, at+".items", path+"[]")
	if err != nil || row == nil {
		return nil, err
	}
	return &fileShape{items: row}, nil
}

var acceptEntryRE = regexp.MustCompile(`^[a-z]+/(\*|[a-z0-9][a-z0-9.+-]*)$`)

func fileLeaf(node map[string]any, at string) (accept []string, err error) {
	if node["type"] != "string" {
		return nil, fmt.Errorf("%s: format: file needs type: string; for several files use type: array with file items", at)
	}
	rest := cloneFacts(node)
	delete(rest, "format")
	delete(rest, "accept")
	if err := refuseFileKeywords(rest, at); err != nil {
		return nil, err
	}
	raw, present := node["accept"]
	if !present {
		return nil, nil
	}
	list, _ := raw.([]any)
	if len(list) == 0 {
		return nil, fmt.Errorf("%s.accept: must be a list of MIME types; leave it out to accept every type", at)
	}
	for i, item := range list {
		entry, _ := item.(string)
		if !acceptEntryRE.MatchString(entry) {
			return nil, fmt.Errorf("%s.accept[%d]: %v is not a MIME type such as application/pdf, or image/*", at, i, item)
		}
		if !strings.HasSuffix(entry, "/*") && !reportedTypes[entry] {
			return nil, fmt.Errorf("%s.accept[%d]: the server never reports %s for a file, so no file would match; name a type it knows, or use type/*", at, i, entry)
		}
		accept = append(accept, entry)
	}
	return accept, nil
}

func fileCounts(node map[string]any, at string) (minItems, maxItems int, err error) {
	if raw, present := node["minItems"]; present {
		n, ok := intFromAny(raw)
		if !ok || n < 0 {
			return 0, 0, fmt.Errorf("%s.minItems: must be a whole number, 0 or more", at)
		}
		minItems = n
	}
	if raw, present := node["maxItems"]; present {
		n, ok := intFromAny(raw)
		if !ok || n < 1 || n < minItems {
			return 0, 0, fmt.Errorf("%s.maxItems: must be a whole number, 1 or more and not below minItems", at)
		}
		maxItems = n
	}
	return minItems, maxItems, nil
}

// schemaNameMaps are the keywords whose value maps names, not keywords, to schemas.
var schemaNameMaps = []string{"properties", "patternProperties", "dependencies", "dependentSchemas", "$defs", "definitions"}

// schemaDataKeywords hold values of the form, which may well have a key called format.
var schemaDataKeywords = []string{"default", "const", "enum", "examples"}

// refuseFileKeywords fails on a file anywhere in schema, except under the keywords the
// caller reads itself. A branch or a map of unknown keys has no fixed path to tie an upload to.
func refuseFileKeywords(schema map[string]any, at string, except ...string) error {
	if schema["format"] == fileFormat {
		return fmt.Errorf("%s: a file field must be a property of the form, of a nested object or of a list item", at)
	}
	if _, present := schema["accept"]; present {
		return fmt.Errorf("%s.accept: accept belongs beside format: file", at)
	}
	for _, key := range sortedKeys(schema) {
		if slices.Contains(except, key) || slices.Contains(schemaDataKeywords, key) {
			continue
		}
		keyAt := at + "." + key
		switch v := schema[key].(type) {
		case map[string]any:
			if !slices.Contains(schemaNameMaps, key) {
				if err := refuseFileKeywords(v, keyAt); err != nil {
					return err
				}
				continue
			}
			for _, name := range sortedKeys(v) {
				if sub, ok := v[name].(map[string]any); ok {
					if err := refuseFileKeywords(sub, keyAt+"."+name); err != nil {
						return err
					}
				}
			}
		case []any:
			for i, item := range v {
				if sub, ok := item.(map[string]any); ok {
					if err := refuseFileKeywords(sub, fmt.Sprintf("%s[%d]", keyAt, i)); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}
