package affiliation

import (
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
)

func TestCountOrgAdmins(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "secret")

	tests := []struct {
		name  string
		users []identity.User
		want  int
	}{
		{name: "empty", want: 0},
		{
			name: "counts org admins only",
			users: []identity.User{
				{ID: "a", IsOrgAdmin: true},
				{ID: "m", IsOrgAdmin: false},
				{ID: "b", IsOrgAdmin: true},
			},
			want: 2,
		},
		{
			name: "skips platform admin identity users",
			users: []identity.User{
				{ID: "a", Email: "owner@example.com", IsOrgAdmin: true},
				{ID: "p", Email: "admin@example.com", IsOrgAdmin: true},
			},
			want: 1,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CountOrgAdmins(tc.users); got != tc.want {
				t.Fatalf("CountOrgAdmins = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestCanChangeOrgAdmin(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                     string
		targetIsAdmin, wantAdmin bool
		otherAdminCount          int
		wantAllowed              bool
		wantReason               string
	}{
		{name: "promote member", targetIsAdmin: false, wantAdmin: true, otherAdminCount: 0, wantAllowed: true},
		{name: "keep admin", targetIsAdmin: true, wantAdmin: true, otherAdminCount: 0, wantAllowed: true},
		{name: "demote with peers", targetIsAdmin: true, wantAdmin: false, otherAdminCount: 1, wantAllowed: true},
		{
			name:            "demote sole denied",
			targetIsAdmin:   true,
			wantAdmin:       false,
			otherAdminCount: 0,
			wantAllowed:     false,
			wantReason:      ReasonSoleOrgAdminDemote,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := CanChangeOrgAdmin(tc.targetIsAdmin, tc.wantAdmin, tc.otherAdminCount)
			if got.Allowed != tc.wantAllowed || got.Reason != tc.wantReason {
				t.Fatalf("CanChangeOrgAdmin = %+v, want Allowed=%v Reason=%q", got, tc.wantAllowed, tc.wantReason)
			}
		})
	}
}

func TestCanLeaveOrganization(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		isOrgAdmin  bool
		adminCount  int
		wantAllowed bool
		wantReason  string
	}{
		{name: "member always", isOrgAdmin: false, adminCount: 1, wantAllowed: true},
		{name: "admin with peer", isOrgAdmin: true, adminCount: 2, wantAllowed: true},
		{
			name:        "sole admin denied",
			isOrgAdmin:  true,
			adminCount:  1,
			wantAllowed: false,
			wantReason:  ReasonSoleOrgAdminLeave,
		},
		{
			name:        "zero admins denied for admin",
			isOrgAdmin:  true,
			adminCount:  0,
			wantAllowed: false,
			wantReason:  ReasonSoleOrgAdminLeave,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := CanLeaveOrganization(tc.isOrgAdmin, tc.adminCount)
			if got.Allowed != tc.wantAllowed || got.Reason != tc.wantReason {
				t.Fatalf("CanLeaveOrganization = %+v, want Allowed=%v Reason=%q", got, tc.wantAllowed, tc.wantReason)
			}
		})
	}
}
