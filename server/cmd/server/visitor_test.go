package main

import (
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestAccountUserFromIdentity(t *testing.T) {
	user := accountUserFromIdentity(identity.User{
		ID:            "user-1",
		Email:         "legacy@example.com",
		OrgSlug:       "acme",
		RoleSlugs:     []string{"qa-reviewer"},
		IsOrgAdmin:    false,
		Status:        "pending",
		EmailVerified: true,
	})
	if user.IdentityUserID != "user-1" || user.Email != "legacy@example.com" || user.OrgSlug != "acme" || len(user.RoleSlugs) != 1 || user.RoleSlugs[0] != "qa-reviewer" || user.Status != "pending" {
		t.Fatalf("user = %#v", user)
	}
	if !user.EmailVerified {
		t.Fatalf("EmailVerified = %#v, want true", user.EmailVerified)
	}

	unverified := accountUserFromIdentity(identity.User{
		ID:            "user-2",
		Email:         "new@example.com",
		EmailVerified: false,
	})
	if unverified.EmailVerified {
		t.Fatalf("EmailVerified = %#v, want false", unverified.EmailVerified)
	}
}

func TestLanding(t *testing.T) {
	cases := []struct {
		name string
		user *AccountUser
		next string
		want string
	}{
		{name: "nil user", user: nil, want: page.VerifyEmailPath},
		{
			name: "unverified goes verify",
			user: &AccountUser{Email: "u@example.com", EmailVerified: false},
			next: page.HomePath,
			want: page.VerifyEmailPath,
		},
		{
			name: "unaffiliated empty next goes onboarding",
			user: &AccountUser{Email: "u@example.com", EmailVerified: true},
			want: page.OnboardingPath,
		},
		{
			name: "unaffiliated app home goes onboarding",
			user: &AccountUser{Email: "u@example.com", EmailVerified: true},
			next: page.HomePath,
			want: page.OnboardingPath,
		},
		{
			name: "unaffiliated app home slash goes onboarding",
			user: &AccountUser{Email: "u@example.com", EmailVerified: true},
			next: page.HomePath + "/",
			want: page.OnboardingPath,
		},
		{
			name: "unaffiliated explicit next wins",
			user: &AccountUser{Email: "u@example.com", EmailVerified: true},
			next: "/my/streams/workflow/",
			want: "/my/streams/workflow/",
		},
		{
			name: "affiliated empty next goes home",
			user: &AccountUser{Email: "m@example.com", OrgSlug: "acme", EmailVerified: true},
			want: page.HomePath,
		},
		{
			name: "affiliated app home stays home",
			user: &AccountUser{Email: "m@example.com", OrgSlug: "acme", EmailVerified: true},
			next: page.HomePath,
			want: page.HomePath,
		},
		{
			name: "affiliated explicit next wins",
			user: &AccountUser{Email: "m@example.com", OrgSlug: "acme", EmailVerified: true},
			next: "/admin/organizations",
			want: "/admin/organizations",
		},
		{
			name: "unsafe next unaffiliated goes onboarding",
			user: &AccountUser{Email: "u@example.com", EmailVerified: true},
			next: "https://evil.example/",
			want: page.OnboardingPath,
		},
		{
			name: "unsafe next affiliated goes home",
			user: &AccountUser{Email: "m@example.com", OrgSlug: "acme", EmailVerified: true},
			next: "https://evil.example/",
			want: page.HomePath,
		},
		{
			name: "platform admin unverified unaffiliated goes onboarding",
			user: &AccountUser{Email: "admin@example.com", IsPlatformAdmin: true, EmailVerified: false},
			want: page.OnboardingPath,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (Guards{}).Landing(tc.user, tc.next); got != tc.want {
				t.Fatalf("Landing = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestMayUseApp(t *testing.T) {
	if (Visitor{}).MayUseApp() {
		t.Fatal("nobody may use the app")
	}
	cases := []struct {
		name string
		user AccountUser
		want bool
	}{
		{name: "platform admin unverified", user: AccountUser{IsPlatformAdmin: true, EmailVerified: false}, want: true},
		{name: "platform admin default", user: AccountUser{IsPlatformAdmin: true}, want: true},
		{name: "verified", user: AccountUser{EmailVerified: true}, want: true},
		{name: "unverified", user: AccountUser{EmailVerified: false}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (Visitor{User: &tc.user}).MayUseApp(); got != tc.want {
				t.Fatalf("MayUseApp = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestUserIsOrgAdmin(t *testing.T) {
	if userIsOrgAdmin(nil) {
		t.Error("nobody is no Organization admin")
	}
	if !userIsOrgAdmin(&AccountUser{RoleSlugs: []string{"org_admin"}}) {
		t.Error("the role org_admin should count")
	}
}
