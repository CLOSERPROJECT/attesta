package publicorigin

import "testing"

func TestNormalize(t *testing.T) {
	if got := Normalize(" https://plant.example/ "); got != "https://plant.example" {
		t.Fatalf("Normalize = %q", got)
	}
	if got := Normalize(""); got != "" {
		t.Fatalf("Normalize empty = %q", got)
	}
}

func TestFromEnv(t *testing.T) {
	t.Setenv("PUBLIC_BASE_URL", " http://localhost:3030/ ")
	if got := FromEnv(); got != "http://localhost:3030" {
		t.Fatalf("FromEnv = %q", got)
	}
	t.Setenv("PUBLIC_BASE_URL", "")
	if got := FromEnv(); got != "" {
		t.Fatalf("FromEnv unset = %q", got)
	}
}
