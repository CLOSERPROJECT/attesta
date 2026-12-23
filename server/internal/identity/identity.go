package identity

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("identity not found")
var ErrUnauthorized = errors.New("identity unauthorized")

type Store interface {
	CreateAccount(ctx context.Context, email, password, name string) (User, error)
	CreateOrganization(ctx context.Context, sessionSecret, name string) (Org, error)
	CreateOrganizationAsAdmin(ctx context.Context, name string) (Org, error)
	EnsurePlatformAdminAccount(ctx context.Context, email, password string) error
	// Demo seed needs create-or-update when public signup is disabled.
	EnsureUserAccount(ctx context.Context, email, password, name string) (User, error)
	AcceptInvite(ctx context.Context, teamID, membershipID, userID, secret string) (Session, error)
	CreateEmailPasswordSession(ctx context.Context, email, password string) (Session, error)
	CreateRecovery(ctx context.Context, email, redirectURL string) error
	CompleteRecovery(ctx context.Context, userID, secret, password string) error
	CreateEmailVerification(ctx context.Context, sessionSecret, redirectURL string) error
	CompleteEmailVerification(ctx context.Context, userID, secret string) error
	UpdateEmailVerification(ctx context.Context, userID string, verified bool) error
	UpdateCurrentPassword(ctx context.Context, sessionSecret, password string) error
	GetSession(ctx context.Context, sessionSecret string) (Session, error)
	DeleteSession(ctx context.Context, sessionSecret string) error
	GetCurrentUser(ctx context.Context, sessionSecret string) (User, error)
	GetUserByID(ctx context.Context, userID string) (User, error)
	GetUserByEmail(ctx context.Context, email string) (User, error)
	AddOrganizationUserByIDAsAdmin(ctx context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (Membership, error)
	InviteOrganizationUser(ctx context.Context, sessionSecret, orgSlug, email, redirectURL string, roleSlugs []string, isOrgAdmin bool) (Membership, error)
	ListOrganizations(ctx context.Context) ([]Org, error)
	ListOrganizationsPage(ctx context.Context, opts OrgListOptions) (OrgPage, error)
	ListOrganizationMemberships(ctx context.Context, orgSlug string) ([]Membership, error)
	// Prefer org.ID (Appwrite team ID) when known so slug≠team-ID orgs resolve without
	// an unpaged ListOrganizations fallback.
	ListOrganizationMembershipsLite(ctx context.Context, org Org) ([]Membership, error)
	ListUserMemberships(ctx context.Context, userID string) ([]Membership, error)
	ListOrganizationUsers(ctx context.Context, orgSlug string) ([]User, error)
	GetOrganizationBySlug(ctx context.Context, slug string) (*Org, error)
	UpdateOrganization(ctx context.Context, sessionSecret, currentSlug, name, logoFileID string, roles []Role) (Org, error)
	UpdateOrganizationAsAdmin(ctx context.Context, currentSlug, name, logoFileID string, roles []Role) (Org, error)
	DeleteOrganizationAsAdmin(ctx context.Context, orgSlug string) error
	UpdateOrganizationMembership(ctx context.Context, sessionSecret, orgSlug, membershipID string, roleSlugs []string, isOrgAdmin bool) (Membership, error)
	UpdateOrganizationMembershipAsAdmin(ctx context.Context, orgSlug, membershipID string, roleSlugs []string, isOrgAdmin bool) (Membership, error)
	// SetUserRoles replaces the roles held by user.ID. A user that was read from
	// the Store keeps what Appwrite holds on it besides roles; a User built with
	// only an ID keeps nothing.
	SetUserRoles(ctx context.Context, user User, roleSlugs []string, isOrgAdmin bool) (User, error)
	DeleteOrganizationMembership(ctx context.Context, sessionSecret, orgSlug, membershipID string) error
	DeleteOrganizationMembershipAsAdmin(ctx context.Context, orgSlug, membershipID string) error
	InviteOrganizationUserAsAdmin(ctx context.Context, orgSlug, email, redirectURL string, roleSlugs []string, isOrgAdmin bool) (Membership, error)
	UploadOrganizationLogo(ctx context.Context, orgSlug string, upload File) (File, error)
	DeleteOrganizationLogo(ctx context.Context, fileID string) error
	GetOrganizationLogo(ctx context.Context, fileID string) (File, error)
}

type User struct {
	ID         string
	Email      string
	OrgSlug    string
	OrgName    string
	RoleSlugs  []string
	IsOrgAdmin bool
	// Never set by the Store: it is for callers that describe the Platform Admin.
	IsPlatformAdmin bool
	MembershipID    string
	Status          string
	PasswordSet     bool
	EmailVerified   bool
	// Kept so that SetUserRoles can write back what is not a role.
	otherLabels []string
}

type Org struct {
	ID         string
	Slug       string
	Name       string
	LogoFileID string
	Roles      []Role
}

type OrgListOptions struct {
	Search string
	Limit  int
	Offset int
}

type OrgPage struct {
	Organizations []Org
	Total         int
}

// Role is a job in an Organization, picked from its list. Org admin is standing, not a Role
// you can pick, even where its slug turns up among Roles.
type Role struct {
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Palette string `json:"palette,omitempty"`
	Color   string `json:"color,omitempty"`  // legacy read only
	Border  string `json:"border,omitempty"` // legacy read only
}

type Session struct {
	Secret    string
	ExpiresAt time.Time
	UserID    string
}

type File struct {
	ID          string
	Filename    string
	ContentType string
	Data        []byte
}

type Membership struct {
	ID         string
	TeamID     string
	OrgSlug    string
	OrgName    string
	UserID     string
	Email      string
	RoleSlugs  []string
	IsOrgAdmin bool
	Confirmed  bool
	InvitedAt  time.Time
}
