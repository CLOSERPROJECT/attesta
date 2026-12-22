package main

import (
	"net/url"
	"strings"
)

const appHomePath = "/my"

func onboardingPath() string {
	return "/my/onboarding"
}

func emailVerificationPath() string {
	return "/verify"
}

func emailVerificationConfirmPath() string {
	return "/verify/confirm"
}

func onboardingJoinPath() string {
	return "/my/onboarding/join"
}

func onboardingRequestOrganizationPath() string {
	return "/my/onboarding/request-organization"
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

// publicHomePath is the landing URL for a taxonomy leaf filter.
// Both slugs required; otherwise returns "/".
func publicHomePath(categorySlug, subCategorySlug string) string {
	cat := strings.TrimSpace(categorySlug)
	sub := strings.TrimSpace(subCategorySlug)
	if cat == "" || sub == "" {
		return "/"
	}
	return "/?" + url.Values{
		"category":    {cat},
		"subCategory": {sub},
	}.Encode()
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

// adminStreamPath takes a streams.Review Ref.
func adminStreamPath(ref string) string {
	return adminPath("streams/calculated/" + url.PathEscape(ref))
}

func adminOrgStreamInstancePath(org, stream, instance string) string {
	return adminOrgStreamPath(org, stream) + strings.TrimSpace(instance) + "/"
}
