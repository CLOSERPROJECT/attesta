package mongoport

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type Database interface {
	Collection(name string) Collection
	RenameCollection(ctx context.Context, from, to string, dropTarget bool) error
}

type Collection interface {
	InsertOne(ctx context.Context, document interface{}, opts ...*options.InsertOneOptions) (*mongo.InsertOneResult, error)
	FindOne(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) SingleResult
	Find(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (Cursor, error)
	UpdateOne(ctx context.Context, filter interface{}, update interface{}, opts ...*options.UpdateOptions) (*mongo.UpdateResult, error)
	DeleteOne(ctx context.Context, filter interface{}, opts ...*options.DeleteOptions) (*mongo.DeleteResult, error)
	DeleteMany(ctx context.Context, filter interface{}, opts ...*options.DeleteOptions) (*mongo.DeleteResult, error)
	FindOneAndUpdate(ctx context.Context, filter interface{}, update interface{}, opts ...*options.FindOneAndUpdateOptions) SingleResult
	CreateIndexes(ctx context.Context, models []mongo.IndexModel) error
}

type SingleResult interface {
	Decode(v interface{}) error
}

type Cursor interface {
	Next(ctx context.Context) bool
	Decode(val interface{}) error
	Err() error
	Close(ctx context.Context) error
}

func New(db *mongo.Database) Database {
	return driverDatabase{db: db}
}

type driverDatabase struct {
	db *mongo.Database
}

func (d driverDatabase) Collection(name string) Collection {
	return driverCollection{collection: d.db.Collection(name)}
}

func (d driverDatabase) RenameCollection(ctx context.Context, from, to string, dropTarget bool) error {
	if d.db == nil {
		return errors.New("database is required")
	}
	from = strings.TrimSpace(from)
	to = strings.TrimSpace(to)
	if from == "" || to == "" {
		return fmt.Errorf("rename collection requires from and to names")
	}
	cmd := bson.D{
		{Key: "renameCollection", Value: d.db.Name() + "." + from},
		{Key: "to", Value: d.db.Name() + "." + to},
	}
	if dropTarget {
		cmd = append(cmd, bson.E{Key: "dropTarget", Value: true})
	}
	return d.db.Client().Database("admin").RunCommand(ctx, cmd).Err()
}

type driverCollection struct {
	collection *mongo.Collection
}

func (c driverCollection) InsertOne(ctx context.Context, document interface{}, opts ...*options.InsertOneOptions) (*mongo.InsertOneResult, error) {
	return c.collection.InsertOne(ctx, document, opts...)
}

func (c driverCollection) FindOne(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) SingleResult {
	return c.collection.FindOne(ctx, filter, opts...)
}

func (c driverCollection) Find(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (Cursor, error) {
	cursor, err := c.collection.Find(ctx, filter, opts...)
	if err != nil {
		return nil, err
	}
	return cursor, nil
}

func (c driverCollection) UpdateOne(ctx context.Context, filter interface{}, update interface{}, opts ...*options.UpdateOptions) (*mongo.UpdateResult, error) {
	return c.collection.UpdateOne(ctx, filter, update, opts...)
}

func (c driverCollection) DeleteOne(ctx context.Context, filter interface{}, opts ...*options.DeleteOptions) (*mongo.DeleteResult, error) {
	return c.collection.DeleteOne(ctx, filter, opts...)
}

func (c driverCollection) DeleteMany(ctx context.Context, filter interface{}, opts ...*options.DeleteOptions) (*mongo.DeleteResult, error) {
	return c.collection.DeleteMany(ctx, filter, opts...)
}

func (c driverCollection) FindOneAndUpdate(ctx context.Context, filter interface{}, update interface{}, opts ...*options.FindOneAndUpdateOptions) SingleResult {
	return c.collection.FindOneAndUpdate(ctx, filter, update, opts...)
}

func (c driverCollection) CreateIndexes(ctx context.Context, models []mongo.IndexModel) error {
	_, err := c.collection.Indexes().CreateMany(ctx, models)
	return err
}
