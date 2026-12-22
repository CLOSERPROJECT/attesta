package main

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/CLOSERPROJECT/attesta/server/internal/mongoport"

	"github.com/CLOSERPROJECT/attesta/server/internal/mongoport/mongotest"
)

func TestMongoStoreEnsureTaxonomyIndexes(t *testing.T) {
	categories := &mongotest.Collection{}
	subs := &mongotest.Collection{}
	db := &mongotest.Database{Collections: map[string]*mongotest.Collection{
		collectionCategories:    categories,
		collectionSubCategories: subs,
	}}
	store := &MongoStore{dbPort: db}

	if err := store.EnsureTaxonomyIndexes(t.Context()); err != nil {
		t.Fatalf("EnsureTaxonomyIndexes: %v", err)
	}
	if len(categories.CreateIndexesModels) != 1 || len(categories.CreateIndexesModels[0]) != 1 {
		t.Fatalf("categories indexes = %#v", categories.CreateIndexesModels)
	}
	catKeys := categories.CreateIndexesModels[0][0].Keys
	if !reflect.DeepEqual(catKeys, bson.D{{Key: "slug", Value: 1}}) {
		t.Fatalf("category index keys = %#v", catKeys)
	}
	if categories.CreateIndexesModels[0][0].Options == nil || !*categories.CreateIndexesModels[0][0].Options.Unique {
		t.Fatal("expected unique category slug index")
	}
	if len(subs.CreateIndexesModels) != 1 || len(subs.CreateIndexesModels[0]) != 1 {
		t.Fatalf("sub indexes = %#v", subs.CreateIndexesModels)
	}
	subKeys := subs.CreateIndexesModels[0][0].Keys
	wantSubKeys := bson.D{{Key: "categorySlug", Value: 1}, {Key: "slug", Value: 1}}
	if !reflect.DeepEqual(subKeys, wantSubKeys) {
		t.Fatalf("sub index keys = %#v", subKeys)
	}
}

func TestMongoStoreReplaceTaxonomyStagesThenRenames(t *testing.T) {
	liveCats := &mongotest.Collection{}
	liveSubs := &mongotest.Collection{}
	stagingCats := &mongotest.Collection{}
	stagingSubs := &mongotest.Collection{}
	db := &mongotest.Database{Collections: map[string]*mongotest.Collection{
		collectionCategories:           liveCats,
		collectionSubCategories:        liveSubs,
		collectionCategoriesStaging:    stagingCats,
		collectionSubCategoriesStaging: stagingSubs,
	}}
	store := &MongoStore{dbPort: db}

	err := store.ReplaceTaxonomy(t.Context(), []Category{
		{Slug: "supply-chain", Names: english("Supply Chain"), Icon: "batch-traceability", SortOrder: 1},
	}, []SubCategory{
		{CategorySlug: "supply-chain", Slug: "procurement", Names: english("Procurement"), Icon: "procurement-workflow", SortOrder: 1},
	})
	if err != nil {
		t.Fatalf("ReplaceTaxonomy: %v", err)
	}
	if len(liveCats.DeleteManyFilters) != 0 || len(liveCats.InsertDocuments) != 0 {
		t.Fatal("live categories must not be written directly")
	}
	if len(liveSubs.DeleteManyFilters) != 0 || len(liveSubs.InsertDocuments) != 0 {
		t.Fatal("live sub_categories must not be written directly")
	}
	if len(stagingCats.DeleteManyFilters) != 1 || len(stagingCats.InsertDocuments) != 1 {
		t.Fatalf("staging categories delete=%d insert=%d", len(stagingCats.DeleteManyFilters), len(stagingCats.InsertDocuments))
	}
	if len(stagingSubs.DeleteManyFilters) != 1 || len(stagingSubs.InsertDocuments) != 1 {
		t.Fatalf("staging subs delete=%d insert=%d", len(stagingSubs.DeleteManyFilters), len(stagingSubs.InsertDocuments))
	}
	cat := stagingCats.InsertDocuments[0].(Category)
	if cat.ID.IsZero() || cat.Slug != "supply-chain" {
		t.Fatalf("inserted category = %#v", cat)
	}
	if len(db.Renames) != 2 {
		t.Fatalf("renameCalls = %#v, want 2", db.Renames)
	}
	if db.Renames[0].From != collectionCategoriesStaging || db.Renames[0].To != collectionCategories || !db.Renames[0].DropTarget {
		t.Fatalf("categories rename = %#v", db.Renames[0])
	}
	if db.Renames[1].From != collectionSubCategoriesStaging || db.Renames[1].To != collectionSubCategories || !db.Renames[1].DropTarget {
		t.Fatalf("sub_categories rename = %#v", db.Renames[1])
	}
}

func TestMongoStoreReplaceTaxonomyLeavesLiveIntactWhenStagingInsertFails(t *testing.T) {
	insertErr := errors.New("staging insert failed")
	liveCats := &mongotest.Collection{}
	liveSubs := &mongotest.Collection{}
	stagingCats := &mongotest.Collection{
		InsertOneFn: func(ctx context.Context, document interface{}, opts ...*options.InsertOneOptions) (*mongo.InsertOneResult, error) {
			return nil, insertErr
		},
	}
	stagingSubs := &mongotest.Collection{}
	db := &mongotest.Database{Collections: map[string]*mongotest.Collection{
		collectionCategories:           liveCats,
		collectionSubCategories:        liveSubs,
		collectionCategoriesStaging:    stagingCats,
		collectionSubCategoriesStaging: stagingSubs,
	}}
	store := &MongoStore{dbPort: db}

	err := store.ReplaceTaxonomy(t.Context(), []Category{
		{Slug: "supply-chain", Names: english("Supply Chain"), Icon: "batch-traceability", SortOrder: 1},
	}, nil)
	if !errors.Is(err, insertErr) {
		t.Fatalf("err = %v, want %v", err, insertErr)
	}
	if len(liveCats.DeleteManyFilters) != 0 || len(liveSubs.DeleteManyFilters) != 0 {
		t.Fatalf("live collections must not be cleared on staging failure; cats=%d subs=%d",
			len(liveCats.DeleteManyFilters), len(liveSubs.DeleteManyFilters))
	}
	if len(liveCats.InsertDocuments) != 0 || len(liveSubs.InsertDocuments) != 0 {
		t.Fatal("live collections must not receive inserts on staging failure")
	}
	if len(db.Renames) != 0 {
		t.Fatalf("rename must not run on staging failure, got %#v", db.Renames)
	}
}

func TestMongoStoreDeleteCategoryRefusesChildren(t *testing.T) {
	categories := &mongotest.Collection{}
	subs := &mongotest.Collection{
		FindOneFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
			return mongotest.SingleResult{DecodeFn: func(v interface{}) error {
				*(v.(*SubCategory)) = SubCategory{Slug: "procurement", CategorySlug: "supply-chain"}
				return nil
			}}
		},
	}
	db := &mongotest.Database{Collections: map[string]*mongotest.Collection{
		collectionCategories:    categories,
		collectionSubCategories: subs,
	}}
	store := &MongoStore{dbPort: db}

	if err := store.DeleteCategory(t.Context(), "supply-chain"); !errors.Is(err, ErrCategoryHasSubCategories) {
		t.Fatalf("err = %v, want ErrCategoryHasSubCategories", err)
	}
	if len(categories.DeleteOneFilters) != 0 {
		t.Fatal("DeleteOne should not run when children exist")
	}
}

func TestMongoStoreDeleteCategoryWhenEmpty(t *testing.T) {
	categories := &mongotest.Collection{
		DeleteOneFn: func(ctx context.Context, filter interface{}, opts ...*options.DeleteOptions) (*mongo.DeleteResult, error) {
			return &mongo.DeleteResult{DeletedCount: 1}, nil
		},
	}
	subs := &mongotest.Collection{
		FindOneFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
			return mongotest.SingleResult{Err: mongo.ErrNoDocuments}
		},
	}
	db := &mongotest.Database{Collections: map[string]*mongotest.Collection{
		collectionCategories:    categories,
		collectionSubCategories: subs,
	}}
	store := &MongoStore{dbPort: db}

	if err := store.DeleteCategory(t.Context(), "supply-chain"); err != nil {
		t.Fatalf("DeleteCategory: %v", err)
	}
	if len(categories.DeleteOneFilters) != 1 {
		t.Fatalf("expected DeleteOne, got %d", len(categories.DeleteOneFilters))
	}
}

func TestMongoStoreGetCategoryBySlug(t *testing.T) {
	want := Category{ID: primitive.NewObjectID(), Slug: "supply-chain", Names: english("Supply Chain"), Icon: "batch-traceability"}
	categories := &mongotest.Collection{
		FindOneFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
			return mongotest.SingleResult{DecodeFn: func(v interface{}) error {
				*(v.(*Category)) = want
				return nil
			}}
		},
	}
	db := &mongotest.Database{Collections: map[string]*mongotest.Collection{
		collectionCategories: categories,
	}}
	store := &MongoStore{dbPort: db}

	got, err := store.GetCategoryBySlug(t.Context(), "supply-chain")
	if err != nil {
		t.Fatalf("GetCategoryBySlug: %v", err)
	}
	if !reflect.DeepEqual(*got, want) {
		t.Fatalf("got %#v want %#v", *got, want)
	}
}

func TestMongoStoreListAndGetAndDeleteSubCategory(t *testing.T) {
	want := SubCategory{
		ID:           primitive.NewObjectID(),
		CategorySlug: "supply-chain",
		Slug:         "procurement",
		Names:        english("Procurement"),
		Icon:         "procurement-workflow",
		SortOrder:    1,
	}
	subs := &mongotest.Collection{
		FindFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoport.Cursor, error) {
			return &mongotest.Cursor{Items: []interface{}{want}}, nil
		},
		FindOneFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
			return mongotest.SingleResult{DecodeFn: func(v interface{}) error {
				*(v.(*SubCategory)) = want
				return nil
			}}
		},
		DeleteOneFn: func(ctx context.Context, filter interface{}, opts ...*options.DeleteOptions) (*mongo.DeleteResult, error) {
			return &mongo.DeleteResult{DeletedCount: 1}, nil
		},
	}
	db := &mongotest.Database{Collections: map[string]*mongotest.Collection{
		collectionSubCategories: subs,
	}}
	store := &MongoStore{dbPort: db}

	listed, err := store.ListSubCategories(t.Context(), "supply-chain")
	if err != nil {
		t.Fatalf("ListSubCategories: %v", err)
	}
	if len(listed) != 1 || listed[0].Slug != "procurement" {
		t.Fatalf("listed = %#v", listed)
	}

	got, err := store.GetSubCategoryBySlug(t.Context(), "supply-chain", "procurement")
	if err != nil {
		t.Fatalf("GetSubCategoryBySlug: %v", err)
	}
	if !reflect.DeepEqual(*got, want) {
		t.Fatalf("got %#v", got)
	}

	if err := store.DeleteSubCategory(t.Context(), "supply-chain", "procurement"); err != nil {
		t.Fatalf("DeleteSubCategory: %v", err)
	}

	subs.DeleteOneFn = func(ctx context.Context, filter interface{}, opts ...*options.DeleteOptions) (*mongo.DeleteResult, error) {
		return &mongo.DeleteResult{DeletedCount: 0}, nil
	}
	if err := store.DeleteSubCategory(t.Context(), "supply-chain", "missing"); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatalf("missing delete err = %v", err)
	}
}

func TestMongoStoreListCategoriesUsesSort(t *testing.T) {
	want := []Category{
		{Slug: "recycling-and-recovery", SortOrder: 1},
		{Slug: "supply-chain", SortOrder: 2},
	}
	categories := &mongotest.Collection{
		FindFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoport.Cursor, error) {
			return &mongotest.Cursor{Items: []interface{}{want[0], want[1]}}, nil
		},
	}
	db := &mongotest.Database{Collections: map[string]*mongotest.Collection{
		collectionCategories: categories,
	}}
	store := &MongoStore{dbPort: db}

	got, err := store.ListCategories(t.Context())
	if err != nil {
		t.Fatalf("ListCategories: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v", got)
	}
	if len(categories.FindOptionsCalls) != 1 || len(categories.FindOptionsCalls[0]) != 1 {
		t.Fatalf("find options = %#v", categories.FindOptionsCalls)
	}
}

func TestMongoStoreTaxonomyErrorPaths(t *testing.T) {
	findErr := errors.New("find failed")
	indexErr := errors.New("index failed")
	deleteErr := errors.New("delete failed")
	insertErr := errors.New("insert failed")

	t.Run("EnsureTaxonomyIndexes category error", func(t *testing.T) {
		categories := &mongotest.Collection{
			CreateIndexesFn: func(ctx context.Context, models []mongo.IndexModel) error { return indexErr },
		}
		store := &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionCategories:    categories,
			collectionSubCategories: &mongotest.Collection{},
		}}}
		if err := store.EnsureTaxonomyIndexes(t.Context()); !errors.Is(err, indexErr) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("ListCategories find error", func(t *testing.T) {
		categories := &mongotest.Collection{
			FindFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoport.Cursor, error) {
				return nil, findErr
			},
		}
		store := &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionCategories: categories,
		}}}
		if _, err := store.ListCategories(t.Context()); !errors.Is(err, findErr) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("ListCategories cursor error", func(t *testing.T) {
		cursorErr := errors.New("cursor iteration failed")
		categories := &mongotest.Collection{
			FindFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoport.Cursor, error) {
				return &mongotest.Cursor{
					Items:   []interface{}{Category{Slug: "supply-chain", Names: english("Supply Chain"), Icon: "weee"}},
					IterErr: cursorErr,
				}, nil
			},
		}
		store := &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionCategories: categories,
		}}}
		if _, err := store.ListCategories(t.Context()); !errors.Is(err, cursorErr) {
			t.Fatalf("err = %v, want %v", err, cursorErr)
		}
	})

	t.Run("ListCategories decode error", func(t *testing.T) {
		categories := &mongotest.Collection{
			FindFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoport.Cursor, error) {
				return &mongotest.Cursor{Items: []interface{}{"bad"}}, nil
			},
		}
		store := &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionCategories: categories,
		}}}
		if _, err := store.ListCategories(t.Context()); err == nil {
			t.Fatal("expected decode error")
		}
	})

	t.Run("GetCategoryBySlug error", func(t *testing.T) {
		categories := &mongotest.Collection{
			FindOneFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
				return mongotest.SingleResult{Err: findErr}
			},
		}
		store := &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionCategories: categories,
		}}}
		if _, err := store.GetCategoryBySlug(t.Context(), "x"); !errors.Is(err, findErr) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("DeleteCategory child lookup error", func(t *testing.T) {
		subs := &mongotest.Collection{
			FindOneFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
				return mongotest.SingleResult{Err: findErr}
			},
		}
		store := &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionCategories:    &mongotest.Collection{},
			collectionSubCategories: subs,
		}}}
		if err := store.DeleteCategory(t.Context(), "x"); !errors.Is(err, findErr) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("DeleteCategory missing", func(t *testing.T) {
		subs := &mongotest.Collection{
			FindOneFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
				return mongotest.SingleResult{Err: mongo.ErrNoDocuments}
			},
		}
		categories := &mongotest.Collection{
			DeleteOneFn: func(ctx context.Context, filter interface{}, opts ...*options.DeleteOptions) (*mongo.DeleteResult, error) {
				return &mongo.DeleteResult{DeletedCount: 0}, nil
			},
		}
		store := &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionCategories:    categories,
			collectionSubCategories: subs,
		}}}
		if err := store.DeleteCategory(t.Context(), "missing"); !errors.Is(err, mongo.ErrNoDocuments) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("DeleteCategory delete error", func(t *testing.T) {
		subs := &mongotest.Collection{
			FindOneFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
				return mongotest.SingleResult{Err: mongo.ErrNoDocuments}
			},
		}
		categories := &mongotest.Collection{
			DeleteOneFn: func(ctx context.Context, filter interface{}, opts ...*options.DeleteOptions) (*mongo.DeleteResult, error) {
				return nil, deleteErr
			},
		}
		store := &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionCategories:    categories,
			collectionSubCategories: subs,
		}}}
		if err := store.DeleteCategory(t.Context(), "x"); !errors.Is(err, deleteErr) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("ListSubCategories find error", func(t *testing.T) {
		subs := &mongotest.Collection{
			FindFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoport.Cursor, error) {
				return nil, findErr
			},
		}
		store := &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionSubCategories: subs,
		}}}
		if _, err := store.ListSubCategories(t.Context(), "x"); !errors.Is(err, findErr) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("ListSubCategories cursor error", func(t *testing.T) {
		cursorErr := errors.New("sub cursor iteration failed")
		subs := &mongotest.Collection{
			FindFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoport.Cursor, error) {
				return &mongotest.Cursor{
					Items:   []interface{}{SubCategory{CategorySlug: "x", Slug: "y", Names: english("Y"), Icon: "weee"}},
					IterErr: cursorErr,
				}, nil
			},
		}
		store := &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionSubCategories: subs,
		}}}
		if _, err := store.ListSubCategories(t.Context(), "x"); !errors.Is(err, cursorErr) {
			t.Fatalf("err = %v, want %v", err, cursorErr)
		}
	})

	t.Run("ListSubCategories decode error", func(t *testing.T) {
		subs := &mongotest.Collection{
			FindFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoport.Cursor, error) {
				return &mongotest.Cursor{Items: []interface{}{"bad"}}, nil
			},
		}
		store := &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionSubCategories: subs,
		}}}
		if _, err := store.ListSubCategories(t.Context(), "x"); err == nil {
			t.Fatal("expected decode error")
		}
	})

	t.Run("GetSubCategoryBySlug error", func(t *testing.T) {
		subs := &mongotest.Collection{
			FindOneFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
				return mongotest.SingleResult{Err: findErr}
			},
		}
		store := &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionSubCategories: subs,
		}}}
		if _, err := store.GetSubCategoryBySlug(t.Context(), "x", "y"); !errors.Is(err, findErr) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("DeleteSubCategory error", func(t *testing.T) {
		subs := &mongotest.Collection{
			DeleteOneFn: func(ctx context.Context, filter interface{}, opts ...*options.DeleteOptions) (*mongo.DeleteResult, error) {
				return nil, deleteErr
			},
		}
		store := &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionSubCategories: subs,
		}}}
		if err := store.DeleteSubCategory(t.Context(), "x", "y"); !errors.Is(err, deleteErr) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("ReplaceTaxonomy validation and write errors", func(t *testing.T) {
		store := &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionCategoriesStaging:    &mongotest.Collection{},
			collectionSubCategoriesStaging: &mongotest.Collection{},
		}}}
		if err := store.ReplaceTaxonomy(t.Context(), []Category{{Names: english("x"), Icon: "weee"}}, nil); err == nil {
			t.Fatal("expected missing slug")
		}
		if err := store.ReplaceTaxonomy(t.Context(), []Category{{Slug: "x", Icon: "bad"}}, nil); err == nil {
			t.Fatal("expected bad icon")
		}
		if err := store.ReplaceTaxonomy(t.Context(), nil, []SubCategory{{Slug: "y", Icon: "weee"}}); err == nil {
			t.Fatal("expected missing parent")
		}
		if err := store.ReplaceTaxonomy(t.Context(), nil, []SubCategory{{CategorySlug: "x", Slug: "y", Icon: "bad"}}); err == nil {
			t.Fatal("expected bad sub icon")
		}

		stagingCats := &mongotest.Collection{
			DeleteManyFn: func(ctx context.Context, filter interface{}, opts ...*options.DeleteOptions) (*mongo.DeleteResult, error) {
				return nil, deleteErr
			},
		}
		store = &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionCategoriesStaging:    stagingCats,
			collectionSubCategoriesStaging: &mongotest.Collection{},
		}}}
		if err := store.ReplaceTaxonomy(t.Context(), nil, nil); !errors.Is(err, deleteErr) {
			t.Fatalf("err = %v", err)
		}

		stagingCats = &mongotest.Collection{}
		stagingSubs := &mongotest.Collection{
			DeleteManyFn: func(ctx context.Context, filter interface{}, opts ...*options.DeleteOptions) (*mongo.DeleteResult, error) {
				return nil, deleteErr
			},
		}
		store = &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionCategoriesStaging:    stagingCats,
			collectionSubCategoriesStaging: stagingSubs,
		}}}
		if err := store.ReplaceTaxonomy(t.Context(), nil, nil); !errors.Is(err, deleteErr) {
			t.Fatalf("err = %v", err)
		}

		stagingCats = &mongotest.Collection{
			InsertOneFn: func(ctx context.Context, document interface{}, opts ...*options.InsertOneOptions) (*mongo.InsertOneResult, error) {
				return nil, insertErr
			},
		}
		store = &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionCategoriesStaging:    stagingCats,
			collectionSubCategoriesStaging: &mongotest.Collection{},
		}}}
		if err := store.ReplaceTaxonomy(t.Context(), []Category{{Slug: "x", Names: english("X"), Icon: "weee"}}, nil); !errors.Is(err, insertErr) {
			t.Fatalf("err = %v", err)
		}

		stagingCats = &mongotest.Collection{}
		stagingSubs = &mongotest.Collection{
			InsertOneFn: func(ctx context.Context, document interface{}, opts ...*options.InsertOneOptions) (*mongo.InsertOneResult, error) {
				return nil, insertErr
			},
		}
		store = &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionCategoriesStaging:    stagingCats,
			collectionSubCategoriesStaging: stagingSubs,
		}}}
		if err := store.ReplaceTaxonomy(t.Context(), nil, []SubCategory{{CategorySlug: "x", Slug: "y", Names: english("Y"), Icon: "weee"}}); !errors.Is(err, insertErr) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestMemoryStoreReplaceTaxonomyValidation(t *testing.T) {
	store := NewMemoryStore()
	if err := store.ReplaceTaxonomy(t.Context(), []Category{{Names: english("X"), Icon: "weee"}}, nil); err == nil {
		t.Fatal("expected missing category slug")
	}
	if err := store.ReplaceTaxonomy(t.Context(), nil, []SubCategory{{Slug: "y", Icon: "weee"}}); err == nil {
		t.Fatal("expected missing parent slug")
	}
	if err := store.DeleteCategory(t.Context(), "missing"); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatalf("err = %v", err)
	}

	// Cover ensureTaxonomyMaps nil-map branches via zero-value store.
	raw := &MemoryStore{}
	if err := raw.ReplaceTaxonomy(t.Context(), []Category{{Slug: "x", Names: english("X"), Icon: "weee", SortOrder: 1}}, nil); err != nil {
		t.Fatalf("ReplaceTaxonomy on zero store: %v", err)
	}
	cats, err := raw.ListCategories(t.Context())
	if err != nil || len(cats) != 1 {
		t.Fatalf("cats = %#v err=%v", cats, err)
	}
	all, err := raw.ListSubCategories(t.Context(), "")
	if err != nil || len(all) != 0 {
		t.Fatalf("subs = %#v err=%v", all, err)
	}
}

func TestMongoStoreCreateUpdateReorderCategory(t *testing.T) {
	categories := &mongotest.Collection{
		FindOneFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
			return mongotest.SingleResult{Err: mongo.ErrNoDocuments}
		},
	}
	db := &mongotest.Database{Collections: map[string]*mongotest.Collection{
		collectionCategories: categories,
	}}
	store := &MongoStore{dbPort: db}

	if _, err := store.CreateCategory(t.Context(), Category{Names: english("X"), Icon: "batch-traceability"}); err == nil {
		t.Fatal("expected missing slug")
	}
	if _, err := store.CreateCategory(t.Context(), Category{Slug: "x", Names: english("X"), Icon: "nope"}); err == nil {
		t.Fatal("expected invalid icon")
	}

	created, err := store.CreateCategory(t.Context(), Category{Slug: "supply-chain", Names: english("Supply Chain"), Icon: "batch-traceability"})
	if err != nil {
		t.Fatalf("CreateCategory: %v", err)
	}
	if created.ID.IsZero() || created.SortOrder != 1 || created.Slug != "supply-chain" {
		t.Fatalf("created = %#v", created)
	}
	if len(categories.InsertDocuments) != 1 {
		t.Fatalf("inserts = %d", len(categories.InsertDocuments))
	}

	categories.FindOneFn = func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
		return mongotest.SingleResult{DecodeFn: func(v interface{}) error {
			*(v.(*Category)) = Category{Slug: "supply-chain", Names: english("Supply Chain"), Icon: "batch-traceability", SortOrder: 3}
			return nil
		}}
	}
	created2, err := store.CreateCategory(t.Context(), Category{Slug: "recycling", Names: english("Recycling"), Icon: "batch-traceability"})
	if err != nil {
		t.Fatalf("CreateCategory second: %v", err)
	}
	if created2.SortOrder != 4 {
		t.Fatalf("sortOrder = %d, want 4", created2.SortOrder)
	}

	categories.FindOneAndUpdateFn = func(ctx context.Context, filter interface{}, update interface{}, opts ...*options.FindOneAndUpdateOptions) mongoport.SingleResult {
		return mongotest.SingleResult{DecodeFn: func(v interface{}) error {
			*(v.(*Category)) = Category{Slug: "supply-chain", Names: english("Updated"), Icon: "batch-traceability", SortOrder: 1}
			return nil
		}}
	}
	updated, err := store.UpdateCategory(t.Context(), "supply-chain", english("Updated"), "batch-traceability")
	if err != nil {
		t.Fatalf("UpdateCategory: %v", err)
	}
	if updated.Names["en"] != "Updated" {
		t.Fatalf("updated = %#v", updated)
	}
	if _, err := store.UpdateCategory(t.Context(), "supply-chain", english(""), "batch-traceability"); err == nil {
		t.Fatal("expected empty name")
	}

	categories.FindFn = func(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoport.Cursor, error) {
		return &mongotest.Cursor{Items: []interface{}{
			Category{Slug: "a", SortOrder: 1},
			Category{Slug: "b", SortOrder: 2},
		}}, nil
	}
	if err := store.ReorderCategory(t.Context(), "a", "down"); err != nil {
		t.Fatalf("ReorderCategory: %v", err)
	}
	if len(categories.UpdateOneFilters) != 2 {
		t.Fatalf("updateOne calls = %d, want 2", len(categories.UpdateOneFilters))
	}
	if err := store.ReorderCategory(t.Context(), "missing", "down"); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatalf("missing reorder err = %v", err)
	}
}

func TestMongoStoreCreateUpdateReorderSubCategory(t *testing.T) {
	parent := Category{Slug: "supply-chain", Names: english("Supply Chain"), Icon: "batch-traceability"}
	categories := &mongotest.Collection{
		FindOneFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
			return mongotest.SingleResult{DecodeFn: func(v interface{}) error {
				*(v.(*Category)) = parent
				return nil
			}}
		},
	}
	subs := &mongotest.Collection{
		FindOneFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
			return mongotest.SingleResult{Err: mongo.ErrNoDocuments}
		},
	}
	db := &mongotest.Database{Collections: map[string]*mongotest.Collection{
		collectionCategories:    categories,
		collectionSubCategories: subs,
	}}
	store := &MongoStore{dbPort: db}

	if _, err := store.CreateSubCategory(t.Context(), SubCategory{Slug: "x", Names: english("X"), Icon: "procurement-workflow"}); err == nil {
		t.Fatal("expected missing parent")
	}

	created, err := store.CreateSubCategory(t.Context(), SubCategory{
		CategorySlug: "supply-chain", Slug: "procurement", Names: english("Procurement"), Icon: "procurement-workflow",
	})
	if err != nil {
		t.Fatalf("CreateSubCategory: %v", err)
	}
	if created.ID.IsZero() || created.SortOrder != 1 || created.CategorySlug != "supply-chain" {
		t.Fatalf("created = %#v", created)
	}

	subs.FindOneFn = func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
		return mongotest.SingleResult{DecodeFn: func(v interface{}) error {
			*(v.(*SubCategory)) = SubCategory{CategorySlug: "supply-chain", Slug: "procurement", SortOrder: 2}
			return nil
		}}
	}
	created2, err := store.CreateSubCategory(t.Context(), SubCategory{
		CategorySlug: "supply-chain", Slug: "shipping", Names: english("Shipping"), Icon: "procurement-workflow",
	})
	if err != nil {
		t.Fatalf("CreateSubCategory second: %v", err)
	}
	if created2.SortOrder != 3 {
		t.Fatalf("sortOrder = %d, want 3", created2.SortOrder)
	}

	subs.FindOneAndUpdateFn = func(ctx context.Context, filter interface{}, update interface{}, opts ...*options.FindOneAndUpdateOptions) mongoport.SingleResult {
		return mongotest.SingleResult{DecodeFn: func(v interface{}) error {
			*(v.(*SubCategory)) = SubCategory{
				CategorySlug: "supply-chain", Slug: "procurement", Names: english("Updated"), Icon: "procurement-workflow", Descriptions: english("d"),
			}
			return nil
		}}
	}
	updated, err := store.UpdateSubCategory(t.Context(), "supply-chain", "procurement", english("Updated"), "procurement-workflow", english("d"))
	if err != nil {
		t.Fatalf("UpdateSubCategory: %v", err)
	}
	if updated.Names["en"] != "Updated" || updated.Descriptions["en"] != "d" {
		t.Fatalf("updated = %#v", updated)
	}
	if _, err := store.UpdateSubCategory(t.Context(), "supply-chain", "procurement", english(""), "procurement-workflow", english("")); err == nil {
		t.Fatal("expected empty name")
	}

	subs.FindFn = func(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoport.Cursor, error) {
		return &mongotest.Cursor{Items: []interface{}{
			SubCategory{CategorySlug: "supply-chain", Slug: "a", SortOrder: 1},
			SubCategory{CategorySlug: "supply-chain", Slug: "b", SortOrder: 2},
		}}, nil
	}
	if err := store.ReorderSubCategory(t.Context(), "supply-chain", "a", "down"); err != nil {
		t.Fatalf("ReorderSubCategory: %v", err)
	}
	if len(subs.UpdateOneFilters) != 2 {
		t.Fatalf("updateOne calls = %d, want 2", len(subs.UpdateOneFilters))
	}
	if err := store.ReorderSubCategory(t.Context(), "supply-chain", "missing", "up"); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatalf("missing reorder err = %v", err)
	}
}

func TestMongoStoreTaxonomyMutationErrorPaths(t *testing.T) {
	findErr := errors.New("find failed")
	insertErr := errors.New("insert failed")
	updateErr := errors.New("update failed")

	t.Run("CreateCategory find max order error", func(t *testing.T) {
		categories := &mongotest.Collection{
			FindOneFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
				return mongotest.SingleResult{Err: findErr}
			},
		}
		store := &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionCategories: categories,
		}}}
		if _, err := store.CreateCategory(t.Context(), Category{Slug: "x", Names: english("X"), Icon: "batch-traceability"}); !errors.Is(err, findErr) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("CreateCategory insert error", func(t *testing.T) {
		categories := &mongotest.Collection{
			FindOneFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
				return mongotest.SingleResult{Err: mongo.ErrNoDocuments}
			},
			InsertOneFn: func(ctx context.Context, document interface{}, opts ...*options.InsertOneOptions) (*mongo.InsertOneResult, error) {
				return nil, insertErr
			},
		}
		store := &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionCategories: categories,
		}}}
		if _, err := store.CreateCategory(t.Context(), Category{Slug: "x", Names: english("X"), Icon: "batch-traceability"}); !errors.Is(err, insertErr) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("UpdateCategory not found and errors", func(t *testing.T) {
		categories := &mongotest.Collection{
			FindOneAndUpdateFn: func(ctx context.Context, filter interface{}, update interface{}, opts ...*options.FindOneAndUpdateOptions) mongoport.SingleResult {
				return mongotest.SingleResult{Err: mongo.ErrNoDocuments}
			},
		}
		store := &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionCategories: categories,
		}}}
		if _, err := store.UpdateCategory(t.Context(), "missing", english("N"), "batch-traceability"); !errors.Is(err, mongo.ErrNoDocuments) {
			t.Fatalf("err = %v", err)
		}
		if _, err := store.UpdateCategory(t.Context(), "x", english("N"), "bad-icon"); err == nil {
			t.Fatal("expected invalid icon")
		}
		categories.FindOneAndUpdateFn = func(ctx context.Context, filter interface{}, update interface{}, opts ...*options.FindOneAndUpdateOptions) mongoport.SingleResult {
			return mongotest.SingleResult{Err: updateErr}
		}
		if _, err := store.UpdateCategory(t.Context(), "x", english("N"), "batch-traceability"); !errors.Is(err, updateErr) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("CreateSubCategory parent and insert errors", func(t *testing.T) {
		categories := &mongotest.Collection{
			FindOneFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
				return mongotest.SingleResult{Err: mongo.ErrNoDocuments}
			},
		}
		store := &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionCategories:    categories,
			collectionSubCategories: &mongotest.Collection{},
		}}}
		if _, err := store.CreateSubCategory(t.Context(), SubCategory{CategorySlug: "missing", Slug: "s", Names: english("S"), Icon: "procurement-workflow"}); !errors.Is(err, mongo.ErrNoDocuments) {
			t.Fatalf("err = %v", err)
		}
		if _, err := store.CreateSubCategory(t.Context(), SubCategory{CategorySlug: "g", Slug: "s", Names: english("S"), Icon: "bad"}); err == nil {
			t.Fatal("expected invalid icon")
		}

		categories.FindOneFn = func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
			return mongotest.SingleResult{DecodeFn: func(v interface{}) error {
				*(v.(*Category)) = Category{Slug: "g"}
				return nil
			}}
		}
		subs := &mongotest.Collection{
			FindOneFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
				return mongotest.SingleResult{Err: findErr}
			},
		}
		store = &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionCategories:    categories,
			collectionSubCategories: subs,
		}}}
		if _, err := store.CreateSubCategory(t.Context(), SubCategory{CategorySlug: "g", Slug: "s", Names: english("S"), Icon: "procurement-workflow"}); !errors.Is(err, findErr) {
			t.Fatalf("err = %v", err)
		}

		subs.FindOneFn = func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
			return mongotest.SingleResult{Err: mongo.ErrNoDocuments}
		}
		subs.InsertOneFn = func(ctx context.Context, document interface{}, opts ...*options.InsertOneOptions) (*mongo.InsertOneResult, error) {
			return nil, insertErr
		}
		if _, err := store.CreateSubCategory(t.Context(), SubCategory{CategorySlug: "g", Slug: "s", Names: english("S"), Icon: "procurement-workflow"}); !errors.Is(err, insertErr) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("UpdateSubCategory and reorder errors", func(t *testing.T) {
		subs := &mongotest.Collection{
			FindOneAndUpdateFn: func(ctx context.Context, filter interface{}, update interface{}, opts ...*options.FindOneAndUpdateOptions) mongoport.SingleResult {
				return mongotest.SingleResult{Err: mongo.ErrNoDocuments}
			},
		}
		store := &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionSubCategories: subs,
		}}}
		if _, err := store.UpdateSubCategory(t.Context(), "g", "s", english("N"), "procurement-workflow", english("")); !errors.Is(err, mongo.ErrNoDocuments) {
			t.Fatalf("err = %v", err)
		}
		if _, err := store.UpdateSubCategory(t.Context(), "g", "s", english("N"), "bad", english("")); err == nil {
			t.Fatal("expected invalid icon")
		}
		subs.FindOneAndUpdateFn = func(ctx context.Context, filter interface{}, update interface{}, opts ...*options.FindOneAndUpdateOptions) mongoport.SingleResult {
			return mongotest.SingleResult{Err: updateErr}
		}
		if _, err := store.UpdateSubCategory(t.Context(), "g", "s", english("N"), "procurement-workflow", english("")); !errors.Is(err, updateErr) {
			t.Fatalf("err = %v", err)
		}

		categories := &mongotest.Collection{
			FindFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoport.Cursor, error) {
				return nil, findErr
			},
		}
		store = &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionCategories: categories,
		}}}
		if err := store.ReorderCategory(t.Context(), "a", "down"); !errors.Is(err, findErr) {
			t.Fatalf("err = %v", err)
		}
		categories.FindFn = func(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoport.Cursor, error) {
			return &mongotest.Cursor{Items: []interface{}{Category{Slug: "a", SortOrder: 1}}}, nil
		}
		if err := store.ReorderCategory(t.Context(), "a", "up"); !errors.Is(err, ErrTaxonomyReorderBoundary) {
			t.Fatalf("err = %v", err)
		}
		categories.FindFn = func(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoport.Cursor, error) {
			return &mongotest.Cursor{Items: []interface{}{
				Category{Slug: "a", SortOrder: 1},
				Category{Slug: "b", SortOrder: 2},
			}}, nil
		}
		categories.UpdateOneFn = func(ctx context.Context, filter interface{}, update interface{}, opts ...*options.UpdateOptions) (*mongo.UpdateResult, error) {
			return nil, updateErr
		}
		if err := store.ReorderCategory(t.Context(), "a", "down"); !errors.Is(err, updateErr) {
			t.Fatalf("err = %v", err)
		}

		subs = &mongotest.Collection{
			FindFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoport.Cursor, error) {
				return nil, findErr
			},
		}
		store = &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
			collectionSubCategories: subs,
		}}}
		if err := store.ReorderSubCategory(t.Context(), "g", "a", "down"); !errors.Is(err, findErr) {
			t.Fatalf("err = %v", err)
		}
		subs.FindFn = func(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoport.Cursor, error) {
			return &mongotest.Cursor{Items: []interface{}{SubCategory{Slug: "a", SortOrder: 1}}}, nil
		}
		if err := store.ReorderSubCategory(t.Context(), "g", "a", "down"); !errors.Is(err, ErrTaxonomyReorderBoundary) {
			t.Fatalf("err = %v", err)
		}
		subs.FindFn = func(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoport.Cursor, error) {
			return &mongotest.Cursor{Items: []interface{}{
				SubCategory{Slug: "a", SortOrder: 1},
				SubCategory{Slug: "b", SortOrder: 2},
			}}, nil
		}
		subs.UpdateOneFn = func(ctx context.Context, filter interface{}, update interface{}, opts ...*options.UpdateOptions) (*mongo.UpdateResult, error) {
			return nil, updateErr
		}
		if err := store.ReorderSubCategory(t.Context(), "g", "a", "down"); !errors.Is(err, updateErr) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestMongoStoreCreateDuplicateAndSecondReorderUpdate(t *testing.T) {
	dup := mongo.WriteException{WriteErrors: []mongo.WriteError{{Code: 11000, Message: "E11000"}}}
	categories := &mongotest.Collection{
		FindOneFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
			return mongotest.SingleResult{Err: mongo.ErrNoDocuments}
		},
		InsertOneFn: func(ctx context.Context, document interface{}, opts ...*options.InsertOneOptions) (*mongo.InsertOneResult, error) {
			return nil, dup
		},
	}
	store := &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
		collectionCategories: categories,
	}}}
	if _, err := store.CreateCategory(t.Context(), Category{Slug: "x", Names: english("X"), Icon: "batch-traceability"}); !errors.Is(err, ErrTaxonomySlugExists) {
		t.Fatalf("err = %v", err)
	}

	categories.FindFn = func(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoport.Cursor, error) {
		return &mongotest.Cursor{Items: []interface{}{
			Category{Slug: "a", SortOrder: 1},
			Category{Slug: "b", SortOrder: 2},
		}}, nil
	}
	calls := 0
	categories.UpdateOneFn = func(ctx context.Context, filter interface{}, update interface{}, opts ...*options.UpdateOptions) (*mongo.UpdateResult, error) {
		calls++
		if calls == 1 {
			return &mongo.UpdateResult{}, nil
		}
		return nil, errors.New("second update failed")
	}
	categories.InsertOneFn = nil
	if err := store.ReorderCategory(t.Context(), "a", "down"); err == nil || !strings.Contains(err.Error(), "second update failed") {
		t.Fatalf("err = %v", err)
	}

	subs := &mongotest.Collection{
		FindFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoport.Cursor, error) {
			return &mongotest.Cursor{Items: []interface{}{
				SubCategory{Slug: "a", SortOrder: 1},
				SubCategory{Slug: "b", SortOrder: 2},
			}}, nil
		},
	}
	calls = 0
	subs.UpdateOneFn = func(ctx context.Context, filter interface{}, update interface{}, opts ...*options.UpdateOptions) (*mongo.UpdateResult, error) {
		calls++
		if calls == 1 {
			return &mongo.UpdateResult{}, nil
		}
		return nil, errors.New("second sub update failed")
	}
	store = &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
		collectionSubCategories: subs,
	}}}
	if err := store.ReorderSubCategory(t.Context(), "g", "a", "down"); err == nil || !strings.Contains(err.Error(), "second sub update failed") {
		t.Fatalf("err = %v", err)
	}

	// CreateSubCategory duplicate
	categories = &mongotest.Collection{
		FindOneFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
			return mongotest.SingleResult{DecodeFn: func(v interface{}) error {
				*(v.(*Category)) = Category{Slug: "g"}
				return nil
			}}
		},
	}
	subs = &mongotest.Collection{
		FindOneFn: func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
			return mongotest.SingleResult{Err: mongo.ErrNoDocuments}
		},
		InsertOneFn: func(ctx context.Context, document interface{}, opts ...*options.InsertOneOptions) (*mongo.InsertOneResult, error) {
			return nil, dup
		},
	}
	store = &MongoStore{dbPort: &mongotest.Database{Collections: map[string]*mongotest.Collection{
		collectionCategories:    categories,
		collectionSubCategories: subs,
	}}}
	if _, err := store.CreateSubCategory(t.Context(), SubCategory{CategorySlug: "g", Slug: "s", Names: english("S"), Icon: "procurement-workflow"}); !errors.Is(err, ErrTaxonomySlugExists) {
		t.Fatalf("err = %v", err)
	}
}
