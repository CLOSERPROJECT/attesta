package palette

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestKeysMatchCSS(t *testing.T) {
	cssPath := filepath.Join("..", "..", "..", "web", "src", "styles", "role-palette.css")
	raw, err := os.ReadFile(cssPath)
	if err != nil {
		t.Fatalf("read role palette css: %v", err)
	}

	re := regexp.MustCompile(`\[data-role-palette="([^"]+)"\]`)
	matches := re.FindAllStringSubmatch(string(raw), -1)
	if len(matches) == 0 {
		t.Fatal("no data-role-palette selectors found in role-palette.css")
	}

	cssKeys := make(map[string]bool, len(matches))
	for _, match := range matches {
		cssKeys[match[1]] = true
	}

	goSet := make(map[string]bool, len(Keys))
	for _, key := range Keys {
		goSet[key] = true
		if !cssKeys[key] {
			t.Errorf("Keys contains %q but role-palette.css does not", key)
		}
	}

	for key := range cssKeys {
		if key == Fallback {
			continue
		}
		if !goSet[key] {
			t.Errorf("role-palette.css contains %q but Keys does not", key)
		}
	}
	if !cssKeys[Fallback] {
		t.Errorf("role-palette.css lacks %q", Fallback)
	}
}

func TestValid(t *testing.T) {
	for _, name := range Keys {
		if !Valid(name) {
			t.Errorf("Valid(%q) = false", name)
		}
	}
	for _, name := range []string{Fallback, "#ff0000", "", "Cyan", "not-a-hue"} {
		if Valid(name) {
			t.Errorf("Valid(%q) = true", name)
		}
	}
}
