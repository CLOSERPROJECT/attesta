package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
)

func TestAffiliationIsAffiliated(t *testing.T) {
	aff := NewAffiliation(&identitytest.Store{}, newAffiliationMemoryStore(), &recordingMailer{}, time.Now, nil)

	if aff.IsAffiliated(identity.User{}) {
		t.Fatal("empty OrgSlug should not be affiliated")
	}
	if aff.IsAffiliated(identity.User{OrgSlug: "   "}) {
		t.Fatal("whitespace OrgSlug should not be affiliated")
	}
	if !aff.IsAffiliated(identity.User{OrgSlug: "acme"}) {
		t.Fatal("non-empty OrgSlug should be affiliated")
	}
}

func TestAffiliationInviteUserCompatibility(t *testing.T) {
	ctx := context.Background()

	t.Run("unaffiliated ok", func(t *testing.T) {
		var invited bool
		identity := &identitytest.Store{
			GetUserByEmailFunc: func(_ context.Context, email string) (identity.User, error) {
				return identity.User{ID: "u", Email: email}, nil
			},
			InviteOrganizationUserFunc: func(_ context.Context, _, orgSlug, email, _ string, _ []string, isOrgAdmin bool) (identity.Membership, error) {
				invited = true
				if orgSlug != "acme" || email != "a@example.com" || !isOrgAdmin {
					t.Fatalf("unexpected invite org=%s email=%s admin=%v", orgSlug, email, isOrgAdmin)
				}
				return identity.Membership{ID: "m1", Confirmed: false}, nil
			},
		}
		aff := NewAffiliation(identity, newAffiliationMemoryStore(), &recordingMailer{}, time.Now, nil)
		result, err := aff.InviteUser(ctx, InviteUserCommand{
			OrgSlug: "acme", Email: "a@example.com", RedirectURL: "http://x/invite/accept",
			IsOrgAdmin: true, SessionSecret: "sess",
		})
		if err != nil || result.Membership.ID != "m1" || !invited {
			t.Fatalf("result=%#v err=%v invited=%v", result, err, invited)
		}
	})

	t.Run("same org ok", func(t *testing.T) {
		identity := &identitytest.Store{
			GetUserByEmailFunc: func(_ context.Context, email string) (identity.User, error) {
				return identity.User{ID: "u", Email: email, OrgSlug: "Acme"}, nil
			},
			InviteOrganizationUserFunc: func(_ context.Context, _, _, _ string, _ string, _ []string, _ bool) (identity.Membership, error) {
				return identity.Membership{ID: "m1"}, nil
			},
		}
		aff := NewAffiliation(identity, newAffiliationMemoryStore(), &recordingMailer{}, time.Now, nil)
		if _, err := aff.InviteUser(ctx, InviteUserCommand{
			OrgSlug: "acme", Email: "a@example.com", SessionSecret: "sess",
		}); err != nil {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("cross org rejected", func(t *testing.T) {
		identity := &identitytest.Store{
			GetUserByEmailFunc: func(_ context.Context, email string) (identity.User, error) {
				return identity.User{ID: "u", Email: email, OrgSlug: "acme"}, nil
			},
			InviteOrganizationUserFunc: func(_ context.Context, _, _, _ string, _ string, _ []string, _ bool) (identity.Membership, error) {
				t.Fatal("must not invite")
				return identity.Membership{}, nil
			},
		}
		aff := NewAffiliation(identity, newAffiliationMemoryStore(), &recordingMailer{}, time.Now, nil)
		_, err := aff.InviteUser(ctx, InviteUserCommand{
			OrgSlug: "other", Email: "a@example.com", SessionSecret: "sess",
		})
		if !errors.Is(err, ErrAffiliationAlreadyAffiliated) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("unknown email uses admin path", func(t *testing.T) {
		var adminPath bool
		identity := &identitytest.Store{
			GetUserByEmailFunc: func(_ context.Context, _ string) (identity.User, error) {
				return identity.User{}, identity.ErrNotFound
			},
			InviteOrganizationUserAsAdminFunc: func(_ context.Context, orgSlug, email, _ string, roles []string, isOrgAdmin bool) (identity.Membership, error) {
				adminPath = true
				if orgSlug != "acme" || email != "new@example.com" || isOrgAdmin || len(roles) != 1 || roles[0] != "viewer" {
					t.Fatalf("unexpected admin invite")
				}
				return identity.Membership{ID: "m2"}, nil
			},
		}
		aff := NewAffiliation(identity, newAffiliationMemoryStore(), &recordingMailer{}, time.Now, nil)
		if _, err := aff.InviteUser(ctx, InviteUserCommand{
			OrgSlug: "acme", Email: "new@example.com", RoleSlugs: []string{"viewer"},
		}); err != nil || !adminPath {
			t.Fatalf("err=%v adminPath=%v", err, adminPath)
		}
	})
}

func TestAffiliationAcceptInvitationSecretPath(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 2, 27, 10, 0, 0, 0, time.UTC)

	t.Run("cross org rejected without AcceptInvite", func(t *testing.T) {
		acceptCalled := false
		identity := &identitytest.Store{
			GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
				return identity.User{ID: userID, OrgSlug: "acme"}, nil
			},
			GetOrganizationBySlugFunc: func(_ context.Context, slug string) (*identity.Org, error) {
				return &identity.Org{ID: "team-acme", Slug: slug}, nil
			},
			AcceptInviteFunc: func(_ context.Context, _, _, _, _ string) (identity.Session, error) {
				acceptCalled = true
				return identity.Session{}, errors.New("nope")
			},
		}
		aff := NewAffiliation(identity, newAffiliationMemoryStore(), &recordingMailer{}, time.Now, nil)
		_, err := aff.AcceptInvitation(ctx, InvitationAccept{
			TeamID: "team-other", MembershipID: "m1", UserID: "u1", Secret: "s1",
		})
		if !errors.Is(err, ErrAffiliationAlreadyAffiliated) || acceptCalled {
			t.Fatalf("err=%v acceptCalled=%v", err, acceptCalled)
		}
	})

	t.Run("unaffiliated accepts and reports password need", func(t *testing.T) {
		identity := &identitytest.Store{
			GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
				return identity.User{ID: userID}, nil
			},
			AcceptInviteFunc: func(_ context.Context, teamID, membershipID, userID, secret string) (identity.Session, error) {
				if teamID != "team-acme" || membershipID != "m1" || userID != "u1" || secret != "s1" {
					t.Fatalf("unexpected accept args")
				}
				return identitytest.Session("sess", userID, now.Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(_ context.Context, _ string) (identity.User, error) {
				return identity.User{ID: "u1", PasswordSet: false}, nil
			},
		}
		aff := NewAffiliation(identity, newAffiliationMemoryStore(), &recordingMailer{}, time.Now, nil)
		result, err := aff.AcceptInvitation(ctx, InvitationAccept{
			TeamID: "team-acme", MembershipID: "m1", UserID: "u1", Secret: "s1",
		})
		if err != nil || !result.HasSession || !result.NeedsPassword || result.Session.Secret != "sess" {
			t.Fatalf("result=%#v err=%v", result, err)
		}
	})
}

func TestAffiliationAcceptInvitationRestoresInviteOnGrantFailure(t *testing.T) {
	ctx := context.Background()
	var restored bool
	idp := &identitytest.Store{
		ListUserMembershipsFunc: func(_ context.Context, userID string) ([]identity.Membership, error) {
			return []identity.Membership{{
				ID: "m1", OrgSlug: "acme", UserID: userID, RoleSlugs: []string{"viewer"}, Confirmed: false,
			}}, nil
		},
		DeleteOrganizationMembershipAsAdminFunc: func(_ context.Context, _, _ string) error {
			return nil
		},
		AddOrganizationUserByIDAsAdminFunc: func(_ context.Context, _, _ string, _ []string, _ bool) (identity.Membership, error) {
			return identity.Membership{}, errors.New("grant failed")
		},
		InviteOrganizationUserAsAdminFunc: func(_ context.Context, orgSlug, email, redirect string, roles []string, isOrgAdmin bool) (identity.Membership, error) {
			restored = true
			if orgSlug != "acme" || email != "a@example.com" || redirect != "http://x/invite/accept" || isOrgAdmin || len(roles) != 1 {
				t.Fatalf("unexpected restore")
			}
			return identity.Membership{ID: "m-restored"}, nil
		},
	}
	aff := NewAffiliation(idp, newAffiliationMemoryStore(), &recordingMailer{}, time.Now, nil)
	_, err := aff.AcceptInvitation(ctx, InvitationAccept{
		User: identity.User{ID: "u1", Email: "a@example.com"}, MembershipID: "m1",
		RedirectURL: "http://x/invite/accept",
	})
	if err == nil || !restored {
		t.Fatalf("err=%v restored=%v", err, restored)
	}
}

func TestAffiliationCancelPendingInvite(t *testing.T) {
	ctx := context.Background()
	var deleted, strippedUser string
	identity := &identitytest.Store{
		ListOrganizationMembershipsFunc: func(_ context.Context, orgSlug string) ([]identity.Membership, error) {
			return []identity.Membership{
				{ID: "pending", OrgSlug: orgSlug, UserID: "u1", Confirmed: false, Email: "a@example.com"},
				{ID: "confirmed", OrgSlug: orgSlug, UserID: "u2", Confirmed: true},
			}, nil
		},
		DeleteOrganizationMembershipFunc: func(_ context.Context, secret, orgSlug, membershipID string) error {
			deleted = secret + ":" + orgSlug + ":" + membershipID
			return nil
		},
		GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
			return identity.User{ID: userID, RoleSlugs: []string{"viewer"}}, nil
		},
		SetUserRolesFunc: func(_ context.Context, target identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
			userID := target.ID
			strippedUser = userID
			if len(roleSlugs) != 0 || isOrgAdmin {
				t.Fatalf("roles=%v admin=%v", roleSlugs, isOrgAdmin)
			}
			return identity.User{ID: userID, RoleSlugs: roleSlugs, IsOrgAdmin: isOrgAdmin}, nil
		},
	}
	aff := NewAffiliation(identity, newAffiliationMemoryStore(), &recordingMailer{}, time.Now, nil)

	if err := aff.CancelPendingInvite(ctx, "sess", "acme", "confirmed"); !errors.Is(err, ErrAffiliationNotFound) {
		t.Fatalf("confirmed err=%v", err)
	}
	if err := aff.CancelPendingInvite(ctx, "sess", "acme", "pending"); err != nil {
		t.Fatalf("pending err=%v", err)
	}
	if deleted != "sess:acme:pending" || strippedUser != "u1" {
		t.Fatalf("deleted=%q stripped=%q", deleted, strippedUser)
	}
}

func TestAffiliationPendingIntentEmpty(t *testing.T) {
	ctx := context.Background()
	store := newAffiliationMemoryStore()
	aff := NewAffiliation(&identitytest.Store{}, store, &recordingMailer{}, time.Now, nil)

	join, err := aff.PendingJoinRequestForUser(ctx, "user-1")
	if err != nil {
		t.Fatalf("PendingJoinRequestForUser: %v", err)
	}
	if join != nil {
		t.Fatalf("expected nil join request, got %+v", join)
	}

	orgReq, err := aff.PendingOrganizationCreationRequestForUser(ctx, "user-1")
	if err != nil {
		t.Fatalf("PendingOrganizationCreationRequestForUser: %v", err)
	}
	if orgReq != nil {
		t.Fatalf("expected nil org creation request, got %+v", orgReq)
	}

	pending, err := aff.HasPendingAffiliationIntent(ctx, "user-1")
	if err != nil {
		t.Fatalf("HasPendingAffiliationIntent: %v", err)
	}
	if pending {
		t.Fatal("expected no pending affiliation intent")
	}
}

func TestWithdrawPendingJoinAndOrgCreationRequests(t *testing.T) {
	ctx := context.Background()
	store := newAffiliationMemoryStore()
	idp := &identitytest.Store{
		GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
			if slug == "acme" {
				return &identity.Org{
					Slug:  "acme",
					Name:  "Acme",
					Roles: []identity.Role{{Slug: "operator", Name: "Operator"}},
				}, nil
			}
			return nil, identity.ErrNotFound
		},
		ListOrganizationUsersFunc: func(ctx context.Context, orgSlug string) ([]identity.User, error) {
			return []identity.User{{ID: "admin-1", Email: "a@example.com", IsOrgAdmin: true}}, nil
		},
	}
	aff := NewAffiliation(idp, store, &recordingMailer{}, time.Now, []string{"platform@example.com"})
	user := identity.User{ID: "user-1", Email: "u@example.com"}

	if _, err := aff.SubmitJoinRequest(ctx, user, "acme", []string{"operator"}); err != nil {
		t.Fatalf("SubmitJoinRequest: %v", err)
	}
	if err := aff.WithdrawPendingJoinRequest(ctx, user); err != nil {
		t.Fatalf("WithdrawPendingJoinRequest: %v", err)
	}
	pending, err := aff.HasPendingAffiliationIntent(ctx, user.ID)
	if err != nil || pending {
		t.Fatalf("pending after join withdraw=%v err=%v", pending, err)
	}
	if err := aff.WithdrawPendingJoinRequest(ctx, user); !errors.Is(err, ErrAffiliationNotFound) {
		t.Fatalf("second withdraw err=%v, want NotFound", err)
	}

	if _, err := aff.SubmitOrganizationCreationRequest(ctx, user, "New Co"); err != nil {
		t.Fatalf("SubmitOrganizationCreationRequest: %v", err)
	}
	if err := aff.WithdrawPendingOrganizationCreationRequest(ctx, user); err != nil {
		t.Fatalf("WithdrawPendingOrganizationCreationRequest: %v", err)
	}
	pending, err = aff.HasPendingAffiliationIntent(ctx, user.ID)
	if err != nil || pending {
		t.Fatalf("pending after org withdraw=%v err=%v", pending, err)
	}
}

func TestAffiliationJoinRequestRoundTrip(t *testing.T) {
	ctx := context.Background()
	store := newAffiliationMemoryStore()
	aff := NewAffiliation(&identitytest.Store{}, store, &recordingMailer{}, time.Now, nil)

	saved, err := store.InsertJoinRequest(ctx, JoinRequest{
		RequesterUserID: "user-1",
		RequesterEmail:  "user@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"viewer", "editor"},
	})
	if err != nil {
		t.Fatalf("InsertJoinRequest: %v", err)
	}
	if saved.ID.IsZero() {
		t.Fatal("expected assigned ID")
	}
	if saved.Status != AffiliationStatusPending {
		t.Fatalf("status=%q, want pending", saved.Status)
	}
	if saved.CreatedAt.IsZero() || saved.UpdatedAt.IsZero() {
		t.Fatal("expected created/updated timestamps")
	}

	loaded, err := store.LoadJoinRequestByID(ctx, saved.ID)
	if err != nil {
		t.Fatalf("LoadJoinRequestByID: %v", err)
	}
	if loaded == nil || loaded.ID != saved.ID {
		t.Fatalf("loaded=%+v", loaded)
	}
	if loaded.RequesterUserID != "user-1" || loaded.OrgSlug != "acme" {
		t.Fatalf("unexpected loaded fields: %+v", loaded)
	}
	if len(loaded.RoleSlugs) != 2 || loaded.RoleSlugs[0] != "viewer" {
		t.Fatalf("roleSlugs=%v", loaded.RoleSlugs)
	}

	pending, err := aff.PendingJoinRequestForUser(ctx, "user-1")
	if err != nil || pending == nil || pending.ID != saved.ID {
		t.Fatalf("pending=%+v err=%v", pending, err)
	}
	hasPending, err := aff.HasPendingAffiliationIntent(ctx, "user-1")
	if err != nil || !hasPending {
		t.Fatalf("HasPendingAffiliationIntent=%v err=%v", hasPending, err)
	}

	pendingListed, err := store.ListPendingJoinRequestsByOrg(ctx, "acme")
	if err != nil || len(pendingListed) != 1 || pendingListed[0].ID != saved.ID {
		t.Fatalf("pending listed=%v err=%v", pendingListed, err)
	}

	updated := *loaded
	updated.Status = AffiliationStatusApproved
	updated.DecidedByUserID = "admin-1"
	updated.DecidedAt = time.Now().UTC()
	updated.UpdatedAt = time.Time{}
	got, err := store.UpdateJoinRequest(ctx, updated)
	if err != nil {
		t.Fatalf("UpdateJoinRequest: %v", err)
	}
	if got.Status != AffiliationStatusApproved || got.UpdatedAt.IsZero() {
		t.Fatalf("updated=%+v", got)
	}

	pendingAfter, err := aff.PendingJoinRequestForUser(ctx, "user-1")
	if err != nil || pendingAfter != nil {
		t.Fatalf("pending after approve=%+v err=%v", pendingAfter, err)
	}
	pendingListedAfter, err := store.ListPendingJoinRequestsByOrg(ctx, "acme")
	if err != nil || len(pendingListedAfter) != 0 {
		t.Fatalf("pending listed after approve=%v err=%v", pendingListedAfter, err)
	}
}

func TestAffiliationOrganizationCreationRequestRoundTrip(t *testing.T) {
	ctx := context.Background()
	store := newAffiliationMemoryStore()
	aff := NewAffiliation(&identitytest.Store{}, store, &recordingMailer{}, time.Now, nil)

	saved, err := store.InsertOrganizationCreationRequest(ctx, OrganizationCreationRequest{
		RequesterUserID: "user-2",
		RequesterEmail:  "founder@example.com",
		ProposedName:    "New Org",
		ProposedSlug:    "new-org",
	})
	if err != nil {
		t.Fatalf("InsertOrganizationCreationRequest: %v", err)
	}
	if saved.ID.IsZero() || saved.Status != AffiliationStatusPending {
		t.Fatalf("saved=%+v", saved)
	}

	loaded, err := store.LoadOrganizationCreationRequestByID(ctx, saved.ID)
	if err != nil || loaded == nil || loaded.ProposedSlug != "new-org" {
		t.Fatalf("loaded=%+v err=%v", loaded, err)
	}

	pending, err := aff.PendingOrganizationCreationRequestForUser(ctx, "user-2")
	if err != nil || pending == nil || pending.ID != saved.ID {
		t.Fatalf("pending=%+v err=%v", pending, err)
	}

	pendingListed, err := store.ListPendingOrganizationCreationRequests(ctx)
	if err != nil || len(pendingListed) != 1 || pendingListed[0].ID != saved.ID {
		t.Fatalf("pending listed=%v err=%v", pendingListed, err)
	}

	updated := *loaded
	updated.Status = AffiliationStatusRejected
	updated.RejectReason = "duplicate"
	updated.DecidedByUserID = "admin-1"
	updated.DecidedAt = time.Now().UTC()
	got, err := store.UpdateOrganizationCreationRequest(ctx, updated)
	if err != nil || got.Status != AffiliationStatusRejected {
		t.Fatalf("updated=%+v err=%v", got, err)
	}

	pendingAfter, err := aff.PendingOrganizationCreationRequestForUser(ctx, "user-2")
	if err != nil || pendingAfter != nil {
		t.Fatalf("pending after reject=%+v err=%v", pendingAfter, err)
	}
	pendingListedAfter, err := store.ListPendingOrganizationCreationRequests(ctx)
	if err != nil || len(pendingListedAfter) != 0 {
		t.Fatalf("pending listed after reject=%v err=%v", pendingListedAfter, err)
	}
}

func TestRecordingMailerCapturesSend(t *testing.T) {
	mailer := &recordingMailer{}
	msg := MailMessage{
		Kind:    "affiliation.join.submitted",
		To:      []string{"admin@example.com"},
		Subject: "Join request",
		Body:    "Please review",
	}
	if err := mailer.Send(context.Background(), msg); err != nil {
		t.Fatalf("Send: %v", err)
	}
	got := mailer.Messages()
	if len(got) != 1 {
		t.Fatalf("messages=%d, want 1", len(got))
	}
	if got[0].Kind != msg.Kind || got[0].Subject != msg.Subject || got[0].Body != msg.Body {
		t.Fatalf("got=%+v", got[0])
	}
	if len(got[0].To) != 1 || got[0].To[0] != "admin@example.com" {
		t.Fatalf("to=%v", got[0].To)
	}
	got[0].To[0] = "mutated"
	if mailer.Messages()[0].To[0] != "admin@example.com" {
		t.Fatal("Messages() should return a defensive copy")
	}
}

func TestSubmitOrganizationCreationRequestHappyPath(t *testing.T) {
	ctx := context.Background()
	store := newAffiliationMemoryStore()
	mailer := &recordingMailer{publicBaseURL: "https://attesta.example"}
	aff := NewAffiliation(&identitytest.Store{}, store, mailer, fixedNow, []string{"platform@example.com"})

	user := identity.User{ID: "user-1", Email: "founder@example.com"}
	saved, err := aff.SubmitOrganizationCreationRequest(ctx, user, "  New Org  ")
	if err != nil {
		t.Fatalf("SubmitOrganizationCreationRequest: %v", err)
	}
	if saved.ID.IsZero() || saved.Status != AffiliationStatusPending {
		t.Fatalf("saved=%+v", saved)
	}
	if saved.ProposedName != "New Org" || saved.ProposedSlug != "new-org" {
		t.Fatalf("name/slug=%q/%q", saved.ProposedName, saved.ProposedSlug)
	}
	if saved.RequesterUserID != "user-1" || saved.RequesterEmail != "founder@example.com" {
		t.Fatalf("requester fields=%+v", saved)
	}

	msgs := mailer.Messages()
	if len(msgs) != 1 {
		t.Fatalf("messages=%d, want 1", len(msgs))
	}
	if msgs[0].Kind != MailKindOrgCreationSubmitted {
		t.Fatalf("kind=%q", msgs[0].Kind)
	}
	if len(msgs[0].To) != 1 || msgs[0].To[0] != "platform@example.com" {
		t.Fatalf("to=%v", msgs[0].To)
	}
	if !strings.Contains(msgs[0].Body, "Open: https://attesta.example/admin/organizations") {
		t.Fatalf("body missing action link: %q", msgs[0].Body)
	}

	pending, err := aff.ListPendingOrganizationCreationRequests(ctx)
	if err != nil || len(pending) != 1 || pending[0].ID != saved.ID {
		t.Fatalf("pending=%v err=%v", pending, err)
	}
}

func TestSubmitOrganizationCreationRequestInvariants(t *testing.T) {
	ctx := context.Background()

	t.Run("empty name", func(t *testing.T) {
		aff := NewAffiliation(&identitytest.Store{}, newAffiliationMemoryStore(), &recordingMailer{}, fixedNow, nil)
		_, err := aff.SubmitOrganizationCreationRequest(ctx, identity.User{ID: "u"}, "  ")
		if !errors.Is(err, ErrAffiliationInvalidName) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("already affiliated", func(t *testing.T) {
		aff := NewAffiliation(&identitytest.Store{}, newAffiliationMemoryStore(), &recordingMailer{}, fixedNow, nil)
		_, err := aff.SubmitOrganizationCreationRequest(ctx, identity.User{ID: "u", OrgSlug: "acme"}, "New Org")
		if !errors.Is(err, ErrAffiliationAlreadyAffiliated) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("pending create exists", func(t *testing.T) {
		store := newAffiliationMemoryStore()
		aff := NewAffiliation(&identitytest.Store{}, store, &recordingMailer{}, fixedNow, nil)
		if _, err := aff.SubmitOrganizationCreationRequest(ctx, identity.User{ID: "u", Email: "u@example.com"}, "First"); err != nil {
			t.Fatalf("first submit: %v", err)
		}
		_, err := aff.SubmitOrganizationCreationRequest(ctx, identity.User{ID: "u", Email: "u@example.com"}, "Second")
		if !errors.Is(err, ErrAffiliationPendingExists) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("pending join exists", func(t *testing.T) {
		store := newAffiliationMemoryStore()
		aff := NewAffiliation(&identitytest.Store{}, store, &recordingMailer{}, fixedNow, nil)
		if _, err := store.InsertJoinRequest(ctx, JoinRequest{
			RequesterUserID: "u",
			RequesterEmail:  "u@example.com",
			OrgSlug:         "acme",
		}); err != nil {
			t.Fatalf("InsertJoinRequest: %v", err)
		}
		_, err := aff.SubmitOrganizationCreationRequest(ctx, identity.User{ID: "u", Email: "u@example.com"}, "New Org")
		if !errors.Is(err, ErrAffiliationPendingExists) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("slug already exists", func(t *testing.T) {
		idp := &identitytest.Store{
			GetOrganizationBySlugFunc: func(_ context.Context, slug string) (*identity.Org, error) {
				if slug == "taken-org" {
					return &identity.Org{ID: "org-1", Slug: "taken-org", Name: "Taken Org"}, nil
				}
				return nil, identity.ErrNotFound
			},
		}
		aff := NewAffiliation(idp, newAffiliationMemoryStore(), &recordingMailer{}, fixedNow, nil)
		_, err := aff.SubmitOrganizationCreationRequest(ctx, identity.User{ID: "u", Email: "u@example.com"}, "Taken Org")
		if !errors.Is(err, ErrAffiliationOrganizationSlugExists) {
			t.Fatalf("err=%v", err)
		}
	})
}

func TestSubmitOrganizationCreationRequestMailFailureDoesNotFailCommand(t *testing.T) {
	ctx := context.Background()

	mailer := &recordingMailer{err: errors.New("smtp down")}
	aff := NewAffiliation(&identitytest.Store{}, newAffiliationMemoryStore(), mailer, fixedNow, []string{"platform@example.com"})
	saved, err := aff.SubmitOrganizationCreationRequest(ctx, identity.User{ID: "u", Email: "u@example.com"}, "New Org")
	if err != nil {
		t.Fatalf("submit should succeed despite mail failure: %v", err)
	}
	if saved.Status != AffiliationStatusPending {
		t.Fatalf("saved=%+v", saved)
	}
	if len(mailer.Messages()) != 1 {
		t.Fatalf("expected mail attempt recorded")
	}
}

func TestApproveOrganizationCreationRequestHappyPath(t *testing.T) {
	ctx := context.Background()
	store := newAffiliationMemoryStore()
	mailer := &recordingMailer{}

	var createdName string
	var addedSlug, addedUserID string
	var addedAsAdmin bool
	var updatedRoles []string
	updatedAdmin := true
	users := map[string]identity.User{
		"user-1": {ID: "user-1", Email: "founder@example.com"},
	}
	idp := &identitytest.Store{
		GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
			user, ok := users[userID]
			if !ok {
				return identity.User{}, identity.ErrNotFound
			}
			return user, nil
		},
		GetOrganizationBySlugFunc: func(_ context.Context, _ string) (*identity.Org, error) {
			return nil, identity.ErrNotFound
		},
		CreateOrganizationAsAdminFunc: func(_ context.Context, name string) (identity.Org, error) {
			createdName = name
			return identity.Org{ID: "team-1", Slug: "new-org", Name: name}, nil
		},
		AddOrganizationUserByIDAsAdminFunc: func(_ context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
			addedSlug, addedUserID, addedAsAdmin = orgSlug, userID, isOrgAdmin
			if len(roleSlugs) != 0 {
				t.Fatalf("roleSlugs=%v, want nil/empty", roleSlugs)
			}
			return identity.Membership{ID: "mem-1", UserID: userID, IsOrgAdmin: isOrgAdmin}, nil
		},
		SetUserRolesFunc: func(_ context.Context, target identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
			userID := target.ID
			updatedRoles, updatedAdmin = append([]string(nil), roleSlugs...), isOrgAdmin
			user := users[userID]
			user.RoleSlugs = append([]string(nil), roleSlugs...)
			user.IsOrgAdmin = isOrgAdmin
			users[userID] = user
			return user, nil
		},
	}
	aff := NewAffiliation(idp, store, mailer, fixedNow, nil)

	saved, err := store.InsertOrganizationCreationRequest(ctx, OrganizationCreationRequest{
		RequesterUserID: "user-1",
		RequesterEmail:  "founder@example.com",
		ProposedName:    "New Org",
		ProposedSlug:    "new-org",
	})
	if err != nil {
		t.Fatalf("seed request: %v", err)
	}

	decidedBy := identity.User{ID: "admin-1", Email: "platform@example.com"}
	updated, org, err := aff.ApproveOrganizationCreationRequest(ctx, saved.ID, decidedBy)
	if err != nil {
		t.Fatalf("ApproveOrganizationCreationRequest: %v", err)
	}
	if updated.Status != AffiliationStatusApproved || updated.DecidedByUserID != "admin-1" {
		t.Fatalf("updated=%+v", updated)
	}
	if updated.DecidedAt.IsZero() {
		t.Fatal("expected DecidedAt")
	}
	if org.Slug != "new-org" || createdName != "New Org" {
		t.Fatalf("org=%+v createdName=%q", org, createdName)
	}
	if addedSlug != "new-org" || addedUserID != "user-1" || !addedAsAdmin {
		t.Fatalf("add membership slug=%q user=%q admin=%v", addedSlug, addedUserID, addedAsAdmin)
	}
	if len(updatedRoles) != 0 || !updatedAdmin {
		t.Fatalf("roles=%v admin=%v", updatedRoles, updatedAdmin)
	}

	msgs := mailer.Messages()
	if len(msgs) != 1 || msgs[0].Kind != MailKindOrgCreationApproved {
		t.Fatalf("messages=%+v", msgs)
	}
	if len(msgs[0].To) != 1 || msgs[0].To[0] != "founder@example.com" {
		t.Fatalf("to=%v", msgs[0].To)
	}

	pending, err := aff.ListPendingOrganizationCreationRequests(ctx)
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending after approve=%v err=%v", pending, err)
	}
}

func TestApproveOrganizationCreationRequestInvariants(t *testing.T) {
	ctx := context.Background()
	decidedBy := identity.User{ID: "admin-1"}

	t.Run("not found", func(t *testing.T) {
		aff := NewAffiliation(&identitytest.Store{}, newAffiliationMemoryStore(), &recordingMailer{}, fixedNow, nil)
		_, _, err := aff.ApproveOrganizationCreationRequest(ctx, primitive.NewObjectID(), decidedBy)
		if !errors.Is(err, ErrAffiliationNotFound) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("not pending", func(t *testing.T) {
		store := newAffiliationMemoryStore()
		aff := NewAffiliation(&identitytest.Store{}, store, &recordingMailer{}, fixedNow, nil)
		saved, err := store.InsertOrganizationCreationRequest(ctx, OrganizationCreationRequest{
			RequesterUserID: "user-1",
			RequesterEmail:  "u@example.com",
			ProposedName:    "New Org",
			ProposedSlug:    "new-org",
		})
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
		saved.Status = AffiliationStatusRejected
		if _, err := store.UpdateOrganizationCreationRequest(ctx, saved); err != nil {
			t.Fatalf("update: %v", err)
		}
		_, _, err = aff.ApproveOrganizationCreationRequest(ctx, saved.ID, decidedBy)
		if !errors.Is(err, ErrAffiliationNotPending) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("requester now affiliated leaves pending", func(t *testing.T) {
		store := newAffiliationMemoryStore()
		identity := &identitytest.Store{
			GetUserByIDFunc: func(_ context.Context, _ string) (identity.User, error) {
				return identity.User{ID: "user-1", Email: "u@example.com", OrgSlug: "other"}, nil
			},
		}
		aff := NewAffiliation(identity, store, &recordingMailer{}, fixedNow, nil)
		saved, err := store.InsertOrganizationCreationRequest(ctx, OrganizationCreationRequest{
			RequesterUserID: "user-1",
			RequesterEmail:  "u@example.com",
			ProposedName:    "New Org",
			ProposedSlug:    "new-org",
		})
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
		_, _, err = aff.ApproveOrganizationCreationRequest(ctx, saved.ID, decidedBy)
		if !errors.Is(err, ErrAffiliationAlreadyAffiliated) {
			t.Fatalf("err=%v", err)
		}
		loaded, err := store.LoadOrganizationCreationRequestByID(ctx, saved.ID)
		if err != nil || loaded == nil || loaded.Status != AffiliationStatusPending {
			t.Fatalf("loaded=%+v err=%v", loaded, err)
		}
	})

	t.Run("slug collision", func(t *testing.T) {
		store := newAffiliationMemoryStore()
		identity := &identitytest.Store{
			GetUserByIDFunc: func(_ context.Context, _ string) (identity.User, error) {
				return identity.User{ID: "user-1", Email: "u@example.com"}, nil
			},
			GetOrganizationBySlugFunc: func(_ context.Context, slug string) (*identity.Org, error) {
				if slug == "new-org" {
					return &identity.Org{ID: "existing", Slug: "new-org", Name: "Existing"}, nil
				}
				return nil, identity.ErrNotFound
			},
		}
		aff := NewAffiliation(identity, store, &recordingMailer{}, fixedNow, nil)
		saved, err := store.InsertOrganizationCreationRequest(ctx, OrganizationCreationRequest{
			RequesterUserID: "user-1",
			RequesterEmail:  "u@example.com",
			ProposedName:    "New Org",
			ProposedSlug:    "new-org",
		})
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
		_, _, err = aff.ApproveOrganizationCreationRequest(ctx, saved.ID, decidedBy)
		if !errors.Is(err, ErrAffiliationOrganizationSlugExists) {
			t.Fatalf("err=%v", err)
		}
	})
}

func TestApproveOrganizationCreationRequestMailFailureDoesNotFailCommand(t *testing.T) {
	ctx := context.Background()
	store := newAffiliationMemoryStore()
	mailer := &recordingMailer{err: errors.New("smtp down")}
	users := map[string]identity.User{
		"user-1": {ID: "user-1", Email: "founder@example.com"},
	}
	idp := &identitytest.Store{
		GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
			return users[userID], nil
		},
		GetOrganizationBySlugFunc: func(_ context.Context, _ string) (*identity.Org, error) {
			return nil, identity.ErrNotFound
		},
		CreateOrganizationAsAdminFunc: func(_ context.Context, name string) (identity.Org, error) {
			return identity.Org{ID: "team-1", Slug: "new-org", Name: name}, nil
		},
		AddOrganizationUserByIDAsAdminFunc: func(_ context.Context, orgSlug, userID string, _ []string, isOrgAdmin bool) (identity.Membership, error) {
			return identity.Membership{ID: "mem-1", UserID: userID, IsOrgAdmin: isOrgAdmin}, nil
		},
		SetUserRolesFunc: func(_ context.Context, target identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
			userID := target.ID
			user := users[userID]
			user.RoleSlugs = append([]string(nil), roleSlugs...)
			user.IsOrgAdmin = isOrgAdmin
			users[userID] = user
			return user, nil
		},
	}
	aff := NewAffiliation(idp, store, mailer, fixedNow, nil)
	saved, err := store.InsertOrganizationCreationRequest(ctx, OrganizationCreationRequest{
		RequesterUserID: "user-1",
		RequesterEmail:  "founder@example.com",
		ProposedName:    "New Org",
		ProposedSlug:    "new-org",
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	updated, _, err := aff.ApproveOrganizationCreationRequest(ctx, saved.ID, identity.User{ID: "admin-1"})
	if err != nil {
		t.Fatalf("approve should succeed despite mail failure: %v", err)
	}
	if updated.Status != AffiliationStatusApproved {
		t.Fatalf("updated=%+v", updated)
	}
}

func TestRejectOrganizationCreationRequestAndResubmit(t *testing.T) {
	ctx := context.Background()

	store := newAffiliationMemoryStore()
	mailer := &recordingMailer{}
	aff := NewAffiliation(&identitytest.Store{}, store, mailer, fixedNow, []string{"platform@example.com"})
	user := identity.User{ID: "user-1", Email: "founder@example.com"}

	saved, err := aff.SubmitOrganizationCreationRequest(ctx, user, "New Org")
	if err != nil {
		t.Fatalf("submit: %v", err)
	}

	rejected, err := aff.RejectOrganizationCreationRequest(ctx, saved.ID, identity.User{ID: "admin-1"}, "duplicate brand")
	if err != nil {
		t.Fatalf("reject: %v", err)
	}
	if rejected.Status != AffiliationStatusRejected || rejected.RejectReason != "duplicate brand" {
		t.Fatalf("rejected=%+v", rejected)
	}
	if rejected.DecidedByUserID != "admin-1" || rejected.DecidedAt.IsZero() {
		t.Fatalf("decision fields=%+v", rejected)
	}

	msgs := mailer.Messages()
	if len(msgs) != 2 {
		t.Fatalf("messages=%d, want submit+reject", len(msgs))
	}
	if msgs[1].Kind != MailKindOrgCreationRejected || msgs[1].To[0] != "founder@example.com" {
		t.Fatalf("reject mail=%+v", msgs[1])
	}

	pending, err := aff.HasPendingAffiliationIntent(ctx, user.ID)
	if err != nil || pending {
		t.Fatalf("pending after reject=%v err=%v", pending, err)
	}

	resubmitted, err := aff.SubmitOrganizationCreationRequest(ctx, user, "Fresh Org")
	if err != nil {
		t.Fatalf("resubmit: %v", err)
	}
	if resubmitted.Status != AffiliationStatusPending || resubmitted.ProposedSlug != "fresh-org" {
		t.Fatalf("resubmitted=%+v", resubmitted)
	}
}

func TestRejectOrganizationCreationRequestInvariants(t *testing.T) {
	ctx := context.Background()
	decidedBy := identity.User{ID: "admin-1"}

	t.Run("not found", func(t *testing.T) {
		aff := NewAffiliation(&identitytest.Store{}, newAffiliationMemoryStore(), &recordingMailer{}, fixedNow, nil)
		_, err := aff.RejectOrganizationCreationRequest(ctx, primitive.NewObjectID(), decidedBy, "")
		if !errors.Is(err, ErrAffiliationNotFound) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("not pending", func(t *testing.T) {
		store := newAffiliationMemoryStore()
		aff := NewAffiliation(&identitytest.Store{}, store, &recordingMailer{}, fixedNow, nil)
		saved, err := store.InsertOrganizationCreationRequest(ctx, OrganizationCreationRequest{
			RequesterUserID: "user-1",
			RequesterEmail:  "u@example.com",
			ProposedName:    "New Org",
			ProposedSlug:    "new-org",
		})
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
		saved.Status = AffiliationStatusApproved
		if _, err := store.UpdateOrganizationCreationRequest(ctx, saved); err != nil {
			t.Fatalf("update: %v", err)
		}
		_, err = aff.RejectOrganizationCreationRequest(ctx, saved.ID, decidedBy, "late")
		if !errors.Is(err, ErrAffiliationNotPending) {
			t.Fatalf("err=%v", err)
		}
	})
}

func TestRejectOrganizationCreationRequestMailFailureDoesNotFailCommand(t *testing.T) {
	ctx := context.Background()
	store := newAffiliationMemoryStore()
	mailer := &recordingMailer{err: errors.New("smtp down")}
	aff := NewAffiliation(&identitytest.Store{}, store, mailer, fixedNow, nil)
	saved, err := store.InsertOrganizationCreationRequest(ctx, OrganizationCreationRequest{
		RequesterUserID: "user-1",
		RequesterEmail:  "founder@example.com",
		ProposedName:    "New Org",
		ProposedSlug:    "new-org",
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	updated, err := aff.RejectOrganizationCreationRequest(ctx, saved.ID, identity.User{ID: "admin-1"}, "nope")
	if err != nil {
		t.Fatalf("reject should succeed despite mail failure: %v", err)
	}
	if updated.Status != AffiliationStatusRejected {
		t.Fatalf("updated=%+v", updated)
	}
}

func TestListPendingOrganizationCreationRequestsFiltersNonPending(t *testing.T) {
	ctx := context.Background()
	store := newAffiliationMemoryStore()
	aff := NewAffiliation(&identitytest.Store{}, store, &recordingMailer{}, fixedNow, nil)

	pendingReq, err := store.InsertOrganizationCreationRequest(ctx, OrganizationCreationRequest{
		RequesterUserID: "user-1",
		RequesterEmail:  "a@example.com",
		ProposedName:    "Pending Org",
		ProposedSlug:    "pending-org",
	})
	if err != nil {
		t.Fatalf("seed pending: %v", err)
	}
	rejected, err := store.InsertOrganizationCreationRequest(ctx, OrganizationCreationRequest{
		RequesterUserID: "user-2",
		RequesterEmail:  "b@example.com",
		ProposedName:    "Rejected Org",
		ProposedSlug:    "rejected-org",
	})
	if err != nil {
		t.Fatalf("seed rejected: %v", err)
	}
	rejected.Status = AffiliationStatusRejected
	if _, err := store.UpdateOrganizationCreationRequest(ctx, rejected); err != nil {
		t.Fatalf("mark rejected: %v", err)
	}

	listed, err := aff.ListPendingOrganizationCreationRequests(ctx)
	if err != nil || len(listed) != 1 || listed[0].ID != pendingReq.ID {
		t.Fatalf("listed=%v err=%v", listed, err)
	}
}

func TestAffiliationRequestableJoinRoles(t *testing.T) {
	aff := NewAffiliation(&identitytest.Store{}, newAffiliationMemoryStore(), &recordingMailer{}, fixedNow, nil)
	org := identity.Org{
		Slug: "acme",
		Name: "Acme",
		Roles: []identity.Role{
			{Slug: "viewer", Name: "Viewer"},
			{Slug: "org-admin", Name: "Org Admin"},
			{Slug: "org_admin", Name: "Org Admin Underscore"},
			{Slug: "editor", Name: "Editor"},
		},
	}
	got := aff.RequestableJoinRoles(org)
	if len(got) != 2 {
		t.Fatalf("RequestableJoinRoles len=%d, want 2; got=%+v", len(got), got)
	}
	if got[0].Slug != "viewer" || got[1].Slug != "editor" {
		t.Fatalf("RequestableJoinRoles=%+v, want viewer then editor", got)
	}
}

func TestSubmitJoinRequestHappyPath(t *testing.T) {
	ctx := context.Background()
	store := newAffiliationMemoryStore()
	mailer := &recordingMailer{}
	idp := joinRequestTestIdentity(nil)
	aff := NewAffiliation(idp, store, mailer, fixedNow, nil)

	user := identity.User{ID: "user-1", Email: "joiner@example.com"}
	saved, err := aff.SubmitJoinRequest(ctx, user, "acme", []string{" viewer ", "editor", "viewer"})
	if err != nil {
		t.Fatalf("SubmitJoinRequest: %v", err)
	}
	if saved.ID.IsZero() || saved.Status != AffiliationStatusPending {
		t.Fatalf("saved=%+v", saved)
	}
	if saved.OrgSlug != "acme" || saved.RequesterUserID != "user-1" || saved.RequesterEmail != "joiner@example.com" {
		t.Fatalf("saved fields=%+v", saved)
	}
	if len(saved.RoleSlugs) != 2 || saved.RoleSlugs[0] != "viewer" || saved.RoleSlugs[1] != "editor" {
		t.Fatalf("roleSlugs=%v", saved.RoleSlugs)
	}

	msgs := mailer.Messages()
	if len(msgs) != 1 || msgs[0].Kind != MailKindJoinSubmitted {
		t.Fatalf("messages=%+v", msgs)
	}
	if len(msgs[0].To) != 1 || msgs[0].To[0] != "owner@example.com" {
		t.Fatalf("to=%v", msgs[0].To)
	}

	pending, err := aff.ListPendingJoinRequests(ctx, "acme")
	if err != nil || len(pending) != 1 || pending[0].ID != saved.ID {
		t.Fatalf("pending=%v err=%v", pending, err)
	}
}

func TestSubmitJoinRequestInvariants(t *testing.T) {
	ctx := context.Background()

	t.Run("already affiliated", func(t *testing.T) {
		aff := NewAffiliation(joinRequestTestIdentity(nil), newAffiliationMemoryStore(), &recordingMailer{}, fixedNow, nil)
		_, err := aff.SubmitJoinRequest(ctx, identity.User{ID: "u", OrgSlug: "other"}, "acme", []string{"viewer"})
		if !errors.Is(err, ErrAffiliationAlreadyAffiliated) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("pending join exists", func(t *testing.T) {
		store := newAffiliationMemoryStore()
		aff := NewAffiliation(joinRequestTestIdentity(nil), store, &recordingMailer{}, fixedNow, nil)
		user := identity.User{ID: "u", Email: "u@example.com"}
		if _, err := aff.SubmitJoinRequest(ctx, user, "acme", []string{"viewer"}); err != nil {
			t.Fatalf("first: %v", err)
		}
		_, err := aff.SubmitJoinRequest(ctx, user, "acme", []string{"editor"})
		if !errors.Is(err, ErrAffiliationPendingExists) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("pending create exists", func(t *testing.T) {
		store := newAffiliationMemoryStore()
		aff := NewAffiliation(joinRequestTestIdentity(nil), store, &recordingMailer{}, fixedNow, nil)
		if _, err := store.InsertOrganizationCreationRequest(ctx, OrganizationCreationRequest{
			RequesterUserID: "u",
			RequesterEmail:  "u@example.com",
			ProposedName:    "New Org",
			ProposedSlug:    "new-org",
		}); err != nil {
			t.Fatalf("seed create: %v", err)
		}
		_, err := aff.SubmitJoinRequest(ctx, identity.User{ID: "u", Email: "u@example.com"}, "acme", []string{"viewer"})
		if !errors.Is(err, ErrAffiliationPendingExists) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("org missing", func(t *testing.T) {
		aff := NewAffiliation(joinRequestTestIdentity(nil), newAffiliationMemoryStore(), &recordingMailer{}, fixedNow, nil)
		_, err := aff.SubmitJoinRequest(ctx, identity.User{ID: "u", Email: "u@example.com"}, "missing", []string{"viewer"})
		if !errors.Is(err, ErrAffiliationNotFound) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("empty org slug", func(t *testing.T) {
		aff := NewAffiliation(joinRequestTestIdentity(nil), newAffiliationMemoryStore(), &recordingMailer{}, fixedNow, nil)
		_, err := aff.SubmitJoinRequest(ctx, identity.User{ID: "u"}, "  ", []string{"viewer"})
		if !errors.Is(err, ErrAffiliationNotFound) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("zero roles", func(t *testing.T) {
		aff := NewAffiliation(joinRequestTestIdentity(nil), newAffiliationMemoryStore(), &recordingMailer{}, fixedNow, nil)
		_, err := aff.SubmitJoinRequest(ctx, identity.User{ID: "u", Email: "u@example.com"}, "acme", nil)
		if !errors.Is(err, ErrAffiliationInvalidRoles) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("unknown role", func(t *testing.T) {
		aff := NewAffiliation(joinRequestTestIdentity(nil), newAffiliationMemoryStore(), &recordingMailer{}, fixedNow, nil)
		_, err := aff.SubmitJoinRequest(ctx, identity.User{ID: "u", Email: "u@example.com"}, "acme", []string{"ghost"})
		if !errors.Is(err, ErrAffiliationInvalidRoles) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("org-admin rejected", func(t *testing.T) {
		aff := NewAffiliation(joinRequestTestIdentity(nil), newAffiliationMemoryStore(), &recordingMailer{}, fixedNow, nil)
		_, err := aff.SubmitJoinRequest(ctx, identity.User{ID: "u", Email: "u@example.com"}, "acme", []string{"org-admin"})
		if !errors.Is(err, ErrAffiliationInvalidRoles) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("org_admin rejected", func(t *testing.T) {
		aff := NewAffiliation(joinRequestTestIdentity(nil), newAffiliationMemoryStore(), &recordingMailer{}, fixedNow, nil)
		_, err := aff.SubmitJoinRequest(ctx, identity.User{ID: "u", Email: "u@example.com"}, "acme", []string{"org_admin"})
		if !errors.Is(err, ErrAffiliationInvalidRoles) {
			t.Fatalf("err=%v", err)
		}
	})
}

func TestSubmitJoinRequestMailFailureDoesNotFailCommand(t *testing.T) {
	ctx := context.Background()
	mailer := &recordingMailer{err: errors.New("smtp down")}
	aff := NewAffiliation(joinRequestTestIdentity(nil), newAffiliationMemoryStore(), mailer, fixedNow, nil)
	saved, err := aff.SubmitJoinRequest(ctx, identity.User{ID: "u", Email: "u@example.com"}, "acme", []string{"viewer"})
	if err != nil {
		t.Fatalf("submit should succeed despite mail failure: %v", err)
	}
	if saved.Status != AffiliationStatusPending {
		t.Fatalf("saved=%+v", saved)
	}
	if len(mailer.Messages()) != 1 {
		t.Fatalf("expected mail attempt recorded")
	}
}

func TestApproveJoinRequestHappyPath(t *testing.T) {
	ctx := context.Background()
	store := newAffiliationMemoryStore()
	mailer := &recordingMailer{}

	var addedSlug, addedUserID string
	var addedRoles []string
	var addedAsAdmin bool
	var updatedRoles []string
	updatedAdmin := true
	users := map[string]identity.User{
		"user-1": {ID: "user-1", Email: "joiner@example.com", RoleSlugs: []string{"stale"}},
	}
	idp := joinRequestTestIdentity(users)
	idp.AddOrganizationUserByIDAsAdminFunc = func(_ context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
		addedSlug, addedUserID, addedAsAdmin = orgSlug, userID, isOrgAdmin
		addedRoles = append([]string(nil), roleSlugs...)
		return identity.Membership{ID: "mem-1", UserID: userID, RoleSlugs: roleSlugs, IsOrgAdmin: isOrgAdmin, Confirmed: true}, nil
	}
	idp.SetUserRolesFunc = func(_ context.Context, target identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
		userID := target.ID
		updatedRoles, updatedAdmin = append([]string(nil), roleSlugs...), isOrgAdmin
		user := users[userID]
		user.RoleSlugs = append([]string(nil), roleSlugs...)
		user.IsOrgAdmin = isOrgAdmin
		users[userID] = user
		return user, nil
	}
	aff := NewAffiliation(idp, store, mailer, fixedNow, nil)

	saved, err := store.InsertJoinRequest(ctx, JoinRequest{
		RequesterUserID: "user-1",
		RequesterEmail:  "joiner@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"viewer", "editor"},
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	decidedBy := identity.User{ID: "admin-1", Email: "owner@example.com", OrgSlug: "acme"}
	updated, err := aff.ApproveJoinRequest(ctx, saved.ID, decidedBy)
	if err != nil {
		t.Fatalf("ApproveJoinRequest: %v", err)
	}
	if updated.Status != AffiliationStatusApproved || updated.DecidedByUserID != "admin-1" {
		t.Fatalf("updated=%+v", updated)
	}
	if updated.DecidedAt.IsZero() {
		t.Fatal("expected DecidedAt")
	}
	if addedSlug != "acme" || addedUserID != "user-1" || addedAsAdmin {
		t.Fatalf("add membership slug=%q user=%q admin=%v", addedSlug, addedUserID, addedAsAdmin)
	}
	if len(addedRoles) != 2 || addedRoles[0] != "viewer" || addedRoles[1] != "editor" {
		t.Fatalf("addedRoles=%v", addedRoles)
	}
	if len(updatedRoles) != 2 || updatedRoles[0] != "viewer" || updatedRoles[1] != "editor" || updatedAdmin {
		t.Fatalf("roles=%v admin=%v", updatedRoles, updatedAdmin)
	}

	msgs := mailer.Messages()
	if len(msgs) != 1 || msgs[0].Kind != MailKindJoinApproved {
		t.Fatalf("messages=%+v", msgs)
	}
	if len(msgs[0].To) != 1 || msgs[0].To[0] != "joiner@example.com" {
		t.Fatalf("to=%v", msgs[0].To)
	}

	pending, err := aff.ListPendingJoinRequests(ctx, "acme")
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending after approve=%v err=%v", pending, err)
	}
}

func TestApproveJoinRequestInvariants(t *testing.T) {
	ctx := context.Background()
	decidedBy := identity.User{ID: "admin-1", OrgSlug: "acme"}

	t.Run("not found", func(t *testing.T) {
		aff := NewAffiliation(joinRequestTestIdentity(nil), newAffiliationMemoryStore(), &recordingMailer{}, fixedNow, nil)
		_, err := aff.ApproveJoinRequest(ctx, primitive.NewObjectID(), decidedBy)
		if !errors.Is(err, ErrAffiliationNotFound) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("not pending", func(t *testing.T) {
		store := newAffiliationMemoryStore()
		aff := NewAffiliation(joinRequestTestIdentity(nil), store, &recordingMailer{}, fixedNow, nil)
		saved, err := store.InsertJoinRequest(ctx, JoinRequest{
			RequesterUserID: "user-1",
			RequesterEmail:  "u@example.com",
			OrgSlug:         "acme",
			RoleSlugs:       []string{"viewer"},
		})
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
		saved.Status = AffiliationStatusRejected
		if _, err := store.UpdateJoinRequest(ctx, saved); err != nil {
			t.Fatalf("update: %v", err)
		}
		_, err = aff.ApproveJoinRequest(ctx, saved.ID, decidedBy)
		if !errors.Is(err, ErrAffiliationNotPending) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("decider org mismatch", func(t *testing.T) {
		store := newAffiliationMemoryStore()
		aff := NewAffiliation(joinRequestTestIdentity(nil), store, &recordingMailer{}, fixedNow, nil)
		saved, err := store.InsertJoinRequest(ctx, JoinRequest{
			RequesterUserID: "user-1",
			RequesterEmail:  "u@example.com",
			OrgSlug:         "acme",
			RoleSlugs:       []string{"viewer"},
		})
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
		_, err = aff.ApproveJoinRequest(ctx, saved.ID, identity.User{ID: "admin-1", OrgSlug: "other"})
		if !errors.Is(err, ErrAffiliationNotFound) {
			t.Fatalf("err=%v", err)
		}
		loaded, err := store.LoadJoinRequestByID(ctx, saved.ID)
		if err != nil || loaded == nil || loaded.Status != AffiliationStatusPending {
			t.Fatalf("loaded=%+v err=%v", loaded, err)
		}
	})

	t.Run("requester now affiliated leaves pending", func(t *testing.T) {
		store := newAffiliationMemoryStore()
		users := map[string]identity.User{
			"user-1": {ID: "user-1", Email: "u@example.com", OrgSlug: "other"},
		}
		aff := NewAffiliation(joinRequestTestIdentity(users), store, &recordingMailer{}, fixedNow, nil)
		saved, err := store.InsertJoinRequest(ctx, JoinRequest{
			RequesterUserID: "user-1",
			RequesterEmail:  "u@example.com",
			OrgSlug:         "acme",
			RoleSlugs:       []string{"viewer"},
		})
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
		_, err = aff.ApproveJoinRequest(ctx, saved.ID, decidedBy)
		if !errors.Is(err, ErrAffiliationAlreadyAffiliated) {
			t.Fatalf("err=%v", err)
		}
		loaded, err := store.LoadJoinRequestByID(ctx, saved.ID)
		if err != nil || loaded == nil || loaded.Status != AffiliationStatusPending {
			t.Fatalf("loaded=%+v err=%v", loaded, err)
		}
	})

	t.Run("roles revalidated on approve", func(t *testing.T) {
		store := newAffiliationMemoryStore()
		users := map[string]identity.User{
			"user-1": {ID: "user-1", Email: "u@example.com"},
		}
		idp := joinRequestTestIdentity(users)
		idp.GetOrganizationBySlugFunc = func(_ context.Context, slug string) (*identity.Org, error) {
			if slug != "acme" {
				return nil, identity.ErrNotFound
			}
			// Role catalog no longer includes "viewer".
			return &identity.Org{
				ID:   "team-1",
				Slug: "acme",
				Name: "Acme",
				Roles: []identity.Role{
					{Slug: "editor", Name: "Editor"},
				},
			}, nil
		}
		aff := NewAffiliation(idp, store, &recordingMailer{}, fixedNow, nil)
		saved, err := store.InsertJoinRequest(ctx, JoinRequest{
			RequesterUserID: "user-1",
			RequesterEmail:  "u@example.com",
			OrgSlug:         "acme",
			RoleSlugs:       []string{"viewer"},
		})
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
		_, err = aff.ApproveJoinRequest(ctx, saved.ID, decidedBy)
		if !errors.Is(err, ErrAffiliationInvalidRoles) {
			t.Fatalf("err=%v", err)
		}
		loaded, err := store.LoadJoinRequestByID(ctx, saved.ID)
		if err != nil || loaded == nil || loaded.Status != AffiliationStatusPending {
			t.Fatalf("loaded=%+v err=%v", loaded, err)
		}
	})
}

func TestApproveJoinRequestMailFailureDoesNotFailCommand(t *testing.T) {
	ctx := context.Background()
	store := newAffiliationMemoryStore()
	mailer := &recordingMailer{err: errors.New("smtp down")}
	users := map[string]identity.User{
		"user-1": {ID: "user-1", Email: "joiner@example.com"},
	}
	idp := joinRequestTestIdentity(users)
	idp.AddOrganizationUserByIDAsAdminFunc = func(_ context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
		return identity.Membership{ID: "mem-1", UserID: userID, RoleSlugs: roleSlugs, IsOrgAdmin: isOrgAdmin}, nil
	}
	idp.SetUserRolesFunc = func(_ context.Context, target identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
		userID := target.ID
		user := users[userID]
		user.RoleSlugs = append([]string(nil), roleSlugs...)
		user.IsOrgAdmin = isOrgAdmin
		users[userID] = user
		return user, nil
	}
	aff := NewAffiliation(idp, store, mailer, fixedNow, nil)
	saved, err := store.InsertJoinRequest(ctx, JoinRequest{
		RequesterUserID: "user-1",
		RequesterEmail:  "joiner@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"viewer"},
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	updated, err := aff.ApproveJoinRequest(ctx, saved.ID, identity.User{ID: "admin-1", OrgSlug: "acme"})
	if err != nil {
		t.Fatalf("approve should succeed despite mail failure: %v", err)
	}
	if updated.Status != AffiliationStatusApproved {
		t.Fatalf("updated=%+v", updated)
	}
}

func TestRejectJoinRequestAndResubmit(t *testing.T) {
	ctx := context.Background()
	store := newAffiliationMemoryStore()
	mailer := &recordingMailer{}
	aff := NewAffiliation(joinRequestTestIdentity(nil), store, mailer, fixedNow, nil)
	user := identity.User{ID: "user-1", Email: "joiner@example.com"}

	saved, err := aff.SubmitJoinRequest(ctx, user, "acme", []string{"viewer"})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}

	rejected, err := aff.RejectJoinRequest(ctx, saved.ID, identity.User{ID: "admin-1", OrgSlug: "acme"}, "not a fit")
	if err != nil {
		t.Fatalf("reject: %v", err)
	}
	if rejected.Status != AffiliationStatusRejected || rejected.RejectReason != "not a fit" {
		t.Fatalf("rejected=%+v", rejected)
	}
	if rejected.DecidedByUserID != "admin-1" || rejected.DecidedAt.IsZero() {
		t.Fatalf("decision fields=%+v", rejected)
	}

	msgs := mailer.Messages()
	if len(msgs) != 2 {
		t.Fatalf("messages=%d, want submit+reject", len(msgs))
	}
	if msgs[1].Kind != MailKindJoinRejected || msgs[1].To[0] != "joiner@example.com" {
		t.Fatalf("reject mail=%+v", msgs[1])
	}

	pending, err := aff.HasPendingAffiliationIntent(ctx, user.ID)
	if err != nil || pending {
		t.Fatalf("pending after reject=%v err=%v", pending, err)
	}

	resubmitted, err := aff.SubmitJoinRequest(ctx, user, "acme", []string{"editor"})
	if err != nil {
		t.Fatalf("resubmit: %v", err)
	}
	if resubmitted.Status != AffiliationStatusPending || len(resubmitted.RoleSlugs) != 1 || resubmitted.RoleSlugs[0] != "editor" {
		t.Fatalf("resubmitted=%+v", resubmitted)
	}
}

func TestRejectJoinRequestInvariants(t *testing.T) {
	ctx := context.Background()
	decidedBy := identity.User{ID: "admin-1", OrgSlug: "acme"}

	t.Run("not found", func(t *testing.T) {
		aff := NewAffiliation(joinRequestTestIdentity(nil), newAffiliationMemoryStore(), &recordingMailer{}, fixedNow, nil)
		_, err := aff.RejectJoinRequest(ctx, primitive.NewObjectID(), decidedBy, "")
		if !errors.Is(err, ErrAffiliationNotFound) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("not pending", func(t *testing.T) {
		store := newAffiliationMemoryStore()
		aff := NewAffiliation(joinRequestTestIdentity(nil), store, &recordingMailer{}, fixedNow, nil)
		saved, err := store.InsertJoinRequest(ctx, JoinRequest{
			RequesterUserID: "user-1",
			RequesterEmail:  "u@example.com",
			OrgSlug:         "acme",
			RoleSlugs:       []string{"viewer"},
		})
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
		saved.Status = AffiliationStatusApproved
		if _, err := store.UpdateJoinRequest(ctx, saved); err != nil {
			t.Fatalf("update: %v", err)
		}
		_, err = aff.RejectJoinRequest(ctx, saved.ID, decidedBy, "late")
		if !errors.Is(err, ErrAffiliationNotPending) {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("decider org mismatch", func(t *testing.T) {
		store := newAffiliationMemoryStore()
		aff := NewAffiliation(joinRequestTestIdentity(nil), store, &recordingMailer{}, fixedNow, nil)
		saved, err := store.InsertJoinRequest(ctx, JoinRequest{
			RequesterUserID: "user-1",
			RequesterEmail:  "u@example.com",
			OrgSlug:         "acme",
			RoleSlugs:       []string{"viewer"},
		})
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
		_, err = aff.RejectJoinRequest(ctx, saved.ID, identity.User{ID: "admin-1", OrgSlug: "other"}, "nope")
		if !errors.Is(err, ErrAffiliationNotFound) {
			t.Fatalf("err=%v", err)
		}
	})
}

func TestRejectJoinRequestMailFailureDoesNotFailCommand(t *testing.T) {
	ctx := context.Background()
	store := newAffiliationMemoryStore()
	mailer := &recordingMailer{err: errors.New("smtp down")}
	aff := NewAffiliation(joinRequestTestIdentity(nil), store, mailer, fixedNow, nil)
	saved, err := store.InsertJoinRequest(ctx, JoinRequest{
		RequesterUserID: "user-1",
		RequesterEmail:  "joiner@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"viewer"},
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	updated, err := aff.RejectJoinRequest(ctx, saved.ID, identity.User{ID: "admin-1", OrgSlug: "acme"}, "nope")
	if err != nil {
		t.Fatalf("reject should succeed despite mail failure: %v", err)
	}
	if updated.Status != AffiliationStatusRejected {
		t.Fatalf("updated=%+v", updated)
	}
}

func TestListPendingJoinRequestsFiltersNonPending(t *testing.T) {
	ctx := context.Background()
	store := newAffiliationMemoryStore()
	aff := NewAffiliation(joinRequestTestIdentity(nil), store, &recordingMailer{}, fixedNow, nil)

	pendingReq, err := store.InsertJoinRequest(ctx, JoinRequest{
		RequesterUserID: "user-1",
		RequesterEmail:  "a@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"viewer"},
	})
	if err != nil {
		t.Fatalf("seed pending: %v", err)
	}
	rejected, err := store.InsertJoinRequest(ctx, JoinRequest{
		RequesterUserID: "user-2",
		RequesterEmail:  "b@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"editor"},
	})
	if err != nil {
		t.Fatalf("seed rejected: %v", err)
	}
	rejected.Status = AffiliationStatusRejected
	if _, err := store.UpdateJoinRequest(ctx, rejected); err != nil {
		t.Fatalf("mark rejected: %v", err)
	}
	if _, err := store.InsertJoinRequest(ctx, JoinRequest{
		RequesterUserID: "user-3",
		RequesterEmail:  "c@example.com",
		OrgSlug:         "other",
		RoleSlugs:       []string{"viewer"},
	}); err != nil {
		t.Fatalf("seed other org: %v", err)
	}

	listed, err := aff.ListPendingJoinRequests(ctx, "acme")
	if err != nil || len(listed) != 1 || listed[0].ID != pendingReq.ID {
		t.Fatalf("listed=%v err=%v", listed, err)
	}
}

func joinRequestTestIdentity(users map[string]identity.User) *identitytest.Store {
	if users == nil {
		users = map[string]identity.User{}
	}
	return &identitytest.Store{
		GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
			user, ok := users[userID]
			if !ok {
				return identity.User{}, identity.ErrNotFound
			}
			return user, nil
		},
		GetOrganizationBySlugFunc: func(_ context.Context, slug string) (*identity.Org, error) {
			if slug != "acme" {
				return nil, identity.ErrNotFound
			}
			return &identity.Org{
				ID:   "team-1",
				Slug: "acme",
				Name: "Acme",
				Roles: []identity.Role{
					{Slug: "viewer", Name: "Viewer"},
					{Slug: "editor", Name: "Editor"},
					{Slug: "org-admin", Name: "Org Admin"},
				},
			}, nil
		},
		ListOrganizationUsersFunc: func(_ context.Context, orgSlug string) ([]identity.User, error) {
			if orgSlug != "acme" {
				return nil, nil
			}
			return []identity.User{
				{ID: "admin-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true},
				{ID: "member-1", Email: "member@example.com", OrgSlug: "acme", IsOrgAdmin: false},
			}, nil
		},
	}
}

func fixedNow() time.Time {
	return time.Date(2026, 9, 24, 12, 0, 0, 0, time.UTC)
}

func TestAffiliationLeaveOrganizationNotAffiliated(t *testing.T) {
	aff := NewAffiliation(&identitytest.Store{}, newAffiliationMemoryStore(), &recordingMailer{}, fixedNow, nil)
	err := aff.LeaveOrganization(context.Background(), "session", identity.User{ID: "user-1"})
	if !errors.Is(err, ErrAffiliationNotAffiliated) {
		t.Fatalf("LeaveOrganization error = %v, want %v", err, ErrAffiliationNotAffiliated)
	}
}

func TestAffiliationLeaveOrganizationMemberAllowed(t *testing.T) {
	ctx := context.Background()
	mailer := &recordingMailer{}
	var deleted struct {
		sessionSecret string
		orgSlug       string
		membershipID  string
	}
	var updatedRoles []string
	updatedAdmin := true
	var updatedUserID string
	usersByID := map[string]identity.User{
		"member-1": {
			ID:           "member-1",
			Email:        "member@example.com",
			OrgSlug:      "acme",
			MembershipID: "mem-member",
			RoleSlugs:    []string{"viewer"},
			IsOrgAdmin:   false,
		},
	}
	idp := &identitytest.Store{
		GetCurrentUserFunc: func(_ context.Context, sessionSecret string) (identity.User, error) {
			if sessionSecret != "session-member" {
				return identity.User{}, identity.ErrUnauthorized
			}
			return usersByID["member-1"], nil
		},
		ListOrganizationUsersFunc: func(_ context.Context, orgSlug string) ([]identity.User, error) {
			if orgSlug != "acme" {
				return nil, nil
			}
			return []identity.User{
				{ID: "admin-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true},
				{ID: "member-1", Email: "member@example.com", OrgSlug: "acme", IsOrgAdmin: false},
			}, nil
		},
		GetOrganizationBySlugFunc: func(_ context.Context, slug string) (*identity.Org, error) {
			if slug != "acme" {
				return nil, identity.ErrNotFound
			}
			return &identity.Org{Slug: "acme", Name: "Acme Org"}, nil
		},
		DeleteOrganizationMembershipFunc: func(_ context.Context, sessionSecret, orgSlug, membershipID string) error {
			deleted.sessionSecret = sessionSecret
			deleted.orgSlug = orgSlug
			deleted.membershipID = membershipID
			u := usersByID["member-1"]
			u.OrgSlug = ""
			u.MembershipID = ""
			usersByID["member-1"] = u
			return nil
		},
		GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
			user, ok := usersByID[userID]
			if !ok {
				return identity.User{}, identity.ErrNotFound
			}
			return user, nil
		},
		SetUserRolesFunc: func(_ context.Context, target identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
			userID := target.ID
			updatedUserID = userID
			updatedRoles, updatedAdmin = append([]string(nil), roleSlugs...), isOrgAdmin
			user := usersByID[userID]
			user.RoleSlugs = append([]string(nil), roleSlugs...)
			user.IsOrgAdmin = isOrgAdmin
			usersByID[userID] = user
			return user, nil
		},
	}
	aff := NewAffiliation(idp, newAffiliationMemoryStore(), mailer, fixedNow, nil)

	err := aff.LeaveOrganization(ctx, "session-member", identity.User{
		ID:      "member-1",
		OrgSlug: "acme",
	})
	if err != nil {
		t.Fatalf("LeaveOrganization: %v", err)
	}
	if deleted.sessionSecret != "session-member" || deleted.orgSlug != "acme" || deleted.membershipID != "mem-member" {
		t.Fatalf("delete params = %#v", deleted)
	}
	if updatedUserID != "member-1" {
		t.Fatalf("updated user id = %q", updatedUserID)
	}
	if len(updatedRoles) != 0 || updatedAdmin {
		t.Fatalf("roles = %#v admin = %v, want none", updatedRoles, updatedAdmin)
	}
	msgs := mailer.Messages()
	if len(msgs) != 1 {
		t.Fatalf("expected leave notify mail, got %#v", msgs)
	}
	if msgs[0].Kind != MailKindMemberLeft {
		t.Fatalf("kind = %q", msgs[0].Kind)
	}
	if len(msgs[0].To) != 1 || msgs[0].To[0] != "owner@example.com" {
		t.Fatalf("to = %#v", msgs[0].To)
	}
	if !strings.Contains(msgs[0].Subject, "Acme Org") {
		t.Fatalf("subject = %q", msgs[0].Subject)
	}
}

func TestAffiliationRemoveOrganizationMemberDeletesMembershipAndClearsLabels(t *testing.T) {
	ctx := context.Background()
	var deleted struct {
		sessionSecret string
		orgSlug       string
		membershipID  string
	}
	var updatedRoles []string
	updatedAdmin := true
	var updatedUserID string
	usersByID := map[string]identity.User{
		"member-2": {
			ID:        "member-2",
			Email:     "member2@example.com",
			RoleSlugs: []string{"viewer"}, IsOrgAdmin: true,
		},
	}
	identity := &identitytest.Store{
		DeleteOrganizationMembershipFunc: func(_ context.Context, sessionSecret, orgSlug, membershipID string) error {
			deleted.sessionSecret = sessionSecret
			deleted.orgSlug = orgSlug
			deleted.membershipID = membershipID
			return nil
		},
		GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
			user, ok := usersByID[userID]
			if !ok {
				return identity.User{}, identity.ErrNotFound
			}
			return user, nil
		},
		SetUserRolesFunc: func(_ context.Context, target identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
			userID := target.ID
			updatedUserID = userID
			updatedRoles, updatedAdmin = append([]string(nil), roleSlugs...), isOrgAdmin
			user := usersByID[userID]
			user.RoleSlugs = append([]string(nil), roleSlugs...)
			user.IsOrgAdmin = isOrgAdmin
			usersByID[userID] = user
			return user, nil
		},
	}
	aff := NewAffiliation(identity, newAffiliationMemoryStore(), &recordingMailer{}, fixedNow, nil)

	err := aff.RemoveOrganizationMember(ctx, "session-admin", "acme", "mem-member-2", "member-2")
	if err != nil {
		t.Fatalf("RemoveOrganizationMember: %v", err)
	}
	if deleted.sessionSecret != "session-admin" || deleted.orgSlug != "acme" || deleted.membershipID != "mem-member-2" {
		t.Fatalf("delete params = %#v", deleted)
	}
	if updatedUserID != "member-2" {
		t.Fatalf("updated user id = %q", updatedUserID)
	}
	if len(updatedRoles) != 0 || updatedAdmin {
		t.Fatalf("roles = %#v admin = %v, want none", updatedRoles, updatedAdmin)
	}
}

func TestAffiliationLeaveOrganizationOrgAdminWithPeerAllowed(t *testing.T) {
	ctx := context.Background()
	mailer := &recordingMailer{}
	var deletedMembershipID string
	usersByID := map[string]identity.User{
		"admin-1": {
			ID:           "admin-1",
			Email:        "owner@example.com",
			OrgSlug:      "acme",
			MembershipID: "mem-admin-1",
			IsOrgAdmin:   true,
		},
	}
	idp := &identitytest.Store{
		GetCurrentUserFunc: func(_ context.Context, _ string) (identity.User, error) {
			return usersByID["admin-1"], nil
		},
		ListOrganizationUsersFunc: func(_ context.Context, orgSlug string) ([]identity.User, error) {
			if orgSlug != "acme" {
				return nil, nil
			}
			return []identity.User{
				{ID: "admin-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true},
				{ID: "admin-2", Email: "co@example.com", OrgSlug: "acme", IsOrgAdmin: true},
			}, nil
		},
		GetOrganizationBySlugFunc: func(_ context.Context, slug string) (*identity.Org, error) {
			return &identity.Org{Slug: "acme", Name: "Acme Org"}, nil
		},
		DeleteOrganizationMembershipFunc: func(_ context.Context, _, _, membershipID string) error {
			deletedMembershipID = membershipID
			return nil
		},
		GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
			return usersByID[userID], nil
		},
		SetUserRolesFunc: func(_ context.Context, target identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
			userID := target.ID
			user := usersByID[userID]
			user.RoleSlugs = append([]string(nil), roleSlugs...)
			user.IsOrgAdmin = isOrgAdmin
			usersByID[userID] = user
			return user, nil
		},
	}
	aff := NewAffiliation(idp, newAffiliationMemoryStore(), mailer, fixedNow, nil)

	if err := aff.LeaveOrganization(ctx, "session", identity.User{ID: "admin-1", OrgSlug: "acme"}); err != nil {
		t.Fatalf("LeaveOrganization: %v", err)
	}
	if deletedMembershipID != "mem-admin-1" {
		t.Fatalf("membership id = %q", deletedMembershipID)
	}
	if got := usersByID["admin-1"]; len(got.RoleSlugs) != 0 || got.IsOrgAdmin {
		t.Fatalf("roles after leave = %#v", got)
	}
	msgs := mailer.Messages()
	if len(msgs) != 1 {
		t.Fatalf("expected leave notify to peer admin, got %#v", msgs)
	}
	if msgs[0].Kind != MailKindMemberLeft || len(msgs[0].To) != 1 || msgs[0].To[0] != "co@example.com" {
		t.Fatalf("leave mail = %#v", msgs[0])
	}
}

func TestAffiliationLeaveOrganizationSoleOrgAdminDenied(t *testing.T) {
	ctx := context.Background()
	var deleteCalled bool
	var labelsCalled bool
	idp := &identitytest.Store{
		GetCurrentUserFunc: func(_ context.Context, _ string) (identity.User, error) {
			return identity.User{
				ID:           "admin-1",
				OrgSlug:      "acme",
				MembershipID: "mem-admin-1",
				IsOrgAdmin:   true,
			}, nil
		},
		ListOrganizationUsersFunc: func(_ context.Context, _ string) ([]identity.User, error) {
			return []identity.User{
				{ID: "admin-1", OrgSlug: "acme", IsOrgAdmin: true},
				{ID: "member-1", OrgSlug: "acme", IsOrgAdmin: false},
			}, nil
		},
		DeleteOrganizationMembershipFunc: func(_ context.Context, _, _, _ string) error {
			deleteCalled = true
			return nil
		},
		SetUserRolesFunc: func(_ context.Context, _ identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
			labelsCalled = true
			return identity.User{RoleSlugs: roleSlugs, IsOrgAdmin: isOrgAdmin}, nil
		},
	}
	aff := NewAffiliation(idp, newAffiliationMemoryStore(), &recordingMailer{}, fixedNow, nil)

	err := aff.LeaveOrganization(ctx, "session", identity.User{ID: "admin-1", OrgSlug: "acme"})
	if !errors.Is(err, ErrAffiliationSoleOrgAdmin) {
		t.Fatalf("LeaveOrganization error = %v, want %v", err, ErrAffiliationSoleOrgAdmin)
	}
	if deleteCalled || labelsCalled {
		t.Fatalf("sole admin leave must not mutate: delete=%v roles=%v", deleteCalled, labelsCalled)
	}
}

func TestAffiliationLeaveOrganizationSessionUserMismatch(t *testing.T) {
	idp := &identitytest.Store{
		GetCurrentUserFunc: func(_ context.Context, _ string) (identity.User, error) {
			return identity.User{ID: "other-user", OrgSlug: "acme", MembershipID: "mem-1"}, nil
		},
	}
	aff := NewAffiliation(idp, newAffiliationMemoryStore(), &recordingMailer{}, fixedNow, nil)
	err := aff.LeaveOrganization(context.Background(), "session", identity.User{ID: "user-1", OrgSlug: "acme"})
	if !errors.Is(err, identity.ErrUnauthorized) {
		t.Fatalf("LeaveOrganization error = %v, want %v", err, identity.ErrUnauthorized)
	}
}

func TestAffiliationLeaveOrganizationThenJoinAllowed(t *testing.T) {
	ctx := context.Background()
	store := newAffiliationMemoryStore()
	left := false
	idp := joinRequestTestIdentity(map[string]identity.User{
		"user-1": {ID: "user-1", Email: "member@example.com"},
	})
	idp.GetCurrentUserFunc = func(_ context.Context, _ string) (identity.User, error) {
		if left {
			return identity.User{ID: "user-1", Email: "member@example.com"}, nil
		}
		return identity.User{
			ID:           "user-1",
			Email:        "member@example.com",
			OrgSlug:      "acme",
			MembershipID: "mem-1",
			IsOrgAdmin:   false,
			RoleSlugs:    []string{"viewer"},
		}, nil
	}
	idp.DeleteOrganizationMembershipFunc = func(_ context.Context, _, _, _ string) error {
		left = true
		return nil
	}
	idp.SetUserRolesFunc = func(_ context.Context, target identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
		userID := target.ID
		return identity.User{ID: userID, RoleSlugs: roleSlugs, IsOrgAdmin: isOrgAdmin}, nil
	}
	idp.GetUserByIDFunc = func(_ context.Context, userID string) (identity.User, error) {
		if left {
			return identity.User{ID: userID, Email: "member@example.com"}, nil
		}
		return identity.User{
			ID:        userID,
			Email:     "member@example.com",
			OrgSlug:   "acme",
			RoleSlugs: []string{"viewer"},
		}, nil
	}
	aff := NewAffiliation(idp, store, &recordingMailer{}, fixedNow, nil)

	if err := aff.LeaveOrganization(ctx, "session", identity.User{ID: "user-1", OrgSlug: "acme"}); err != nil {
		t.Fatalf("LeaveOrganization: %v", err)
	}
	saved, err := aff.SubmitJoinRequest(ctx, identity.User{ID: "user-1", Email: "member@example.com"}, "acme", []string{"viewer"})
	if err != nil {
		t.Fatalf("SubmitJoinRequest after leave: %v", err)
	}
	if saved.Status != AffiliationStatusPending {
		t.Fatalf("join status = %q", saved.Status)
	}
}

func TestApproveJoinRequestCompensatesWhenIdentityFails(t *testing.T) {
	ctx := context.Background()
	store := newAffiliationMemoryStore()
	mailer := &recordingMailer{}
	users := map[string]identity.User{
		"user-1": {ID: "user-1", Email: "joiner@example.com"},
	}
	idp := joinRequestTestIdentity(users)
	var savedID primitive.ObjectID
	var calls []string
	idp.AddOrganizationUserByIDAsAdminFunc = func(_ context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
		loaded, err := store.LoadJoinRequestByID(ctx, savedID)
		if err != nil || loaded == nil || loaded.Status != AffiliationStatusApproved {
			t.Fatalf("expected approved status before identity add: loaded=%+v err=%v", loaded, err)
		}
		calls = append(calls, "add")
		return identity.Membership{}, errors.New("add membership failed")
	}
	idp.SetUserRolesFunc = func(_ context.Context, _ identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
		calls = append(calls, "labels")
		return identity.User{}, nil
	}
	aff := NewAffiliation(idp, store, mailer, fixedNow, nil)

	saved, err := store.InsertJoinRequest(ctx, JoinRequest{
		RequesterUserID: "user-1",
		RequesterEmail:  "joiner@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"viewer"},
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	savedID = saved.ID

	_, err = aff.ApproveJoinRequest(ctx, saved.ID, identity.User{ID: "admin-1", OrgSlug: "acme"})
	if err == nil || err.Error() != "add membership failed" {
		t.Fatalf("err=%v", err)
	}
	if len(calls) != 1 || calls[0] != "add" {
		t.Fatalf("calls=%v", calls)
	}
	loaded, err := store.LoadJoinRequestByID(ctx, saved.ID)
	if err != nil || loaded == nil || loaded.Status != AffiliationStatusPending {
		t.Fatalf("loaded=%+v err=%v", loaded, err)
	}
	if loaded.DecidedByUserID != "" || !loaded.DecidedAt.IsZero() || loaded.RejectReason != "" {
		t.Fatalf("decided fields not cleared: %+v", loaded)
	}
	if len(mailer.Messages()) != 0 {
		t.Fatalf("mail must not send after identity failure: %+v", mailer.Messages())
	}
}

func TestApproveJoinRequestCompensatesWhenStampLabelsFails(t *testing.T) {
	ctx := context.Background()
	store := newAffiliationMemoryStore()
	mailer := &recordingMailer{}
	users := map[string]identity.User{
		"user-1": {ID: "user-1", Email: "joiner@example.com"},
	}
	idp := joinRequestTestIdentity(users)
	var calls []string
	var deletedOrgSlug, deletedMembershipID string
	idp.AddOrganizationUserByIDAsAdminFunc = func(_ context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
		calls = append(calls, "add")
		return identity.Membership{ID: "mem-1", UserID: userID, RoleSlugs: roleSlugs}, nil
	}
	idp.SetUserRolesFunc = func(_ context.Context, _ identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
		calls = append(calls, "labels")
		return identity.User{}, errors.New("stamp labels failed")
	}
	idp.DeleteOrganizationMembershipAsAdminFunc = func(_ context.Context, orgSlug, membershipID string) error {
		calls = append(calls, "delete")
		deletedOrgSlug = orgSlug
		deletedMembershipID = membershipID
		return nil
	}
	aff := NewAffiliation(idp, store, mailer, fixedNow, nil)

	saved, err := store.InsertJoinRequest(ctx, JoinRequest{
		RequesterUserID: "user-1",
		RequesterEmail:  "joiner@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"viewer"},
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	_, err = aff.ApproveJoinRequest(ctx, saved.ID, identity.User{ID: "admin-1", OrgSlug: "acme"})
	if err == nil || err.Error() != "stamp labels failed" {
		t.Fatalf("err=%v", err)
	}
	if len(calls) != 3 || calls[0] != "add" || calls[1] != "labels" || calls[2] != "delete" {
		t.Fatalf("calls=%v", calls)
	}
	if deletedOrgSlug != "acme" || deletedMembershipID != "mem-1" {
		t.Fatalf("delete args org=%q membership=%q", deletedOrgSlug, deletedMembershipID)
	}
	loaded, err := store.LoadJoinRequestByID(ctx, saved.ID)
	if err != nil || loaded == nil || loaded.Status != AffiliationStatusPending {
		t.Fatalf("loaded=%+v err=%v", loaded, err)
	}
	if loaded.DecidedByUserID != "" || !loaded.DecidedAt.IsZero() || loaded.RejectReason != "" {
		t.Fatalf("decided fields not cleared: %+v", loaded)
	}
	if len(mailer.Messages()) != 0 {
		t.Fatalf("mail must not send after identity failure: %+v", mailer.Messages())
	}
}

func TestApproveOrganizationCreationRequestCompensatesWhenCreateOrgFails(t *testing.T) {
	ctx := context.Background()
	store := newAffiliationMemoryStore()
	mailer := &recordingMailer{}
	users := map[string]identity.User{
		"user-1": {ID: "user-1", Email: "founder@example.com"},
	}
	var savedID primitive.ObjectID
	var calls []string
	idp := &identitytest.Store{
		GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
			return users[userID], nil
		},
		GetOrganizationBySlugFunc: func(_ context.Context, _ string) (*identity.Org, error) {
			return nil, identity.ErrNotFound
		},
		CreateOrganizationAsAdminFunc: func(_ context.Context, name string) (identity.Org, error) {
			loaded, err := store.LoadOrganizationCreationRequestByID(ctx, savedID)
			if err != nil || loaded == nil || loaded.Status != AffiliationStatusApproved {
				t.Fatalf("expected approved before create: loaded=%+v err=%v", loaded, err)
			}
			calls = append(calls, "create")
			return identity.Org{}, errors.New("create org failed")
		},
		AddOrganizationUserByIDAsAdminFunc: func(_ context.Context, _, _ string, _ []string, _ bool) (identity.Membership, error) {
			calls = append(calls, "add")
			return identity.Membership{}, nil
		},
		DeleteOrganizationAsAdminFunc: func(_ context.Context, _ string) error {
			calls = append(calls, "delete")
			return nil
		},
	}
	aff := NewAffiliation(idp, store, mailer, fixedNow, nil)
	saved, err := store.InsertOrganizationCreationRequest(ctx, OrganizationCreationRequest{
		RequesterUserID: "user-1",
		RequesterEmail:  "founder@example.com",
		ProposedName:    "New Org",
		ProposedSlug:    "new-org",
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	savedID = saved.ID

	_, _, err = aff.ApproveOrganizationCreationRequest(ctx, saved.ID, identity.User{ID: "admin-1"})
	if err == nil || err.Error() != "create org failed" {
		t.Fatalf("err=%v", err)
	}
	if len(calls) != 1 || calls[0] != "create" {
		t.Fatalf("calls=%v", calls)
	}
	loaded, err := store.LoadOrganizationCreationRequestByID(ctx, saved.ID)
	if err != nil || loaded == nil || loaded.Status != AffiliationStatusPending {
		t.Fatalf("loaded=%+v err=%v", loaded, err)
	}
	if len(mailer.Messages()) != 0 {
		t.Fatalf("mail must not send: %+v", mailer.Messages())
	}
}

func TestApproveOrganizationCreationRequestCompensatesWhenAddMembershipFails(t *testing.T) {
	ctx := context.Background()
	store := newAffiliationMemoryStore()
	mailer := &recordingMailer{}
	users := map[string]identity.User{
		"user-1": {ID: "user-1", Email: "founder@example.com"},
	}
	var calls []string
	var deletedSlug string
	idp := &identitytest.Store{
		GetUserByIDFunc: func(_ context.Context, userID string) (identity.User, error) {
			return users[userID], nil
		},
		GetOrganizationBySlugFunc: func(_ context.Context, _ string) (*identity.Org, error) {
			return nil, identity.ErrNotFound
		},
		CreateOrganizationAsAdminFunc: func(_ context.Context, name string) (identity.Org, error) {
			calls = append(calls, "create")
			return identity.Org{ID: "team-1", Slug: "new-org", Name: name}, nil
		},
		AddOrganizationUserByIDAsAdminFunc: func(_ context.Context, orgSlug, userID string, _ []string, isOrgAdmin bool) (identity.Membership, error) {
			calls = append(calls, "add")
			return identity.Membership{}, errors.New("add membership failed")
		},
		DeleteOrganizationAsAdminFunc: func(_ context.Context, orgSlug string) error {
			calls = append(calls, "delete")
			deletedSlug = orgSlug
			return nil
		},
		SetUserRolesFunc: func(_ context.Context, _ identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
			calls = append(calls, "labels")
			return identity.User{}, nil
		},
	}
	aff := NewAffiliation(idp, store, mailer, fixedNow, nil)
	saved, err := store.InsertOrganizationCreationRequest(ctx, OrganizationCreationRequest{
		RequesterUserID: "user-1",
		RequesterEmail:  "founder@example.com",
		ProposedName:    "New Org",
		ProposedSlug:    "new-org",
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	_, _, err = aff.ApproveOrganizationCreationRequest(ctx, saved.ID, identity.User{ID: "admin-1"})
	if err == nil || err.Error() != "add membership failed" {
		t.Fatalf("err=%v", err)
	}
	if len(calls) != 3 || calls[0] != "create" || calls[1] != "add" || calls[2] != "delete" {
		t.Fatalf("calls=%v", calls)
	}
	if deletedSlug != "new-org" {
		t.Fatalf("deletedSlug=%q", deletedSlug)
	}
	loaded, err := store.LoadOrganizationCreationRequestByID(ctx, saved.ID)
	if err != nil || loaded == nil || loaded.Status != AffiliationStatusPending {
		t.Fatalf("loaded=%+v err=%v", loaded, err)
	}
	if loaded.DecidedByUserID != "" || !loaded.DecidedAt.IsZero() {
		t.Fatalf("decided fields not cleared: %+v", loaded)
	}
	if len(mailer.Messages()) != 0 {
		t.Fatalf("mail must not send: %+v", mailer.Messages())
	}
}

func TestAffiliationPendingInviteAcceptReject(t *testing.T) {
	ctx := context.Background()
	idp := &identitytest.Store{}
	aff := NewAffiliation(idp, newAffiliationMemoryStore(), nil, nil, nil)

	idp.ListUserMembershipsFunc = func(ctx context.Context, userID string) ([]identity.Membership, error) {
		return []identity.Membership{{
			ID: "m1", TeamID: "team-acme", OrgSlug: "acme", OrgName: "Acme",
			UserID: userID, RoleSlugs: []string{"viewer"}, IsOrgAdmin: true, Confirmed: false,
		}}, nil
	}
	var deleted string
	idp.DeleteOrganizationMembershipAsAdminFunc = func(ctx context.Context, orgSlug, membershipID string) error {
		deleted = orgSlug + ":" + membershipID
		return nil
	}
	idp.AddOrganizationUserByIDAsAdminFunc = func(ctx context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
		if !isOrgAdmin || len(roleSlugs) != 1 || roleSlugs[0] != "viewer" {
			t.Fatalf("grant roles=%v admin=%v", roleSlugs, isOrgAdmin)
		}
		return identity.Membership{ID: "m2", Confirmed: true}, nil
	}
	idp.SetUserRolesFunc = func(ctx context.Context, target identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
		userID := target.ID
		return identity.User{ID: userID, RoleSlugs: roleSlugs, IsOrgAdmin: isOrgAdmin}, nil
	}
	idp.GetUserByIDFunc = func(ctx context.Context, userID string) (identity.User, error) {
		return identity.User{ID: userID, Email: "a@example.com"}, nil
	}

	user := identity.User{ID: "user-1", Email: "a@example.com"}
	invites, err := aff.ListPendingInvitesForUser(ctx, user.ID)
	if err != nil || len(invites) != 1 || !invites[0].IsOrgAdmin {
		t.Fatalf("invites=%#v err=%v", invites, err)
	}
	if err := aff.AcceptPendingInvite(ctx, user, "m1"); err != nil {
		t.Fatalf("AcceptPendingInvite: %v", err)
	}
	if deleted != "acme:m1" {
		t.Fatalf("deleted=%q", deleted)
	}
	if err := aff.RejectPendingInvite(ctx, user, "missing"); !errors.Is(err, ErrAffiliationNotFound) {
		t.Fatalf("RejectPendingInvite missing = %v", err)
	}
}
