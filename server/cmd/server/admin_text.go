package main

import (
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

// AdminTextView shows a name and a description in one language, with a switch to the
// others.
type AdminTextView struct {
	// ID starts the ids of the fields.
	ID             string
	Locale         string
	HintKey        string
	Name           string
	NameRequired   bool
	Description    string
	HasDescription bool
	Typed          []AdminTypedText
}

// AdminTypedText is text in a language that is off screen and not saved yet. The
// form carries it along, so that changing language does not lose it.
type AdminTypedText struct{ Field, Value string }

type adminText struct{ names, descriptions localized.Text }

// adminTextView shows typed over saved. Without a chosen locale it is that of the
// reader, or English while no English name is saved.
func adminTextView(id, chosen, reader string, saved, typed adminText) AdminTextView {
	isNew := saved.names[localized.Primary] == ""
	locale := chosen
	switch {
	case locale != "":
	case isNew:
		locale = localized.Primary
	default:
		locale = reader
	}
	text := typed.over(saved)
	view := AdminTextView{
		ID:             id,
		Locale:         locale,
		Name:           text.names[locale],
		NameRequired:   locale == localized.Primary,
		Description:    text.descriptions[locale],
		HasDescription: true,
		Typed: append(unsavedText("name", locale, typed.names, saved.names),
			unsavedText("description", locale, typed.descriptions, saved.descriptions)...),
	}
	switch {
	case !view.NameRequired:
		view.HintKey = "admin_text_hint_translation"
	case isNew:
		view.HintKey = "admin_text_hint_english"
	}
	return view
}

// chosenLanguage is raw, or nothing when the site does not speak it.
func chosenLanguage(raw string) string {
	raw = strings.TrimSpace(raw)
	if !slices.Contains(page.Languages, raw) {
		return ""
	}
	return raw
}

func postedAdminText(values url.Values) adminText {
	return adminText{names: postedText(values, "name"), descriptions: postedText(values, "description")}
}

// postedText reads the field_<locale> inputs. A language that was not on screen is
// missing, so that saving does not undo what somebody else wrote in it.
func postedText(values url.Values, field string) localized.Text {
	text := localized.Text{}
	for _, locale := range page.Languages {
		if name := field + "_" + locale; values.Has(name) {
			text[locale] = strings.TrimSpace(values.Get(name))
		}
	}
	return text
}

func (typed adminText) over(saved adminText) adminText {
	return adminText{
		names:        typedOver(saved.names, typed.names),
		descriptions: typedOver(saved.descriptions, typed.descriptions),
	}
}

func typedOver(saved, typed localized.Text) localized.Text {
	text := localized.Text{}
	maps.Copy(text, saved)
	maps.Copy(text, typed)
	return text
}

func unsavedText(field, shown string, typed, saved localized.Text) []AdminTypedText {
	var out []AdminTypedText
	for _, locale := range page.Languages {
		if v, ok := typed[locale]; ok && locale != shown && v != saved[locale] {
			out = append(out, AdminTypedText{field + "_" + locale, v})
		}
	}
	return out
}
