package main

import "testing"

func TestJoinHref(t *testing.T) {
	for _, tc := range []struct {
		orgSlug, search string
		number          int
		want            string
	}{
		{want: "/my/onboarding/join"},
		{search: "acme", number: 1, want: "/my/onboarding/join?q=acme"},
		{search: "acme", number: 2, want: "/my/onboarding/join?page=2&q=acme"},
		{number: 3, want: "/my/onboarding/join?page=3"},
		{orgSlug: "acme", search: "ac", number: 2, want: "/my/onboarding/join?org=acme&page=2&q=ac"},
	} {
		if got := joinHref(tc.orgSlug, tc.search, tc.number); got != tc.want {
			t.Errorf("joinHref(%q, %q, %d) = %q, want %q", tc.orgSlug, tc.search, tc.number, got, tc.want)
		}
	}
}
