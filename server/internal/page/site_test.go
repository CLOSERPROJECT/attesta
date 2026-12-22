package page_test

import (
	"bytes"
	"errors"
	"html/template"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

func TestLoadSiteErrors(t *testing.T) {
	missing := folder("{}", nil)
	delete(missing, "messages/en.json")
	if _, err := page.Load(page.Settings{Files: missing}); err == nil {
		t.Error("no messages in one language: no error")
	}
	for _, tc := range []struct{ why, file, content string }{
		{"messages", "messages/it.json", "{"},
		{"template", "templates/a.html", "{{"},
		{"function of an area that brought none", "templates/a.html", "{{ ofAnArea }}"},
	} {
		if _, err := page.Load(page.Settings{Files: folder("{}", map[string]string{tc.file: tc.content})}); err == nil {
			t.Errorf("%s: no error", tc.why)
		}
	}
	ofAnArea := template.FuncMap{"ofAnArea": func() string { return "" }}
	if _, err := page.Load(page.Settings{Files: folder("{}", map[string]string{"templates/a.html": "{{ ofAnArea }}"})}, ofAnArea); err != nil {
		t.Errorf("with the function of the area: %v", err)
	}
}

func TestSiteDrawsInTheLanguageOfTheRequest(t *testing.T) {
	cats, site := visitors(t), pagetest.Site(t)
	for cookie, want := range map[string]string{"it": "it", "en": "en", "xx": "en"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(&http.Cookie{Name: "PARAGLIDE_LOCALE", Value: cookie})
		if got := site.Text(req, "chrome_locale_en"); got != cats[want].T("chrome_locale_en") {
			t.Errorf("cookie %s: Text = %q", cookie, got)
		}
		rec := httptest.NewRecorder()
		if err := site.Render(rec, req, "layout.html", site.Base(req, "")); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(rec.Body.String(), `<html lang="`+want+`"`) {
			t.Errorf("cookie %s: page is not in %s", cookie, want)
		}
	}
}

func TestRenderVariesByLocaleHeaders(t *testing.T) {
	site := pagetest.Site(t)
	for _, status := range []int{http.StatusOK, http.StatusBadRequest} {
		req := httptest.NewRequest(http.MethodGet, "/account", nil)
		rec := httptest.NewRecorder()
		if err := site.RenderStatus(rec, req, status, "layout.html", site.Base(req, "")); err != nil {
			t.Fatalf("RenderStatus(%d) error = %v", status, err)
		}
		if rec.Code != status {
			t.Errorf("status = %d, want %d", rec.Code, status)
		}
		vary := rec.Header().Values("Vary")
		for _, want := range []string{"Cookie", "Accept-Language"} {
			if !slices.Contains(vary, want) {
				t.Errorf("status %d: Vary = %v, missing %q", status, vary, want)
			}
		}
	}
}

func TestRenderPersistsDetectedLocale(t *testing.T) {
	site := pagetest.Site(t)
	for _, tc := range []struct {
		name           string
		cookie         string
		acceptLanguage string
		status         int
		want           string // empty: no Set-Cookie expected
	}{
		{name: "accept-language", acceptLanguage: "it", status: http.StatusOK, want: "it"},
		{name: "english fallback", status: http.StatusOK, want: "en"},
		{name: "error status", acceptLanguage: "it", status: http.StatusBadRequest, want: "it"},
		{name: "valid cookie kept", cookie: "en", acceptLanguage: "it", status: http.StatusOK},
		{name: "invalid cookie replaced", cookie: "xx", acceptLanguage: "it", status: http.StatusOK, want: "it"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/account", nil)
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: "PARAGLIDE_LOCALE", Value: tc.cookie})
			}
			if tc.acceptLanguage != "" {
				req.Header.Set("Accept-Language", tc.acceptLanguage)
			}
			rec := httptest.NewRecorder()
			if err := site.RenderStatus(rec, req, tc.status, "layout.html", site.Base(req, "")); err != nil {
				t.Fatalf("RenderStatus() error = %v", err)
			}
			var got string
			for _, c := range rec.Result().Cookies() {
				if c.Name == "PARAGLIDE_LOCALE" {
					got = c.Value
				}
			}
			if got != tc.want {
				t.Errorf("Set-Cookie %s = %q, want %q", "PARAGLIDE_LOCALE", got, tc.want)
			}
		})
	}
}

func TestPageBaseSetsLocaleNextForLayout(t *testing.T) {
	site := pagetest.Site(t)

	req := httptest.NewRequest(http.MethodGet, "/account", nil)
	rec := httptest.NewRecorder()
	if err := site.Render(rec, req, "layout.html", site.Base(req, "")); err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	if !strings.Contains(rec.Body.String(), `next=%2Faccount`) {
		t.Fatalf("expected locale next /account in body, got:\n%s", rec.Body.String())
	}
}

func TestFlashCodeFromURLNoticeUsesCatalogKeysOnly(t *testing.T) {
	site := pagetest.Site(t)
	req := httptest.NewRequest(http.MethodGet, "/onboarding?notice=home_notice_email_verified", nil)
	if got := site.FlashCode(req, "notice"); got != "home_notice_email_verified" {
		t.Fatalf("known notice = %q", got)
	}
	opaque := httptest.NewRequest(http.MethodGet, "/login?notice=password_reset_success", nil)
	if got := site.FlashCode(opaque, "notice"); got != "" {
		t.Fatalf("opaque notice = %q, want empty", got)
	}
}

func TestBaseCarriesTheSettings(t *testing.T) {
	site, err := page.Load(page.Settings{Files: folder("{}", nil), BuildVersion: "1.abc1234", ViteDevServer: "http://vite", TurnstileSiteKey: "key"})
	if err != nil {
		t.Fatal(err)
	}
	base := site.Base(nil, "home_body")
	if base.Body != "home_body" || base.BuildVersion != "1.abc1234" || base.ViteDevServer != "http://vite" || base.TurnstileSiteKey != "key" || base.LocaleNext != "/" {
		t.Fatalf("base = %+v", base)
	}
}

func TestFlashCodeOfNoRequestOrNoMessage(t *testing.T) {
	site := pagetest.Site(t)
	for _, r := range []*http.Request{nil, {}, httptest.NewRequest(http.MethodGet, "/", nil), httptest.NewRequest(http.MethodGet, "/?notice=Your+account+is+suspended", nil)} {
		if got := site.FlashCode(r, "notice"); got != "" {
			t.Errorf("FlashCode = %q, want none", got)
		}
	}
}

func TestWithNotice(t *testing.T) {
	for _, tc := range []struct{ path, notice, want string }{
		{" /my ", "home_notice_email_verified", "/my?notice=home_notice_email_verified"},
		{"/my", " ", "/my"},
		{"", "home_notice_email_verified", ""},
	} {
		if got := page.WithNotice(tc.path, tc.notice); got != tc.want {
			t.Errorf("WithNotice(%q, %q) = %q, want %q", tc.path, tc.notice, got, tc.want)
		}
	}
}

func TestOrigin(t *testing.T) {
	plain := httptest.NewRequest(http.MethodGet, "http://attesta.local/", nil)
	proxied := httptest.NewRequest(http.MethodGet, "http://attesta.local/", nil)
	proxied.Header.Set("X-Forwarded-Proto", "https")
	hostless := httptest.NewRequest(http.MethodGet, "/", nil)
	hostless.Host = ""
	t.Setenv("PUBLIC_BASE_URL", "")
	site := pagetest.SiteOf("")
	for want, r := range map[string]*http.Request{"http://attesta.local": plain, "https://attesta.local": proxied, "http://localhost:3000": hostless} {
		if got := page.RequestOrigin(r); got != want || site.Origin(r) != want || site.InviteURL(r) != want+"/invite/accept" {
			t.Errorf("RequestOrigin = %q, Origin = %q, InviteURL = %q, want %q", got, site.Origin(r), site.InviteURL(r), want)
		}
	}
	t.Setenv("PUBLIC_BASE_URL", "https://app.example")
	site = pagetest.SiteOf("")
	if site.Origin(plain) != "https://app.example" || site.InviteURL(plain) != "https://app.example/invite/accept" || page.RequestOrigin(plain) != "http://attesta.local" {
		t.Errorf("configured: Origin = %q, InviteURL = %q", site.Origin(plain), site.InviteURL(plain))
	}
}

func TestSecureCookie(t *testing.T) {
	plain := httptest.NewRequest(http.MethodGet, "http://attesta.local/", nil)
	for value, want := range map[string]bool{"": false, "false": false, "maybe": false, " TRUE ": true, "1": true, "on": true, "yes": true} {
		t.Setenv("COOKIE_SECURE", value)
		if got := page.SecureCookie(plain); got != want {
			t.Errorf("COOKIE_SECURE=%q: %v", value, got)
		}
	}
	t.Setenv("COOKIE_SECURE", "false")
	if !page.SecureCookie(httptest.NewRequest(http.MethodGet, "https://attesta.local/", nil)) {
		t.Error("a TLS request needs a secure cookie")
	}
}

func TestFailAnswersAndLogs(t *testing.T) {
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(previous) })

	rec := httptest.NewRecorder()
	page.Fail(rec, httptest.NewRequest(http.MethodGet, "/my", nil), http.StatusBadGateway, "try later", errors.New("down"), "ask %s", "Cerbos")
	if rec.Code != http.StatusBadGateway || strings.TrimSpace(rec.Body.String()) != "try later" {
		t.Errorf("answer = %d %q", rec.Code, rec.Body)
	}
	page.LogError(nil, errors.New("down"), "no request")
	page.LogError(nil, nil, "no error")
	for _, want := range []string{"GET /my: ask Cerbos: down", "no request: down"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("log %q has no %q", logs.String(), want)
		}
	}
	if strings.Contains(logs.String(), "no error") {
		t.Error("nothing went wrong, but the log says so")
	}
}

func TestAssetsComeFromTheirFolder(t *testing.T) {
	built := t.TempDir()
	if err := os.WriteFile(filepath.Join(built, "main.js"), []byte("built"), 0o644); err != nil {
		t.Fatal(err)
	}
	site, err := page.Load(page.Settings{Files: folder("{}", nil), Assets: built})
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	site.Assets(rec, httptest.NewRequest(http.MethodGet, "/static/main.js", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "built" {
		t.Fatalf("asset = %d %q", rec.Code, rec.Body)
	}
}
