package mongotest_test

import (
	"context"
	"errors"
	"testing"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/CLOSERPROJECT/attesta/server/internal/mongoport"
	"github.com/CLOSERPROJECT/attesta/server/internal/mongoport/mongotest"
)

func TestUnconfiguredCollection(t *testing.T) {
	ctx := context.Background()
	db := &mongotest.Database{}
	coll := db.Collection("things")

	if _, err := coll.InsertOne(ctx, "doc"); err != nil {
		t.Fatal(err)
	}
	if err := coll.FindOne(ctx, "f").Decode(nil); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatalf("FindOne = %v", err)
	}
	if _, err := coll.Find(ctx, "f"); err == nil {
		t.Fatal("Find: no error")
	}
	if _, err := coll.UpdateOne(ctx, "f", "u"); err != nil {
		t.Fatal(err)
	}
	if _, err := coll.DeleteOne(ctx, "one"); err != nil {
		t.Fatal(err)
	}
	if _, err := coll.DeleteMany(ctx, "many"); err != nil {
		t.Fatal(err)
	}
	if err := coll.FindOneAndUpdate(ctx, "f", "u").Decode(nil); err != nil {
		t.Fatal(err)
	}
	if err := coll.CreateIndexes(ctx, nil); err != nil {
		t.Fatal(err)
	}

	got := db.Collections["things"]
	if len(got.InsertDocuments) != 1 || len(got.FindOptionsCalls) != 1 || len(got.UpdateOneFilters) != 1 ||
		len(got.DeleteOneFilters) != 1 || len(got.DeleteManyFilters) != 1 || len(got.CreateIndexesModels) != 1 {
		t.Fatalf("recorded %#v", got)
	}
}

func TestConfiguredCollection(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("boom")
	single := mongotest.SingleResult{DecodeFn: func(interface{}) error { return boom }}
	coll := &mongotest.Collection{
		InsertOneFn: func(context.Context, interface{}, ...*options.InsertOneOptions) (*mongo.InsertOneResult, error) {
			return nil, boom
		},
		FindOneFn: func(context.Context, interface{}, ...*options.FindOneOptions) mongoport.SingleResult { return single },
		FindFn: func(context.Context, interface{}, ...*options.FindOptions) (mongoport.Cursor, error) {
			return nil, boom
		},
		UpdateOneFn: func(context.Context, interface{}, interface{}, ...*options.UpdateOptions) (*mongo.UpdateResult, error) {
			return nil, boom
		},
		DeleteOneFn: func(context.Context, interface{}, ...*options.DeleteOptions) (*mongo.DeleteResult, error) {
			return nil, boom
		},
		DeleteManyFn: func(context.Context, interface{}, ...*options.DeleteOptions) (*mongo.DeleteResult, error) {
			return nil, boom
		},
		FindOneAndUpdateFn: func(context.Context, interface{}, interface{}, ...*options.FindOneAndUpdateOptions) mongoport.SingleResult {
			return single
		},
		CreateIndexesFn: func(context.Context, []mongo.IndexModel) error { return boom },
	}

	_, insertErr := coll.InsertOne(ctx, nil)
	_, findErr := coll.Find(ctx, nil)
	_, updateErr := coll.UpdateOne(ctx, nil, nil)
	_, deleteOneErr := coll.DeleteOne(ctx, nil)
	_, deleteManyErr := coll.DeleteMany(ctx, nil)
	for i, err := range []error{
		insertErr, findErr, updateErr, deleteOneErr, deleteManyErr,
		coll.FindOne(ctx, nil).Decode(nil),
		coll.FindOneAndUpdate(ctx, nil, nil).Decode(nil),
		coll.CreateIndexes(ctx, nil),
	} {
		if !errors.Is(err, boom) {
			t.Errorf("call %d = %v", i, err)
		}
	}
}

func TestRenameCollection(t *testing.T) {
	ctx := context.Background()
	db := &mongotest.Database{}
	if err := db.RenameCollection(ctx, "a", "b", false); err == nil {
		t.Fatal("missing source: no error")
	}
	a := db.Collection("a")
	db.Collection("b")
	if err := db.RenameCollection(ctx, "a", "b", false); err == nil {
		t.Fatal("existing target: no error")
	}
	if err := db.RenameCollection(ctx, "a", "b", true); err != nil {
		t.Fatal(err)
	}
	if db.Collection("b") != a || len(db.Renames) != 3 {
		t.Fatalf("after rename: %#v", db)
	}
}

func TestCursor(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("boom")
	cursor := &mongotest.Cursor{
		Items:       []interface{}{"one", "two", 3},
		DecodeErrAt: map[int]error{1: boom},
		IterErr:     boom,
	}
	var got []error
	var first string
	for cursor.Next(ctx) {
		var s string
		err := cursor.Decode(&s)
		got = append(got, err)
		if len(got) == 1 {
			first = s
		}
	}
	if len(got) != 3 || first != "one" || got[0] != nil || !errors.Is(got[1], boom) || got[2] == nil {
		t.Fatalf("decoded %q, errors %v", first, got)
	}
	if !errors.Is(cursor.Err(), boom) || cursor.Close(ctx) != nil {
		t.Fatal("Err or Close")
	}
}
