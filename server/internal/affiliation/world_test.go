package affiliation_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
)

var (
	errDown    = errors.New("down")
	decisionAt = time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC)
)

// world has the parts of Appwrite that matter here. Roles and Org admin standing sit on
// the account, apart from the membership, and outlive it.
type world struct {
	*affiliation.Affiliation
	people      *identitytest.Store
	store       *brokenStore
	mail        *mail.Recorder
	accounts    map[string]identity.User
	orgs        map[string]identity.Org
	memberships []identity.Membership
	ids, sent   int
}

// newWorld has the Organization Acme with the Org admin "owner" and the member
// "worker", and "ada", who belongs nowhere. An account's ID is also the name in its
// address, and its session is "session of <ID>".
func newWorld(t *testing.T) *world {
	t.Setenv("ADMIN_EMAIL", "platform@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	w := &world{
		people: &identitytest.Store{}, store: &brokenStore{Store: affiliation.NewMemoryStore(), fails: map[string]error{}},
		mail: &mail.Recorder{BaseURL: "https://attesta.example"}, accounts: map[string]identity.User{}, orgs: map[string]identity.Org{},
	}
	w.addOrg("acme", "Acme", "viewer", "editor", "org-admin", "org_admin")
	w.addAccount("ada")
	w.addMember("acme", "owner", true)
	w.addMember("acme", "worker", false, "viewer")

	w.people.GetUserByIDFunc = func(_ context.Context, id string) (identity.User, error) { return w.account(id) }
	w.people.GetUserByEmailFunc = func(_ context.Context, email string) (identity.User, error) {
		return w.account(strings.TrimSuffix(email, "@example.com"))
	}
	w.people.GetCurrentUserFunc = func(_ context.Context, secret string) (identity.User, error) {
		return w.account(strings.TrimPrefix(secret, "session of "))
	}
	w.people.SetUserRolesFunc = func(_ context.Context, user identity.User, roles []string, isOrgAdmin bool) (identity.User, error) {
		account := w.accounts[user.ID]
		account.RoleSlugs, account.IsOrgAdmin = roles, isOrgAdmin
		w.accounts[user.ID] = account
		return account, nil
	}
	w.people.GetOrganizationBySlugFunc = func(_ context.Context, slug string) (*identity.Org, error) {
		org, ok := w.orgs[slug]
		if !ok {
			return nil, identity.ErrNotFound
		}
		return &org, nil
	}
	w.people.CreateOrganizationAsAdminFunc = func(_ context.Context, name string) (identity.Org, error) {
		return w.addOrg(strings.ReplaceAll(strings.ToLower(name), " ", "-"), name), nil
	}
	w.people.DeleteOrganizationAsAdminFunc = func(_ context.Context, slug string) error {
		delete(w.orgs, slug)
		w.memberships = slices.DeleteFunc(w.memberships, func(m identity.Membership) bool { return m.OrgSlug == slug })
		return nil
	}
	w.people.AddOrganizationUserByIDAsAdminFunc = func(_ context.Context, orgSlug, userID string, roles []string, isOrgAdmin bool) (identity.Membership, error) {
		return w.addMembership(orgSlug, userID, true, isOrgAdmin, roles), nil
	}
	invite := func(orgSlug, email, acceptURL string, roles []string, isOrgAdmin bool) (identity.Membership, error) {
		w.sent++
		if acceptURL != "https://attesta.example/invite" {
			t.Errorf("invitation leads to %q", acceptURL)
		}
		return w.addMembership(orgSlug, strings.TrimSuffix(email, "@example.com"), false, isOrgAdmin, roles), nil
	}
	w.people.InviteOrganizationUserFunc = func(_ context.Context, secret, orgSlug, email, acceptURL string, roles []string, isOrgAdmin bool) (identity.Membership, error) {
		if secret != "session of owner" {
			return identity.Membership{}, identity.ErrUnauthorized
		}
		return invite(orgSlug, email, acceptURL, roles, isOrgAdmin)
	}
	w.people.InviteOrganizationUserAsAdminFunc = func(_ context.Context, orgSlug, email, acceptURL string, roles []string, isOrgAdmin bool) (identity.Membership, error) {
		return invite(orgSlug, email, acceptURL, roles, isOrgAdmin)
	}
	w.people.AcceptInviteFunc = func(_ context.Context, teamID, membershipID, userID, secret string) (identity.Session, error) {
		i := slices.IndexFunc(w.memberships, func(m identity.Membership) bool { return m.ID == membershipID })
		if secret != "right" || i < 0 || w.memberships[i].UserID != userID || w.memberships[i].TeamID != teamID {
			return identity.Session{}, identity.ErrUnauthorized
		}
		w.memberships[i].Confirmed = true
		return identity.Session{Secret: "session of " + userID, UserID: userID}, nil
	}
	remove := func(orgSlug, membershipID string) error {
		before := len(w.memberships)
		w.memberships = slices.DeleteFunc(w.memberships, func(m identity.Membership) bool { return m.OrgSlug == orgSlug && m.ID == membershipID })
		if len(w.memberships) == before {
			return identity.ErrNotFound
		}
		return nil
	}
	w.people.DeleteOrganizationMembershipFunc = func(_ context.Context, secret, orgSlug, membershipID string) error {
		if !strings.HasPrefix(secret, "session of ") {
			return identity.ErrUnauthorized
		}
		return remove(orgSlug, membershipID)
	}
	w.people.DeleteOrganizationMembershipAsAdminFunc = func(_ context.Context, orgSlug, membershipID string) error {
		return remove(orgSlug, membershipID)
	}
	where := func(keep func(identity.Membership) bool) []identity.Membership {
		return slices.DeleteFunc(slices.Clone(w.memberships), func(m identity.Membership) bool { return !keep(m) })
	}
	w.people.ListUserMembershipsFunc = func(_ context.Context, userID string) ([]identity.Membership, error) {
		return where(func(m identity.Membership) bool { return m.UserID == userID }), nil
	}
	w.people.ListOrganizationMembershipsFunc = func(_ context.Context, orgSlug string) ([]identity.Membership, error) {
		return where(func(m identity.Membership) bool { return m.OrgSlug == orgSlug }), nil
	}
	w.people.ListOrganizationUsersFunc = func(_ context.Context, orgSlug string) ([]identity.User, error) {
		var users []identity.User
		for _, m := range where(func(m identity.Membership) bool { return m.OrgSlug == orgSlug && m.Confirmed }) {
			users = append(users, w.user(m.UserID))
		}
		return users, nil
	}
	w.Affiliation = affiliation.New(w.people, w.store, w.mail, func() time.Time { return decisionAt }, []string{" ", " platform@example.com "})
	return w
}

func (w *world) addOrg(slug, name string, roles ...string) identity.Org {
	org := identity.Org{ID: "team " + slug, Slug: slug, Name: name}
	for _, role := range roles {
		org.Roles = append(org.Roles, identity.Role{Slug: role, Name: role})
	}
	w.orgs[slug] = org
	return org
}

func (w *world) addAccount(id string) {
	w.accounts[id] = identity.User{ID: id, Email: id + "@example.com"}
}

func (w *world) addMembership(orgSlug, userID string, confirmed, isOrgAdmin bool, roles []string) identity.Membership {
	w.ids++
	m := identity.Membership{
		ID: fmt.Sprintf("membership %d", w.ids), TeamID: "team " + orgSlug, OrgSlug: orgSlug, OrgName: w.orgs[orgSlug].Name,
		UserID: userID, Email: userID + "@example.com", Confirmed: confirmed, IsOrgAdmin: isOrgAdmin, RoleSlugs: roles, InvitedAt: decisionAt,
	}
	w.memberships = append(w.memberships, m)
	return m
}

func (w *world) addMember(orgSlug, id string, isOrgAdmin bool, roles ...string) {
	w.addAccount(id)
	account := w.accounts[id]
	account.IsOrgAdmin, account.RoleSlugs = isOrgAdmin, roles
	w.accounts[id] = account
	w.addMembership(orgSlug, id, true, isOrgAdmin, roles)
}

func (w *world) account(id string) (identity.User, error) {
	user, ok := w.accounts[id]
	if !ok {
		return identity.User{}, identity.ErrNotFound
	}
	for _, m := range w.memberships {
		if m.UserID == id && m.Confirmed {
			user.OrgSlug, user.MembershipID = m.OrgSlug, m.ID
		}
	}
	return user, nil
}

func (w *world) user(id string) identity.User {
	user, _ := w.account(id)
	return user
}

// belongs holds what an account ends up with: "" for nothing at all.
func (w *world) belongs(t *testing.T, id, want string) {
	t.Helper()
	user := w.user(id)
	got := user.OrgSlug
	if user.IsOrgAdmin {
		got += " Org admin"
	}
	if len(user.RoleSlugs) > 0 {
		got += " " + strings.Join(user.RoleSlugs, ",")
	}
	if got != want {
		t.Errorf("%s belongs to %q, want %q", id, got, want)
	}
}

func (w *world) waits(t *testing.T, id, want string) {
	t.Helper()
	waiting, err := w.Waiting(t.Context(), identity.User{ID: id})
	if err != nil {
		t.Fatal(err)
	}
	got := ""
	if waiting.Join != nil {
		got = "join " + waiting.Join.OrgSlug
	}
	if waiting.Organization != nil {
		got += "create " + waiting.Organization.ProposedSlug
	}
	if got != want || waiting.Any() != (want != "") {
		t.Errorf("%s waits for %q (any: %v), want %q", id, got, waiting.Any(), want)
	}
}

func (w *world) mailed(t *testing.T, want ...mail.Message) {
	t.Helper()
	if got := w.mail.Messages(); len(got)+len(want) > 0 && !reflect.DeepEqual(got, want) {
		t.Errorf("mails sent:\n%+v\nwant:\n%+v", got, want)
	}
}

func refused(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("error is %v, want %v", err, want)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// brokenStore fails the calls named in fails.
type brokenStore struct {
	affiliation.Store
	fails map[string]error
}

func (s *brokenStore) InsertJoinRequest(ctx context.Context, r affiliation.JoinRequest) (affiliation.JoinRequest, error) {
	if err := s.fails["insert"]; err != nil {
		return affiliation.JoinRequest{}, err
	}
	return s.Store.InsertJoinRequest(ctx, r)
}

func (s *brokenStore) InsertOrganizationCreationRequest(ctx context.Context, r affiliation.OrganizationCreationRequest) (affiliation.OrganizationCreationRequest, error) {
	if err := s.fails["insert"]; err != nil {
		return affiliation.OrganizationCreationRequest{}, err
	}
	return s.Store.InsertOrganizationCreationRequest(ctx, r)
}

func (s *brokenStore) LoadJoinRequestByID(ctx context.Context, id primitive.ObjectID) (*affiliation.JoinRequest, error) {
	if err := s.fails["load"]; err != nil {
		return nil, err
	}
	return s.Store.LoadJoinRequestByID(ctx, id)
}

func (s *brokenStore) LoadOrganizationCreationRequestByID(ctx context.Context, id primitive.ObjectID) (*affiliation.OrganizationCreationRequest, error) {
	if err := s.fails["load"]; err != nil {
		return nil, err
	}
	return s.Store.LoadOrganizationCreationRequestByID(ctx, id)
}

func (s *brokenStore) UpdateJoinRequest(ctx context.Context, r affiliation.JoinRequest) (affiliation.JoinRequest, error) {
	if err := s.fails["update"]; err != nil {
		return affiliation.JoinRequest{}, err
	}
	return s.Store.UpdateJoinRequest(ctx, r)
}

func (s *brokenStore) UpdateOrganizationCreationRequest(ctx context.Context, r affiliation.OrganizationCreationRequest) (affiliation.OrganizationCreationRequest, error) {
	if err := s.fails["update"]; err != nil {
		return affiliation.OrganizationCreationRequest{}, err
	}
	return s.Store.UpdateOrganizationCreationRequest(ctx, r)
}

func (s *brokenStore) DeleteJoinRequest(ctx context.Context, id primitive.ObjectID) error {
	if err := s.fails["delete"]; err != nil {
		return err
	}
	return s.Store.DeleteJoinRequest(ctx, id)
}

func (s *brokenStore) DeleteOrganizationCreationRequest(ctx context.Context, id primitive.ObjectID) error {
	if err := s.fails["delete"]; err != nil {
		return err
	}
	return s.Store.DeleteOrganizationCreationRequest(ctx, id)
}

func (s *brokenStore) FindPendingJoinRequestByUser(ctx context.Context, userID string) (*affiliation.JoinRequest, error) {
	if err := s.fails["find join"]; err != nil {
		return nil, err
	}
	return s.Store.FindPendingJoinRequestByUser(ctx, userID)
}

func (s *brokenStore) FindPendingOrganizationCreationRequestByUser(ctx context.Context, userID string) (*affiliation.OrganizationCreationRequest, error) {
	if err := s.fails["find organization"]; err != nil {
		return nil, err
	}
	return s.Store.FindPendingOrganizationCreationRequestByUser(ctx, userID)
}
