package main

func CanDeleteMember(actorKey, targetKey string) PolicyDecision {
	if actorKey == targetKey {
		return PolicyDecision{Reason: adminPolicySelfDelete}
	}
	return PolicyDecision{Allowed: true}
}

func CanDeleteCatalogRole(catalogLen int, inUse bool) PolicyDecision {
	if inUse {
		return PolicyDecision{Reason: adminPolicyRoleInUse}
	}
	if catalogLen <= 1 {
		return PolicyDecision{Reason: adminPolicyLastCatalogRole}
	}
	return PolicyDecision{Allowed: true}
}

func CanEditCatalogRole(inUse bool) PolicyDecision {
	if inUse {
		return PolicyDecision{Reason: adminPolicyRoleInUse}
	}
	return PolicyDecision{Allowed: true}
}
