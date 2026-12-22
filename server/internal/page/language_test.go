package page_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

func TestLanguage(t *testing.T) {
	if got := page.Language(nil); got != "en" {
		t.Errorf("no request: %q", got)
	}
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
				req.AddCookie(&http.Cookie{Name: "PARAGLIDE_LOCALE", Value: tc.cookie})
			}
			if tc.acceptLanguage != "" {
				req.Header.Set("Accept-Language", tc.acceptLanguage)
			}
			if got := page.Language(req); got != tc.want {
				t.Errorf("locale = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSetLanguageSetsCookieAndRedirects(t *testing.T) {
	site := pagetest.SiteOf("")
	req := httptest.NewRequest(http.MethodGet, "/locale?lang=en&next=/login", nil)
	rec := httptest.NewRecorder()

	site.SetLanguage(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if loc := rec.Header().Get("Location"); loc != "/login" {
		t.Fatalf("Location = %q, want /login", loc)
	}
	set := rec.Result().Cookies()
	var locale *http.Cookie
	for _, c := range set {
		if c.Name == "PARAGLIDE_LOCALE" {
			locale = c
			break
		}
	}
	if locale == nil {
		t.Fatal("missing PARAGLIDE_LOCALE cookie")
	}
	if locale.Value != "en" {
		t.Fatalf("cookie value = %q, want en", locale.Value)
	}
	if locale.Path != "/" {
		t.Fatalf("cookie Path = %q, want /", locale.Path)
	}
	if locale.MaxAge != 34560000 {
		t.Fatalf("cookie MaxAge = %d, want %d", locale.MaxAge, 34560000)
	}
	if locale.HttpOnly {
		t.Fatal("locale cookie must not be HttpOnly")
	}
	if locale.SameSite != http.SameSiteLaxMode {
		t.Fatalf("SameSite = %v, want Lax", locale.SameSite)
	}
}

func TestSetLanguageRejectsBadLang(t *testing.T) {
	site := pagetest.SiteOf("")
	req := httptest.NewRequest(http.MethodGet, "/locale?lang=fr&next=/login", nil)
	rec := httptest.NewRecorder()

	site.SetLanguage(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if loc := rec.Header().Get("Location"); loc != "/login" {
		t.Fatalf("Location = %q, want /login", loc)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == "PARAGLIDE_LOCALE" {
			t.Fatalf("unexpected locale cookie for bad lang: %+v", c)
		}
	}
}

func TestSetLanguageSanitizesNext(t *testing.T) {
	site := pagetest.SiteOf("")
	req := httptest.NewRequest(http.MethodGet, "/locale?lang=it&next=https://evil.example/phish", nil)
	rec := httptest.NewRecorder()

	site.SetLanguage(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if loc := rec.Header().Get("Location"); loc != "/" {
		t.Fatalf("Location = %q, want /", loc)
	}
}

func TestLanguageMenu(t *testing.T) {
	site := pagetest.SiteOf(`{{ define "menu" }}{{ range locales . }}{{ .Code }} {{ .LabelKey }} {{ .Icon }} {{ .Current }};{{ end }}{{ end }}`)
	var out strings.Builder
	if err := (pagetest.Visitor{Site: site, Language: "it"}).ExecuteTemplate(&out, "menu", "en"); err != nil {
		t.Fatal(err)
	}
	if want := "it chrome_locale_it icon-flag-it false;en chrome_locale_en icon-flag-en true;"; out.String() != want {
		t.Fatalf("menu = %q, want %q", out.String(), want)
	}
}
