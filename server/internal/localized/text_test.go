package localized

import (
	"maps"
	"testing"
)

func TestTextIn(t *testing.T) {
	cases := []struct {
		name   string
		text   Text
		locale string
		want   string
	}{
		{"asked locale", Text{"en": "Glass", "it": "Vetro"}, "it", "Vetro"},
		{"English when the locale is missing", Text{"en": "Glass", "de": "Glas"}, "it", "Glass"},
		{"English when the locale is empty", Text{"en": "Glass", "it": ""}, "it", "Glass"},
		{"first locale with text when English is missing", Text{"fr": "Verre", "de": "Glas", "cs": ""}, "it", "Glas"},
		{"no text", nil, "it", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.text.In(tc.locale); got != tc.want {
				t.Errorf("In(%q) = %q, want %q", tc.locale, got, tc.want)
			}
		})
	}
}

func TestTextWith(t *testing.T) {
	saved := Text{"en": "Glass", "it": "Vetro"}
	if got := saved.With(Text{"it": "", "de": "Glas"}); !maps.Equal(got, Text{"en": "Glass", "it": "", "de": "Glas"}) {
		t.Errorf("With() = %v", got)
	}
	if !maps.Equal(saved, Text{"en": "Glass", "it": "Vetro"}) {
		t.Error("With changed its receiver")
	}
	if got := Text(nil).With(nil); got == nil || len(got) != 0 {
		t.Errorf("With() of nothing = %v, want an empty text", got)
	}
}

func TestTextClean(t *testing.T) {
	dirty := Text{"en": "  Glass ", "it": " \n"}
	if got := dirty.Clean(); !maps.Equal(got, Text{"en": "Glass"}) {
		t.Errorf("Clean() = %v", got)
	}
	if dirty["en"] != "  Glass " {
		t.Error("Clean changed its receiver")
	}
	if got := Text(nil).Clean(); got == nil || len(got) != 0 {
		t.Errorf("Clean() of nil = %v, want an empty text", got)
	}
}
