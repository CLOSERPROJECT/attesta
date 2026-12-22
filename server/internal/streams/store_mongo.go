package streams

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const collectionRecords = "stream_records"

var _ Records = (*MongoRecords)(nil)

type MongoRecords struct {
	records *mongo.Collection
}

func NewMongoRecords(db *mongo.Database) *MongoRecords {
	return &MongoRecords{records: db.Collection(collectionRecords)}
}

// EnsureIndexes must run before the first Save, which relies on the unique slug.
func (m *MongoRecords) EnsureIndexes(ctx context.Context) error {
	_, err := m.records.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "slug", Value: 1}},
		Options: options.Index().SetUnique(true),
	})
	if err != nil {
		return fmt.Errorf("streams mongo indexes: %w", err)
	}
	return nil
}

func (m *MongoRecords) List(ctx context.Context) ([]Record, error) {
	cur, err := m.records.Find(ctx, bson.M{}, options.Find().SetSort(bson.M{"_id": 1}))
	if err != nil {
		return nil, fmt.Errorf("streams mongo list: %w", err)
	}
	var out []Record
	if err := cur.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("streams mongo list: %w", err)
	}
	return out, nil
}

func (m *MongoRecords) Save(ctx context.Context, record Record) (Record, error) {
	stored := record.Revision
	record.Revision++
	written := int64(1)
	var err error
	if stored == 0 {
		_, err = m.records.InsertOne(ctx, record)
	} else {
		var res *mongo.UpdateResult
		res, err = m.records.ReplaceOne(ctx, bson.M{"_id": record.ID, "revision": stored}, record)
		if err == nil {
			written = res.MatchedCount
		}
	}
	switch {
	case mongo.IsDuplicateKeyError(err) || err == nil && written == 0:
		return Record{}, ErrRecordChanged
	case err != nil:
		return Record{}, fmt.Errorf("streams mongo save: %w", err)
	}
	return record, nil
}

func (m *MongoRecords) Clear(ctx context.Context) error {
	if _, err := m.records.DeleteMany(ctx, bson.M{}); err != nil {
		return fmt.Errorf("streams mongo clear: %w", err)
	}
	return nil
}
