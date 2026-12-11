package main

import "testing"

func TestStreamPath(t *testing.T) {
	if got := streamPath("  wf-a  "); got != "/my/streams/wf-a" {
		t.Fatalf("streamPath = %q", got)
	}
}

func TestStreamInstancePath(t *testing.T) {
	if got := streamInstancePath("wf-a", "abc123"); got != "/my/streams/wf-a/instance/abc123" {
		t.Fatalf("streamInstancePath = %q", got)
	}
}

func TestSubstepHeadingID(t *testing.T) {
	if got := substepHeadingID("1.1"); got != "substep-1-1-heading" {
		t.Fatalf("substepHeadingID(1.1) = %q", got)
	}
	if got := substepHeadingID(" 2.10 "); got != "substep-2-10-heading" {
		t.Fatalf("substepHeadingID(2.10) = %q", got)
	}
}

func TestStreamInstanceSubstepPath(t *testing.T) {
	want := "/my/streams/wf-a/instance/abc123?substep=1.1#substep-1-1-heading"
	if got := streamInstanceSubstepPath("wf-a", "abc123", "1.1"); got != want {
		t.Fatalf("streamInstanceSubstepPath = %q, want %q", got, want)
	}
	if got := streamInstanceSubstepPath("wf-a", "abc123", ""); got != "/my/streams/wf-a/instance/abc123" {
		t.Fatalf("empty substep = %q", got)
	}
}

func TestOrganizationPath(t *testing.T) {
	cases := []struct {
		rest string
		want string
	}{
		{"", "/my/organization"},
		{"profile", "/my/organization/profile"},
		{"/roles", "/my/organization/roles"},
		{"formata-builder?stream=x", "/my/organization/formata-builder?stream=x"},
	}
	for _, tc := range cases {
		if got := organizationPath(tc.rest); got != tc.want {
			t.Fatalf("organizationPath(%q) = %q, want %q", tc.rest, got, tc.want)
		}
	}
}

func TestAppHomePath(t *testing.T) {
	if appHomePath != "/my" {
		t.Fatalf("appHomePath = %q", appHomePath)
	}
}

func TestOnboardingPaths(t *testing.T) {
	if got := onboardingPath(); got != "/my/onboarding" {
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
	if got := leaveOrganizationPath(); got != "/my/leave-organization" {
		t.Fatalf("leaveOrganizationPath = %q", got)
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

func TestAdminPath(t *testing.T) {
	cases := []struct {
		rest string
		want string
	}{
		{"", "/admin"},
		{"organizations", "/admin/organizations"},
		{"/categories", "/admin/categories"},
		{"organizations/logo/logo-1", "/admin/organizations/logo/logo-1"},
		{"  organizations  ", "/admin/organizations"},
	}
	for _, tc := range cases {
		if got := adminPath(tc.rest); got != tc.want {
			t.Fatalf("adminPath(%q) = %q, want %q", tc.rest, got, tc.want)
		}
	}
}


func TestAdminFormataStreamPath(t *testing.T) {
	if got := adminFormataStreamPath("abc123"); got != "/admin/streams/abc123/" {
		t.Fatalf("adminFormataStreamPath = %q", got)
	}
	if got := adminFormataStreamPath("  abc123  "); got != "/admin/streams/abc123/" {
		t.Fatalf("trim adminFormataStreamPath = %q", got)
	}
}

func TestAdminFormataStreamInstancePath(t *testing.T) {
	if got := adminFormataStreamInstancePath("abc123", "inst-1"); got != "/admin/streams/abc123/instance/inst-1" {
		t.Fatalf("adminFormataStreamInstancePath = %q", got)
	}
	if got := adminFormataStreamInstancePath("  abc123  ", "  inst-1  "); got != "/admin/streams/abc123/instance/inst-1" {
		t.Fatalf("trim adminFormataStreamInstancePath = %q", got)
	}
}

func TestAdminOrgStreamPath(t *testing.T) {
	cases := []struct {
		org, stream, want string
	}{
		{"feragame", "pv-recovery", "/admin/streams/org/feragame/pv-recovery/"},
		{"  feragame  ", "  pv-recovery  ", "/admin/streams/org/feragame/pv-recovery/"},
		{"acme", "intake", "/admin/streams/org/acme/intake/"},
	}
	for _, tc := range cases {
		if got := adminOrgStreamPath(tc.org, tc.stream); got != tc.want {
			t.Fatalf("adminOrgStreamPath(%q, %q) = %q, want %q", tc.org, tc.stream, got, tc.want)
		}
	}
}

func TestAdminOrgStreamInstancePath(t *testing.T) {
	cases := []struct {
		org, stream, instance, want string
	}{
		{"feragame", "pv-recovery", "261102-1", "/admin/streams/org/feragame/pv-recovery/261102-1/"},
		{"  feragame  ", "  pv-recovery  ", "  T1  ", "/admin/streams/org/feragame/pv-recovery/T1/"},
		{"acme", "intake", "inst-9", "/admin/streams/org/acme/intake/inst-9/"},
	}
	for _, tc := range cases {
		if got := adminOrgStreamInstancePath(tc.org, tc.stream, tc.instance); got != tc.want {
			t.Fatalf("adminOrgStreamInstancePath(%q, %q, %q) = %q, want %q", tc.org, tc.stream, tc.instance, got, tc.want)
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
