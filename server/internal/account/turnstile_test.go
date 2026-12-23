package account

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

func TestVerifyTurnstilePostsTokenAndClientIP(t *testing.T) {
	verification := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatalf("parse form: %v", err)
		}
		if got := r.Form.Get("secret"); got != "secret-key" {
			t.Errorf("secret = %q", got)
		}
		if got := r.Form.Get("response"); got != "response-token" {
			t.Errorf("response = %q", got)
		}
		if got := r.Form.Get("remoteip"); got != "203.0.113.10" {
			t.Errorf("remoteip = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer verification.Close()

	server := &testArea{turnstile: Turnstile{
		siteKey:   "site-key",
		secretKey: "secret-key",
		client:    verification.Client(),
		verifyURL: verification.URL,
	}}
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("cf-turnstile-response=response-token"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("CF-Connecting-IP", "203.0.113.10")
	if err := req.ParseForm(); err != nil {
		t.Fatalf("parse form: %v", err)
	}

	if err := server.turnstile.verify(req); err != nil {
		t.Fatalf("verify Turnstile: %v", err)
	}
}

func TestVerifyTurnstileRejectsInvalidSiteverifyResponses(t *testing.T) {
	for name, response := range map[string]struct {
		status int
		body   string
	}{
		"non-success status": {status: http.StatusBadGateway, body: `upstream unavailable`},
		"invalid JSON":       {status: http.StatusOK, body: `not JSON`},
		"rejected token":     {status: http.StatusOK, body: `{"success":false,"error-codes":["invalid-input-response"]}`},
	} {
		t.Run(name, func(t *testing.T) {
			verification := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(response.status)
				_, _ = w.Write([]byte(response.body))
			}))
			defer verification.Close()

			server := &testArea{turnstile: Turnstile{
				siteKey:   "site-key",
				secretKey: "secret-key",
				verifyURL: verification.URL,
			}}
			req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("cf-turnstile-response=response-token"))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

			if err := server.turnstile.verify(req); err == nil {
				t.Fatal("Verify succeeded for an invalid Siteverify response")
			}
		})
	}
}

func TestVerifyTurnstileSkipsValidationWhenDisabled(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/login", nil)
	if err := (Turnstile{}).verify(req); err != nil {
		t.Fatalf("Verify when disabled: %v", err)
	}
}

func TestRequestRemoteIP(t *testing.T) {
	for name, test := range map[string]struct {
		request *http.Request
		want    string
	}{
		"valid Cloudflare header": {
			request: func() *http.Request {
				req := httptest.NewRequest(http.MethodPost, "/", nil)
				req.Header.Set("CF-Connecting-IP", "203.0.113.10")
				return req
			}(),
			want: "203.0.113.10",
		},
		"socket address fallback": {
			request: func() *http.Request {
				req := httptest.NewRequest(http.MethodPost, "/", nil)
				req.Header.Set("CF-Connecting-IP", "not-an-ip")
				req.RemoteAddr = "198.51.100.20:443"
				return req
			}(),
			want: "198.51.100.20",
		},
		"raw address fallback": {
			request: func() *http.Request {
				req := httptest.NewRequest(http.MethodPost, "/", nil)
				req.RemoteAddr = "2001:db8::1"
				return req
			}(),
			want: "2001:db8::1",
		},
		"unparseable address": {
			request: func() *http.Request {
				req := httptest.NewRequest(http.MethodPost, "/", nil)
				req.RemoteAddr = "unknown"
				return req
			}(),
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := requestRemoteIP(test.request); got != test.want {
				t.Errorf("requestRemoteIP() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestHandleLoginRejectsInvalidTurnstileBeforeIdentity(t *testing.T) {
	called := false
	server := &testArea{
		identity: &identitytest.Store{CreateEmailPasswordSessionFunc: func(context.Context, string, string) (identity.Session, error) {
			called = true
			return identity.Session{}, nil
		}},
		site:      pagetest.SiteOf(signupTemplates()),
		turnstile: Turnstile{siteKey: "site-key", secretKey: "secret-key"},
	}
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("email=user%40example.com&password=password"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if called {
		t.Fatal("identity login called after a failed Turnstile verification")
	}
}

func TestHandleSignupRejectsInvalidTurnstileBeforeAccountCreation(t *testing.T) {
	called := false
	server := &testArea{
		identity: &identitytest.Store{CreateAccountFunc: func(context.Context, string, string, string) (identity.User, error) {
			called = true
			return identity.User{}, nil
		}},
		site:      pagetest.SiteOf(signupTemplates()),
		turnstile: Turnstile{siteKey: "site-key", secretKey: "secret-key"},
	}
	t.Setenv("ANYONE_CAN_CREATE_ACCOUNT", "true")
	req := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader("name=User&email=user%40example.com&password=long-enough-password&confirm_password=long-enough-password"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	server.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if called {
		t.Fatal("account creation called after a failed Turnstile verification")
	}
	if !strings.Contains(rec.Body.String(), "signup_error_verification_failed") {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestTurnstileSiteKeyRequiresBothKeys(t *testing.T) {
	if got := (Turnstile{siteKey: "site-key"}).SiteKey(); got != "" {
		t.Fatalf("site key without secret = %q", got)
	}
	if got := (Turnstile{secretKey: "secret-key"}).SiteKey(); got != "" {
		t.Fatalf("site key without public key = %q", got)
	}
	if got := (Turnstile{siteKey: "site-key", secretKey: "secret-key"}).SiteKey(); got != "site-key" {
		t.Fatalf("site key = %q", got)
	}
}

func TestAuthTemplatesRenderTurnstileWhenConfigured(t *testing.T) {
	tmpl := pagetest.Visitor{Site: pagetest.Site(t), Language: "en"}
	for name, view := range map[string]any{
		"login_body":  loginView{Base: page.Base{TurnstileSiteKey: "site-key"}},
		"signup_body": signupView{Base: page.Base{TurnstileSiteKey: "site-key"}},
	} {
		var out bytes.Buffer
		if err := tmpl.ExecuteTemplate(&out, name, view); err != nil {
			t.Fatalf("render %s: %v", name, err)
		}
		body := out.String()
		if !strings.Contains(body, `data-turnstile-gate`) || !strings.Contains(body, `class="turnstile-gate-widget cf-turnstile"`) {
			t.Fatalf("%s missing Turnstile widget: %s", name, body)
		}
		if !strings.Contains(body, `name="cf-turnstile-response"`) || !strings.Contains(body, `hidden`) {
			t.Fatalf("%s should hide the form until verification: %s", name, body)
		}
		if !strings.Contains(body, "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit") {
			t.Fatalf("%s missing Turnstile script: %s", name, body)
		}
		if !strings.Contains(body, `data-turnstile-error-failed=`) || !strings.Contains(body, `data-turnstile-error-expired=`) {
			t.Fatalf("%s missing localized Turnstile error data attrs: %s", name, body)
		}
	}
}

func TestTurnstileFromEnv(t *testing.T) {
	t.Setenv("TURNSTILE_SITE_KEY", " site-key ")
	t.Setenv("TURNSTILE_SECRET_KEY", " secret-key ")
	if got := TurnstileFromEnv(); got != (Turnstile{siteKey: "site-key", secretKey: "secret-key", client: http.DefaultClient}) {
		t.Fatalf("TurnstileFromEnv() = %+v", got)
	}
}
