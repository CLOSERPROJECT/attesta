package affiliation_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/mongoenv"
)

func TestMemoryStore(t *testing.T) {
	storeContract(t, affiliation.NewMemoryStore())
}

func TestMongoStore(t *testing.T) {
	db := mongoDatabase(t)
	storeContract(t, affiliation.NewMongoStore(db))

	t.Run("unreadable documents are left out of the lists", func(t *testing.T) {
		store := affiliation.NewMongoStore(db)
		broken := map[string]any{}
		for _, collection := range []string{"join_requests", "organization_creation_requests"} {
			inserted, err := db.Collection(collection).InsertOne(t.Context(), bson.M{"status": "pending", "orgSlug": "broken", "createdAt": "yesterday"})
			must(t, err)
			broken[collection] = inserted.InsertedID
		}
		if got, err := store.ListPendingJoinRequestsByOrg(t.Context(), "broken"); err != nil || len(got) != 0 {
			t.Errorf("join requests %+v (%v)", got, err)
		}
		creations, err := store.ListPendingOrganizationCreationRequests(t.Context())
		must(t, err)
		for _, request := range creations {
			if request.ID == broken["organization_creation_requests"] {
				t.Errorf("creation request %+v", request)
			}
		}
	})
}

// The documents already stored have these names, whatever the fields are called in Go.
func TestMongoStoreFieldNames(t *testing.T) {
	db := mongoDatabase(t)
	store := affiliation.NewMongoStore(db)
	fields := func(collection string) map[string]any {
		var document bson.M
		must(t, db.Collection(collection).FindOne(t.Context(), bson.M{}).Decode(&document))
		return document
	}
	at := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	when := primitive.NewDateTimeFromTime(at)

	join, err := store.InsertJoinRequest(t.Context(), affiliation.JoinRequest{RequesterUserID: "ada", RequesterEmail: "ada@example.com", OrgSlug: "acme", RoleSlugs: []string{"viewer"}, CreatedAt: at})
	must(t, err)
	want := bson.M{
		"_id": join.ID, "requesterUserId": "ada", "requesterEmail": "ada@example.com", "orgSlug": "acme",
		"roleSlugs": primitive.A{"viewer"}, "status": "pending", "createdAt": when, "updatedAt": when,
	}
	if got := fields("join_requests"); !reflect.DeepEqual(got, map[string]any(want)) {
		t.Errorf("inserted %v", got)
	}
	join.Status, join.RejectReason, join.DecidedByUserID, join.DecidedAt = "rejected", "full", "owner", at
	_, err = store.UpdateJoinRequest(t.Context(), join)
	must(t, err)
	want["status"], want["rejectReason"], want["decidedByUserId"], want["decidedAt"] = "rejected", "full", "owner", when
	if got := fields("join_requests"); !reflect.DeepEqual(got, map[string]any(want)) {
		t.Errorf("updated %v", got)
	}

	creation, err := store.InsertOrganizationCreationRequest(t.Context(), affiliation.OrganizationCreationRequest{RequesterUserID: "ada", RequesterEmail: "ada@example.com", ProposedName: "New", ProposedSlug: "new", CreatedAt: at})
	must(t, err)
	want = bson.M{
		"_id": creation.ID, "requesterUserId": "ada", "requesterEmail": "ada@example.com", "proposedName": "New", "proposedSlug": "new",
		"status": "pending", "createdAt": when, "updatedAt": when,
	}
	if got := fields("organization_creation_requests"); !reflect.DeepEqual(got, map[string]any(want)) {
		t.Errorf("inserted %v", got)
	}
	creation.Status, creation.RejectReason, creation.DecidedByUserID, creation.DecidedAt = "rejected", "twice", "platform", at
	_, err = store.UpdateOrganizationCreationRequest(t.Context(), creation)
	must(t, err)
	want["status"], want["rejectReason"], want["decidedByUserId"], want["decidedAt"] = "rejected", "twice", "platform", when
	if got := fields("organization_creation_requests"); !reflect.DeepEqual(got, map[string]any(want)) {
		t.Errorf("updated %v", got)
	}
}

func TestMongoStoreUnreachable(t *testing.T) {
	client, err := mongo.Connect(t.Context(), options.Client().ApplyURI("mongodb://127.0.0.1:1/?directConnection=true").SetServerSelectionTimeout(time.Millisecond))
	must(t, err)
	t.Cleanup(func() { _ = client.Disconnect(context.Background()) })
	store, id := affiliation.NewMongoStore(client.Database("unreachable")), primitive.NewObjectID()
	for name, call := range map[string]func(context.Context) error{
		"insert join": func(ctx context.Context) error {
			_, err := store.InsertJoinRequest(ctx, affiliation.JoinRequest{})
			return err
		},
		"load join": func(ctx context.Context) error { _, err := store.LoadJoinRequestByID(ctx, id); return err },
		"update join": func(ctx context.Context) error {
			_, err := store.UpdateJoinRequest(ctx, affiliation.JoinRequest{ID: id})
			return err
		},
		"delete join": func(ctx context.Context) error { return store.DeleteJoinRequest(ctx, id) },
		"find join":   func(ctx context.Context) error { _, err := store.FindPendingJoinRequestByUser(ctx, "ada"); return err },
		"list joins":  func(ctx context.Context) error { _, err := store.ListPendingJoinRequestsByOrg(ctx, "acme"); return err },
		"insert creation": func(ctx context.Context) error {
			_, err := store.InsertOrganizationCreationRequest(ctx, affiliation.OrganizationCreationRequest{})
			return err
		},
		"load creation": func(ctx context.Context) error {
			_, err := store.LoadOrganizationCreationRequestByID(ctx, id)
			return err
		},
		"update creation": func(ctx context.Context) error {
			_, err := store.UpdateOrganizationCreationRequest(ctx, affiliation.OrganizationCreationRequest{ID: id})
			return err
		},
		"delete creation": func(ctx context.Context) error { return store.DeleteOrganizationCreationRequest(ctx, id) },
		"find creation": func(ctx context.Context) error {
			_, err := store.FindPendingOrganizationCreationRequestByUser(ctx, "ada")
			return err
		},
		"list creations": func(ctx context.Context) error {
			_, err := store.ListPendingOrganizationCreationRequests(ctx)
			return err
		},
	} {
		if err := call(t.Context()); err == nil || errors.Is(err, mongo.ErrNoDocuments) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func mongoDatabase(t *testing.T) *mongo.Database {
	t.Helper()
	if os.Getenv("MONGODB_URI") == "" {
		t.Skip("MONGODB_URI not set")
	}
	client, err := mongo.Connect(t.Context(), options.Client().ApplyURI(mongoenv.URI()).SetServerSelectionTimeout(5*time.Second))
	must(t, err)
	db := client.Database(fmt.Sprintf("attesta_affiliation_%d", time.Now().UnixNano()))
	t.Cleanup(func() {
		_ = db.Drop(context.Background())
		_ = client.Disconnect(context.Background())
	})
	return db
}

func storeContract(t *testing.T, store affiliation.Store) {
	at := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	t.Run("join requests", func(t *testing.T) {
		requestContract(t, requests[affiliation.JoinRequest]{
			insert: store.InsertJoinRequest, load: store.LoadJoinRequestByID, update: store.UpdateJoinRequest, delete: store.DeleteJoinRequest,
			find: store.FindPendingJoinRequestByUser,
			list: func(ctx context.Context) ([]affiliation.JoinRequest, error) {
				return store.ListPendingJoinRequestsByOrg(ctx, " acme ")
			},
			full: affiliation.JoinRequest{
				ID: primitive.NewObjectID(), RequesterUserID: "ada", RequesterEmail: "ada@example.com", OrgSlug: "acme", RoleSlugs: []string{"viewer", "editor"},
				Status: "pending", CreatedAt: at, UpdatedAt: at.Add(time.Hour),
			},
			fields: func(r *affiliation.JoinRequest) common {
				return common{&r.ID, &r.RequesterUserID, &r.Status, &r.RejectReason, &r.DecidedByUserID, &r.CreatedAt, &r.UpdatedAt, &r.DecidedAt}
			},
		})

		_, err := store.InsertJoinRequest(t.Context(), affiliation.JoinRequest{RequesterUserID: "bo", OrgSlug: "other"})
		must(t, err)
		if got, err := store.ListPendingJoinRequestsByOrg(t.Context(), "other"); err != nil || len(got) != 1 || got[0].RequesterUserID != "bo" {
			t.Errorf("other's requests %+v (%v)", got, err)
		}
		if got, err := store.ListPendingJoinRequestsByOrg(t.Context(), "nobody"); err != nil || len(got) != 0 {
			t.Errorf("nobody's requests %+v (%v)", got, err)
		}
	})
	t.Run("creation requests", func(t *testing.T) {
		requestContract(t, requests[affiliation.OrganizationCreationRequest]{
			insert: store.InsertOrganizationCreationRequest, load: store.LoadOrganizationCreationRequestByID, update: store.UpdateOrganizationCreationRequest,
			delete: store.DeleteOrganizationCreationRequest, find: store.FindPendingOrganizationCreationRequestByUser, list: store.ListPendingOrganizationCreationRequests,
			full: affiliation.OrganizationCreationRequest{
				ID: primitive.NewObjectID(), RequesterUserID: "ada", RequesterEmail: "ada@example.com", ProposedName: "New Org", ProposedSlug: "new-org",
				Status: "pending", CreatedAt: at, UpdatedAt: at.Add(time.Hour),
			},
			fields: func(r *affiliation.OrganizationCreationRequest) common {
				return common{&r.ID, &r.RequesterUserID, &r.Status, &r.RejectReason, &r.DecidedByUserID, &r.CreatedAt, &r.UpdatedAt, &r.DecidedAt}
			},
		})
	})
}

type requests[R any] struct {
	insert func(context.Context, R) (R, error)
	load   func(context.Context, primitive.ObjectID) (*R, error)
	update func(context.Context, R) (R, error)
	delete func(context.Context, primitive.ObjectID) error
	find   func(context.Context, string) (*R, error)
	list   func(context.Context) ([]R, error)
	full   R
	fields func(*R) common
}

type common struct {
	id                                   *primitive.ObjectID
	requester, status, reason, decidedBy *string
	createdAt, updatedAt, decidedAt      *time.Time
}

func requestContract[R any](t *testing.T, s requests[R]) {
	ctx, missing := t.Context(), primitive.NewObjectID()
	listed := func(want ...primitive.ObjectID) {
		t.Helper()
		all, err := s.list(ctx)
		must(t, err)
		got := []primitive.ObjectID{}
		for i := range all {
			got = append(got, *s.fields(&all[i]).id)
		}
		if len(got)+len(want) > 0 && !reflect.DeepEqual(got, want) {
			t.Errorf("pending %v, want %v", got, want)
		}
	}
	found := func(user string, want primitive.ObjectID) {
		t.Helper()
		got, err := s.find(ctx, user)
		must(t, err)
		if want.IsZero() != (got == nil) || got != nil && *s.fields(got).id != want {
			t.Errorf("%q waits for %+v, want %v", user, got, want)
		}
	}

	listed()
	found("ada", primitive.NilObjectID)
	if _, err := s.load(ctx, missing); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Errorf("load missing: %v", err)
	}
	for _, id := range []primitive.ObjectID{{}, missing} {
		unknown := s.full
		*s.fields(&unknown).id = id
		if _, err := s.update(ctx, unknown); !errors.Is(err, mongo.ErrNoDocuments) {
			t.Errorf("update %v: %v", id, err)
		}
		if err := s.delete(ctx, id); !errors.Is(err, mongo.ErrNoDocuments) {
			t.Errorf("delete %v: %v", id, err)
		}
	}

	saved, err := s.insert(ctx, s.full)
	must(t, err)
	loaded, err := s.load(ctx, *s.fields(&s.full).id)
	must(t, err)
	if !reflect.DeepEqual(saved, s.full) || !reflect.DeepEqual(*loaded, s.full) {
		t.Errorf("inserted %+v\nsaved  %+v\nloaded %+v", s.full, saved, *loaded)
	}

	// Everything but the person is filled in, and of two as old the higher ID comes first.
	var bare R
	*s.fields(&bare).requester = "ada"
	before := time.Now().Add(-time.Second)
	filled, err := s.insert(ctx, bare)
	must(t, err)
	if f := s.fields(&filled); f.id.IsZero() || *f.status != "pending" || f.createdAt.Before(before) || !f.updatedAt.Equal(*f.createdAt) {
		t.Errorf("filled in %+v", filled)
	}
	must(t, s.delete(ctx, *s.fields(&filled).id))
	twin, newer := s.full, s.full
	*s.fields(&twin).id = primitive.NewObjectID()
	*s.fields(&newer).id, *s.fields(&newer).createdAt = primitive.NewObjectID(), s.fields(&s.full).createdAt.Add(time.Minute)
	for _, r := range []R{newer, twin} {
		_, err := s.insert(ctx, r)
		must(t, err)
	}
	fullID, twinID, newerID := *s.fields(&s.full).id, *s.fields(&twin).id, *s.fields(&newer).id
	listed(newerID, twinID, fullID)
	found(" ada ", newerID)
	found("bo", primitive.NilObjectID)
	found(" ", primitive.NilObjectID)

	decided := newer
	f := s.fields(&decided)
	*f.status, *f.reason, *f.decidedBy, *f.decidedAt, *f.updatedAt = "rejected", "no", "owner", time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC), time.Time{}
	updated, err := s.update(ctx, decided)
	must(t, err)
	if s.fields(&updated).updatedAt.Before(before) {
		t.Errorf("updatedAt not filled in: %+v", updated)
	}
	*f.updatedAt = *f.decidedAt
	_, err = s.update(ctx, decided)
	must(t, err)
	if loaded, err = s.load(ctx, newerID); err != nil || !reflect.DeepEqual(*loaded, decided) {
		t.Errorf("updated %+v\nloaded  %+v (%v)", decided, loaded, err)
	}
	listed(twinID, fullID)
	found("ada", twinID)

	must(t, s.delete(ctx, twinID))
	found("ada", fullID)
	must(t, s.delete(ctx, fullID))
	found("ada", primitive.NilObjectID)
	listed()
}
