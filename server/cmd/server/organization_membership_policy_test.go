package main

import "testing"

func TestCanDeleteMember(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                string
		actorKey, targetKey string
		wantAllowed         bool
		wantReason          string
	}{
		{name: "peer allowed", actorKey: "admin-1", targetKey: "member-1", wantAllowed: true},
		{
			name:        "self denied",
			actorKey:    "admin-1",
			targetKey:   "admin-1",
			wantAllowed: false,
			wantReason:  adminPolicySelfDelete,
		},
		{name: "empty keys treated as match denied", actorKey: "", targetKey: "", wantAllowed: false, wantReason: adminPolicySelfDelete},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := CanDeleteMember(tc.actorKey, tc.targetKey)
			if got.Allowed != tc.wantAllowed || got.Reason != tc.wantReason {
				t.Fatalf("CanDeleteMember = %+v, want Allowed=%v Reason=%q", got, tc.wantAllowed, tc.wantReason)
			}
		})
	}
}

func TestCanDeleteCatalogRole(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		catalogLen  int
		inUse       bool
		wantAllowed bool
		wantReason  string
	}{
		{name: "unused with peers", catalogLen: 2, inUse: false, wantAllowed: true},
		{name: "in use", catalogLen: 3, inUse: true, wantAllowed: false, wantReason: adminPolicyRoleInUse},
		{name: "last role", catalogLen: 1, inUse: false, wantAllowed: false, wantReason: adminPolicyLastCatalogRole},
		{name: "in use wins over last", catalogLen: 1, inUse: true, wantAllowed: false, wantReason: adminPolicyRoleInUse},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := CanDeleteCatalogRole(tc.catalogLen, tc.inUse)
			if got.Allowed != tc.wantAllowed || got.Reason != tc.wantReason {
				t.Fatalf("CanDeleteCatalogRole = %+v, want Allowed=%v Reason=%q", got, tc.wantAllowed, tc.wantReason)
			}
		})
	}
}

func TestCanEditCatalogRole(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		inUse       bool
		wantAllowed bool
		wantReason  string
	}{
		{name: "unused", inUse: false, wantAllowed: true},
		{name: "in use", inUse: true, wantAllowed: false, wantReason: adminPolicyRoleInUse},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := CanEditCatalogRole(tc.inUse)
			if got.Allowed != tc.wantAllowed || got.Reason != tc.wantReason {
				t.Fatalf("CanEditCatalogRole = %+v, want Allowed=%v Reason=%q", got, tc.wantAllowed, tc.wantReason)
			}
		})
	}
}
