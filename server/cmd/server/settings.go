package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/account"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/publicorigin"
	"github.com/CLOSERPROJECT/attesta/server/internal/signing"
)

// settings is what main needs from the environment. What concerns one package alone, such
// as the database or the cookies, that package reads by itself.
type settings struct {
	address        string
	site           page.Settings
	appwrite       identity.Config
	platformAdmins []string // emails
	mailer         mail.Mailer
	turnstile      account.Turnstile
	cerbos         string
	appFolder      string               // the built files of /app
	appDevServer   string               // serves /app in place of appFolder; empty in production
	publicOrigin   string               // empty: unknown
	signing        *signing.Keys        // signs Passports, unless there is no key
	orgHTTP        *org.SidecarHttpPort // nil: there is no such service
	maxFileBytes   int64
}

func settingsFromEnv() (settings, error) {
	turnstile, publicOrigin := account.TurnstileFromEnv(), publicorigin.FromEnv()
	keys, err := signing.FromEnv(publicOrigin)
	if err != nil {
		return settings{}, err
	}
	return settings{
		address: listenAddrFromEnv(),
		site: page.Settings{
			Files:            os.DirFS("."),
			Assets:           "../web/dist",
			BuildVersion:     applicationVersion(),
			ViteDevServer:    strings.TrimRight(envOr("VITE_DEV_SERVER", ""), "/"),
			TurnstileSiteKey: turnstile.SiteKey(),
			PublicOrigin:     publicOrigin,
		},
		appwrite:       identity.ConfigFromEnv(),
		platformAdmins: platformAdminEmails(),
		mailer:         mail.FromEnv(),
		turnstile:      turnstile,
		cerbos:         envOr("CERBOS_URL", "http://localhost:3592"),
		appFolder:      appBuildDir(),
		appDevServer:   strings.TrimRight(envOr("APP_DEV_SERVER", ""), "/"),
		publicOrigin:   publicOrigin,
		signing:        keys,
		orgHTTP:        orgHTTPFromEnv(),
		maxFileBytes:   attachmentMaxBytes(),
	}, nil
}

// envOr takes a blank value for none.
func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func listenAddrFromEnv() string {
	if addr := envOr("ADDR", ""); addr != "" {
		return addr
	}
	port := envOr("PORT", "3000")
	if strings.HasPrefix(port, ":") {
		return port
	}
	return ":" + port
}

func platformAdminEmails() []string {
	if email, _, ok := identity.PlatformAdmin(); ok {
		return []string{email}
	}
	return nil
}

func appBuildDir() string {
	if dir := envOr("ATTESTA_APP_DIR", ""); dir != "" {
		return dir
	}
	return filepath.Join(envOr("ATTESTA_ROOT_DIR", ".."), "app", "build")
}

func orgHTTPFromEnv() *org.SidecarHttpPort {
	base := envOr("ORG_HTTP_URL", "")
	if base == "" {
		return nil
	}
	return org.NewSidecarHttpPort(base, envOr("ORG_HTTP_TOKEN", ""), nil)
}

func attachmentMaxBytes() int64 {
	value, err := strconv.ParseInt(envOr("ATTACHMENT_MAX_BYTES", ""), 10, 64)
	if err != nil || value <= 0 {
		return 25 * 1024 * 1024
	}
	return value
}
