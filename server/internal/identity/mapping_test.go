package identity

import (
	"strings"
	"testing"
)

func TestIdentityAccountDisplayName(t *testing.T) {
	t.Parallel()
	cases := []struct {
		email, name, want string
	}{
		{"giovanniabb@gmail.com", "", "giovanniabb"},
		{"user@example.com", "Ada", "Ada"},
		{"@example.com", "", "user"},
		{"", "", "user"},
		{"x@" + strings.Repeat("a", 200), strings.Repeat("n", 200), strings.Repeat("n", 128)},
	}
	for _, tc := range cases {
		if got := identityAccountDisplayName(tc.email, tc.name); got != tc.want {
			t.Fatalf("identityAccountDisplayName(%q, %q) = %q, want %q", tc.email, tc.name, got, tc.want)
		}
	}
}

func TestIdentityRoleLabelsRoundTrip(t *testing.T) {
	labels := []string{
		orgAdminLabel,
		encodeRoleLabel("qa-reviewer"),
		"ignored",
		encodeRoleLabel("qa-approver"),
		encodeRoleLabel("qa-reviewer"),
	}

	roleSlugs := decodeRoleLabels(labels)

	if len(roleSlugs) != 2 {
		t.Fatalf("len(roleSlugs) = %d, want 2", len(roleSlugs))
	}
	if roleSlugs[0] != "qa-reviewer" || roleSlugs[1] != "qa-approver" {
		t.Fatalf("roleSlugs = %#v", roleSlugs)
	}
}

func TestIdentityOrgPrefsRoundTrip(t *testing.T) {
	org := Org{
		ID:         "acme",
		Slug:       "acme",
		Name:       "Acme Org",
		LogoFileID: "logo-file-1",
		Roles: []Role{
			{Slug: "qa-reviewer", Name: "QA Reviewer", Palette: "blue"},
			{Slug: "qa-approver", Name: "QA Approver", Palette: "emerald"},
		},
	}

	prefs := encodeIdentityOrgPrefs(org)
	decoded := decodeIdentityOrgFromTeam(org.ID, org.Name, prefs)

	if prefs.SchemaVersion != identityTeamPrefsSchemaVersion {
		t.Fatalf("schema version = %d, want %d", prefs.SchemaVersion, identityTeamPrefsSchemaVersion)
	}
	if decoded.ID != org.ID || decoded.Slug != org.Slug || decoded.Name != org.Name {
		t.Fatalf("decoded org = %#v", decoded)
	}
	if decoded.LogoFileID != org.LogoFileID {
		t.Fatalf("logo = %q, want %q", decoded.LogoFileID, org.LogoFileID)
	}
	if len(decoded.Roles) != 2 {
		t.Fatalf("roles = %#v", decoded.Roles)
	}
	if decoded.Roles[0].Slug != "qa-reviewer" || decoded.Roles[1].Slug != "qa-approver" {
		t.Fatalf("roles = %#v", decoded.Roles)
	}
	if decoded.Roles[0].Palette != "blue" || decoded.Roles[1].Palette != "emerald" {
		t.Fatalf("role palettes = %#v", decoded.Roles)
	}
}

func TestInviteMembershipRolesRoundTrip(t *testing.T) {
	encoded := encodeInviteMembershipRoles([]string{"qa-reviewer", "qa-approver", "qa-reviewer"}, true)
	decoded := decodeInviteMembershipRoles(encoded)

	if len(encoded) != 3 {
		t.Fatalf("encoded = %#v", encoded)
	}
	if encoded[0] != identityMembershipOwnerRole {
		t.Fatalf("team role = %q, want %q", encoded[0], identityMembershipOwnerRole)
	}
	if !decoded.IsOrgAdmin {
		t.Fatal("expected org admin")
	}
	if len(decoded.MembershipRoles) != 1 || decoded.MembershipRoles[0] != identityMembershipOwnerRole {
		t.Fatalf("membership roles = %#v", decoded.MembershipRoles)
	}
	if len(decoded.BusinessRoles) != 2 {
		t.Fatalf("business roles = %#v", decoded.BusinessRoles)
	}
	if decoded.BusinessRoles[0] != "qa-reviewer" || decoded.BusinessRoles[1] != "qa-approver" {
		t.Fatalf("business roles = %#v", decoded.BusinessRoles)
	}
}

func TestIdentityLabelsAvoidColon(t *testing.T) {
	if strings.Contains(orgAdminLabel, ":") {
		t.Fatalf("identityOrgAdminLabel = %q, contains ':'", orgAdminLabel)
	}
	if strings.Contains(roleLabelPrefix, ":") {
		t.Fatalf("identityRoleLabelPrefix = %q, contains ':'", roleLabelPrefix)
	}
	if strings.Contains(inviteRolePrefix, ":") {
		t.Fatalf("identityInviteRolePrefix = %q, contains ':'", inviteRolePrefix)
	}
	if strings.Contains(encodeRoleLabel("qa-reviewer"), ":") {
		t.Fatalf("encoded role label contains ':'")
	}
}

func TestIdentityMappingEmptySlugEdges(t *testing.T) {
	if got := decodeRoleLabels([]string{roleLabelPrefix, roleLabelPrefix + "viewer"}); len(got) != 1 || got[0] != "viewer" {
		t.Fatalf("decodeRoleLabels = %#v", got)
	}
	if got := encodeInviteMembershipRoles([]string{"", "viewer"}, false); len(got) != 2 || got[1] != inviteRolePrefix+"viewer" {
		t.Fatalf("encodeInviteMembershipRoles = %#v", got)
	}
	if got := uniqueStrings([]string{"", "a", "a", " b "}); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("uniqueStrings = %#v", got)
	}
}
