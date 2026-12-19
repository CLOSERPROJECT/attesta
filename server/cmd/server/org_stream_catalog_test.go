package main

import (
	"context"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

func TestMergeAdminOrgCatalogStreamsUsesDomainInstanceCounts(t *testing.T) {
	store := NewMemoryStore()
	server := newStreamsAdminServer(t, store)
	server.ensureOrgStores()
	if _, err := org.SeedDemo(t.Context(), server.orgDomains, server.orgConfigs, org.SeedOptions{
		Target: org.SeedTargetFeragameConfig,
	}); err != nil {
		t.Fatal(err)
	}
	if err := org.StageParallelTruckMatrix(t.Context(), server.orgDomains, server.orgConfigs, server.orgDPPs); err != nil {
		t.Fatal(err)
	}
	server.identity = &fakeIdentityStore{
		listOrganizationsFunc: func(context.Context) ([]IdentityOrg, error) {
			return []IdentityOrg{{Slug: "feragame", Name: "Feragame"}}, nil
		},
	}

	accessibleKeys := []string{}
	cardsByKey := map[string]ManagedPublicStreamCardView{}
	catalog := map[string]RuntimeConfig{}
	if err := server.mergeAdminOrgCatalogStreams(t.Context(), nil, &accessibleKeys, cardsByKey, catalog); err != nil {
		t.Fatal(err)
	}

	key := adminOrgCatalogKey("feragame", "pv-recovery")
	managed, ok := cardsByKey[key]
	if !ok {
		t.Fatalf("missing PA Org card %q in %#v", key, cardsByKey)
	}
	// Matrix fixture stages two active trucks; PA counts use OperatorIdentity{Org} only.
	if managed.Card.InstanceCount != 2 {
		t.Fatalf("InstanceCount = %d, want 2 (Domain via ListStreamInstances)", managed.Card.InstanceCount)
	}
	if managed.Card.ActiveCount != 2 {
		t.Fatalf("ActiveCount = %d, want 2", managed.Card.ActiveCount)
	}
	if managed.Card.Href != adminOrgStreamPath("feragame", "pv-recovery") {
		t.Fatalf("Href = %q, want admin Org stream path", managed.Card.Href)
	}
	if managed.CanEdit || managed.CanDelete || managed.CanClone || managed.Startable {
		t.Fatalf("management flags must stay false: %#v", managed)
	}
}
