package main

import "strings"

const (
	appHomePath    = "/my"
	onboardingPath = "/my/onboarding"
)

// organizationPath joins /my/organization with rest.
// rest may be "profile", "/roles", or "roles?x=1".
func organizationPath(rest string) string {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "/my/organization"
	}
	rest = strings.TrimPrefix(rest, "/")
	return "/my/organization/" + rest
}

// adminPath joins /admin with rest.
// rest may be "organizations", "/categories", or "organizations/logo/{id}".
func adminPath(rest string) string {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "/admin"
	}
	rest = strings.TrimPrefix(rest, "/")
	return "/admin/" + rest
}
