package affiliation

import "github.com/CLOSERPROJECT/attesta/server/internal/identity"

type PolicyDecision struct {
	Allowed bool
	// Reason is a message key, empty when Allowed.
	Reason string
}

const (
	ReasonSoleOrgAdminDemote = "admin_policy_sole_org_admin_demote"
	ReasonSoleOrgAdminLeave  = "admin_policy_sole_org_admin_leave"
)

// CountOrgAdmins returns how many non-platform-admin users hold Org admin standing.
func CountOrgAdmins(users []identity.User) int {
	n := 0
	for _, user := range users {
		if identity.IsPlatformAdmin(user.Email) {
			continue
		}
		if user.IsOrgAdmin {
			n++
		}
	}
	return n
}

func CanChangeOrgAdmin(targetIsAdmin, wantAdmin bool, otherAdminCount int) PolicyDecision {
	if targetIsAdmin && !wantAdmin && otherAdminCount == 0 {
		return PolicyDecision{Reason: ReasonSoleOrgAdminDemote}
	}
	return PolicyDecision{Allowed: true}
}

func CanLeaveOrganization(isOrgAdmin bool, adminCount int) PolicyDecision {
	if !isOrgAdmin {
		return PolicyDecision{Allowed: true}
	}
	if adminCount < 2 {
		return PolicyDecision{Reason: ReasonSoleOrgAdminLeave}
	}
	return PolicyDecision{Allowed: true}
}
