package main

import (
	"maps"
	"net/url"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
)

// AdminTypedText is text in a language that is off screen and not saved yet. The
// form carries it along, so that changing language does not lose it.
type AdminTypedText struct{ Field, Value string }

// postedText reads the field_<locale> inputs. A language that was not on screen is
// missing, so that saving does not undo what somebody else wrote in it.
func postedText(values url.Values, field string) localized.Text {
	text := localized.Text{}
	for _, locale := range supportedLocales {
		if name := field + "_" + locale; values.Has(name) {
			text[locale] = strings.TrimSpace(values.Get(name))
		}
	}
	return text
}

func typedOver(saved, typed localized.Text) localized.Text {
	text := localized.Text{}
	maps.Copy(text, saved)
	maps.Copy(text, typed)
	return text
}

func unsavedText(field, shown string, typed, saved localized.Text) []AdminTypedText {
	var out []AdminTypedText
	for _, locale := range supportedLocales {
		if v, ok := typed[locale]; ok && locale != shown && v != saved[locale] {
			out = append(out, AdminTypedText{field + "_" + locale, v})
		}
	}
	return out
}
