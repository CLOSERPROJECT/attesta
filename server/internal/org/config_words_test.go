package org

import (
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"

	"gopkg.in/yaml.v3"
)

// Waste operations, hazard properties and a media type are what people in the trade read.
var realCodeRE = regexp.MustCompile(`^((R|D|HP)[0-9]+|rc-wrp\+jwt)$`)

// looksLikeCode tells a value stored for programs from a word written for people: it starts
// lower case, holds "_" or has no lower case letter.
func looksLikeCode(s string) bool {
	if realCodeRE.MatchString(s) || strings.IndexFunc(s, unicode.IsLetter) < 0 {
		return false
	}
	return unicode.IsLower([]rune(s)[0]) || strings.Contains(s, "_") || s == strings.ToUpper(s)
}

// choiceFields lists the form fields of a Config, those inside objects and lists included.
func choiceFields(fields []formField) []formField {
	out := fields
	for _, field := range fields {
		scope := scopeInside([]formField{field})
		if len(scope.fields) > 0 {
			out = append(out, choiceFields(scope.fields)...)
		}
	}
	return out
}

func fieldChoices(field formField) []string {
	var out []string
	items, _ := field.schema["items"].(map[string]any)
	for _, node := range []map[string]any{field.schema, items} {
		codes, _ := node["enum"].([]any)
		for _, code := range codes {
			out = append(out, plainText(code))
		}
	}
	return out
}

func TestEmbeddedChoicesHaveLabels(t *testing.T) {
	set, err := EmbeddedConfigSet()
	if err != nil {
		t.Fatal(err)
	}
	for _, cfg := range set.Configs {
		missing := map[string]bool{}
		for _, field := range choiceFields(configFormFields(cfg)) {
			for _, code := range fieldChoices(field) {
				at := field.name + " " + code
				if looksLikeCode(code) && field.choiceLabel(code) == "" && !missing[at] {
					missing[at] = true
					t.Errorf("%s: the choice %q of %s has no label", cfg.Stream.Key, code, field.name)
				}
			}
		}
	}
}

// cutValues lists what follows a comma in an unquoted value of a flow mapping: YAML ends the value
// at the comma and reads the rest as a key without a value.
func cutValues(node *yaml.Node) []string {
	var out []string
	if node.Kind == yaml.MappingNode && node.Style&yaml.FlowStyle != 0 {
		for i := 0; i+1 < len(node.Content); i += 2 {
			key, value := node.Content[i], node.Content[i+1]
			if value.Kind == yaml.ScalarNode && value.Tag == "!!null" && value.Value == "" {
				out = append(out, fmt.Sprintf("line %d: %q", key.Line, key.Value))
			}
		}
	}
	for _, child := range node.Content {
		out = append(out, cutValues(child)...)
	}
	return out
}

func TestCutValues(t *testing.T) {
	var node yaml.Node
	if err := yaml.Unmarshal([]byte("a: {title: Material, component, unit: null, note: \"one, two\"}\nb:\nc: {d: [{title: Losses (kg, wet)}]}"), &node); err != nil {
		t.Fatal(err)
	}
	if got, want := cutValues(&node), []string{`line 1: "component"`, `line 3: "wet)"`}; !slices.Equal(got, want) {
		t.Fatalf("cut values %q, want %q", got, want)
	}
}

func TestEmbeddedValuesAreNotCutAtAComma(t *testing.T) {
	err := fs.WalkDir(embeddedFixtures, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".yaml") {
			return err
		}
		raw, err := embeddedFixtures.ReadFile(path)
		if err != nil {
			return err
		}
		var node yaml.Node
		if err := yaml.Unmarshal(raw, &node); err != nil {
			return err
		}
		for _, cut := range cutValues(&node) {
			t.Errorf("%s: a value is cut before %s; put it in quotes", path, cut)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The form numbers the rows of a list with the title of its items ("Load 1"), and falls back to
// the title of the whole list ("Loads 1"). Files are shown without such titles.
func TestEmbeddedListsNameTheirItems(t *testing.T) {
	set, err := EmbeddedConfigSet()
	if err != nil {
		t.Fatal(err)
	}
	for _, cfg := range set.Configs {
		for _, field := range choiceFields(configFormFields(cfg)) {
			items, isList := field.schema["items"].(map[string]any)
			if !isList || items["format"] == "file" {
				continue
			}
			if title, _ := items["title"].(string); title == "" {
				t.Errorf("%s: the items of %s have no title", cfg.Stream.Key, field.name)
			}
		}
	}
}

// The words of a Passport are those of the demo data, so the codes of its Config must not be
// among them, and two lines must not read alike.
func TestEmbeddedDemoPassportsReadAsWords(t *testing.T) {
	set, dpps, _ := seedEmbeddedChainsWithFiles(t)
	wordsRE := regexp.MustCompile(`[^\s,·()]+`)
	for _, cfg := range set.Configs {
		if cfg.DPP == nil {
			continue
		}
		codes := map[string]bool{}
		for _, field := range choiceFields(configFormFields(cfg)) {
			for _, code := range append(fieldChoices(field), field.codes...) {
				if looksLikeCode(code) && field.choiceLabel(code) != code {
					codes[code] = true
				}
			}
		}
		for name := range cfg.Catalogs {
			keys, labels, err := resolveEnumCatalog(name, cfg.Catalogs)
			if err != nil {
				continue // not a list of choices
			}
			for i, key := range keys {
				if looksLikeCode(key) && labels[i] != key {
					codes[key] = true
				}
			}
		}
		page, err := dpps.List(t.Context(), PassportQuery{Sources: []PassportSource{{Org: cfg.Org, Stream: cfg.Stream.Key}}, Limit: maxPassportPageLimit})
		if err != nil {
			t.Fatal(err)
		}
		reported := map[string]bool{}
		report := func(format string, args ...any) {
			if message := fmt.Sprintf(format, args...); !reported[message] {
				reported[message] = true
				t.Errorf("%s: %s", cfg.Stream.Key, message)
			}
		}
		for _, passport := range page.Items {
			lines := map[string]bool{}
			for _, fact := range passport.Facts {
				line := joinGroup(fact.Group, fact.Label)
				if lines[line] {
					report("two facts are called %q", line)
				}
				lines[line] = true
				// A label may use a word that is also a code, so only a label that is nothing else counts.
				for _, word := range append(wordsRE.FindAllString(plainText(fact.Value), -1), fact.Label) {
					if codes[word] {
						report("the fact %q shows the code %q", fact.Label, word)
					}
				}
			}
		}
	}
}
