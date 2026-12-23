package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

// baseFor is what every page says to user when there is no work in any Stage.
func baseFor(area *testArea, user *access.User) page.Base {
	if area.affiliation == nil {
		area.affiliation = affiliationOf(area, affiliation.NewMemoryStore())
	}
	site := pagetest.SiteOf("")
	site.Greet(area.pages(), noWork{})
	return site.BaseFor(httptest.NewRequest(http.MethodGet, "/", nil), user.Person(), "any_body")
}

func affiliationOf(area *testArea, requests affiliation.Store) *affiliation.Affiliation {
	return affiliation.New(area.identity, requests, &mail.Recorder{}, area.now, nil)
}

type noWork struct{}

func (noWork) HasWork(context.Context, identity.User) (bool, error) { return false, nil }

// brokenRequests cannot list what is pending.
type brokenRequests struct {
	affiliation.Store
	err error
}

func (s brokenRequests) ListPendingJoinRequestsByOrg(context.Context, string) ([]affiliation.JoinRequest, error) {
	return nil, s.err
}

func (s brokenRequests) ListPendingOrganizationCreationRequests(context.Context) ([]affiliation.OrganizationCreationRequest, error) {
	return nil, s.err
}

func TestAccountSettingsBlockLeaveOfSoleOrgAdmin(t *testing.T) {
	owner := identity.User{ID: "admin-1", Email: "owner@example.com", IsOrgAdmin: true}
	coOwner := identity.User{ID: "admin-2", Email: "co@example.com", IsOrgAdmin: true}
	for _, tc := range []struct {
		name       string
		user       *access.User
		members    []identity.User
		listErr    error
		wantLeave  bool
		wantReason string
	}{
		{name: "sole Org admin", user: &access.User{RoleSlugs: []string{"org-admin"}}, members: []identity.User{owner}, wantReason: "admin_policy_sole_org_admin_leave"},
		{name: "shared admins", user: &access.User{RoleSlugs: []string{"org-admin"}}, members: []identity.User{owner, coOwner}, wantLeave: true},
		{name: "member", user: &access.User{RoleSlugs: []string{"viewer"}}, members: []identity.User{owner}, wantLeave: true},
		{name: "members unknown", user: &access.User{RoleSlugs: []string{"org-admin"}}, listErr: errors.New("list failed"), wantLeave: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			area := &testArea{identity: &identitytest.Store{
				ListOrganizationUsersFunc: func(context.Context, string) ([]identity.User, error) { return tc.members, tc.listErr },
			}}
			area.affiliation = affiliationOf(area, affiliation.NewMemoryStore())
			tc.user.IdentityUserID, tc.user.Email, tc.user.OrgSlug = owner.ID, owner.Email, "acme"
			base := baseFor(area, tc.user)
			if base.CanLeave != tc.wantLeave || base.LeaveReason != tc.wantReason {
				t.Fatalf("canLeave=%v reason=%q", base.CanLeave, base.LeaveReason)
			}
		})
	}
}

func TestPageAccountSettingsAffiliatedMember(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	identity := &identitytest.Store{
		GetOrganizationBySlugFunc: func(_ context.Context, slug string) (*identity.Org, error) {
			if slug != "acme" {
				return nil, identity.ErrNotFound
			}
			return &identity.Org{
				ID:   "team-1",
				Slug: "acme",
				Name: "Acme Org",
			}, nil
		},
	}
	area := &testArea{
		identity:   identity,
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}
	user := &access.User{
		IdentityUserID: "member-1",
		Email:          "member@example.com",
		OrgSlug:        "acme",
		RoleSlugs:      []string{"viewer"},
		Status:         "active",
	}
	base := baseFor(area, user)
	if base.ShowMyOrgLink {
		t.Fatal("non-admin must not get My organization console link")
	}
	if !base.ShowAccountSettings {
		t.Fatal("expected ShowAccountSettings for affiliated member")
	}
	if !base.CanLeave {
		t.Fatal("member must be able to leave")
	}
	if base.AccountOrgName != "Acme Org" {
		t.Fatalf("AccountOrgName = %q", base.AccountOrgName)
	}
	if base.LeavePath != "/my/leave-organization" {
		t.Fatalf("LeavePath = %q", base.LeavePath)
	}
}

func TestPageHidesAccountSettingsWhenUnaffiliated(t *testing.T) {
	area := &testArea{
		identity:   &identitytest.Store{},
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC) },
	}
	area.affiliation = affiliationOf(area, affiliation.NewMemoryStore())
	base := baseFor(area, &access.User{
		IdentityUserID: "user-1",
		Email:          "solo@example.com",
		Status:         "active",
	})
	if base.ShowAccountSettings {
		t.Fatal("unaffiliated must not see Account settings")
	}
}

func TestAccountMenuOrganizationName(t *testing.T) {
	area := &testArea{identity: &identitytest.Store{
		GetOrganizationBySlugFunc: func(_ context.Context, _ string) (*identity.Org, error) {
			return nil, identity.ErrNotFound
		},
	}}
	base := baseFor(area, &access.User{OrgSlug: "acme", RoleSlugs: []string{"viewer"}})
	if !base.ShowAccountSettings || base.AccountOrgName != "acme" || !base.CanLeave {
		t.Fatalf("missing org settings = %#v", base)
	}

	area.identity = &identitytest.Store{
		GetOrganizationBySlugFunc: func(_ context.Context, _ string) (*identity.Org, error) {
			return &identity.Org{Slug: "acme", Name: "   "}, nil
		},
	}
	base = baseFor(area, &access.User{OrgSlug: "acme", RoleSlugs: []string{"viewer"}})
	if base.AccountOrgName != "acme" {
		t.Fatalf("blank org name keeps slug = %q", base.AccountOrgName)
	}
}

func TestAttentionSwallowsQueueErrors(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	wantErr := errors.New("attention store down")

	t.Run("platform admin org creation", func(t *testing.T) {
		area := &testArea{
			identity:    &identitytest.Store{},
			affiliation: affiliation.New(&identitytest.Store{}, brokenRequests{affiliation.NewMemoryStore(), wantErr}, &mail.Recorder{}, nil, nil),
			authorizer:  accesstest.Cerbos{},
			now:         time.Now,
		}
		pa := accesstest.PlatformAdmin()
		if pa == nil {
			t.Fatal("expected a Platform Admin")
		}
		base := baseFor(area, pa)
		if base.HasAttention || base.HasOrgCreationAttention {
			t.Fatalf("error path must leave Attention unset: %+v", base)
		}
	})

	t.Run("org admin join requests", func(t *testing.T) {
		area := &testArea{
			identity:    &identitytest.Store{},
			affiliation: affiliation.New(&identitytest.Store{}, brokenRequests{affiliation.NewMemoryStore(), wantErr}, &mail.Recorder{}, nil, nil),
			authorizer:  accesstest.Cerbos{},
			now:         time.Now,
		}
		base := baseFor(area, &access.User{
			IdentityUserID: "admin-1",
			Email:          "admin@acme.example",
			OrgSlug:        "acme",
			RoleSlugs:      []string{"org-admin"},
			Status:         "active",
		})
		if base.HasAttention || base.HasJoinRequestAttention {
			t.Fatalf("error path must leave Attention unset: %+v", base)
		}
	})

	t.Run("invitations", func(t *testing.T) {
		area := &testArea{identity: &identitytest.Store{
			ListUserMembershipsFunc: func(context.Context, string) ([]identity.Membership, error) { return nil, wantErr },
		}}
		area.affiliation = affiliationOf(area, affiliation.NewMemoryStore())
		base := baseFor(area, &access.User{IdentityUserID: "newcomer", Email: "newcomer@example.com"})
		if base.HasAttention {
			t.Fatal("expected no attention when the invitations cannot be listed")
		}
	})
}

func TestPageHasAttentionOpenInvitation(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	identity := &identitytest.Store{
		ListUserMembershipsFunc: func(_ context.Context, userID string) ([]identity.Membership, error) {
			if userID != "invitee-1" {
				return nil, nil
			}
			return []identity.Membership{{
				ID:        "m1",
				OrgSlug:   "acme",
				OrgName:   "Acme",
				UserID:    "invitee-1",
				Confirmed: false,
				InvitedAt: now,
			}}, nil
		},
	}
	area := &testArea{
		identity:   identity,
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}
	area.affiliation = affiliationOf(area, affiliation.NewMemoryStore())
	base := baseFor(area, &access.User{
		IdentityUserID: "invitee-1",
		Email:          "invitee@example.com",
		Status:         "active",
	})
	if !base.HasAttention {
		t.Fatal("expected HasAttention for open Invitation")
	}
}

func TestAttentionIgnoresInvitationsOfAffiliated(t *testing.T) {
	area := &testArea{identity: &identitytest.Store{
		ListUserMembershipsFunc: func(context.Context, string) ([]identity.Membership, error) {
			return []identity.Membership{{ID: "m1", OrgSlug: "other"}}, nil
		},
	}}
	area.affiliation = affiliationOf(area, affiliation.NewMemoryStore())
	base := baseFor(area, &access.User{IdentityUserID: "member-1", Email: "member@example.com", OrgSlug: "acme"})
	if base.HasAttention {
		t.Fatal("an Invitation from elsewhere must not light the mark of someone affiliated")
	}
}

func TestPageHasAttentionWaitingDoesNotLight(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	requests := affiliation.NewMemoryStore()
	if _, err := requests.InsertJoinRequest(context.Background(), affiliation.JoinRequest{
		ID:              primitive.NewObjectID(),
		RequesterUserID: "waiter-1",
		RequesterEmail:  "waiter@example.com",
		OrgSlug:         "acme",
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatalf("InsertJoinRequest: %v", err)
	}
	area := &testArea{
		identity: &identitytest.Store{
			ListUserMembershipsFunc: func(_ context.Context, _ string) ([]identity.Membership, error) {
				return nil, nil
			},
		},
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}
	area.affiliation = affiliationOf(area, requests)
	base := baseFor(area, &access.User{
		IdentityUserID: "waiter-1",
		Email:          "waiter@example.com",
		Status:         "active",
	})
	if base.HasAttention {
		t.Fatal("Waiting must not set HasAttention")
	}
}

func TestPageHasJoinRequestAttention(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	requests := affiliation.NewMemoryStore()
	if _, err := requests.InsertJoinRequest(context.Background(), affiliation.JoinRequest{
		ID:              primitive.NewObjectID(),
		RequesterUserID: "joiner-1",
		RequesterEmail:  "joiner@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"viewer"},
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatalf("InsertJoinRequest: %v", err)
	}
	area := &testArea{
		identity: &identitytest.Store{
			ListUserMembershipsFunc: func(_ context.Context, _ string) ([]identity.Membership, error) {
				return nil, nil
			},
		},
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}
	area.affiliation = affiliationOf(area, requests)
	adminBase := baseFor(area, &access.User{
		IdentityUserID: "admin-1",
		Email:          "admin@example.com",
		OrgSlug:        "acme",
		RoleSlugs:      []string{"org-admin"},
		Status:         "active",
	})
	if !adminBase.HasAttention || !adminBase.HasJoinRequestAttention {
		t.Fatalf("Org admin with pending Join must light Attention chrome: %+v", adminBase)
	}

	memberBase := baseFor(area, &access.User{
		IdentityUserID: "member-1",
		Email:          "member@example.com",
		OrgSlug:        "acme",
		RoleSlugs:      []string{"viewer"},
		Status:         "active",
	})
	if memberBase.HasAttention || memberBase.HasJoinRequestAttention {
		t.Fatalf("Member must not see Join-request Attention: %+v", memberBase)
	}
}

func TestNoRequestWaitsForAnOrgAdminWithoutAnID(t *testing.T) {
	requests := affiliation.NewMemoryStore()
	if _, err := requests.InsertJoinRequest(t.Context(), affiliation.JoinRequest{RequesterUserID: "joiner", OrgSlug: "acme"}); err != nil {
		t.Fatal(err)
	}
	area := &testArea{identity: &identitytest.Store{}, now: time.Now}
	area.affiliation = affiliationOf(area, requests)
	for id, want := range map[string]bool{"": false, "admin-1": true} {
		visitor := identity.User{ID: id, Email: "admin@example.com", OrgSlug: "acme", IsOrgAdmin: true}
		if got, err := area.pages().Attention(t.Context(), visitor); err != nil || got.HasAttention != want {
			t.Errorf("ID %q: %+v, %v", id, got, err)
		}
	}
}

func TestPageHasOrgCreationAttention(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	requests := affiliation.NewMemoryStore()
	if _, err := requests.InsertOrganizationCreationRequest(context.Background(), affiliation.OrganizationCreationRequest{
		ID:              primitive.NewObjectID(),
		RequesterUserID: "founder-1",
		RequesterEmail:  "founder@example.com",
		ProposedName:    "New Co",
		ProposedSlug:    "new-co",
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatalf("InsertOrganizationCreationRequest: %v", err)
	}
	area := &testArea{
		identity:   &identitytest.Store{},
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}
	area.affiliation = affiliationOf(area, requests)

	// Platform admin has no Appwrite IdentityUserID — Attention must still resolve.
	pa := accesstest.PlatformAdmin()
	if pa == nil {
		t.Fatal("expected a Platform Admin")
	}
	if strings.TrimSpace(pa.IdentityUserID) != "" {
		t.Fatalf("platform admin must have empty IdentityUserID for this regression, got %q", pa.IdentityUserID)
	}
	base := baseFor(area, pa)
	if !base.HasAttention || !base.HasOrgCreationAttention {
		t.Fatalf("platform admin with pending org creation must light Attention chrome: %+v", base)
	}
	if base.HasJoinRequestAttention {
		t.Fatalf("platform admin must not get Join-request Attention: %+v", base)
	}

	emptyStore := &testArea{
		identity:   &identitytest.Store{},
		authorizer: accesstest.Cerbos{},
		now:        func() time.Time { return now },
	}
	emptyStore.affiliation = affiliationOf(emptyStore, affiliation.NewMemoryStore())
	cleared := baseFor(emptyStore, pa)
	if cleared.HasAttention || cleared.HasOrgCreationAttention {
		t.Fatalf("empty org-creation queue must clear Attention chrome: %+v", cleared)
	}
}

func TestMenuAsksCerbosAsTheVisitor(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	type principal struct {
		ID    string         `json:"id"`
		Roles []string       `json:"roles"`
		Attr  map[string]any `json:"attr"`
	}
	for _, tc := range []struct {
		name string
		user *access.User
		want principal
	}{
		{"Platform Admin", accesstest.PlatformAdmin(), principal{
			ID: "platform-admin:admin@example.com", Roles: []string{"authenticated", "platform_admin"},
			Attr: map[string]any{
				"userId": "platform-admin:admin@example.com", "identityUserId": "", "orgSlug": "", "roleSlugs": nil,
				"isPlatformAdmin": true, "isOrgAdmin": false, "status": "active",
			},
		}},
		{"Org admin", access.FromIdentity(identity.User{ID: "u-1", Email: "a@acme.test", OrgSlug: "acme", RoleSlugs: []string{"operator"}, IsOrgAdmin: true}), principal{
			ID: "u-1", Roles: []string{"authenticated", "org_admin"},
			Attr: map[string]any{
				"userId": "u-1", "identityUserId": "u-1", "orgSlug": "acme", "roleSlugs": []any{"operator", "org-admin"},
				"isPlatformAdmin": false, "isOrgAdmin": true, "status": "active",
			},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var asked []string
			cerbos := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var question struct {
					Principal principal
					Resource  struct{ Kind string }
				}
				if err := json.NewDecoder(r.Body).Decode(&question); err != nil {
					t.Error(err)
				}
				if !reflect.DeepEqual(question.Principal, tc.want) {
					t.Errorf("asked as %+v, want %+v", question.Principal, tc.want)
				}
				asked = append(asked, question.Resource.Kind)
				_, _ = w.Write([]byte(`{}`))
			}))
			defer cerbos.Close()
			baseFor(&testArea{identity: &identitytest.Store{}, authorizer: access.NewCerbos(cerbos.URL, nil, time.Now)}, tc.user)
			if want := []string{"platform_admin_console", "org_admin_console"}; !reflect.DeepEqual(asked, want) {
				t.Fatalf("asked about %v, want %v", asked, want)
			}
		})
	}
}
