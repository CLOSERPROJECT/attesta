package admin

import (
	"net/url"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

const (
	englishNameMissingKey        = "admin_text_error_name_english"
	englishDescriptionMissingKey = "admin_taxonomy_error_description_english"
)

// textView shows a name and a description in one language, with a switch to the
// others.
type textView struct {
	// ID starts the ids of the fields.
	ID             string
	Locale         string
	HintKey        string
	Name           string
	NameRequired   bool
	Description    string
	HasDescription bool
	Typed          []typedText
}

// typedText is text in a language that is off screen and not saved yet. The
// form carries it along, so that changing language does not lose it.
type typedText struct{ Field, Value string }

type translations struct{ names, descriptions localized.Text }

// newTextView shows typed over saved. Without a chosen locale it is that of the
// reader, or English while no English name is saved.
func newTextView(id, chosen, reader string, saved, typed translations) textView {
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
	view := textView{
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

func postedTranslations(values url.Values) translations {
	return translations{names: postedText(values, "name"), descriptions: postedText(values, "description")}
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

func (typed translations) over(saved translations) translations {
	return translations{
		names:        saved.names.With(typed.names),
		descriptions: saved.descriptions.With(typed.descriptions),
	}
}

func unsavedText(field, shown string, typed, saved localized.Text) []typedText {
	var out []typedText
	for _, locale := range page.Languages {
		if v, ok := typed[locale]; ok && locale != shown && v != saved[locale] {
			out = append(out, typedText{field + "_" + locale, v})
		}
	}
	return out
}
