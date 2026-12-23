package access

import (
	"cmp"
	"slices"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/slug"
)

// An Organization admin has "org-admin" among RoleSlugs. The Platform Admin has no
// IdentityUserID, because identity does not know them.
type User struct {
	IdentityUserID  string
	OrgSlug         string
	Email           string
	RoleSlugs       []string
	Status          string
	IsPlatformAdmin bool
	EmailVerified   bool
}

// Landing is where a user goes who asked for no page in particular. next may be empty, and
// is trusted: take it from page.NextPath.
func (Guards) Landing(user *User, next string) string {
	if !mayUseApp(user) {
		return page.VerifyEmailPath
	}
	next = strings.TrimSpace(next)
	affiliated := affiliation.IsAffiliated(ForAffiliation(user))
	switch {
	case !affiliated && (next == "" || isAppHomePath(next)):
		return page.OnboardingPath
	case strings.HasPrefix(next, "/"):
		return next
	case affiliated:
		return page.HomePath
	default:
		return page.OnboardingPath
	}
}

func isAppHomePath(path string) bool {
	path = strings.TrimSpace(path)
	return path == page.HomePath || path == page.HomePath+"/"
}

type Visitor struct {
	User    *User
	Session *identity.Session
}

func (v Visitor) MayUseApp() bool { return mayUseApp(v.User) }

// mayUseApp holds everybody back until they have confirmed their email, except the
// Platform Admin, whose account comes from the settings of the server.
func mayUseApp(user *User) bool {
	return user != nil && (user.IsPlatformAdmin || user.EmailVerified)
}

// A handler asks for one of these, so it cannot stand in a row that lets in more people.
// Only this package and tests may make them.
type (
	SignedIn      struct{ Visitor }
	Verified      struct{ Visitor }
	OrgAdmin      struct{ Visitor }
	PlatformAdmin struct{ Visitor }
)

// Person keeps the ID empty when there is none. The questions about an affiliation want
// ForAffiliation instead.
func (u *User) Person() identity.User {
	return identity.User{
		ID:              strings.TrimSpace(u.IdentityUserID),
		Email:           strings.TrimSpace(u.Email),
		OrgSlug:         strings.TrimSpace(u.OrgSlug),
		RoleSlugs:       u.RoleSlugs,
		IsOrgAdmin:      isOrgAdmin(u),
		IsPlatformAdmin: u.IsPlatformAdmin,
		Status:          strings.TrimSpace(u.Status),
		EmailVerified:   u.EmailVerified,
	}
}

// FromPage is the way back from Person, for what a page asks about its visitor. Signing in
// goes through FromIdentity, which makes nobody a Platform Admin.
func FromPage(person identity.User) *User {
	user := FromIdentity(person)
	user.IsPlatformAdmin = person.IsPlatformAdmin
	return user
}

// ForAffiliation puts the email in place of a missing ID, and leaves "org-admin" out of the
// roles: it is no role of an Organization.
func ForAffiliation(user *User) identity.User {
	if user == nil {
		return identity.User{}
	}
	person := user.Person()
	person.ID = cmp.Or(person.ID, person.Email)
	person.RoleSlugs = make([]string, 0, len(user.RoleSlugs))
	for _, slug := range user.RoleSlugs {
		slug = strings.TrimSpace(slug)
		if slug == "" || slug == "org-admin" || slug == "org_admin" {
			continue
		}
		person.RoleSlugs = append(person.RoleSlugs, slug)
	}
	return person
}

func FromIdentity(identityUser identity.User) *User {
	roleSlugs := append([]string{}, identityUser.RoleSlugs...)
	if identityUser.IsOrgAdmin {
		roleSlugs = slug.Unique(append(roleSlugs, "org-admin"))
	}
	user := &User{
		IdentityUserID: strings.TrimSpace(identityUser.ID),
		Email:          strings.TrimSpace(identityUser.Email),
		OrgSlug:        strings.TrimSpace(identityUser.OrgSlug),
		RoleSlugs:      roleSlugs,
		Status:         strings.TrimSpace(identityUser.Status),
		EmailVerified:  identityUser.EmailVerified,
	}
	if user.Status == "" {
		user.Status = "active"
	}
	return user
}

func isOrgAdmin(user *User) bool {
	return user != nil && slices.ContainsFunc(user.RoleSlugs, func(slug string) bool {
		slug = strings.TrimSpace(slug)
		return slug == "org-admin" || slug == "org_admin"
	})
}
