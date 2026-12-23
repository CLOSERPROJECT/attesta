package account

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

func TestLoginTemplateShowsForgotPasswordLink(t *testing.T) {
	tmpl := pagetest.Visitor{Site: pagetest.Site(t), Language: "en"}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "login_body", loginView{}); err != nil {
		t.Fatalf("render login template: %v", err)
	}
	body := out.String()

	if !strings.Contains(body, `href="/reset"`) {
		t.Fatalf("expected reset action link, got: %s", body)
	}
	if !strings.Contains(body, "Forgot password?") {
		t.Fatalf("expected forgot password copy, got: %s", body)
	}
}

func TestLoginTemplateShowsConfirmation(t *testing.T) {
	tmpl := pagetest.Visitor{Site: pagetest.Site(t), Language: "en"}
	want := pagetest.Visitor{Site: pagetest.Site(t), Language: "en"}.T("login_notice_password_reset_success")

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "login_body", loginView{Confirmation: "login_notice_password_reset_success"}); err != nil {
		t.Fatalf("render login template: %v", err)
	}
	body := out.String()

	if !strings.Contains(body, want) {
		t.Fatalf("expected confirmation copy, got: %s", body)
	}
}

func TestLoginTemplateShowsPlaceholdersAndSignupSwitch(t *testing.T) {
	tmpl := pagetest.Visitor{Site: pagetest.Site(t), Language: "en"}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "login_body", loginView{ShowSignup: true}); err != nil {
		t.Fatalf("render login template: %v", err)
	}
	body := out.String()

	if !strings.Contains(body, `placeholder="you@example.com"`) {
		t.Fatalf("expected email placeholder, got: %s", body)
	}
	if !strings.Contains(body, `placeholder="Your password"`) {
		t.Fatalf("expected password placeholder, got: %s", body)
	}
	if !strings.Contains(body, `data-target="password"`) {
		t.Fatalf("expected password toggle target, got: %s", body)
	}
	if !strings.Contains(body, `class="auth-footer"`) {
		t.Fatalf("expected auth footer under CTA, got: %s", body)
	}
	if !strings.Contains(body, `class="auth-footer-switch"`) {
		t.Fatalf("expected auth footer switch copy, got: %s", body)
	}
	if !strings.Contains(body, `href="/signup"`) || !strings.Contains(body, "Sign up") {
		t.Fatalf("expected signup cross-link, got: %s", body)
	}
}

func TestSignupTemplateShowsConfirmPasswordAndLoginSwitch(t *testing.T) {
	tmpl := pagetest.Visitor{Site: pagetest.Site(t), Language: "en"}
	mismatch := tmpl.T("signup_error_password_mismatch")

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "signup_body", signupView{}); err != nil {
		t.Fatalf("render signup template: %v", err)
	}
	body := out.String()

	if !strings.Contains(body, `name="confirm_password"`) {
		t.Fatalf("expected confirm password field, got: %s", body)
	}
	if !strings.Contains(body, `data-target="signup-password"`) {
		t.Fatalf("expected password toggle target, got: %s", body)
	}
	if !strings.Contains(body, `data-target="confirm-password"`) {
		t.Fatalf("expected confirm password toggle target, got: %s", body)
	}
	if !strings.Contains(body, `placeholder="Your name"`) {
		t.Fatalf("expected name placeholder, got: %s", body)
	}
	if !strings.Contains(body, `placeholder="you@example.com"`) {
		t.Fatalf("expected email placeholder, got: %s", body)
	}
	if !strings.Contains(body, `class="auth-footer"`) {
		t.Fatalf("expected auth footer under CTA, got: %s", body)
	}
	if !strings.Contains(body, `class="auth-footer-switch"`) {
		t.Fatalf("expected auth footer switch copy, got: %s", body)
	}
	if !strings.Contains(body, `href="/login"`) || !strings.Contains(body, "Log in") {
		t.Fatalf("expected login cross-link, got: %s", body)
	}
	if !strings.Contains(body, mismatch) {
		t.Fatalf("expected client-side mismatch message, got: %s", body)
	}
}

func TestHandleLoginLocalizesByCookie(t *testing.T) {
	server := &testArea{
		site: pagetest.Site(t),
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
				req.AddCookie(&http.Cookie{Name: "PARAGLIDE_LOCALE", Value: tc.cookie})
			}
			rec := httptest.NewRecorder()
			server.ServeHTTP(rec, req)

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
