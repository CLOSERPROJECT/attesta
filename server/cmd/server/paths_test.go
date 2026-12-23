package main

import (
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestOnboardingPaths(t *testing.T) {
	if got := page.OnboardingPath; got != "/my/onboarding" {
		t.Fatalf("onboardingPath = %q", got)
	}
	if got := onboardingJoinPath(); got != "/my/onboarding/join" {
		t.Fatalf("onboardingJoinPath = %q", got)
	}
	if got := onboardingJoinHref("acme", 1); got != "/my/onboarding/join?q=acme" {
		t.Fatalf("onboardingJoinHref page1 = %q", got)
	}
	if got := onboardingJoinHref("acme", 2); got != "/my/onboarding/join?page=2&q=acme" {
		t.Fatalf("onboardingJoinHref page2 = %q", got)
	}
	if got := onboardingJoinHref("", 3); got != "/my/onboarding/join?page=3" {
		t.Fatalf("onboardingJoinHref browse = %q", got)
	}
	if got := onboardingRequestOrganizationPath(); got != "/my/onboarding/request-organization" {
		t.Fatalf("onboardingRequestOrganizationPath = %q", got)
	}
}

func TestPublicStreamPath(t *testing.T) {
	if got := publicStreamPath("  wf-a  "); got != "/streams/wf-a" {
		t.Fatalf("publicStreamPath = %q, want /streams/wf-a", got)
	}
	if got := publicStreamPath(""); got != "/streams/" {
		t.Fatalf("empty key = %q, want /streams/", got)
	}
}

func TestPublicHomePath(t *testing.T) {
	cases := []struct {
		cat, sub, want string
	}{
		{"supply-chain", "procurement", "/?category=supply-chain&subCategory=procurement"},
		{"  supply-chain  ", "  procurement  ", "/?category=supply-chain&subCategory=procurement"},
		{"", "procurement", "/"},
		{"supply-chain", "", "/"},
		{"", "", "/"},
		{"  ", "  ", "/"},
	}
	for _, tc := range cases {
		if got := publicHomePath(tc.cat, tc.sub); got != tc.want {
			t.Fatalf("publicHomePath(%q, %q) = %q, want %q", tc.cat, tc.sub, got, tc.want)
		}
	}
}
