package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestHandlePublicHomeLocalizesByCookie(t *testing.T) {
	store := taxonomy.NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := &Server{
		site:     testSite(t),
		identity: &identitytest.Store{},
		store:    store,
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: localeCookie, Value: "en"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`<html lang="en">`,
		`id="locale-menu"`,
		`icon-flag-en`,
		`/locale?lang=it`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in body:\n%s", want, body)
		}
	}
}

var writeHeaderBeforeRender = regexp.MustCompile(`w\.WriteHeader\([^)]*\)\s*\n\s*(_ = |if err := )?\w+(\.\w+)*\.Render\(`)

func TestProductionHandlersUseRenderEntrypoint(t *testing.T) {
	for _, path := range goSources(t) {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		s := string(raw)
		if name := filepath.Base(path); strings.Contains(s, ".ExecuteTemplate(") && name != "site.go" && name != "templates.go" {
			t.Errorf("%s: only Site executes a template; use Site.Render", path)
		}
		if writeHeaderBeforeRender.MatchString(s) {
			t.Errorf("%s: w.WriteHeader before Render drops Vary and the locale cookie; use RenderStatus", path)
		}
	}
	if !writeHeaderBeforeRender.MatchString("w.WriteHeader(400)\n\t_ = s.site.Render(w, r, name, view)") {
		t.Error("the pattern does not find what it looks for")
	}
}

func TestPlatformAdminConfirmation(t *testing.T) {
	server := &Server{site: testSite(t)}
	it := parseTestTemplates(t)
	for _, tc := range []struct {
		name, query, want string
	}{
		{"known code", "confirmation=" + paConfirmationOrganizationCreated, it.T(paConfirmationOrganizationCreated)},
		{"known code with known detail", "confirmation=" + paConfirmationOrganizationCreatedNamed + "&flash_detail=" + paConfirmationInviteSent,
			it.T(paConfirmationOrganizationCreatedNamed, "detail", it.T(paConfirmationInviteSent))},
		{"free text code", "confirmation=Your+account+is+suspended", ""},
		{"free text detail is dropped", "confirmation=" + paConfirmationOrganizationCreatedNamed + "&flash_detail=call+555",
			it.T(paConfirmationOrganizationCreatedNamed)},
		{"missing", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/?"+tc.query, nil)
			// The template translates what is still a key.
			if got := it.T(server.platformAdminConfirmation(req, server.site.FlashCode(req, "confirmation"))); got != tc.want {
				t.Fatalf("confirmation = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHandleLoginLocalizesByCookie(t *testing.T) {
	server := &Server{
		site: testSite(t),
	}

	for _, tc := range []struct {
		name, cookie, lang, heading, forgot string
	}{
		{"default is English", "", "en", "<h1>Login</h1>", "Forgot password?"},
		{"Italian cookie", "it", "it", "<h1>Accedi</h1>", "Password dimenticata?"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/login", nil)
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: localeCookie, Value: tc.cookie})
			}
			rec := httptest.NewRecorder()
			testMux(server).ServeHTTP(rec, req)

			body := rec.Body.String()
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d", rec.Code)
			}
			trigger := "IT"
			if tc.lang == "en" {
				trigger = "EN"
			}
			localeIdx := strings.Index(body, `id="locale-menu"`)
			themeIdx := strings.Index(body, `id="theme-toggle"`)
			if localeIdx < 0 || themeIdx < localeIdx {
				t.Errorf("expected locale menu before theme toggle in body:\n%s", body)
			} else if !strings.Contains(body[localeIdx:themeIdx], trigger) {
				t.Errorf("expected locale menu trigger %q in body:\n%s", trigger, body[localeIdx:themeIdx])
			}
			flagIcon := `icon-flag-it`
			if tc.lang == "en" {
				flagIcon = `icon-flag-en`
			}
			otherLang := "en"
			if tc.lang == "en" {
				otherLang = "it"
			}
			for _, want := range []string{
				`<html lang="` + tc.lang + `">`,
				tc.heading,
				tc.forgot,
				`id="locale-menu"`,
				flagIcon,
				`/locale?lang=` + otherLang,
				`next=%2Flogin`,
				`aria-current="true"`,
			} {
				if !strings.Contains(body, want) {
					t.Errorf("missing %q in body:\n%s", want, body)
				}
			}
		})
	}
}
