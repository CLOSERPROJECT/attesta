package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestAttentionHasAttentionOpenInvitation(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	identity := &fakeIdentityStore{
		listUserMembershipsFunc: func(_ context.Context, userID string) ([]IdentityMembership, error) {
			if userID != "invitee-1" {
				return nil, nil
			}
			return []IdentityMembership{{
				ID:        "membership-1",
				TeamID:    "team-acme",
				OrgSlug:   "acme",
				OrgName:   "Acme",
				UserID:    "invitee-1",
				Confirmed: false,
				InvitedAt: now,
			}}, nil
		},
	}
	aff := NewAffiliation(identity, NewMemoryStore(), nil, func() time.Time { return now }, nil)
	attention := NewAttention(aff)

	has, err := attention.HasAttention(ctx, IdentityUser{ID: "invitee-1", Email: "invitee@example.com"})
	if err != nil {
		t.Fatalf("HasAttention: %v", err)
	}
	if !has {
		t.Fatal("open Invitation must be an Attention item")
	}
}

func TestAttentionHasAttentionWaitingAloneDoesNotCount(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	identity := &fakeIdentityStore{
		listUserMembershipsFunc: func(_ context.Context, _ string) ([]IdentityMembership, error) {
			return nil, nil
		},
	}

	t.Run("join request", func(t *testing.T) {
		store := NewMemoryStore()
		if _, err := store.InsertJoinRequest(ctx, JoinRequest{
			ID:              primitive.NewObjectID(),
			RequesterUserID: "waiter-1",
			RequesterEmail:  "waiter@example.com",
			OrgSlug:         "acme",
			RoleSlugs:       []string{"viewer"},
			Status:          AffiliationStatusPending,
			CreatedAt:       now,
			UpdatedAt:       now,
		}); err != nil {
			t.Fatalf("InsertJoinRequest: %v", err)
		}
		has, err := NewAttention(NewAffiliation(identity, store, nil, func() time.Time { return now }, nil)).HasAttention(ctx, IdentityUser{ID: "waiter-1"})
		if err != nil {
			t.Fatalf("HasAttention: %v", err)
		}
		if has {
			t.Fatal("Join Waiting must not light Attention")
		}
	})

	t.Run("organization creation request", func(t *testing.T) {
		store := NewMemoryStore()
		if _, err := store.InsertOrganizationCreationRequest(ctx, OrganizationCreationRequest{
			ID:              primitive.NewObjectID(),
			RequesterUserID: "waiter-2",
			RequesterEmail:  "founder@example.com",
			ProposedName:    "New Co",
			ProposedSlug:    "new-co",
			Status:          AffiliationStatusPending,
			CreatedAt:       now,
			UpdatedAt:       now,
		}); err != nil {
			t.Fatalf("InsertOrganizationCreationRequest: %v", err)
		}
		has, err := NewAttention(NewAffiliation(identity, store, nil, func() time.Time { return now }, nil)).HasAttention(ctx, IdentityUser{ID: "waiter-2"})
		if err != nil {
			t.Fatalf("HasAttention: %v", err)
		}
		if has {
			t.Fatal("Organization creation Waiting must not light Attention")
		}
	})
}

func TestAttentionHasAttentionSkipsAffiliatedWithoutInviteLookup(t *testing.T) {
	ctx := context.Background()
	called := false
	identity := &fakeIdentityStore{
		listUserMembershipsFunc: func(_ context.Context, _ string) ([]IdentityMembership, error) {
			called = true
			return []IdentityMembership{{
				ID: "m1", OrgSlug: "acme", UserID: "member-1", Confirmed: false,
			}}, nil
		},
	}
	has, err := NewAttention(NewAffiliation(identity, NewMemoryStore(), nil, time.Now, nil)).HasAttention(ctx, IdentityUser{
		ID: "member-1", OrgSlug: "acme",
	})
	if err != nil {
		t.Fatalf("HasAttention: %v", err)
	}
	if has {
		t.Fatal("affiliated Member must not get Invitation Attention")
	}
	if called {
		t.Fatal("affiliated path must not list memberships for Invitation Attention")
	}
}

func TestAttentionHasAttentionPlatformAdminPendingOrgCreation(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	if _, err := store.InsertOrganizationCreationRequest(ctx, OrganizationCreationRequest{
		ID:              primitive.NewObjectID(),
		RequesterUserID: "founder-1",
		RequesterEmail:  "founder@example.com",
		ProposedName:    "New Co",
		ProposedSlug:    "new-co",
		Status:          AffiliationStatusPending,
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatalf("InsertOrganizationCreationRequest: %v", err)
	}
	attention := NewAttention(NewAffiliation(&fakeIdentityStore{}, store, nil, func() time.Time { return now }, nil))

	pa := IdentityUser{Email: "admin@example.com", IsPlatformAdmin: true}
	has, err := attention.HasAttention(ctx, pa)
	if err != nil {
		t.Fatalf("HasAttention: %v", err)
	}
	if !has {
		t.Fatal("platform admin with pending Organization creation must have Attention")
	}
	items, err := attention.PendingOrganizationCreationRequests(ctx, pa)
	if err != nil {
		t.Fatalf("PendingOrganizationCreationRequests: %v", err)
	}
	if len(items) != 1 || items[0].ProposedSlug != "new-co" {
		t.Fatalf("PendingOrganizationCreationRequests = %+v", items)
	}

	nonPA := IdentityUser{ID: "user-1", Email: "user@example.com"}
	has, err = attention.HasAttention(ctx, nonPA)
	if err != nil {
		t.Fatalf("HasAttention non-PA: %v", err)
	}
	if has {
		t.Fatal("non-platform-admin must not get Organization-creation Attention")
	}
	items, err = attention.PendingOrganizationCreationRequests(ctx, nonPA)
	if err != nil {
		t.Fatalf("PendingOrganizationCreationRequests non-PA: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("PendingOrganizationCreationRequests for non-PA = %+v", items)
	}
}

func TestAttentionHasAttentionOrgAdminPendingJoin(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	if _, err := store.InsertJoinRequest(ctx, JoinRequest{
		ID:              primitive.NewObjectID(),
		RequesterUserID: "joiner-1",
		RequesterEmail:  "joiner@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"viewer"},
		Status:          AffiliationStatusPending,
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatalf("InsertJoinRequest: %v", err)
	}
	aff := NewAffiliation(&fakeIdentityStore{}, store, nil, func() time.Time { return now }, nil)
	attention := NewAttention(aff)

	has, err := attention.HasAttention(ctx, IdentityUser{ID: "admin-1", OrgSlug: "acme", IsOrgAdmin: true})
	if err != nil {
		t.Fatalf("HasAttention: %v", err)
	}
	if !has {
		t.Fatal("Org admin with pending Join request must have Attention")
	}

	items, err := attention.PendingJoinRequests(ctx, IdentityUser{ID: "admin-1", OrgSlug: "acme", IsOrgAdmin: true})
	if err != nil {
		t.Fatalf("PendingJoinRequests: %v", err)
	}
	if len(items) != 1 || items[0].RequesterEmail != "joiner@example.com" {
		t.Fatalf("PendingJoinRequests = %+v", items)
	}
}

func TestAttentionHasAttentionMemberNeverSeesJoinQueue(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	if _, err := store.InsertJoinRequest(ctx, JoinRequest{
		ID:              primitive.NewObjectID(),
		RequesterUserID: "joiner-1",
		RequesterEmail:  "joiner@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"viewer"},
		Status:          AffiliationStatusPending,
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatalf("InsertJoinRequest: %v", err)
	}
	attention := NewAttention(NewAffiliation(&fakeIdentityStore{}, store, nil, func() time.Time { return now }, nil))

	has, err := attention.HasAttention(ctx, IdentityUser{ID: "member-1", OrgSlug: "acme", IsOrgAdmin: false})
	if err != nil {
		t.Fatalf("HasAttention: %v", err)
	}
	if has {
		t.Fatal("Member without Org admin standing must not see Join-request Attention")
	}
	items, err := attention.PendingJoinRequests(ctx, IdentityUser{ID: "member-1", OrgSlug: "acme"})
	if err != nil {
		t.Fatalf("PendingJoinRequests: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("PendingJoinRequests for Member = %+v", items)
	}
}

func TestAttentionHasAttentionEmpty(t *testing.T) {
	ctx := context.Background()
	aff := NewAffiliation(&fakeIdentityStore{
		listUserMembershipsFunc: func(_ context.Context, _ string) ([]IdentityMembership, error) {
			return nil, nil
		},
	}, NewMemoryStore(), nil, time.Now, nil)

	has, err := NewAttention(aff).HasAttention(ctx, IdentityUser{ID: "user-1"})
	if err != nil {
		t.Fatalf("HasAttention: %v", err)
	}
	if has {
		t.Fatal("no Attention items expected")
	}
}

func TestAttentionHasAttentionPropagatesInviteListError(t *testing.T) {
	ctx := context.Background()
	wantErr := errors.New("memberships unavailable")
	aff := NewAffiliation(&fakeIdentityStore{
		listUserMembershipsFunc: func(_ context.Context, _ string) ([]IdentityMembership, error) {
			return nil, wantErr
		},
	}, NewMemoryStore(), nil, time.Now, nil)

	has, err := NewAttention(aff).HasAttention(ctx, IdentityUser{ID: "user-1"})
	if !errors.Is(err, wantErr) {
		t.Fatalf("err=%v has=%v", err, has)
	}
	if has {
		t.Fatal("error path must not report Attention")
	}
}

func TestAttentionHasAttentionNilSafe(t *testing.T) {
	var attention *Attention
	has, err := attention.HasAttention(context.Background(), IdentityUser{ID: "user-1"})
	if err != nil || has {
		t.Fatalf("nil Attention: has=%v err=%v", has, err)
	}
	has, err = NewAttention(nil).HasAttention(context.Background(), IdentityUser{ID: "user-1"})
	if err != nil || has {
		t.Fatalf("nil affiliation: has=%v err=%v", has, err)
	}
	has, err = NewAttention(NewAffiliation(nil, NewMemoryStore(), nil, time.Now, nil)).HasAttention(context.Background(), IdentityUser{})
	if err != nil || has {
		t.Fatalf("empty userID: has=%v err=%v", has, err)
	}

	orgItems, err := attention.PendingOrganizationCreationRequests(context.Background(), IdentityUser{IsPlatformAdmin: true})
	if err != nil || orgItems != nil {
		t.Fatalf("nil Attention org queue: items=%v err=%v", orgItems, err)
	}
	orgItems, err = NewAttention(nil).PendingOrganizationCreationRequests(context.Background(), IdentityUser{IsPlatformAdmin: true})
	if err != nil || orgItems != nil {
		t.Fatalf("nil affiliation org queue: items=%v err=%v", orgItems, err)
	}
	joinItems, err := attention.PendingJoinRequests(context.Background(), IdentityUser{IsOrgAdmin: true, OrgSlug: "acme"})
	if err != nil || joinItems != nil {
		t.Fatalf("nil Attention join queue: items=%v err=%v", joinItems, err)
	}
	joinItems, err = NewAttention(nil).PendingJoinRequests(context.Background(), IdentityUser{IsOrgAdmin: true, OrgSlug: "acme"})
	if err != nil || joinItems != nil {
		t.Fatalf("nil affiliation join queue: items=%v err=%v", joinItems, err)
	}
}

func TestAttentionPendingJoinRequestsEmptyOrgSlug(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	if _, err := store.InsertJoinRequest(ctx, JoinRequest{
		ID:              primitive.NewObjectID(),
		RequesterUserID: "joiner-1",
		RequesterEmail:  "joiner@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"viewer"},
		Status:          AffiliationStatusPending,
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatalf("InsertJoinRequest: %v", err)
	}
	attention := NewAttention(NewAffiliation(&fakeIdentityStore{}, store, nil, func() time.Time { return now }, nil))

	items, err := attention.PendingJoinRequests(ctx, IdentityUser{ID: "admin-1", IsOrgAdmin: true, OrgSlug: "  "})
	if err != nil {
		t.Fatalf("PendingJoinRequests: %v", err)
	}
	if len(items) != 0 {
		t.Fatalf("empty OrgSlug must not load Join queue, got %+v", items)
	}
	has, err := attention.HasAttention(ctx, IdentityUser{ID: "admin-1", IsOrgAdmin: true, OrgSlug: ""})
	if err != nil || has {
		t.Fatalf("empty OrgSlug Org admin: has=%v err=%v", has, err)
	}
}

type failingPendingOrgCreationStore struct {
	*MemoryStore
	err error
}

func (s *failingPendingOrgCreationStore) ListPendingOrganizationCreationRequests(context.Context) ([]OrganizationCreationRequest, error) {
	return nil, s.err
}

type failingPendingJoinStore struct {
	*MemoryStore
	err error
}

func (s *failingPendingJoinStore) ListPendingJoinRequestsByOrg(context.Context, string) ([]JoinRequest, error) {
	return nil, s.err
}

func TestAttentionHasAttentionPropagatesQueueErrors(t *testing.T) {
	ctx := context.Background()
	wantErr := errors.New("queue unavailable")

	t.Run("organization creation", func(t *testing.T) {
		aff := NewAffiliation(&fakeIdentityStore{}, &failingPendingOrgCreationStore{MemoryStore: NewMemoryStore(), err: wantErr}, nil, time.Now, nil)
		has, err := NewAttention(aff).HasAttention(ctx, IdentityUser{Email: "admin@example.com", IsPlatformAdmin: true})
		if !errors.Is(err, wantErr) || has {
			t.Fatalf("err=%v has=%v", err, has)
		}
	})

	t.Run("join requests", func(t *testing.T) {
		aff := NewAffiliation(&fakeIdentityStore{}, &failingPendingJoinStore{MemoryStore: NewMemoryStore(), err: wantErr}, nil, time.Now, nil)
		has, err := NewAttention(aff).HasAttention(ctx, IdentityUser{ID: "admin-1", OrgSlug: "acme", IsOrgAdmin: true})
		if !errors.Is(err, wantErr) || has {
			t.Fatalf("err=%v has=%v", err, has)
		}
	})

	t.Run("your-turn streams", func(t *testing.T) {
		aff := NewAffiliation(&fakeIdentityStore{}, NewMemoryStore(), nil, time.Now, nil)
		has, err := NewAttention(aff).WithYourTurnStreams(&stubYourTurnStreams{err: wantErr}).HasAttention(
			ctx, IdentityUser{ID: "member-1", OrgSlug: "acme", Labels: []string{encodeIdentityRoleLabel("dep1")}},
		)
		if !errors.Is(err, wantErr) || has {
			t.Fatalf("err=%v has=%v", err, has)
		}
	})
}

type stubYourTurnStreams struct {
	items []StreamAttentionItem
	err   error
}

func (s *stubYourTurnStreams) ListYourTurn(_ context.Context, _ *AccountUser) ([]StreamAttentionItem, error) {
	if s == nil {
		return nil, nil
	}
	if s.err != nil {
		return nil, s.err
	}
	return append([]StreamAttentionItem(nil), s.items...), nil
}

func (s *stubYourTurnStreams) HasYourTurn(ctx context.Context, user *AccountUser) (bool, error) {
	items, err := s.ListYourTurn(ctx, user)
	return len(items) > 0, err
}

func TestAttentionPendingStreamActionsYourTurnForAffiliated(t *testing.T) {
	ctx := context.Background()
	aff := NewAffiliation(&fakeIdentityStore{}, NewMemoryStore(), nil, time.Now, nil)
	item := StreamAttentionItem{
		ProcessID:    "proc-1",
		WorkflowKey:  "workflow",
		WorkflowName: "Main workflow",
		InstanceName: "Batch A",
		SubstepTitle: "Input",
		Href:         "/my/streams/workflow/instance/proc-1",
	}
	attention := NewAttention(aff).WithYourTurnStreams(&stubYourTurnStreams{items: []StreamAttentionItem{item}})

	member := IdentityUser{ID: "member-1", OrgSlug: "acme", Labels: []string{encodeIdentityRoleLabel("dep1")}}
	items, err := attention.PendingStreamActions(ctx, member)
	if err != nil {
		t.Fatalf("PendingStreamActions: %v", err)
	}
	if len(items) != 1 || items[0].ProcessID != "proc-1" || items[0].Href != item.Href {
		t.Fatalf("PendingStreamActions = %+v", items)
	}

	has, err := attention.HasAttention(ctx, member)
	if err != nil {
		t.Fatalf("HasAttention: %v", err)
	}
	if !has {
		t.Fatal("your-turn Stream instance must be Attention")
	}
}

func TestAttentionPendingStreamActionsORsWithJoin(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	if _, err := store.InsertJoinRequest(ctx, JoinRequest{
		RequesterUserID: "joiner-1",
		RequesterEmail:  "joiner@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"viewer"},
		Status:          AffiliationStatusPending,
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatalf("InsertJoinRequest: %v", err)
	}
	attention := NewAttention(NewAffiliation(&fakeIdentityStore{}, store, nil, func() time.Time { return now }, nil)).
		WithYourTurnStreams(&stubYourTurnStreams{})

	has, err := attention.HasAttention(ctx, IdentityUser{ID: "admin-1", OrgSlug: "acme", IsOrgAdmin: true})
	if err != nil {
		t.Fatalf("HasAttention: %v", err)
	}
	if !has {
		t.Fatal("Join Attention alone must still light HasAttention when stream source is empty")
	}

	attention = NewAttention(NewAffiliation(&fakeIdentityStore{}, NewMemoryStore(), nil, time.Now, nil)).
		WithYourTurnStreams(&stubYourTurnStreams{items: []StreamAttentionItem{{ProcessID: "p1", Href: "/x"}}})
	has, err = attention.HasAttention(ctx, IdentityUser{ID: "member-1", OrgSlug: "acme", Labels: []string{encodeIdentityRoleLabel("dep1")}})
	if err != nil || !has {
		t.Fatalf("stream-only Attention: has=%v err=%v", has, err)
	}
}

func TestAttentionPendingStreamActionsExcludedCases(t *testing.T) {
	ctx := context.Background()
	item := StreamAttentionItem{ProcessID: "p1", Href: "/x"}
	source := &stubYourTurnStreams{items: []StreamAttentionItem{item}}
	aff := NewAffiliation(&fakeIdentityStore{}, NewMemoryStore(), nil, time.Now, nil)
	attention := NewAttention(aff).WithYourTurnStreams(source)

	t.Run("platform admin", func(t *testing.T) {
		items, err := attention.PendingStreamActions(ctx, IdentityUser{
			ID: "pa-1", Email: "admin@example.com", IsPlatformAdmin: true, OrgSlug: "acme",
			Labels: []string{encodeIdentityRoleLabel("dep1")},
		})
		if err != nil || len(items) != 0 {
			t.Fatalf("PA must not get stream Attention: items=%+v err=%v", items, err)
		}
		has, err := attention.HasAttention(ctx, IdentityUser{Email: "admin@example.com", IsPlatformAdmin: true})
		if err != nil || has {
			t.Fatalf("PA without org-creation queue: has=%v err=%v", has, err)
		}
	})

	t.Run("unaffiliated", func(t *testing.T) {
		items, err := attention.PendingStreamActions(ctx, IdentityUser{ID: "orphan-1", Labels: []string{encodeIdentityRoleLabel("dep1")}})
		if err != nil || len(items) != 0 {
			t.Fatalf("unaffiliated must not get stream Attention: items=%+v err=%v", items, err)
		}
	})

	t.Run("waiting join does not count as stream", func(t *testing.T) {
		now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
		store := NewMemoryStore()
		if _, err := store.InsertJoinRequest(ctx, JoinRequest{
			RequesterUserID: "waiter-1",
			RequesterEmail:  "waiter@example.com",
			OrgSlug:         "acme",
			RoleSlugs:       []string{"viewer"},
			Status:          AffiliationStatusPending,
			CreatedAt:       now,
			UpdatedAt:       now,
		}); err != nil {
			t.Fatalf("InsertJoinRequest: %v", err)
		}
		waitingAttention := NewAttention(NewAffiliation(&fakeIdentityStore{
			listUserMembershipsFunc: func(_ context.Context, _ string) ([]IdentityMembership, error) {
				return nil, nil
			},
		}, store, nil, func() time.Time { return now }, nil)).WithYourTurnStreams(source)
		has, err := waitingAttention.HasAttention(ctx, IdentityUser{ID: "waiter-1"})
		if err != nil {
			t.Fatalf("HasAttention: %v", err)
		}
		if has {
			t.Fatal("Waiting must not light Attention even when a stream source is wired")
		}
		items, err := waitingAttention.PendingStreamActions(ctx, IdentityUser{ID: "waiter-1"})
		if err != nil || len(items) != 0 {
			t.Fatalf("Waiting user is unaffiliated: items=%+v err=%v", items, err)
		}
	})
}

func TestAttentionPendingStreamActionsNilSafe(t *testing.T) {
	var attention *Attention
	items, err := attention.PendingStreamActions(context.Background(), IdentityUser{ID: "u1", OrgSlug: "acme"})
	if err != nil || items != nil {
		t.Fatalf("nil Attention: items=%v err=%v", items, err)
	}
	items, err = NewAttention(nil).PendingStreamActions(context.Background(), IdentityUser{ID: "u1", OrgSlug: "acme"})
	if err != nil || items != nil {
		t.Fatalf("nil affiliation: items=%v err=%v", items, err)
	}
	items, err = NewAttention(NewAffiliation(&fakeIdentityStore{}, NewMemoryStore(), nil, time.Now, nil)).
		PendingStreamActions(context.Background(), IdentityUser{ID: "u1", OrgSlug: "acme"})
	if err != nil || items != nil {
		t.Fatalf("nil stream source: items=%v err=%v", items, err)
	}
}
