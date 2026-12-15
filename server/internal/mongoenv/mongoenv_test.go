package mongoenv

import "testing"

func TestURI(t *testing.T) {
	t.Setenv("MONGODB_URI", "")
	if got := URI(); got != defaultURI {
		t.Fatalf("URI() = %q, want default %q", got, defaultURI)
	}
	t.Setenv("MONGODB_URI", "mongodb://example:27017")
	if got := URI(); got != "mongodb://example:27017" {
		t.Fatalf("URI() = %q, want env value", got)
	}
}
