package access_test

import (
	"reflect"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestFromIdentity(t *testing.T) {
	user := access.FromIdentity(identity.User{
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

	unverified := access.FromIdentity(identity.User{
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
		user *access.User
		next string
		want string
	}{
		{name: "nil user", user: nil, want: page.VerifyEmailPath},
		{
			name: "unverified goes verify",
			user: &access.User{Email: "u@example.com", EmailVerified: false},
			next: page.HomePath,
			want: page.VerifyEmailPath,
		},
		{
			name: "unaffiliated empty next goes onboarding",
			user: &access.User{Email: "u@example.com", EmailVerified: true},
			want: page.OnboardingPath,
		},
		{
			name: "unaffiliated app home goes onboarding",
			user: &access.User{Email: "u@example.com", EmailVerified: true},
			next: page.HomePath,
			want: page.OnboardingPath,
		},
		{
			name: "unaffiliated app home slash goes onboarding",
			user: &access.User{Email: "u@example.com", EmailVerified: true},
			next: page.HomePath + "/",
			want: page.OnboardingPath,
		},
		{
			name: "unaffiliated explicit next wins",
			user: &access.User{Email: "u@example.com", EmailVerified: true},
			next: "/my/streams/workflow/",
			want: "/my/streams/workflow/",
		},
		{
			name: "affiliated empty next goes home",
			user: &access.User{Email: "m@example.com", OrgSlug: "acme", EmailVerified: true},
			want: page.HomePath,
		},
		{
			name: "affiliated app home stays home",
			user: &access.User{Email: "m@example.com", OrgSlug: "acme", EmailVerified: true},
			next: page.HomePath,
			want: page.HomePath,
		},
		{
			name: "affiliated explicit next wins",
			user: &access.User{Email: "m@example.com", OrgSlug: "acme", EmailVerified: true},
			next: "/admin/organizations",
			want: "/admin/organizations",
		},
		{
			name: "unsafe next unaffiliated goes onboarding",
			user: &access.User{Email: "u@example.com", EmailVerified: true},
			next: "https://evil.example/",
			want: page.OnboardingPath,
		},
		{
			name: "unsafe next affiliated goes home",
			user: &access.User{Email: "m@example.com", OrgSlug: "acme", EmailVerified: true},
			next: "https://evil.example/",
			want: page.HomePath,
		},
		{
			name: "platform admin unverified unaffiliated goes onboarding",
			user: &access.User{Email: "admin@example.com", IsPlatformAdmin: true, EmailVerified: false},
			want: page.OnboardingPath,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (access.Guards{}).Landing(tc.user, tc.next); got != tc.want {
				t.Fatalf("Landing = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestMayUseApp(t *testing.T) {
	if (access.Visitor{}).MayUseApp() {
		t.Fatal("nobody may use the app")
	}
	cases := []struct {
		name string
		user access.User
		want bool
	}{
		{name: "platform admin unverified", user: access.User{IsPlatformAdmin: true, EmailVerified: false}, want: true},
		{name: "platform admin default", user: access.User{IsPlatformAdmin: true}, want: true},
		{name: "verified", user: access.User{EmailVerified: true}, want: true},
		{name: "unverified", user: access.User{EmailVerified: false}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := (access.Visitor{User: &tc.user}).MayUseApp(); got != tc.want {
				t.Fatalf("MayUseApp = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSigningInMakesNobodyPlatformAdmin(t *testing.T) {
	person := identity.User{ID: "u", Email: "m@acme.test", IsPlatformAdmin: true}
	if access.FromIdentity(person).IsPlatformAdmin {
		t.Error("identity made somebody the Platform Admin")
	}
	if !access.FromPage(person).IsPlatformAdmin {
		t.Error("a page forgot that its visitor is the Platform Admin")
	}
}

func TestPersonAndBack(t *testing.T) {
	admin := access.FromIdentity(identity.User{Email: " a@acme.test ", OrgSlug: "acme", RoleSlugs: []string{"operator"}, IsOrgAdmin: true, EmailVerified: true})
	if want := []string{"operator", "org-admin"}; !reflect.DeepEqual(admin.RoleSlugs, want) || admin.Status != "active" {
		t.Fatalf("user = %+v, want the roles %q and active", admin, want)
	}
	person := admin.Person()
	if person.ID != "" || person.Email != "a@acme.test" || !person.IsOrgAdmin || !person.EmailVerified {
		t.Errorf("person = %+v", person)
	}
	if back := access.FromPage(person); !reflect.DeepEqual(back, admin) {
		t.Errorf("back = %+v, want %+v", back, admin)
	}
	if !(&access.User{RoleSlugs: []string{"org_admin"}}).Person().IsOrgAdmin {
		t.Error("the role org_admin should count too")
	}
}

func TestForAffiliation(t *testing.T) {
	got := access.ForAffiliation(&access.User{Email: "a@acme.test", OrgSlug: "acme", RoleSlugs: []string{" operator ", "", "org-admin", "org_admin"}})
	want := identity.User{ID: "a@acme.test", Email: "a@acme.test", OrgSlug: "acme", RoleSlugs: []string{"operator"}, IsOrgAdmin: true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got := access.ForAffiliation(nil); !reflect.DeepEqual(got, identity.User{}) {
		t.Errorf("nobody = %+v", got)
	}
}
