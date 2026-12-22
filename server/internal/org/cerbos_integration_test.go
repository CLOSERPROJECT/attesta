//go:build integration
// +build integration

package org

import (
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestCommitRegisterIntegrationCerbosPolicy(t *testing.T) {
	auth := integrationCerbos(t)
	c, domains, _ := testTaskCommitter(t, auth)

	allowOp := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"administration"}}
	if _, err := c.Commit(t.Context(), FeragameScope(), allowOp, CommitRequest{
		TaskPath: "intake/truckArrive",
		Value:    truckArriveValue(),
		Mint:     startingNewMint(),
	}); err != nil {
		t.Fatalf("administration should be allowed by living policy: %v", err)
	}

	denyDomains := NewMemoryDomainStore()
	denyConfigs := NewMemoryConfigStore()
	if _, err := SeedFixtureConfigStore(denyConfigs); err != nil {
		t.Fatal(err)
	}
	denyCommitter := &TaskCommitter{
		Domains:    denyDomains,
		Configs:    denyConfigs,
		Authorizer: auth,
		Now:        func() time.Time { return time.Date(2026, 10, 29, 15, 0, 0, 0, time.UTC) },
	}
	_, err := denyCommitter.Commit(t.Context(), FeragameScope(), OperatorIdentity{
		UserID: "gio", Org: "feragame", Roles: []string{"logistic"},
	}, CommitRequest{
		TaskPath: "intake/truckArrive",
		Value:    truckArriveValue(),
		Mint:     startingNewMint(),
	})
	var ce *Refusal
	if err == nil || !asRefusal(err, &ce) || ce.Code != CodeRoleNotAllowed {
		t.Fatalf("logistic should be denied: %v", err)
	}
	if _, getErr := denyDomains.GetOpen(t.Context(), FeragameScope()); getErr == nil {
		t.Fatal("domain should remain unset on deny")
	}
	_ = domains
}

// The unit tests run these rules against roleAuthorizer; here the real policy gives the same answers.
func TestTaskRulesIntegrationCerbosPolicy(t *testing.T) {
	auth := integrationCerbos(t)
	testTaskRules(t, auth)
	testTaskRulesOtherOrganization(t, auth)
	testUploadRule(t, auth)
	testCommitRoleRule(t, auth)
}

// integrationCerbos skips only where nobody named a Cerbos: with CERBOS_URL set, one that does not
// answer fails.
func integrationCerbos(t *testing.T) *CerbosAuthorizer {
	t.Helper()
	cerbosURL := strings.TrimSpace(os.Getenv("CERBOS_URL"))
	named := cerbosURL != ""
	if !named {
		cerbosURL = "http://localhost:3592"
	}
	if !cerbosHealthy(cerbosURL) {
		if named {
			t.Fatalf("cerbos does not answer at %s", cerbosURL)
		}
		t.Skipf("skip: no cerbos at %s, and CERBOS_URL is not set", cerbosURL)
	}
	return NewCerbosAuthorizer(cerbosURL, http.DefaultClient, time.Now)
}

func cerbosHealthy(url string) bool {
	endpoint := strings.TrimSuffix(url, "/") + "/_cerbos/health"
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
