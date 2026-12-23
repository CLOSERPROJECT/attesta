package page

import "strings"

const (
	HomePath        = "/my"
	OnboardingPath  = "/my/onboarding"
	VerifyEmailPath = "/verify"
)

// OrganizationPath joins /my/organization with rest.
// rest may be "profile", "/roles", or "roles?x=1".
func OrganizationPath(rest string) string {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "/my/organization"
	}
	rest = strings.TrimPrefix(rest, "/")
	return "/my/organization/" + rest
}

// AdminPath joins /admin with rest.
// rest may be "organizations", "/categories", or "organizations/logo/{id}".
func AdminPath(rest string) string {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "/admin"
	}
	rest = strings.TrimPrefix(rest, "/")
	return "/admin/" + rest
}
