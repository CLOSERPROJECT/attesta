package org

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"unicode"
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

// YAML ends an unquoted title of a flow mapping at its first comma.
func TestEmbeddedTitlesCloseTheirBrackets(t *testing.T) {
	set, err := EmbeddedConfigSet()
	if err != nil {
		t.Fatal(err)
	}
	for _, cfg := range set.Configs {
		for _, field := range choiceFields(configFormFields(cfg)) {
			title, _ := field.schema["title"].(string)
			if strings.Count(title, "(") != strings.Count(title, ")") {
				t.Errorf("%s: the title of %s is cut: %q", cfg.Stream.Key, field.name, title)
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
