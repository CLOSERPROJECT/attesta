package organization

import (
	"net/url"
	"testing"
)

func TestFormRequestsOrgAdmin(t *testing.T) {
	if formRequestsOrgAdmin(nil) {
		t.Fatal("nil form must not request Org admin")
	}
	for _, raw := range []string{"1", "true", "ON", "yes"} {
		if !formRequestsOrgAdmin(url.Values{"is_org_admin": {raw}}) {
			t.Fatalf("expected Org admin for %q", raw)
		}
	}
	if formRequestsOrgAdmin(url.Values{"is_org_admin": {"0"}}) {
		t.Fatal("0 must not request Org admin")
	}
}
