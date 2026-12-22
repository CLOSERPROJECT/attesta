package page

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"path"
	"strings"
	"time"
)

// Same inlang envelope as app/messages; not a message.
const catalogSchemaKey = "$schema"

// catalog holds the messages of one language by key.
type catalog map[string]string
type catalogs map[string]catalog

// T returns the message for key with {name} placeholders replaced by the
// name/value pairs in args. A missing key returns the key so gaps are visible
// on the page instead of blank.
func (c catalog) T(key string, args ...any) string {
	msg, ok := c[key]
	if !ok {
		return key
	}
	for i := 0; i+1 < len(args); i += 2 {
		msg = strings.ReplaceAll(msg, "{"+fmt.Sprint(args[i])+"}", fmt.Sprint(args[i+1]))
	}
	return msg
}

// Message is one piece of user-facing copy: a catalog key with named args, or
// literal Text for content we do not own (user input, taxonomy names, errors).
type Message struct {
	Key  string
	Args []any
	Text string
}

func Say(key string, args ...any) Message {
	return Message{Key: key, Args: args}
}

// Count picks the _one or _other form of key, and puts count in it.
func Count(key string, count int, args ...any) Message {
	form := "_other"
	if count == 1 {
		form = "_one"
	}
	return Say(key+form, append(args, "count", count)...)
}

func Literal(text string) Message {
	return Message{Text: text}
}

func (m Message) IsZero() bool {
	return m.Key == "" && strings.TrimSpace(m.Text) == ""
}

func (c catalog) Message(m Message) string {
	if m.Key != "" {
		return c.T(m.Key, m.Args...)
	}
	return m.Text
}

// ShortDay prints a plant day as "16 Dec" / "16 dic". The year is left out: rows are
// recent, and the caller keeps the ISO day in a title. Input that is not YYYY-MM-DD is
// returned unchanged.
func (c catalog) ShortDay(day string) string {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return c.T("date_day_short", "day", t.Day(), "month", c.T(fmt.Sprintf("date_month_short_%d", int(t.Month()))))
}

func (c catalog) Has(key string) bool {
	_, ok := c[key]
	return ok
}

func loadCatalogs(files fs.FS, dir string) (catalogs, error) {
	cats := make(catalogs, len(Languages))
	for _, locale := range Languages {
		name := path.Join(dir, locale+".json")
		raw, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, fmt.Errorf("read catalog %s: %w", name, err)
		}
		var entries map[string]string
		if err := json.Unmarshal(raw, &entries); err != nil {
			return nil, fmt.Errorf("parse catalog %s: %w", name, err)
		}
		delete(entries, catalogSchemaKey)
		cats[locale] = catalog(entries)
	}
	return cats, nil
}

// bindLanguage gives tmpl the functions that depend on the language.
func bindLanguage(tmpl *template.Template, cat catalog, locale string) {
	tmpl.Funcs(template.FuncMap{
		"t":        cat.T,
		"tm":       cat.Message,
		"shortDay": cat.ShortDay,
		"lang":     func() string { return locale },
		"locales":  languageOptions,
		"localeIcon": func() string {
			return languageIcon(locale)
		},
		"render": func(name string, data any) (template.HTML, error) {
			return renderTemplate(tmpl, name, data)
		},
	})
}
