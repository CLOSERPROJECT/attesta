package org

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/gridfs"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	bucketOrgFiles       = "org_files"
	collectionOrgUploads = "org_uploads"
	// One record for each person who uploads, written to put their uploads in a row.
	collectionOrgUploaders = "org_uploaders"
)

const discardUploadTimeout = 30 * time.Second

// maxRunningSaves limits the memory of uploads: GridFS allocates 16 MiB for each file it is
// writing, however small, so this is 128 MiB at most. More would run out of memory on a small
// server. A Save holds its place for as long as its content takes to read, so callers must not
// pass a request body.
const maxRunningSaves = 8

var _ FileStore = (*MongoFileStore)(nil)

// MongoFileStore keeps the bytes in GridFS and what is known about each upload in its own
// record. GridFS writes its file document last, so after a crash halfway only the record,
// written first, still tells the clean-up that there are chunks to delete.
type MongoFileStore struct {
	db     *mongo.Database
	saving chan struct{}
}

func NewMongoFileStore(db *mongo.Database) *MongoFileStore {
	return &MongoFileStore{db: db, saving: make(chan struct{}, maxRunningSaves)}
}

type uploadDoc struct {
	ID            string    `bson:"_id"`
	Org           string    `bson:"org"`
	Stream        string    `bson:"stream"`
	JobID         string    `bson:"jobId"`
	JobInstanceID string    `bson:"jobInstanceId,omitempty"`
	TaskID        string    `bson:"taskId"`
	Field         string    `bson:"field"`
	UserID        string    `bson:"userId"`
	Name          string    `bson:"name"`
	Type          string    `bson:"type"`
	Size          int64     `bson:"size"`
	SHA256        string    `bson:"sha256,omitempty"`
	UploadedAt    time.Time `bson:"uploadedAt"`
}

func (d uploadDoc) upload() Upload {
	u := Upload(d)
	u.UploadedAt = u.UploadedAt.UTC()
	return u
}

func (s *MongoFileStore) EnsureIndexes(ctx context.Context) error {
	models := []mongo.IndexModel{
		{Keys: bson.D{{Key: "uploadedAt", Value: 1}, {Key: "_id", Value: 1}}},
		{Keys: bson.D{{Key: "userId", Value: 1}, {Key: "uploadedAt", Value: 1}}},
	}
	if _, err := s.uploads().Indexes().CreateMany(ctx, models); err != nil {
		return fmt.Errorf("org mongo file indexes: %w", err)
	}
	return nil
}

func (s *MongoFileStore) uploads() *mongo.Collection { return s.db.Collection(collectionOrgUploads) }

func (s *MongoFileStore) uploaders() *mongo.Collection {
	return s.db.Collection(collectionOrgUploaders)
}

func (s *MongoFileStore) bucket() (*gridfs.Bucket, error) {
	return gridfs.NewBucket(s.db, options.GridFSBucket().SetName(bucketOrgFiles))
}

func (s *MongoFileStore) Save(ctx context.Context, upload Upload, content io.Reader, maxBytes int64, admit AdmitUpload) (_ Upload, err error) {
	upload, err = newUpload(upload)
	if err != nil {
		return Upload{}, err
	}
	select {
	case s.saving <- struct{}{}:
		defer func() { <-s.saving }()
	case <-ctx.Done():
		return Upload{}, ctx.Err()
	}
	bucket, err := s.bucket()
	if err != nil {
		return Upload{}, fmt.Errorf("org mongo file save: %w", err)
	}
	if _, err := s.uploads().InsertOne(ctx, uploadDoc(upload)); err != nil {
		return Upload{}, fmt.Errorf("org mongo file save: %w", err)
	}
	defer func() {
		if err != nil {
			// The usual cause is a client that went away, which also cancelled ctx.
			discardCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), discardUploadTimeout)
			defer cancel()
			_ = s.Delete(discardCtx, upload.ID)
		}
	}()

	measured := newMeasuredReader(content, maxBytes)
	// GridFS keeps the id as its name: the record holds the real one.
	stream, err := bucket.OpenUploadStreamWithID(upload.ID, upload.ID)
	if err != nil {
		return Upload{}, fmt.Errorf("org mongo file save: %w", err)
	}
	if _, err := io.Copy(stream, measured); err != nil {
		return Upload{}, err
	}
	if err := stream.Close(); err != nil {
		return Upload{}, fmt.Errorf("org mongo file save: %w", err)
	}
	upload.Size, upload.SHA256 = measured.size, measured.sum()
	if admit == nil {
		err = s.finish(ctx, upload)
	} else {
		err = s.finishAdmitted(ctx, upload, admit)
	}
	if err != nil {
		return Upload{}, err
	}
	return upload, nil
}

// finish makes the upload one that Get, Open and ListRecentOf know.
func (s *MongoFileStore) finish(ctx context.Context, upload Upload) error {
	set := bson.D{{Key: "$set", Value: bson.D{{Key: "size", Value: upload.Size}, {Key: "sha256", Value: upload.SHA256}}}}
	res, err := s.uploads().UpdateOne(ctx, bson.D{{Key: "_id", Value: upload.ID}}, set)
	if err != nil {
		return fmt.Errorf("org mongo file save: %w", err)
	}
	if res.MatchedCount == 0 {
		return fmt.Errorf("org mongo file save: upload %s was deleted while it was being stored", upload.ID)
	}
	return nil
}

func (s *MongoFileStore) finishAdmitted(ctx context.Context, upload Upload, admit AdmitUpload) error {
	sess, err := s.db.Client().StartSession()
	if err != nil {
		return fmt.Errorf("org mongo file save: %w", err)
	}
	defer sess.EndSession(ctx)
	_, err = sess.WithTransaction(ctx, func(sc mongo.SessionContext) (any, error) {
		// Written first: of two uploads of one person at the same moment, one conflicts here and
		// starts again, after the other is stored.
		turn := bson.D{{Key: "$inc", Value: bson.D{{Key: "turn", Value: int64(1)}}}}
		if _, err := s.uploaders().UpdateOne(sc, bson.D{{Key: "_id", Value: upload.UserID}}, turn, options.Update().SetUpsert(true)); err != nil {
			return nil, fmt.Errorf("org mongo file save: %w", err)
		}
		recent, err := s.ListRecentOf(sc, upload.UserID, upload.UploadedAt)
		if err != nil {
			return nil, err
		}
		if err := admit(recent); err != nil {
			return nil, err
		}
		return nil, s.finish(sc, upload)
	}, domainTxnOptions())
	return err
}

func (s *MongoFileStore) Get(ctx context.Context, id string) (Upload, error) {
	var doc uploadDoc
	err := s.uploads().FindOne(ctx, bson.D{{Key: "_id", Value: id}}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) || err == nil && doc.SHA256 == "" {
		return Upload{}, ErrNotFound
	}
	if err != nil {
		return Upload{}, fmt.Errorf("org mongo file get: %w", err)
	}
	return doc.upload(), nil
}

func (s *MongoFileStore) Open(ctx context.Context, id string) (io.ReadCloser, error) {
	if _, err := s.Get(ctx, id); err != nil {
		return nil, err
	}
	bucket, err := s.bucket()
	if err != nil {
		return nil, fmt.Errorf("org mongo file open: %w", err)
	}
	stream, err := bucket.OpenDownloadStream(id)
	if errors.Is(err, gridfs.ErrFileNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("org mongo file open: %w", err)
	}
	return stream, nil
}

func (s *MongoFileStore) ListUploadedBefore(ctx context.Context, before time.Time, after UploadCursor, limit int) ([]Upload, error) {
	if limit <= 0 {
		return nil, nil
	}
	filter := bson.D{
		{Key: "uploadedAt", Value: bson.D{{Key: "$lt", Value: before}, {Key: "$gte", Value: after.UploadedAt}}},
		{Key: "$or", Value: bson.A{
			bson.D{{Key: "uploadedAt", Value: bson.D{{Key: "$gt", Value: after.UploadedAt}}}},
			bson.D{{Key: "_id", Value: bson.D{{Key: "$gt", Value: after.ID}}}},
		}},
	}
	opts := options.Find().SetSort(bson.D{{Key: "uploadedAt", Value: 1}, {Key: "_id", Value: 1}}).SetLimit(int64(limit))
	var out []Upload
	if err := streamDocs(ctx, s.uploads(), filter, opts, func(doc uploadDoc) { out = append(out, doc.upload()) }); err != nil {
		return nil, fmt.Errorf("org mongo file list: %w", err)
	}
	return out, nil
}

func (s *MongoFileStore) ListRecentOf(ctx context.Context, userID string, now time.Time) ([]Upload, error) {
	filter := bson.D{
		{Key: "userId", Value: userID},
		{Key: "uploadedAt", Value: bson.D{{Key: "$gte", Value: now.Add(-uploadRecentFor)}}},
		{Key: "sha256", Value: bson.D{{Key: "$exists", Value: true}}},
	}
	var out []Upload
	if err := streamDocs(ctx, s.uploads(), filter, options.Find(), func(doc uploadDoc) { out = append(out, doc.upload()) }); err != nil {
		return nil, fmt.Errorf("org mongo file list recent: %w", err)
	}
	return out, nil
}

// Delete removes the record last, so the clean-up finds an interrupted delete again.
func (s *MongoFileStore) Delete(ctx context.Context, id string) error {
	bucket, err := s.bucket()
	if err != nil {
		return fmt.Errorf("org mongo file delete: %w", err)
	}
	// Without a file document DeleteContext still removes the chunks, but hides the outcome.
	if err := bucket.DeleteContext(ctx, id); errors.Is(err, gridfs.ErrFileNotFound) {
		_, err = bucket.GetChunksCollection().DeleteMany(ctx, bson.D{{Key: "files_id", Value: id}})
		if err != nil {
			return fmt.Errorf("org mongo file delete: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("org mongo file delete: %w", err)
	}
	if _, err := s.uploads().DeleteOne(ctx, bson.D{{Key: "_id", Value: id}}); err != nil {
		return fmt.Errorf("org mongo file delete: %w", err)
	}
	return nil
}
