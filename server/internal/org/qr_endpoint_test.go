package org

import "testing"

func TestOrgAppBaseURLJoinsOriginAndStream(t *testing.T) {
	if got := OrgAppBaseURL("http://localhost:3030/", "pv-recovery"); got != "http://localhost:3030/app/pv-recovery" {
		t.Fatalf("OrgAppBaseURL = %q", got)
	}
	if got := OrgAppBaseURL(" https://plant.example ", "pv-recovery"); got != "https://plant.example/app/pv-recovery" {
		t.Fatalf("OrgAppBaseURL = %q", got)
	}
}

func TestOrgAppBaseURLEmpty(t *testing.T) {
	if got := OrgAppBaseURL("", "pv-recovery"); got != "" {
		t.Fatalf("OrgAppBaseURL = %q", got)
	}
	if got := OrgAppBaseURL("https://plant.example", ""); got != "" {
		t.Fatalf("OrgAppBaseURL empty stream = %q", got)
	}
}

func TestSubmitBindingsForStreamIncludesQrEndpoint(t *testing.T) {
	bindings := SubmitBindingsForStream("https://plant.example", "pv-recovery")
	if bindings["qrEndpoint"] != "https://plant.example/app/pv-recovery" {
		t.Fatalf("SubmitBindingsForStream = %#v", bindings)
	}
}

func TestSubmitBindingsForStreamOmitsWhenUnset(t *testing.T) {
	if got := SubmitBindingsForStream("", "pv-recovery"); got != nil {
		t.Fatalf("SubmitBindingsForStream = %#v", got)
	}
}
