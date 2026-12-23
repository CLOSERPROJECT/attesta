package organization

type policyDecision struct {
	Allowed bool
	// Reason is a message key, empty when Allowed.
	Reason string
}

func canDeleteMember(actorKey, targetKey string) policyDecision {
	if actorKey == targetKey {
		return policyDecision{Reason: policySelfDelete}
	}
	return policyDecision{Allowed: true}
}

func canDeleteCatalogRole(catalogLen int, inUse bool) policyDecision {
	if inUse {
		return policyDecision{Reason: policyRoleInUse}
	}
	if catalogLen <= 1 {
		return policyDecision{Reason: policyLastCatalogRole}
	}
	return policyDecision{Allowed: true}
}

func canEditCatalogRole(inUse bool) policyDecision {
	if inUse {
		return policyDecision{Reason: policyRoleInUse}
	}
	return policyDecision{Allowed: true}
}

const (
	policySelfDelete         = "admin_policy_self_delete"
	policyLastCatalogRole    = "admin_policy_last_catalog_role"
	policyRoleInUse          = "admin_policy_role_in_use"
	policySoleOrgAdminDemote = "admin_policy_sole_org_admin_demote"
)
