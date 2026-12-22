package main

import "strings"

// operatorOrgSlug picks the org for Org API / list SSE: PA uses explicit query org;
// affiliates keep session OrgSlug and ignore client org. No cookie (ADR-0017).
func operatorOrgSlug(isPlatformAdmin bool, sessionOrg, queryOrg string) string {
	if isPlatformAdmin {
		return strings.TrimSpace(queryOrg)
	}
	return strings.TrimSpace(sessionOrg)
}
