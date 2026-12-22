package main

type policyDecision struct {
	Allowed bool
	// Reason is a message key, empty when Allowed.
	Reason string
}

func CanDeleteMember(actorKey, targetKey string) policyDecision {
	if actorKey == targetKey {
		return policyDecision{Reason: adminPolicySelfDelete}
	}
	return policyDecision{Allowed: true}
}

func CanDeleteCatalogRole(catalogLen int, inUse bool) policyDecision {
	if inUse {
		return policyDecision{Reason: adminPolicyRoleInUse}
	}
	if catalogLen <= 1 {
		return policyDecision{Reason: adminPolicyLastCatalogRole}
	}
	return policyDecision{Allowed: true}
}

func CanEditCatalogRole(inUse bool) policyDecision {
	if inUse {
		return policyDecision{Reason: adminPolicyRoleInUse}
	}
	return policyDecision{Allowed: true}
}
