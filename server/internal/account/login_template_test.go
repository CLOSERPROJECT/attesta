package account

import (
	"bytes"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

func TestLoginTemplateShowsForgotPasswordLink(t *testing.T) {
	tmpl := pagetest.Visitor{Site: pagetest.Site(t), Language: "en"}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "login_body", LoginView{}); err != nil {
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
	if err := tmpl.ExecuteTemplate(&out, "login_body", LoginView{Confirmation: "login_notice_password_reset_success"}); err != nil {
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
	if err := tmpl.ExecuteTemplate(&out, "login_body", LoginView{ShowSignup: true}); err != nil {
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
	if err := tmpl.ExecuteTemplate(&out, "signup_body", SignupView{}); err != nil {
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
