package account

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

func TestLoginPanelMarkup(t *testing.T) {
	tmpl := pagetest.Visitor{Site: pagetest.Site(t), Language: "en"}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "login_body", LoginView{}); err != nil {
		t.Fatalf("render login_body: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="panel login"`,
		`class="panel-heading"`,
		"<h1>Login</h1>",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in login panel markup, got:\n%s", want, body)
		}
	}

	if strings.Contains(body, `class="panel-head-actions"`) {
		t.Fatalf("heading-only login panel must not use panel-head-actions, got:\n%s", body)
	}
}

func TestVerifyEmailPanelMarkup(t *testing.T) {
	tmpl := pagetest.Visitor{Site: pagetest.Site(t), Language: "en"}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "verify_email_body", VerifyEmailView{Email: "waiting@example.com"}); err != nil {
		t.Fatalf("render verify_email_body: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="login-wrapper"`,
		`class="panel login"`,
		"<h1>" + tmpl.T("verify_email_title") + "</h1>",
		`class="input-form"`,
		`value="waiting@example.com"`,
		`class="form-actions form-actions-end"`,
		tmpl.T("verify_email_resend"),
		`data-resend-cooldown`,
		`data-resend-ready`,
		`data-resend-wait`,
		`class="auth-footer"`,
		`action="/logout"`,
		`class="auth-footer-action"`,
		tmpl.T("verify_email_logout"),
		`class="icon-svg`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in verify email panel markup, got:\n%s", want, body)
		}
	}
	if strings.Contains(body, `class="btn btn-outline"`) {
		t.Fatalf("verify logout must use auth-footer link styling, got:\n%s", body)
	}
	waitPrefix := tmpl.T("verify_email_resend_wait_prefix")
	if strings.Contains(body, waitPrefix) && !strings.Contains(body, `data-resend-wait hidden`) {
		t.Fatalf("ready state must keep wait label hidden, got:\n%s", body)
	}
}

func TestVerifyEmailResendCooldownMarkup(t *testing.T) {
	tmpl := pagetest.Visitor{Site: pagetest.Site(t), Language: "en"}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "verify_email_body", VerifyEmailView{
		Email:                  "waiting@example.com",
		ResendDisabled:         true,
		ResendAvailableAt:      1772366430,
		ResendRemainingSeconds: 42,
	}); err != nil {
		t.Fatalf("render verify_email_body cooldown: %v", err)
	}
	body := out.String()
	waitPrefix := tmpl.T("verify_email_resend_wait_prefix")
	for _, want := range []string{
		`data-resend-available-at="1772366430"`,
		`disabled`,
		waitPrefix + " ",
		`data-resend-seconds>42`,
		`data-resend-ready hidden`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in cooldown markup, got:\n%s", want, body)
		}
	}
}

func TestLayoutRendersVerifyEmailBody(t *testing.T) {
	tmpl := pagetest.Visitor{Site: pagetest.Site(t), Language: "en"}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "layout.html", VerifyEmailView{
		Base:  page.Base{Body: "verify_email_body"},
		Email: "waiting@example.com",
	}); err != nil {
		t.Fatalf("render layout verify_email_body: %v", err)
	}
	body := out.String()
	title := tmpl.T("verify_email_title")
	if !strings.Contains(body, "<h1>"+title+"</h1>") {
		t.Fatalf("layout must render verify_email_body, got:\n%s", body)
	}
	if strings.Contains(body, `href="/login"`) && strings.Contains(body, ">Login</a>") {
		t.Fatalf("signed-out login CTA must not appear on verify waiting path, got:\n%s", body)
	}
}

func TestResetLinkUsesTheOriginOfTheSite(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "http://attesta.local/", nil)
	for configured, origin := range map[string]string{"": "http://attesta.local", "https://app.example": "https://app.example"} {
		t.Setenv("PUBLIC_BASE_URL", configured)
		if got := (&testArea{site: pagetest.SiteOf("")}).pages().resetRedirectURL(req); got != origin+"/reset/confirm" {
			t.Fatalf("resetRedirectURL = %q", got)
		}
	}
}
