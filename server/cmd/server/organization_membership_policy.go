package main

type policyDecision struct {
	Allowed bool
	// Reason is a message key, empty when Allowed.
	Reason string
}

func canDeleteMember(actorKey, targetKey string) policyDecision {
	if actorKey == targetKey {
		return policyDecision{Reason: adminPolicySelfDelete}
	}
	return policyDecision{Allowed: true}
}

func canDeleteCatalogRole(catalogLen int, inUse bool) policyDecision {
	if inUse {
		return policyDecision{Reason: adminPolicyRoleInUse}
	}
	if catalogLen <= 1 {
		return policyDecision{Reason: adminPolicyLastCatalogRole}
	}
	return policyDecision{Allowed: true}
}

func canEditCatalogRole(inUse bool) policyDecision {
	if inUse {
		return policyDecision{Reason: adminPolicyRoleInUse}
	}
	return policyDecision{Allowed: true}
}

const (
	adminPolicySelfDelete         = "admin_policy_self_delete"
	adminPolicyLastCatalogRole    = "admin_policy_last_catalog_role"
	adminPolicyRoleInUse          = "admin_policy_role_in_use"
	adminPolicySoleOrgAdminDemote = "admin_policy_sole_org_admin_demote"
)
