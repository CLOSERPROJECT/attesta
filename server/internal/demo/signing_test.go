package demo

import (
	"bytes"
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/signing"
	"github.com/CLOSERPROJECT/attesta/server/internal/signing/signingtest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

const signingOrigin = "http://localhost:3000"

func logged(t *testing.T) *bytes.Buffer {
	t.Helper()
	var lines bytes.Buffer
	log.SetOutput(&lines)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &lines
}

// emptyCheckout has no setting that names a key.
func emptyCheckout(t *testing.T) (keyFile string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("ATTESTA_ROOT_DIR", root)
	for _, name := range []string{"PASSPORT_SIGNING_KEY", "PASSPORT_SIGNING_KEY_USE", "PASSPORT_FORMER_KEYS"} {
		t.Setenv(name, "")
	}
	return filepath.Join(root, ".env.signing")
}

func prepareWith(t *testing.T, policy string, seed func() error) error {
	t.Helper()
	return prepareDemoWith(t.Context(), prepareDeps{
		SeedEnabled: boolPtr(true), ReadyTimeoutSeconds: intPtr(0), Endpoint: "http://appwrite/v1", Policy: policy,
		Seed: func(context.Context, identity.Config) error { return seed() },
	}, prepareHooks{Bootstrap: func(context.Context, string) (identity.Config, error) {
		return identity.Config{ProjectID: "attesta", APIKey: "k"}, nil
	}})
}

func TestPrepareGivesACheckoutOneTestKey(t *testing.T) {
	emptyCheckout(t)
	var names []string
	for range 2 {
		if err := prepareWith(t, preparePolicyWorktree, func() error {
			keys, err := signing.FromEnv(signingOrigin)
			if err == nil && !keys.IsTest() {
				t.Error("the seed has no test key")
			}
			names = append(names, keys.Name())
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	if len(names) != 2 || names[0] != names[1] {
		t.Errorf("signs with %q, want the same key twice", names)
	}
}

func TestPrepareNeverMakesAKeyForADeployment(t *testing.T) {
	for _, policy := range []string{"", preparePolicyCoolify} {
		file := emptyCheckout(t)
		if err := prepareWith(t, policy, func() error { return nil }); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Errorf("policy %q made a key: %v", policy, err)
		}
	}
}

func TestSeedSaysWhatItSignsWith(t *testing.T) {
	emptyCheckout(t)
	key := signingtest.Key(t)
	for name, test := range map[string]struct {
		key, use string
		signs    bool
		says     string
	}{
		"no key":   {says: "without a signature"},
		"test key": {key: key, signs: true, says: "did:web:localhost%3A3000#test-"},
		"live key": {key: key, use: "live", says: "without a signature"},
	} {
		t.Setenv("PASSPORT_SIGNING_KEY", test.key)
		t.Setenv("PASSPORT_SIGNING_KEY_USE", test.use)
		keys, err := signing.FromEnv(signingOrigin)
		if err != nil {
			t.Fatal(err)
		}
		lines := logged(t)
		if signer := seedSigner(keys); (signer != nil) != test.signs {
			t.Errorf("%s: signs: %v", name, signer != nil)
		}
		if !strings.Contains(lines.String(), test.says) || strings.Contains(lines.String(), key) {
			t.Errorf("%s: the log does not say %q, or shows the key", name, test.says)
		}
	}
}

// A bad key must stop the seed before it wipes anything.
func TestSeedStopsAtAKeyThatCannotBeUsed(t *testing.T) {
	emptyCheckout(t)
	t.Setenv("PUBLIC_BASE_URL", signingOrigin)
	t.Setenv("PASSPORT_SIGNING_KEY", "bm90IGEga2V5")
	t.Setenv("MONGODB_URI", "mongodb://127.0.0.1:1/?serverSelectionTimeoutMS=1")
	if err := Seed(t.Context(), []string{"--replace"}); err == nil || !strings.HasPrefix(err.Error(), "PASSPORT_SIGNING_KEY ") {
		t.Errorf("%v", err)
	}
}

func TestSeedFixturesSignsPassports(t *testing.T) {
	keys := signingtest.Keys(t, signingOrigin)
	staging, err := seedStagingFromArgs([]string{"--days", "0"}, org.SeedTargetBoth, true, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	passports := org.NewMemoryDPPStore()
	if err := seedFixtures(t.Context(), seedDeps{
		Identity: newSeedFakeIdentity(), Store: taxonomy.NewMemoryStore(), ConfigDir: writeSeedTestConfigDir(t),
		OrgDomains: org.NewMemoryDomainStore(), OrgConfigs: org.NewMemoryConfigStore(),
		OrgDPPs: passports, OrgFiles: org.NewMemoryFileStore(),
		Replace: true, Staging: staging, Signer: keys, PublicOrigin: signingOrigin,
	}); err != nil {
		t.Fatal(err)
	}
	scope := org.FeragameScope()
	page, err := passports.List(t.Context(), org.PassportQuery{Sources: []org.PassportSource{{Org: scope.Org, Stream: scope.Stream}}, Limit: 1})
	if err != nil || len(page.Items) == 0 {
		t.Fatalf("no Passport: %v", err)
	}
	rec, err := passports.Get(t.Context(), scope, page.Items[0].SubjectID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := keys.Check(rec.Signed); err != nil {
		t.Error(err)
	}
}
