package identity

import "strings"

const (
	orgAdminLabel                  = "attestaOrgAdmin"
	roleLabelPrefix                = "r"
	inviteRolePrefix               = "i"
	identityMembershipOwnerRole    = "owner"
	identityMembershipMemberRole   = "member"
	identityTeamPrefsSchemaVersion = 1
)

type identityInviteRoles struct {
	IsOrgAdmin      bool
	MembershipRoles []string
	BusinessRoles   []string
}

// identityAccountDisplayName returns an Appwrite-safe account name (1–128 chars).
// When name is empty, the email local part is used so open signup can omit a name field.
func identityAccountDisplayName(email, name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		local, _, _ := strings.Cut(strings.TrimSpace(email), "@")
		name = strings.TrimSpace(local)
	}
	if name == "" {
		name = "user"
	}
	if len(name) > 128 {
		return name[:128]
	}
	return name
}

func encodeRoleLabel(slug string) string {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return ""
	}
	return roleLabelPrefix + slug
}

func decodeRoleLabels(labels []string) []string {
	roleSlugs := make([]string, 0, len(labels))
	for _, label := range labels {
		label = strings.TrimSpace(label)
		if !strings.HasPrefix(label, roleLabelPrefix) {
			continue
		}
		slug := strings.TrimSpace(strings.TrimPrefix(label, roleLabelPrefix))
		if slug == "" {
			continue
		}
		roleSlugs = append(roleSlugs, slug)
	}
	return uniqueStrings(roleSlugs)
}

func encodeIdentityOrgPrefs(org Org) appwriteTeamPrefs {
	return appwriteTeamPrefs{
		SchemaVersion: identityTeamPrefsSchemaVersion,
		Slug:          strings.TrimSpace(org.Slug),
		LogoFileID:    strings.TrimSpace(org.LogoFileID),
		Roles:         append([]Role(nil), org.Roles...),
	}
}

func decodeIdentityOrgFromTeam(id, name string, prefs appwriteTeamPrefs) Org {
	slug := strings.TrimSpace(prefs.Slug)
	if slug == "" {
		slug = strings.TrimSpace(id)
	}
	return Org{
		ID:         strings.TrimSpace(id),
		Slug:       slug,
		Name:       strings.TrimSpace(name),
		LogoFileID: strings.TrimSpace(prefs.LogoFileID),
		Roles:      append([]Role(nil), prefs.Roles...),
	}
}

func encodeInviteMembershipRoles(roleSlugs []string, isOrgAdmin bool) []string {
	roles := []string{identityMembershipMemberRole}
	if isOrgAdmin {
		roles[0] = identityMembershipOwnerRole
	}
	for _, slug := range uniqueStrings(roleSlugs) {
		if slug == "" {
			continue
		}
		roles = append(roles, inviteRolePrefix+slug)
	}
	return roles
}

func foreignLabels(labels []string) []string {
	out := make([]string, 0, len(labels))
	for _, label := range labels {
		if !isManagedLabel(label) {
			out = append(out, strings.TrimSpace(label))
		}
	}
	return out
}

func userLabels(foreign, roleSlugs []string, isOrgAdmin bool) []string {
	labels := append([]string(nil), foreign...)
	for _, roleSlug := range roleSlugs {
		labels = append(labels, encodeRoleLabel(roleSlug))
	}
	if isOrgAdmin {
		labels = append(labels, orgAdminLabel)
	}
	return uniqueStrings(labels)
}

func isManagedLabel(label string) bool {
	label = strings.TrimSpace(label)
	if strings.EqualFold(label, orgAdminLabel) {
		return true
	}
	return strings.HasPrefix(label, roleLabelPrefix)
}

func decodeInviteMembershipRoles(roles []string) identityInviteRoles {
	decoded := identityInviteRoles{
		MembershipRoles: []string{identityMembershipMemberRole},
	}
	for _, role := range roles {
		role = strings.TrimSpace(role)
		switch {
		case strings.EqualFold(role, identityMembershipOwnerRole):
			decoded.IsOrgAdmin = true
			decoded.MembershipRoles = []string{identityMembershipOwnerRole}
		case strings.EqualFold(role, identityMembershipMemberRole):
		case strings.HasPrefix(role, inviteRolePrefix):
			slug := strings.TrimSpace(strings.TrimPrefix(role, inviteRolePrefix))
			if slug != "" {
				decoded.BusinessRoles = append(decoded.BusinessRoles, slug)
			}
		}
	}
	decoded.BusinessRoles = uniqueStrings(decoded.BusinessRoles)
	return decoded
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}
