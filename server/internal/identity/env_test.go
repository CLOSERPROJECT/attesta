package identity

import (
	"strings"
	"testing"
)

func TestConfigMissing(t *testing.T) {
	t.Parallel()
	if got := strings.Join(Config{}.Missing(), ","); got != "APPWRITE_ENDPOINT,APPWRITE_PROJECT_ID,APPWRITE_API_KEY" {
		t.Fatalf("missing = %q", got)
	}
	if got := (Config{Endpoint: "http://appwrite/v1", ProjectID: "attesta", APIKey: "k"}).Missing(); len(got) != 0 {
		t.Fatalf("missing = %q, want none", got)
	}
}
