package signing_test

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/signing"
)

const localOrigin = "http://localhost:3000"

// inCheckout is an empty checkout in which no setting names a key.
func inCheckout(t *testing.T) (keyFile string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("ATTESTA_ROOT_DIR", root)
	for _, name := range []string{"PASSPORT_SIGNING_KEY", "PASSPORT_SIGNING_KEY_USE", "PASSPORT_FORMER_KEYS"} {
		t.Setenv(name, "")
	}
	return filepath.Join(root, ".env.signing")
}

func makeLocalKey(t *testing.T) {
	t.Helper()
	if err := signing.MakeLocalKey(); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, file string) string {
	t.Helper()
	content, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func keysAt(t *testing.T, origin string) *signing.Keys {
	t.Helper()
	keys, err := signing.FromEnv(origin)
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

func logged(t *testing.T) *bytes.Buffer {
	t.Helper()
	var lines bytes.Buffer
	log.SetOutput(&lines)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &lines
}

func TestALocalKeySignsAndStaysTheSame(t *testing.T) {
	file, lines := inCheckout(t), logged(t)
	makeLocalKey(t)
	content := read(t, file)
	if first, _, _ := strings.Cut(content, "\n"); first != "# test key, for this checkout only" {
		t.Errorf("first line %q", first)
	}
	if info, err := os.Stat(file); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("%v, %v", info.Mode(), err)
	}
	if beside, _ := os.ReadDir(filepath.Dir(file)); len(beside) != 1 {
		t.Errorf("%d files in the checkout, want only the key", len(beside))
	}

	keys := keysAt(t, localOrigin)
	if !keys.CanSign() || !keys.IsTest() || !strings.HasPrefix(keys.Name(), "did:web:localhost%3A3000#test-") {
		t.Fatalf("the key is called %q", keys.Name())
	}
	makeLocalKey(t)
	if read(t, file) != content || keysAt(t, localOrigin).Name() != keys.Name() {
		t.Error("the second time gave another key")
	}
	_, secret, _ := strings.Cut(strings.TrimSpace(content), "PASSPORT_SIGNING_KEY=")
	if secret == "" || strings.Contains(lines.String(), secret) {
		t.Error("the log shows the key, or there is none")
	}
}

func TestALocalKeyDoesNotStandInForALiveOne(t *testing.T) {
	inCheckout(t)
	makeLocalKey(t)
	t.Setenv("PASSPORT_SIGNING_KEY_USE", "live")
	if keys, err := signing.FromEnv(localOrigin); err == nil || !strings.HasPrefix(err.Error(), "PASSPORT_SIGNING_KEY ") {
		t.Errorf("%v, %v, want an error that names the setting", keys, err)
	}
}

func TestAKeyInTheSettingsWinsOverALocalOne(t *testing.T) {
	file := inCheckout(t)
	key := newKey(t)
	t.Setenv("PASSPORT_SIGNING_KEY", asSetting(t, key))
	makeLocalKey(t)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("made a key although one is set: %v", err)
	}

	t.Setenv("PASSPORT_SIGNING_KEY", "")
	makeLocalKey(t)
	t.Setenv("PASSPORT_SIGNING_KEY", asSetting(t, key))
	if name := keysAt(t, localOrigin).Name(); !strings.HasSuffix(name, thumbprint(key)) {
		t.Errorf("signs with %q", name)
	}
}

func TestALocalKeyFileIsNeverWrittenOver(t *testing.T) {
	file := inCheckout(t)
	for content, wrong := range map[string]bool{
		"":                                    false,
		"# no signatures here\n":              false,
		"PASSPORT_SIGNING_KEY=\n":             false,
		"PASSPORT_SIGNING_KEY=c2VjcmV0dGV4dA": true,
	} {
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		makeLocalKey(t)
		if read(t, file) != content {
			t.Errorf("%q was changed", content)
		}
		keys, err := signing.FromEnv(localOrigin)
		switch {
		case !wrong && (err != nil || keys.CanSign()):
			t.Errorf("%q: %v, want no key and no error", content, err)
		case wrong && (err == nil || !strings.Contains(err.Error(), file) || strings.Contains(err.Error(), "c2VjcmV0dGV4dA")):
			t.Errorf("%q: %v, want an error that names the file and not what it holds", content, err)
		}
	}
}

// Nobody asked for a local key, so it must not stop a server that worked without one.
func TestALocalKeyIsLeftOutWhereNoDIDCanBe(t *testing.T) {
	inCheckout(t)
	makeLocalKey(t)
	for _, origin := range []string{"", "http://192.168.1.5:3000", "http://127.0.0.1:3000"} {
		lines := logged(t)
		if keysAt(t, origin).CanSign() {
			t.Errorf("%q: signs", origin)
		}
		if !strings.Contains(lines.String(), "PUBLIC_BASE_URL") {
			t.Errorf("%q: the log does not say why: %s", origin, lines)
		}
	}
}

func TestWithoutACheckoutThereIsNoLocalKey(t *testing.T) {
	inCheckout(t)
	t.Setenv("ATTESTA_ROOT_DIR", "")
	t.Chdir(t.TempDir())
	makeLocalKey(t)
	if files, _ := os.ReadDir("."); len(files) != 0 {
		t.Error("wrote a key into the current folder")
	}
}

func TestALocalKeyThatCannotBeKeptIsAnError(t *testing.T) {
	inCheckout(t)
	t.Setenv("ATTESTA_ROOT_DIR", filepath.Join(t.TempDir(), "missing"))
	if err := signing.MakeLocalKey(); err == nil {
		t.Error("no error")
	}
	folder := inCheckout(t)
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := signing.FromEnv(localOrigin); err == nil {
		t.Error("no error for a file that cannot be read")
	}
}
