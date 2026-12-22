package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestCatalogLookup(t *testing.T) {
	c := Catalog{"hello": "Ciao {name}, {name}!"}
	if got := c.T("hello", "name", "Ada"); got != "Ciao Ada, Ada!" {
		t.Fatalf("T = %q", got)
	}
	if got := c.T("nope"); got != "nope" {
		t.Fatalf("missing key = %q, want the key", got)
	}
}

func TestLocaleFromRequestNilRequest(t *testing.T) {
	if got := localeFromRequest(nil); got != defaultLocale {
		t.Fatalf("nil request locale = %q, want %q", got, defaultLocale)
	}
}

func TestLoadCatalogsErrors(t *testing.T) {
	dir := t.TempDir()
	_, err := loadCatalogs(os.DirFS(dir), ".")
	if err == nil {
		t.Fatal("expected error for missing catalog files")
	}
	if err := os.WriteFile(filepath.Join(dir, "it.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "en.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = loadCatalogs(os.DirFS(dir), ".")
	if err == nil {
		t.Fatal("expected parse error for invalid it.json")
	}
}

func TestChromeLocaleKeysByConvention(t *testing.T) {
	for _, code := range supportedLocales {
		for _, row := range chromeLocales(code) {
			if row.Code != code {
				continue
			}
			if row.LabelKey != chromeLocaleLabelKey(code) {
				t.Fatalf("LabelKey = %q, want %q", row.LabelKey, chromeLocaleLabelKey(code))
			}
			if row.Icon != chromeLocaleIcon(code) {
				t.Fatalf("Icon = %q, want %q", row.Icon, chromeLocaleIcon(code))
			}
		}
	}
}

func TestChromeLocalesMarksCurrent(t *testing.T) {
	got := chromeLocales("en")
	var current int
	for _, row := range got {
		if row.Current {
			current++
		}
		if row.Code == "en" && !row.Current {
			t.Fatal("expected en to be current")
		}
		if row.Code == "it" && row.Current {
			t.Fatal("expected it not to be current")
		}
	}
	if current != 1 {
		t.Fatalf("expected exactly one current locale, got %d", current)
	}
}

func TestLocaleFromRequest(t *testing.T) {
	for _, tc := range []struct {
		name, cookie, acceptLanguage, want string
	}{
		{"nothing set", "", "", "en"},
		{"cookie en", "en", "", "en"},
		{"cookie it", "it", "", "it"},
		{"unsupported cookie falls back", "fr", "", "en"},
		{"cookie beats browser", "en", "it-IT,it;q=0.9", "en"},
		{"browser region tag", "", "it-CH", "it"},
		{"unsupported cookie then browser", "fr", "it", "it"},
		{"first supported browser language", "", "fr-FR,fr;q=0.9,it;q=0.8,en;q=0.7", "it"},
		{"q-values outrank order", "", "en;q=0.5,it;q=0.9", "it"},
		{"q=0 is refused", "", "it;q=0,fr", "en"},
		{"wildcard ignored", "", "*", "en"},
		{"unsupported browser", "", "de-DE,fr", "en"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: localeCookie, Value: tc.cookie})
			}
			if tc.acceptLanguage != "" {
				req.Header.Set("Accept-Language", tc.acceptLanguage)
			}
			if got := localeFromRequest(req); got != tc.want {
				t.Errorf("locale = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCatalogShortDay(t *testing.T) {
	cats, err := loadCatalogs(os.DirFS(filepath.Join("..", "..")), "messages")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ locale, in, want string }{
		{"it", "2026-12-16", "16 dic"},
		{"en", "2026-12-16", "16 Dec"},
		{"it", "2026-01-05", "5 gen"},
		{"en", "2026-03-31", "31 Mar"},
		{"it", "not a day", "not a day"},
		{"it", "", ""},
	}
	for _, tc := range cases {
		if got := cats[tc.locale].ShortDay(tc.in); got != tc.want {
			t.Fatalf("%s ShortDay(%q) = %q, want %q", tc.locale, tc.in, got, tc.want)
		}
	}
}
