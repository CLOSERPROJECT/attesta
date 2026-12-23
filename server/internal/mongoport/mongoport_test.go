package mongoport_test

import (
	"context"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/CLOSERPROJECT/attesta/server/internal/mongoport"
)

// Nothing listens on the port, so every operation has to come back with the
// driver's error.
func unreachable(t *testing.T) mongoport.Database {
	t.Helper()
	client, err := mongo.Connect(context.Background(), options.Client().
		ApplyURI("mongodb://127.0.0.1:1/?directConnection=true").
		SetServerSelectionTimeout(time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Disconnect(context.Background()) })
	return mongoport.New(client.Database("unreachable"))
}

func TestDriverErrorsReachTheCaller(t *testing.T) {
	ctx := context.Background()
	db := unreachable(t)
	coll := db.Collection("things")
	var out bson.M
	calls := map[string]func() error{
		"InsertOne": func() error { _, err := coll.InsertOne(ctx, bson.M{}); return err },
		"FindOne":   func() error { return coll.FindOne(ctx, bson.M{}).Decode(&out) },
		"Find": func() error {
			cursor, err := coll.Find(ctx, bson.M{})
			if cursor != nil {
				t.Errorf("Find returned a cursor with its error: %#v", cursor)
			}
			return err
		},
		"UpdateOne":  func() error { _, err := coll.UpdateOne(ctx, bson.M{}, bson.M{"$set": bson.M{"a": 1}}); return err },
		"DeleteOne":  func() error { _, err := coll.DeleteOne(ctx, bson.M{}); return err },
		"DeleteMany": func() error { _, err := coll.DeleteMany(ctx, bson.M{}); return err },
		"FindOneAndUpdate": func() error {
			return coll.FindOneAndUpdate(ctx, bson.M{}, bson.M{"$set": bson.M{"a": 1}}).Decode(&out)
		},
		"CreateIndexes": func() error {
			return coll.CreateIndexes(ctx, []mongo.IndexModel{{Keys: bson.D{{Key: "a", Value: 1}}}})
		},
		"RenameCollection": func() error { return db.RenameCollection(ctx, "from", "to", true) },
	}
	for name, call := range calls {
		if err := call(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestRenameCollectionRejectsMissingInput(t *testing.T) {
	ctx := context.Background()
	if err := mongoport.New(nil).RenameCollection(ctx, "from", "to", false); err == nil {
		t.Error("nil database: no error")
	}
	if err := unreachable(t).RenameCollection(ctx, " ", "to", false); err == nil {
		t.Error("empty name: no error")
	}
}
