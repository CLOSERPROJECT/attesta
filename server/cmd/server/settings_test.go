package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/signing/signingtest"
)

func TestSettingsFromEnv(t *testing.T) {
	for _, name := range []string{"CERBOS_URL", "APP_DEV_SERVER", "VITE_DEV_SERVER", "PUBLIC_BASE_URL", "ORG_HTTP_URL", "ORG_HTTP_TOKEN", "ADMIN_EMAIL", "ADMIN_PASSWORD", "ATTESTA_APP_DIR", "ATTESTA_ROOT_DIR", "ATTACHMENT_MAX_BYTES", "PASSPORT_SIGNING_KEY", "PASSPORT_SIGNING_KEY_USE", "PASSPORT_FORMER_KEYS"} {
		t.Setenv(name, "  ")
	}
	set, err := settingsFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if set.cerbos != "http://localhost:3592" || set.appDevServer != "" || set.site.ViteDevServer != "" || set.publicOrigin != "" || set.orgHTTP != nil || set.platformAdmins != nil || set.signing.CanSign() {
		t.Errorf("with nothing set: %+v", set)
	}
	if set.appFolder != filepath.Join("..", "app", "build") || set.maxFileBytes != 25<<20 {
		t.Errorf("with nothing set: /app from %q, files up to %d bytes", set.appFolder, set.maxFileBytes)
	}

	for name, value := range map[string]string{
		"CERBOS_URL": " http://cerbos:3592 ", "APP_DEV_SERVER": " http://app:5173/ ", "VITE_DEV_SERVER": " http://vite:5173/ ",
		"PUBLIC_BASE_URL": " https://attesta.example/ ", "ORG_HTTP_URL": " http://org-http:8090/ ", "ORG_HTTP_TOKEN": " secret ",
		"ADMIN_EMAIL": "admin@example.com", "ADMIN_PASSWORD": "change-me", "ATTESTA_APP_DIR": " /built/app ", "ATTACHMENT_MAX_BYTES": " 1024 ",
		"PASSPORT_SIGNING_KEY": signingtest.Key(t),
	} {
		t.Setenv(name, value)
	}
	if set, err = settingsFromEnv(); err != nil {
		t.Fatal(err)
	}
	if set.cerbos != "http://cerbos:3592" || set.appDevServer != "http://app:5173" || set.site.ViteDevServer != "http://vite:5173" {
		t.Errorf("services: %q, %q, %q", set.cerbos, set.appDevServer, set.site.ViteDevServer)
	}
	if set.publicOrigin != "https://attesta.example" || set.site.PublicOrigin != set.publicOrigin {
		t.Errorf("public origin: %q, on pages %q", set.publicOrigin, set.site.PublicOrigin)
	}
	if !set.signing.CanSign() || set.signing.Issuer() != "did:web:attesta.example" {
		t.Errorf("signs %v, as %q", set.signing.CanSign(), set.signing.Issuer())
	}
	if set.appFolder != "/built/app" || set.maxFileBytes != 1024 {
		t.Errorf("/app from %q, files up to %d bytes", set.appFolder, set.maxFileBytes)
	}
	if !slices.Equal(set.platformAdmins, []string{"admin@example.com"}) {
		t.Errorf("Platform Admins: %q", set.platformAdmins)
	}
	if set.orgHTTP == nil || set.orgHTTP.BaseURL != "http://org-http:8090" || set.orgHTTP.Token != "secret" || set.orgHTTP.HTTP.Timeout != 8*time.Second {
		t.Errorf("org-http: %+v", set.orgHTTP)
	}
}

func TestServeStopsAtASigningKeyThatItCannotUse(t *testing.T) {
	t.Setenv("ATTESTA_ROOT_DIR", t.TempDir())
	t.Setenv("PUBLIC_BASE_URL", "")
	t.Setenv("PASSPORT_SIGNING_KEY", signingtest.Key(t))
	t.Setenv("PASSPORT_SIGNING_KEY_USE", "")
	t.Setenv("PASSPORT_FORMER_KEYS", "")
	if err := serve(t.Context()); err == nil || !strings.HasPrefix(err.Error(), "PUBLIC_BASE_URL ") {
		t.Errorf("a key without a public origin: %v", err)
	}
}

func TestEnvOr(t *testing.T) {
	if got := envOr("ATTESTA_TEST_ENV_OR_UNSET", "fallback"); got != "fallback" {
		t.Fatalf("envOr for unset value = %q, want fallback", got)
	}

	t.Setenv("ATTESTA_TEST_ENV_OR_SET", "configured")
	if got := envOr("ATTESTA_TEST_ENV_OR_SET", "fallback"); got != "configured" {
		t.Fatalf("envOr for set value = %q, want configured", got)
	}

	t.Setenv("ATTESTA_TEST_ENV_OR_EMPTY", "")
	if got := envOr("ATTESTA_TEST_ENV_OR_EMPTY", "fallback"); got != "fallback" {
		t.Fatalf("envOr for empty value = %q, want fallback", got)
	}
}

func TestListenAddrFromEnv(t *testing.T) {
	t.Setenv("ADDR", "")
	t.Setenv("PORT", "3001")
	if got := listenAddrFromEnv(); got != ":3001" {
		t.Fatalf("listenAddrFromEnv() = %q, want %q", got, ":3001")
	}

	t.Setenv("PORT", ":3003")
	if got := listenAddrFromEnv(); got != ":3003" {
		t.Fatalf("listenAddrFromEnv() = %q, want %q", got, ":3003")
	}

	t.Setenv("ADDR", "127.0.0.1:3002")
	if got := listenAddrFromEnv(); got != "127.0.0.1:3002" {
		t.Fatalf("listenAddrFromEnv() = %q, want %q", got, "127.0.0.1:3002")
	}

	t.Setenv("ADDR", "")
	t.Setenv("PORT", "")
	if got := listenAddrFromEnv(); got != ":3000" {
		t.Fatalf("listenAddrFromEnv() = %q, want %q", got, ":3000")
	}
}

func TestAppBuildDirEnvPrecedence(t *testing.T) {
	t.Setenv("ATTESTA_APP_DIR", "")
	t.Setenv("ATTESTA_ROOT_DIR", "/tmp/attesta-root")
	if got := appBuildDir(); got != filepath.Join("/tmp/attesta-root", "app", "build") {
		t.Fatalf("root dir = %q", got)
	}
	t.Setenv("ATTESTA_APP_DIR", "/explicit/app")
	if got := appBuildDir(); got != "/explicit/app" {
		t.Fatalf("app dir wins = %q", got)
	}
	t.Setenv("ATTESTA_APP_DIR", "")
	t.Setenv("ATTESTA_ROOT_DIR", "")
	if got := appBuildDir(); got != filepath.Join("..", "app", "build") {
		t.Fatalf("default = %q", got)
	}
}

func TestAttachmentMaxBytes(t *testing.T) {
	t.Run("defaults", func(t *testing.T) {
		t.Setenv("ATTACHMENT_MAX_BYTES", "")
		if got := attachmentMaxBytes(); got != 25*1024*1024 {
			t.Fatalf("attachmentMaxBytes = %d, want default", got)
		}
	})

	t.Run("custom value", func(t *testing.T) {
		t.Setenv("ATTACHMENT_MAX_BYTES", "1024")
		if got := attachmentMaxBytes(); got != 1024 {
			t.Fatalf("attachmentMaxBytes = %d, want 1024", got)
		}
	})

	t.Run("invalid value falls back", func(t *testing.T) {
		t.Setenv("ATTACHMENT_MAX_BYTES", "not-a-number")
		if got := attachmentMaxBytes(); got != 25*1024*1024 {
			t.Fatalf("attachmentMaxBytes = %d, want default", got)
		}
	})
}
