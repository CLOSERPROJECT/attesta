package main

import "strings"

const appHomePath = "/my"

func onboardingPath() string {
	return "/my/onboarding"
}

func emailVerificationPath() string {
	return "/verify"
}

func leaveOrganizationPath() string {
	return "/my/leave-organization"
}

func streamPath(key string) string {
	return "/my/streams/" + strings.TrimSpace(key)
}

func publicStreamPath(key string) string {
	return "/streams/" + strings.TrimSpace(key)
}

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

// adminOrgStreamPath is the Platform Admin Org stream URL (ADR-0017).
func adminOrgStreamPath(org, stream string) string {
	return "/admin/streams/org/" + strings.TrimSpace(org) + "/" + strings.TrimSpace(stream) + "/"
}

func isAppHomePath(path string) bool {
	path = strings.TrimSpace(path)
	return path == appHomePath || path == appHomePath+"/"
}
