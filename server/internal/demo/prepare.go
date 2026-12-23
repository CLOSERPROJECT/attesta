package demo

import (
	"context"
	"fmt"

	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/signing"
)

const defaultAppwriteReadyTimeoutSeconds = 120

// Prepare host policies (ADR-0004). Empty Policy means coolify.
const (
	preparePolicyCoolify  = "coolify"
	preparePolicyWorktree = "worktree"
)

type prepareDeps struct {
	// Non-nil overrides ATTESTA_SEED.
	SeedEnabled *bool

	// Appwrite API base (…/v1). HealthURL defaults to Endpoint+"/health".
	Endpoint  string
	HealthURL string

	// Nil reads ATTESTA_APPWRITE_READY_TIMEOUT_SECONDS (default 120). Zero skips the probe.
	ReadyTimeoutSeconds *int

	EnvFilePath string

	// Empty or "coolify" hard-fails; "worktree" soft-skips with warnings, and gives the
	// checkout a test key to sign Passports with.
	Policy string

	HTTPClient *http.Client

	// Nil → return after bootstrap (env file may still be written for Server restart).
	Seed func(ctx context.Context, creds identity.Config) error
}

// The steps that reach Appwrite, so a test can stand in for them; seeding is on prepareDeps.
type prepareHooks struct {
	Wait      func(ctx context.Context, healthURL string, timeoutSec int) error
	Bootstrap func(ctx context.Context, keysFile string) (identity.Config, error)
}

func defaultPrepareHooks(client *http.Client) prepareHooks {
	if client == nil {
		client = http.DefaultClient
	}
	return prepareHooks{
		Wait: func(ctx context.Context, healthURL string, timeoutSec int) error {
			return identity.WaitReady(ctx, client, healthURL, timeoutSec)
		},
		Bootstrap: identity.Bootstrap,
	}
}

// Wait → bootstrap → seed when enabled. prepare→seed passes credentials by value;
// the on-disk env file is only there for the server when it restarts.
// Standalone seed applies the file; prepare does not. Disabled seed is a no-op success.
func prepareDemo(ctx context.Context, deps prepareDeps) error {
	return prepareDemoWith(ctx, deps, defaultPrepareHooks(deps.HTTPClient))
}

func prepareDemoWith(ctx context.Context, deps prepareDeps, hooks prepareHooks) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !prepareSeedEnabled(deps) {
		return nil
	}

	deps = normalizePrepareDeps(deps)
	timeoutSec := prepareReadyTimeout(deps)

	if timeoutSec != 0 {
		waitFn := hooks.Wait
		if waitFn == nil {
			waitFn = defaultPrepareHooks(deps.HTTPClient).Wait
		}
		if err := waitFn(ctx, deps.HealthURL, timeoutSec); err != nil {
			return err
		}
	}

	soft, err := preparePolicyIsSoft(deps.Policy)
	if err != nil {
		return err
	}

	if soft {
		if err := signing.MakeLocalKey(); err != nil {
			return fmt.Errorf("prepare: test key: %w", err)
		}
	}

	bootstrapFn := hooks.Bootstrap
	if bootstrapFn == nil {
		bootstrapFn = identity.Bootstrap
	}
	fromBootstrap, bootstrapErr := bootstrapFn(ctx, deps.EnvFilePath)
	// Prepare's own endpoint wins over the one bootstrap read.
	fromBootstrap.Endpoint = deps.Endpoint

	ambient := identity.ConfigFromEnv()
	creds, usedAmbient, err := prepareCredentialsAfterBootstrap(soft, bootstrapErr, fromBootstrap, ambient)
	if err != nil {
		return err
	}
	if usedAmbient {
		log.Printf("warning: attesta bootstrap failed; continuing with existing APPWRITE_* credentials: %v", bootstrapErr)
	}

	skip, err := prepareSeedCredentialGate(soft, creds)
	if err != nil {
		return err
	}
	if skip {
		missing := creds.Missing()
		log.Printf("skipping attesta seed: prepare: missing %s (or run mise run seed later)", strings.Join(missing, ", "))
		return nil
	}

	if deps.Seed == nil {
		return nil
	}
	if err := deps.Seed(ctx, creds); err != nil {
		return fmt.Errorf("prepare: seed: %w", err)
	}
	return nil
}

func prepareSeedEnabled(deps prepareDeps) bool {
	if deps.SeedEnabled != nil {
		return *deps.SeedEnabled
	}
	return attestaSeedEnabled(os.Getenv("ATTESTA_SEED"))
}

func normalizePreparePolicy(policy string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(policy)) {
	case "", preparePolicyCoolify:
		return preparePolicyCoolify, nil
	case preparePolicyWorktree:
		return preparePolicyWorktree, nil
	default:
		return "", fmt.Errorf("prepare: unknown policy %q (want coolify or worktree)", policy)
	}
}

func preparePolicyIsSoft(policy string) (bool, error) {
	normalized, err := normalizePreparePolicy(policy)
	if err != nil {
		return false, err
	}
	return normalized == preparePolicyWorktree, nil
}

func attestaSeedEnabled(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func normalizePrepareDeps(deps prepareDeps) prepareDeps {
	deps.Endpoint = strings.TrimRight(strings.TrimSpace(deps.Endpoint), "/")
	deps.HealthURL = strings.TrimSpace(deps.HealthURL)
	deps.EnvFilePath = strings.TrimSpace(deps.EnvFilePath)
	if deps.Endpoint == "" {
		deps.Endpoint = strings.TrimRight(strings.TrimSpace(identity.ConfigFromEnv().EndpointOrDefault()), "/")
	}
	if deps.HealthURL == "" {
		deps.HealthURL = deps.Endpoint + "/health"
	}
	return deps
}

func prepareReadyTimeout(deps prepareDeps) int {
	if deps.ReadyTimeoutSeconds != nil {
		return *deps.ReadyTimeoutSeconds
	}
	raw := strings.TrimSpace(os.Getenv("ATTESTA_APPWRITE_READY_TIMEOUT_SECONDS"))
	if raw == "" {
		return defaultAppwriteReadyTimeoutSeconds
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return defaultAppwriteReadyTimeoutSeconds
	}
	return n
}

// Soft policy falls back to ambient on bootstrap error; hard returns the error.
// usedAmbient is true when soft fallback was taken (caller may log).
func prepareCredentialsAfterBootstrap(
	soft bool,
	bootstrapErr error,
	fromBootstrap, ambient identity.Config,
) (creds identity.Config, usedAmbient bool, err error) {
	if bootstrapErr != nil {
		if !soft {
			return identity.Config{}, false, fmt.Errorf("prepare: bootstrap: %w", bootstrapErr)
		}
		return ambient, true, nil
	}
	return fromBootstrap, false, nil
}

// Soft + missing → skip seed (no error). Hard + missing → error.
func prepareSeedCredentialGate(soft bool, creds identity.Config) (skip bool, err error) {
	missing := creds.Missing()
	if len(missing) == 0 {
		return false, nil
	}
	msg := "prepare: missing " + strings.Join(missing, ", ")
	if soft {
		return true, nil
	}
	return false, fmt.Errorf("%s", msg)
}
