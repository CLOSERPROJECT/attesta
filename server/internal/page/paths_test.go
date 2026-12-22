package page_test

import (
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestOrganizationPath(t *testing.T) {
	cases := []struct {
		rest string
		want string
	}{
		{"", "/my/organization"},
		{"profile", "/my/organization/profile"},
		{"/roles", "/my/organization/roles"},
		{"roles?x=1", "/my/organization/roles?x=1"},
	}
	for _, tc := range cases {
		if got := page.OrganizationPath(tc.rest); got != tc.want {
			t.Fatalf("organizationPath(%q) = %q, want %q", tc.rest, got, tc.want)
		}
	}
}

func TestAppHomePath(t *testing.T) {
	if page.HomePath != "/my" {
		t.Fatalf("appHomePath = %q", page.HomePath)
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
		if got := page.AdminPath(tc.rest); got != tc.want {
			t.Fatalf("adminPath(%q) = %q, want %q", tc.rest, got, tc.want)
		}
	}
}
