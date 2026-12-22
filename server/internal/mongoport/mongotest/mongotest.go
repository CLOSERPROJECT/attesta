package mongotest

import (
	"context"
	"errors"
	"reflect"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/CLOSERPROJECT/attesta/server/internal/mongoport"
)

type Database struct {
	Collections map[string]*Collection
	Renames     []Rename
}

type Rename struct {
	From       string
	To         string
	DropTarget bool
}

func (db *Database) Collection(name string) mongoport.Collection {
	if db.Collections == nil {
		db.Collections = map[string]*Collection{}
	}
	if collection, ok := db.Collections[name]; ok {
		return collection
	}
	collection := &Collection{}
	db.Collections[name] = collection
	return collection
}

func (db *Database) RenameCollection(_ context.Context, from, to string, dropTarget bool) error {
	if db.Collections == nil {
		db.Collections = map[string]*Collection{}
	}
	db.Renames = append(db.Renames, Rename{From: from, To: to, DropTarget: dropTarget})
	src, ok := db.Collections[from]
	if !ok {
		return errors.New("source collection not found")
	}
	if _, exists := db.Collections[to]; exists && !dropTarget {
		return errors.New("target collection already exists")
	}
	db.Collections[to] = src
	delete(db.Collections, from)
	return nil
}

type Collection struct {
	InsertOneFn         func(ctx context.Context, document interface{}, opts ...*options.InsertOneOptions) (*mongo.InsertOneResult, error)
	FindOneFn           func(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult
	FindFn              func(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoport.Cursor, error)
	UpdateOneFn         func(ctx context.Context, filter interface{}, update interface{}, opts ...*options.UpdateOptions) (*mongo.UpdateResult, error)
	DeleteOneFn         func(ctx context.Context, filter interface{}, opts ...*options.DeleteOptions) (*mongo.DeleteResult, error)
	DeleteManyFn        func(ctx context.Context, filter interface{}, opts ...*options.DeleteOptions) (*mongo.DeleteResult, error)
	FindOneAndUpdateFn  func(ctx context.Context, filter interface{}, update interface{}, opts ...*options.FindOneAndUpdateOptions) mongoport.SingleResult
	InsertDocuments     []interface{}
	FindOptionsCalls    [][]*options.FindOptions
	UpdateOneFilters    []interface{}
	DeleteOneFilters    []interface{}
	DeleteManyFilters   []interface{}
	CreateIndexesFn     func(ctx context.Context, models []mongo.IndexModel) error
	CreateIndexesModels [][]mongo.IndexModel
}

func (c *Collection) InsertOne(ctx context.Context, document interface{}, opts ...*options.InsertOneOptions) (*mongo.InsertOneResult, error) {
	c.InsertDocuments = append(c.InsertDocuments, document)
	if c.InsertOneFn != nil {
		return c.InsertOneFn(ctx, document, opts...)
	}
	return &mongo.InsertOneResult{}, nil
}

func (c *Collection) FindOne(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoport.SingleResult {
	if c.FindOneFn != nil {
		return c.FindOneFn(ctx, filter, opts...)
	}
	return SingleResult{Err: mongo.ErrNoDocuments}
}

func (c *Collection) Find(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoport.Cursor, error) {
	c.FindOptionsCalls = append(c.FindOptionsCalls, opts)
	if c.FindFn != nil {
		return c.FindFn(ctx, filter, opts...)
	}
	return nil, errors.New("find not configured")
}

func (c *Collection) UpdateOne(ctx context.Context, filter interface{}, update interface{}, opts ...*options.UpdateOptions) (*mongo.UpdateResult, error) {
	c.UpdateOneFilters = append(c.UpdateOneFilters, filter)
	if c.UpdateOneFn != nil {
		return c.UpdateOneFn(ctx, filter, update, opts...)
	}
	return &mongo.UpdateResult{}, nil
}

func (c *Collection) DeleteOne(ctx context.Context, filter interface{}, opts ...*options.DeleteOptions) (*mongo.DeleteResult, error) {
	c.DeleteOneFilters = append(c.DeleteOneFilters, filter)
	if c.DeleteOneFn != nil {
		return c.DeleteOneFn(ctx, filter, opts...)
	}
	return &mongo.DeleteResult{}, nil
}

func (c *Collection) DeleteMany(ctx context.Context, filter interface{}, opts ...*options.DeleteOptions) (*mongo.DeleteResult, error) {
	c.DeleteManyFilters = append(c.DeleteManyFilters, filter)
	if c.DeleteManyFn != nil {
		return c.DeleteManyFn(ctx, filter, opts...)
	}
	return &mongo.DeleteResult{}, nil
}

func (c *Collection) FindOneAndUpdate(ctx context.Context, filter interface{}, update interface{}, opts ...*options.FindOneAndUpdateOptions) mongoport.SingleResult {
	if c.FindOneAndUpdateFn != nil {
		return c.FindOneAndUpdateFn(ctx, filter, update, opts...)
	}
	return SingleResult{}
}

func (c *Collection) CreateIndexes(ctx context.Context, models []mongo.IndexModel) error {
	c.CreateIndexesModels = append(c.CreateIndexesModels, models)
	if c.CreateIndexesFn != nil {
		return c.CreateIndexesFn(ctx, models)
	}
	return nil
}

type SingleResult struct {
	DecodeFn func(v interface{}) error
	Err      error
}

func (r SingleResult) Decode(v interface{}) error {
	if r.DecodeFn != nil {
		return r.DecodeFn(v)
	}
	return r.Err
}

type Cursor struct {
	Items       []interface{}
	DecodeErrAt map[int]error
	index       int
	IterErr     error
}

func (c *Cursor) Next(ctx context.Context) bool {
	return c.index < len(c.Items)
}

func (c *Cursor) Decode(val interface{}) error {
	if err, ok := c.DecodeErrAt[c.index]; ok {
		c.index++
		return err
	}
	item := c.Items[c.index]
	c.index++
	target := reflect.ValueOf(val).Elem()
	if v := reflect.ValueOf(item); v.IsValid() && v.Type().AssignableTo(target.Type()) {
		target.Set(v)
		return nil
	}
	return errors.New("unsupported decode target")
}

func (c *Cursor) Err() error {
	return c.IterErr
}

func (c *Cursor) Close(ctx context.Context) error {
	return nil
}
