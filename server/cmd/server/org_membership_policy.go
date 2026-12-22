package main

import "github.com/CLOSERPROJECT/attesta/server/internal/affiliation"

func CanDeleteMember(actorKey, targetKey string) affiliation.PolicyDecision {
	if actorKey == targetKey {
		return affiliation.PolicyDecision{Reason: adminPolicySelfDelete}
	}
	return affiliation.PolicyDecision{Allowed: true}
}

func CanDeleteCatalogRole(catalogLen int, inUse bool) affiliation.PolicyDecision {
	if inUse {
		return affiliation.PolicyDecision{Reason: adminPolicyRoleInUse}
	}
	if catalogLen <= 1 {
		return affiliation.PolicyDecision{Reason: adminPolicyLastCatalogRole}
	}
	return affiliation.PolicyDecision{Allowed: true}
}

func CanEditCatalogRole(inUse bool) affiliation.PolicyDecision {
	if inUse {
		return affiliation.PolicyDecision{Reason: adminPolicyRoleInUse}
	}
	return affiliation.PolicyDecision{Allowed: true}
}
