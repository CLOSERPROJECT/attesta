package main

import (
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/slug"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type AccountUser struct {
	ID              primitive.ObjectID
	IdentityUserID  string
	OrgID           *primitive.ObjectID
	OrgSlug         string
	Email           string
	PasswordHash    string
	RoleSlugs       []string
	Status          string
	IsPlatformAdmin bool
	CreatedAt       time.Time
	LastLoginAt     *time.Time
	// Appwrite verification gate, set by accountUserFromIdentity.
	EmailVerified bool
}

// Landing is where a user goes who asked for no page in particular. next may be empty, and
// is trusted: take it from page.NextPath.
func (Guards) Landing(user *AccountUser, next string) string {
	if !mayUseApp(user) {
		return page.VerifyEmailPath
	}
	next = strings.TrimSpace(next)
	affiliated := affiliation.IsAffiliated(identityUserForAffiliation(user))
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
	User    *AccountUser
	Session *identity.Session
}

func (v Visitor) MayUseApp() bool { return mayUseApp(v.User) }

// mayUseApp holds everybody back until they have confirmed their email, except the
// Platform Admin, whose account comes from the settings of the server.
func mayUseApp(user *AccountUser) bool {
	return user != nil && (user.IsPlatformAdmin || user.EmailVerified)
}

// A handler asks for one of these, so it cannot stand in a row that lets in more people.
// Only guards.go and tests may make them.
type (
	SignedIn      struct{ Visitor }
	Verified      struct{ Visitor }
	OrgAdmin      struct{ Visitor }
	PlatformAdmin struct{ Visitor }
)

// person keeps the ID empty when there is none. The questions about an affiliation want
// identityUserForAffiliation instead.
func (u *AccountUser) person() identity.User {
	return identity.User{
		ID:              strings.TrimSpace(u.IdentityUserID),
		Email:           strings.TrimSpace(u.Email),
		OrgSlug:         strings.TrimSpace(u.OrgSlug),
		RoleSlugs:       u.RoleSlugs,
		IsOrgAdmin:      userIsOrgAdmin(u),
		IsPlatformAdmin: u.IsPlatformAdmin,
		Status:          strings.TrimSpace(u.Status),
		EmailVerified:   u.EmailVerified,
	}
}

// accountUserOf is the way back from person. Signing in goes through
// accountUserFromIdentity, which makes nobody a Platform Admin.
func accountUserOf(person identity.User) *AccountUser {
	user := accountUserFromIdentity(person)
	user.IsPlatformAdmin = person.IsPlatformAdmin
	return user
}

func identityUserForAffiliation(user *AccountUser) identity.User {
	if user == nil {
		return identity.User{}
	}
	person := user.person()
	person.ID = firstNonEmpty(person.ID, person.Email)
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

func accountUserFromIdentity(identityUser identity.User) *AccountUser {
	roleSlugs := append([]string{}, identityUser.RoleSlugs...)
	if identityUser.IsOrgAdmin {
		roleSlugs = slug.Unique(append(roleSlugs, "org-admin"))
	}
	user := &AccountUser{
		IdentityUserID: strings.TrimSpace(identityUser.ID),
		Email:          strings.TrimSpace(identityUser.Email),
		OrgSlug:        strings.TrimSpace(identityUser.OrgSlug),
		RoleSlugs:      roleSlugs,
		Status:         strings.TrimSpace(identityUser.Status),
		EmailVerified:  identityUser.EmailVerified,
	}
	if user.OrgSlug != "" {
		orgID := stableOrgObjectID(user.OrgSlug)
		user.OrgID = &orgID
	}
	if user.Status == "" {
		user.Status = "active"
	}
	return user
}

func userIsOrgAdmin(user *AccountUser) bool {
	if user == nil {
		return false
	}
	if !containsRole(user.RoleSlugs, "org-admin") && !containsRole(user.RoleSlugs, "org_admin") {
		return false
	}
	return true
}

func userHasOrganizationContext(user *AccountUser) bool {
	if user == nil {
		return false
	}
	if user.OrgID == nil {
		return false
	}
	return strings.TrimSpace(user.OrgSlug) != ""
}
