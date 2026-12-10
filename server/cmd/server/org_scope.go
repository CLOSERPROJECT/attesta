package main

import (
	"net/url"
	"strings"
)

// operatorOrgSlug picks the org for Org API / list SSE: PA uses explicit query org;
// affiliates keep session OrgSlug and ignore client org. No cookie (ADR-0017).
func operatorOrgSlug(isPlatformAdmin bool, sessionOrg, queryOrg string) string {
	if isPlatformAdmin {
		return strings.TrimSpace(queryOrg)
	}
	return strings.TrimSpace(sessionOrg)
}

// orgEventsURL builds the stamped /api/org/events URL for list SSE. Empty stream → "".
// Non-empty orgScope adds &org= (PA needs it; affiliates may stamp too — gate ignores).
func orgEventsURL(stream, orgScope string) string {
	stream = strings.TrimSpace(stream)
	if stream == "" {
		return ""
	}
	u := "/api/org/events?stream=" + url.QueryEscape(stream)
	if org := strings.TrimSpace(orgScope); org != "" {
		u += "&org=" + url.QueryEscape(org)
	}
	return u
}
