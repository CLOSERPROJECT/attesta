package taxonomy_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/mongoenv"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestMemoryStore(t *testing.T) {
	contract(t, taxonomy.NewMemoryStore())
	replaceContract(t, taxonomy.NewMemoryStore())
}

func TestMongoStore(t *testing.T) {
	db := mongoDatabase(t)
	store := taxonomy.NewMongoStore(db)
	// The unique slugs are indexes, which seeding makes.
	must(t, store.Replace(t.Context(), nil, nil))
	contract(t, store)
	replaceContract(t, store)
}

// A replacement that fails leaves the old records.
func replaceContract(t *testing.T, store taxonomy.Store) {
	ctx := t.Context()
	subject := taxonomy.New(store, languages, nil)
	kept := []taxonomy.Category{{Slug: "kept", Names: english("Kept"), Icon: "weee", SortOrder: 1}}
	must(t, store.Replace(ctx, kept, nil))
	if !kept[0].ID.IsZero() {
		t.Error("Replace changed the caller's records")
	}
	twice := []taxonomy.Category{{Slug: "a"}, {Slug: "a"}}
	subTwice := []taxonomy.SubCategory{{CategorySlug: "a", Slug: "s"}, {CategorySlug: "a", Slug: "s"}}
	for range 2 {
		refused(t, "category twice", store.Replace(ctx, twice, nil), taxonomy.ErrSlugExists)
		refused(t, "sub-category twice", store.Replace(ctx, twice[:1], subTwice), taxonomy.ErrSlugExists)
	}
	if got := outline(t, subject); got != "kept[]" {
		t.Errorf("tree = %s", got)
	}
}

// The documents already stored have these names, whatever the fields are called in Go.
func TestMongoStoreFieldNames(t *testing.T) {
	db := mongoDatabase(t)
	subject := taxonomy.New(taxonomy.NewMongoStore(db), languages, nil)
	ctx := t.Context()
	must(t, subject.AddCategory(ctx, english("Energy"), "weee"))
	must(t, subject.AddSubCategory(ctx, "energy", english("Solar"), english("Panels"), "pcb"))

	document := func(collection string) map[string]any {
		var found bson.M
		must(t, db.Collection(collection).FindOne(ctx, bson.M{}).Decode(&found))
		delete(found, "_id")
		return found
	}
	want := bson.M{"names": bson.M{"en": "Energy"}, "icon": "weee", "slug": "energy", "sortOrder": int32(1)}
	if got := document("categories"); !reflect.DeepEqual(got, map[string]any(want)) {
		t.Errorf("category = %v", got)
	}
	want = bson.M{"names": bson.M{"en": "Solar"}, "descriptions": bson.M{"en": "Panels"}, "icon": "pcb", "slug": "solar", "categorySlug": "energy", "sortOrder": int32(1)}
	if got := document("sub_categories"); !reflect.DeepEqual(got, map[string]any(want)) {
		t.Errorf("sub-category = %v", got)
	}
}

func TestMongoStoreRefusesUnreadableDocuments(t *testing.T) {
	db := mongoDatabase(t)
	_, err := db.Collection("categories").InsertOne(t.Context(), bson.M{"slug": "broken", "sortOrder": "first"})
	must(t, err)
	if _, err := taxonomy.New(taxonomy.NewMongoStore(db), languages, nil).Tree(t.Context(), "en"); err == nil {
		t.Error("read a broken category")
	}
}

func TestMongoStoreReportsAnUnreachableServer(t *testing.T) {
	client, err := mongo.Connect(t.Context(), options.Client().ApplyURI("mongodb://127.0.0.1:1/?serverSelectionTimeoutMS=20"))
	must(t, err)
	t.Cleanup(func() { _ = client.Disconnect(context.Background()) })
	store := taxonomy.NewMongoStore(client.Database("none"))
	subject := taxonomy.New(store, languages, nil)
	ctx := t.Context()

	text := localized.Text{"en": "A"}
	category := func(_ taxonomy.Category, err error) error { return err }
	_, treeErr := subject.Tree(ctx, "en")
	for what, err := range map[string]error{
		"tree":               treeErr,
		"category":           category(subject.Category(ctx, "a")),
		"add":                subject.AddCategory(ctx, text, "weee"),
		"add sub":            subject.AddSubCategory(ctx, "a", text, nil, "weee"),
		"edit":               subject.EditCategory(ctx, "a", text, "weee"),
		"edit sub":           subject.EditSubCategory(ctx, "a", "b", text, nil, "weee"),
		"move":               subject.MoveCategory(ctx, "a", "up"),
		"move sub":           subject.MoveSubCategory(ctx, "a", "b", "up"),
		"delete":             subject.DeleteCategory(ctx, "a"),
		"bootstrap":          subject.Bootstrap(ctx, "../../config"),
		"seed":               subject.Seed(ctx, "", "../../config"),
		"update":             store.UpdateCategory(ctx, taxonomy.Category{}),
		"delete sub":         store.DeleteSubCategory(ctx, "a", "b"),
		"delete in a delete": store.DeleteCategory(ctx, "a"),
	} {
		if err == nil || errors.Is(err, taxonomy.ErrNotFound) {
			t.Errorf("%s: err = %v", what, err)
		}
	}
}

// mongoDatabase is an empty database that the test drops, on the server of MONGODB_URI.
func mongoDatabase(t *testing.T) *mongo.Database {
	t.Helper()
	if os.Getenv("MONGODB_URI") == "" {
		t.Skip("MONGODB_URI not set")
	}
	client, err := mongo.Connect(t.Context(), options.Client().ApplyURI(mongoenv.URI()).SetServerSelectionTimeout(5*time.Second))
	must(t, err)
	db := client.Database(fmt.Sprintf("attesta_taxonomy_%d", time.Now().UnixNano()))
	t.Cleanup(func() {
		_ = db.Drop(context.Background())
		_ = client.Disconnect(context.Background())
	})
	return db
}
