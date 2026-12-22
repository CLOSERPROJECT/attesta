package identitytest

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
)

type Store struct {
	// respectEmailVerified keeps GetCurrentUser EmailVerified as the callback
	// returned it. When false (default), successful GetCurrentUser results are
	// forced verified so authenticated app-flow fixtures that omit EmailVerified
	// still pass AllowsAppAccess. Set true when a fixture must stay unverified.
	RespectEmailVerified bool

	CreateAccountFunc                       func(ctx context.Context, email, password, name string) (identity.User, error)
	CreateOrganizationFunc                  func(ctx context.Context, sessionSecret, name string) (identity.Org, error)
	CreateOrganizationAsAdminFunc           func(ctx context.Context, name string) (identity.Org, error)
	EnsurePlatformAdminAccountFunc          func(ctx context.Context, email, password string) error
	EnsureUserAccountFunc                   func(ctx context.Context, email, password, name string) (identity.User, error)
	AcceptInviteFunc                        func(ctx context.Context, teamID, membershipID, userID, secret string) (identity.Session, error)
	CreateEmailPasswordSessionFunc          func(ctx context.Context, email, password string) (identity.Session, error)
	CreateRecoveryFunc                      func(ctx context.Context, email, redirectURL string) error
	CompleteRecoveryFunc                    func(ctx context.Context, userID, secret, password string) error
	CreateEmailVerificationFunc             func(ctx context.Context, sessionSecret, redirectURL string) error
	CompleteEmailVerificationFunc           func(ctx context.Context, userID, secret string) error
	UpdateEmailVerificationFunc             func(ctx context.Context, userID string, verified bool) error
	UpdateCurrentPasswordFunc               func(ctx context.Context, sessionSecret, password string) error
	GetSessionFunc                          func(ctx context.Context, sessionSecret string) (identity.Session, error)
	DeleteSessionFunc                       func(ctx context.Context, sessionSecret string) error
	GetCurrentUserFunc                      func(ctx context.Context, sessionSecret string) (identity.User, error)
	GetUserByIDFunc                         func(ctx context.Context, userID string) (identity.User, error)
	GetUserByEmailFunc                      func(ctx context.Context, email string) (identity.User, error)
	AddOrganizationUserByIDAsAdminFunc      func(ctx context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error)
	InviteOrganizationUserFunc              func(ctx context.Context, sessionSecret, orgSlug, email, redirectURL string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error)
	ListOrganizationsFunc                   func(ctx context.Context) ([]identity.Org, error)
	ListOrganizationsPageFunc               func(ctx context.Context, opts identity.OrgListOptions) (identity.OrgPage, error)
	ListOrganizationMembershipsFunc         func(ctx context.Context, orgSlug string) ([]identity.Membership, error)
	ListOrganizationMembershipsLiteFunc     func(ctx context.Context, org identity.Org) ([]identity.Membership, error)
	ListUserMembershipsFunc                 func(ctx context.Context, userID string) ([]identity.Membership, error)
	ListOrganizationUsersFunc               func(ctx context.Context, orgSlug string) ([]identity.User, error)
	GetOrganizationBySlugFunc               func(ctx context.Context, slug string) (*identity.Org, error)
	UpdateOrganizationFunc                  func(ctx context.Context, sessionSecret, currentSlug, name, logoFileID string, roles []identity.Role) (identity.Org, error)
	UpdateOrganizationAsAdminFunc           func(ctx context.Context, currentSlug, name, logoFileID string, roles []identity.Role) (identity.Org, error)
	DeleteOrganizationAsAdminFunc           func(ctx context.Context, orgSlug string) error
	UpdateOrganizationMembershipFunc        func(ctx context.Context, sessionSecret, orgSlug, membershipID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error)
	UpdateOrganizationMembershipAsAdminFunc func(ctx context.Context, orgSlug, membershipID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error)
	SetUserRolesFunc                        func(ctx context.Context, user identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error)
	DeleteOrganizationMembershipFunc        func(ctx context.Context, sessionSecret, orgSlug, membershipID string) error
	DeleteOrganizationMembershipAsAdminFunc func(ctx context.Context, orgSlug, membershipID string) error
	InviteOrganizationUserAsAdminFunc       func(ctx context.Context, orgSlug, email, redirectURL string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error)
	UploadOrganizationLogoFunc              func(ctx context.Context, orgSlug string, upload identity.File) (identity.File, error)
	DeleteOrganizationLogoFunc              func(ctx context.Context, fileID string) error
	GetOrganizationLogoFunc                 func(ctx context.Context, fileID string) (identity.File, error)
}

func (f *Store) CreateAccount(ctx context.Context, email, password, name string) (identity.User, error) {
	if f.CreateAccountFunc != nil {
		return f.CreateAccountFunc(ctx, email, password, name)
	}
	return identity.User{}, identity.ErrUnauthorized
}

func (f *Store) CreateOrganization(ctx context.Context, sessionSecret, name string) (identity.Org, error) {
	if f.CreateOrganizationFunc != nil {
		return f.CreateOrganizationFunc(ctx, sessionSecret, name)
	}
	return identity.Org{}, identity.ErrUnauthorized
}

func (f *Store) CreateOrganizationAsAdmin(ctx context.Context, name string) (identity.Org, error) {
	if f.CreateOrganizationAsAdminFunc != nil {
		return f.CreateOrganizationAsAdminFunc(ctx, name)
	}
	return identity.Org{}, identity.ErrUnauthorized
}

func (f *Store) EnsurePlatformAdminAccount(ctx context.Context, email, password string) error {
	if f.EnsurePlatformAdminAccountFunc != nil {
		return f.EnsurePlatformAdminAccountFunc(ctx, email, password)
	}
	if f.EnsureUserAccountFunc != nil {
		_, err := f.EnsureUserAccountFunc(ctx, email, password, "Platform Admin")
		return err
	}
	return nil
}

func (f *Store) EnsureUserAccount(ctx context.Context, email, password, name string) (identity.User, error) {
	if f.EnsureUserAccountFunc != nil {
		return f.EnsureUserAccountFunc(ctx, email, password, name)
	}
	if f.EnsurePlatformAdminAccountFunc != nil {
		if err := f.EnsurePlatformAdminAccountFunc(ctx, email, password); err != nil {
			return identity.User{}, err
		}
	}
	if f.GetUserByEmailFunc != nil {
		return f.GetUserByEmailFunc(ctx, email)
	}
	return identity.User{}, identity.ErrNotFound
}

func (f *Store) AcceptInvite(ctx context.Context, teamID, membershipID, userID, secret string) (identity.Session, error) {
	if f.AcceptInviteFunc != nil {
		return f.AcceptInviteFunc(ctx, teamID, membershipID, userID, secret)
	}
	return identity.Session{}, identity.ErrUnauthorized
}

func (f *Store) CreateEmailPasswordSession(ctx context.Context, email, password string) (identity.Session, error) {
	if f.CreateEmailPasswordSessionFunc != nil {
		return f.CreateEmailPasswordSessionFunc(ctx, email, password)
	}
	return identity.Session{}, identity.ErrUnauthorized
}

func (f *Store) CreateRecovery(ctx context.Context, email, redirectURL string) error {
	if f.CreateRecoveryFunc != nil {
		return f.CreateRecoveryFunc(ctx, email, redirectURL)
	}
	return nil
}

func (f *Store) CompleteRecovery(ctx context.Context, userID, secret, password string) error {
	if f.CompleteRecoveryFunc != nil {
		return f.CompleteRecoveryFunc(ctx, userID, secret, password)
	}
	return nil
}

func (f *Store) CreateEmailVerification(ctx context.Context, sessionSecret, redirectURL string) error {
	if f.CreateEmailVerificationFunc != nil {
		return f.CreateEmailVerificationFunc(ctx, sessionSecret, redirectURL)
	}
	return nil
}

func (f *Store) CompleteEmailVerification(ctx context.Context, userID, secret string) error {
	if f.CompleteEmailVerificationFunc != nil {
		return f.CompleteEmailVerificationFunc(ctx, userID, secret)
	}
	return nil
}

func (f *Store) UpdateEmailVerification(ctx context.Context, userID string, verified bool) error {
	if f.UpdateEmailVerificationFunc != nil {
		return f.UpdateEmailVerificationFunc(ctx, userID, verified)
	}
	return nil
}

func (f *Store) UpdateCurrentPassword(ctx context.Context, sessionSecret, password string) error {
	if f.UpdateCurrentPasswordFunc != nil {
		return f.UpdateCurrentPasswordFunc(ctx, sessionSecret, password)
	}
	return nil
}

func (f *Store) GetSession(ctx context.Context, sessionSecret string) (identity.Session, error) {
	if f.GetSessionFunc != nil {
		return f.GetSessionFunc(ctx, sessionSecret)
	}
	return identity.Session{}, identity.ErrUnauthorized
}

func (f *Store) DeleteSession(ctx context.Context, sessionSecret string) error {
	if f.DeleteSessionFunc != nil {
		return f.DeleteSessionFunc(ctx, sessionSecret)
	}
	return nil
}

func (f *Store) GetCurrentUser(ctx context.Context, sessionSecret string) (identity.User, error) {
	if f.GetCurrentUserFunc != nil {
		user, err := f.GetCurrentUserFunc(ctx, sessionSecret)
		if err != nil {
			return user, err
		}
		if !f.RespectEmailVerified {
			user.EmailVerified = true
		}
		return user, nil
	}
	return identity.User{}, identity.ErrUnauthorized
}

func (f *Store) GetUserByID(ctx context.Context, userID string) (identity.User, error) {
	if f.GetUserByIDFunc != nil {
		return f.GetUserByIDFunc(ctx, userID)
	}
	return identity.User{}, identity.ErrNotFound
}

func (f *Store) GetUserByEmail(ctx context.Context, email string) (identity.User, error) {
	if f.GetUserByEmailFunc != nil {
		return f.GetUserByEmailFunc(ctx, email)
	}
	return identity.User{}, identity.ErrNotFound
}

func (f *Store) AddOrganizationUserByIDAsAdmin(ctx context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
	if f.AddOrganizationUserByIDAsAdminFunc != nil {
		return f.AddOrganizationUserByIDAsAdminFunc(ctx, orgSlug, userID, roleSlugs, isOrgAdmin)
	}
	return identity.Membership{}, identity.ErrUnauthorized
}

func (f *Store) InviteOrganizationUser(ctx context.Context, sessionSecret, orgSlug, email, redirectURL string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
	if f.InviteOrganizationUserFunc != nil {
		return f.InviteOrganizationUserFunc(ctx, sessionSecret, orgSlug, email, redirectURL, roleSlugs, isOrgAdmin)
	}
	return identity.Membership{}, identity.ErrUnauthorized
}

func (f *Store) ListOrganizations(ctx context.Context) ([]identity.Org, error) {
	if f.ListOrganizationsFunc != nil {
		return f.ListOrganizationsFunc(ctx)
	}
	return nil, nil
}

func (f *Store) ListOrganizationsPage(ctx context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
	if f.ListOrganizationsPageFunc != nil {
		return f.ListOrganizationsPageFunc(ctx, opts)
	}
	orgs, err := f.ListOrganizations(ctx)
	if err != nil {
		return identity.OrgPage{}, err
	}
	filtered := append([]identity.Org(nil), orgs...)
	if q := strings.ToLower(strings.TrimSpace(opts.Search)); q != "" {
		filtered = nil
		for _, org := range orgs {
			if strings.Contains(strings.ToLower(org.Name), q) {
				filtered = append(filtered, org)
			}
		}
	}
	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].Name != filtered[j].Name {
			return filtered[i].Name < filtered[j].Name
		}
		return filtered[i].Slug < filtered[j].Slug
	})
	total := len(filtered)
	limit := opts.Limit
	if limit < 1 {
		limit = 12
	}
	offset := opts.Offset
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return identity.OrgPage{Organizations: append([]identity.Org(nil), filtered[offset:end]...), Total: total}, nil
}

func (f *Store) ListOrganizationMemberships(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
	if f.ListOrganizationMembershipsFunc != nil {
		return f.ListOrganizationMembershipsFunc(ctx, orgSlug)
	}
	return nil, nil
}

func (f *Store) ListOrganizationMembershipsLite(ctx context.Context, org identity.Org) ([]identity.Membership, error) {
	if f.ListOrganizationMembershipsLiteFunc != nil {
		return f.ListOrganizationMembershipsLiteFunc(ctx, org)
	}
	// Default: reuse full list hook so existing fakes keep working when only listOrganizationMembershipsFunc is set.
	return f.ListOrganizationMemberships(ctx, org.Slug)
}

func (f *Store) ListUserMemberships(ctx context.Context, userID string) ([]identity.Membership, error) {
	if f.ListUserMembershipsFunc != nil {
		return f.ListUserMembershipsFunc(ctx, userID)
	}
	return nil, nil
}

func (f *Store) ListOrganizationUsers(ctx context.Context, orgSlug string) ([]identity.User, error) {
	if f.ListOrganizationUsersFunc != nil {
		return f.ListOrganizationUsersFunc(ctx, orgSlug)
	}
	return nil, nil
}

func (f *Store) GetOrganizationBySlug(ctx context.Context, slug string) (*identity.Org, error) {
	if f.GetOrganizationBySlugFunc != nil {
		return f.GetOrganizationBySlugFunc(ctx, slug)
	}
	return nil, identity.ErrNotFound
}

func (f *Store) UpdateOrganization(ctx context.Context, sessionSecret, currentSlug, name, logoFileID string, roles []identity.Role) (identity.Org, error) {
	if f.UpdateOrganizationFunc != nil {
		return f.UpdateOrganizationFunc(ctx, sessionSecret, currentSlug, name, logoFileID, roles)
	}
	return identity.Org{}, identity.ErrUnauthorized
}

func (f *Store) UpdateOrganizationAsAdmin(ctx context.Context, currentSlug, name, logoFileID string, roles []identity.Role) (identity.Org, error) {
	if f.UpdateOrganizationAsAdminFunc != nil {
		return f.UpdateOrganizationAsAdminFunc(ctx, currentSlug, name, logoFileID, roles)
	}
	return identity.Org{}, identity.ErrUnauthorized
}

func (f *Store) DeleteOrganizationAsAdmin(ctx context.Context, orgSlug string) error {
	if f.DeleteOrganizationAsAdminFunc != nil {
		return f.DeleteOrganizationAsAdminFunc(ctx, orgSlug)
	}
	return identity.ErrUnauthorized
}

func (f *Store) UpdateOrganizationMembership(ctx context.Context, sessionSecret, orgSlug, membershipID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
	if f.UpdateOrganizationMembershipFunc != nil {
		return f.UpdateOrganizationMembershipFunc(ctx, sessionSecret, orgSlug, membershipID, roleSlugs, isOrgAdmin)
	}
	return identity.Membership{}, identity.ErrUnauthorized
}

func (f *Store) UpdateOrganizationMembershipAsAdmin(ctx context.Context, orgSlug, membershipID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
	if f.UpdateOrganizationMembershipAsAdminFunc != nil {
		return f.UpdateOrganizationMembershipAsAdminFunc(ctx, orgSlug, membershipID, roleSlugs, isOrgAdmin)
	}
	return identity.Membership{}, identity.ErrUnauthorized
}

func (f *Store) SetUserRoles(ctx context.Context, user identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
	if f.SetUserRolesFunc != nil {
		return f.SetUserRolesFunc(ctx, user, roleSlugs, isOrgAdmin)
	}
	return identity.User{}, identity.ErrUnauthorized
}

func (f *Store) DeleteOrganizationMembership(ctx context.Context, sessionSecret, orgSlug, membershipID string) error {
	if f.DeleteOrganizationMembershipFunc != nil {
		return f.DeleteOrganizationMembershipFunc(ctx, sessionSecret, orgSlug, membershipID)
	}
	return nil
}

func (f *Store) DeleteOrganizationMembershipAsAdmin(ctx context.Context, orgSlug, membershipID string) error {
	if f.DeleteOrganizationMembershipAsAdminFunc != nil {
		return f.DeleteOrganizationMembershipAsAdminFunc(ctx, orgSlug, membershipID)
	}
	return nil
}

func (f *Store) InviteOrganizationUserAsAdmin(ctx context.Context, orgSlug, email, redirectURL string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
	if f.InviteOrganizationUserAsAdminFunc != nil {
		return f.InviteOrganizationUserAsAdminFunc(ctx, orgSlug, email, redirectURL, roleSlugs, isOrgAdmin)
	}
	return identity.Membership{}, identity.ErrUnauthorized
}

func (f *Store) UploadOrganizationLogo(ctx context.Context, orgSlug string, upload identity.File) (identity.File, error) {
	if f.UploadOrganizationLogoFunc != nil {
		return f.UploadOrganizationLogoFunc(ctx, orgSlug, upload)
	}
	return identity.File{}, identity.ErrUnauthorized
}

func (f *Store) DeleteOrganizationLogo(ctx context.Context, fileID string) error {
	if f.DeleteOrganizationLogoFunc != nil {
		return f.DeleteOrganizationLogoFunc(ctx, fileID)
	}
	return nil
}

func (f *Store) GetOrganizationLogo(ctx context.Context, fileID string) (identity.File, error) {
	if f.GetOrganizationLogoFunc != nil {
		return f.GetOrganizationLogoFunc(ctx, fileID)
	}
	return identity.File{}, identity.ErrNotFound
}

func Session(secret, userID string, expiresAt time.Time) identity.Session {
	return identity.Session{
		Secret:    strings.TrimSpace(secret),
		UserID:    strings.TrimSpace(userID),
		ExpiresAt: expiresAt.UTC(),
	}
}
