package main

import (
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestStagePath(t *testing.T) {
	if got := stagePath("  wf-a  "); got != "/my/streams/wf-a" {
		t.Fatalf("stagePath = %q", got)
	}
}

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

func TestReadOnlyStagePath(t *testing.T) {
	cases := []struct {
		org, stream, want string
	}{
		{"feragame", "pv-recovery", "/admin/streams/org/feragame/pv-recovery/"},
		{"  feragame  ", "  pv-recovery  ", "/admin/streams/org/feragame/pv-recovery/"},
		{"acme", "intake", "/admin/streams/org/acme/intake/"},
	}
	for _, tc := range cases {
		if got := readOnlyStagePath(org.Scope{Org: tc.org, Stream: tc.stream}); got != tc.want {
			t.Fatalf("readOnlyStagePath(%q, %q) = %q, want %q", tc.org, tc.stream, got, tc.want)
		}
	}
}

func TestReadOnlyInstancePath(t *testing.T) {
	cases := []struct {
		org, stream, instance, want string
	}{
		{"feragame", "pv-recovery", "261102-1", "/admin/streams/org/feragame/pv-recovery/261102-1/"},
		{"  feragame  ", "  pv-recovery  ", "  T1  ", "/admin/streams/org/feragame/pv-recovery/T1/"},
		{"acme", "intake", "inst-9", "/admin/streams/org/acme/intake/inst-9/"},
	}
	for _, tc := range cases {
		if got := readOnlyInstancePath(org.Scope{Org: tc.org, Stream: tc.stream}, tc.instance); got != tc.want {
			t.Fatalf("readOnlyInstancePath(%q, %q, %q) = %q, want %q", tc.org, tc.stream, tc.instance, got, tc.want)
		}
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
