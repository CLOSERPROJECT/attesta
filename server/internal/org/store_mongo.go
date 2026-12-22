package org

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	collectionOrgConfigs      = "org_configs"
	collectionOrgActiveConfig = "org_active_config"
)

var _ ConfigStore = (*MongoConfigStore)(nil)

// MongoConfigStore persists versioned Org Config documents and Active Config pointers.
type MongoConfigStore struct {
	db *mongo.Database
}

func NewMongoConfigStore(db *mongo.Database) *MongoConfigStore {
	return &MongoConfigStore{db: db}
}

type mongoOrgConfigDoc struct {
	ID      string `bson:"_id"`
	Org     string `bson:"org"`
	Stream  string `bson:"stream"`
	Version string `bson:"version"`
	Payload []byte `bson:"payload"`
	Digest  string `bson:"digest"`
}

type mongoActiveConfigDoc struct {
	ID      string `bson:"_id"`
	Org     string `bson:"org"`
	Stream  string `bson:"stream"`
	Version string `bson:"version"`
}

func (s *MongoConfigStore) configs() *mongo.Collection {
	return s.db.Collection(collectionOrgConfigs)
}

func (s *MongoConfigStore) active() *mongo.Collection {
	return s.db.Collection(collectionOrgActiveConfig)
}

func (s *MongoConfigStore) Get(ctx context.Context, scope Scope, version string) (OrgConfig, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return OrgConfig{}, ErrNotFound
	}
	version = strings.TrimSpace(version)
	if version == "" {
		return OrgConfig{}, ErrNotFound
	}
	var doc mongoOrgConfigDoc
	err = s.configs().FindOne(ctx, bson.M{"_id": configKey(scope, version)}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return OrgConfig{}, ErrNotFound
	}
	if err != nil {
		return OrgConfig{}, fmt.Errorf("org mongo config get: %w", err)
	}
	var cfg OrgConfig
	if err := json.Unmarshal(doc.Payload, &cfg); err != nil {
		return OrgConfig{}, fmt.Errorf("org mongo config decode: %w", err)
	}
	normalizeOrgConfigJobs(&cfg)
	cfg.Org = scope.Org
	cfg.Version = version
	if cfg.Stream == nil {
		cfg.Stream = &StreamConfig{Key: scope.Stream}
	} else {
		cfg.Stream.Key = scope.Stream
	}
	return cfg, nil
}

func (s *MongoConfigStore) Put(ctx context.Context, scope Scope, version string, cfg OrgConfig) error {
	scope, cfg, payload, digest, err := prepareConfig(scope, version, cfg)
	if err != nil {
		return fmt.Errorf("org mongo config put: %w", err)
	}
	doc := mongoOrgConfigDoc{
		ID:      configKey(scope, cfg.Version),
		Org:     scope.Org,
		Stream:  scope.Stream,
		Version: cfg.Version,
		Payload: payload,
		Digest:  digest,
	}
	// Insert, never replace: the unique _id decides between two Puts that arrive together.
	_, err = s.configs().InsertOne(ctx, doc)
	if mongo.IsDuplicateKeyError(err) {
		var stored mongoOrgConfigDoc
		if err := s.configs().FindOne(ctx, bson.M{"_id": doc.ID}, options.FindOne().SetProjection(bson.M{"payload": 0})).Decode(&stored); err != nil {
			return fmt.Errorf("org mongo config put: read the stored version: %w", err)
		}
		if stored.Digest != digest {
			return fmt.Errorf("org mongo config put: %s/%s version %s: %w", scope.Org, scope.Stream, cfg.Version, ErrConfigVersionTaken)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("org mongo config put: %w", err)
	}
	return nil
}

func (s *MongoConfigStore) ActiveVersion(ctx context.Context, scope Scope) (string, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return "", ErrNotFound
	}
	var doc mongoActiveConfigDoc
	err = s.active().FindOne(ctx, bson.M{"_id": scopeKey(scope)}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("org mongo active get: %w", err)
	}
	if strings.TrimSpace(doc.Version) == "" {
		return "", ErrNotFound
	}
	return doc.Version, nil
}

func (s *MongoConfigStore) SetActiveVersion(ctx context.Context, scope Scope, version string) error {
	scope, err := scope.Normalize()
	if err != nil {
		return fmt.Errorf("org mongo active set: %w", err)
	}
	version = strings.TrimSpace(version)
	if version == "" {
		return fmt.Errorf("org mongo active set: org, stream and version required")
	}
	err = s.configs().FindOne(ctx, bson.M{"_id": configKey(scope, version)}).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("org mongo active set: lookup: %w", err)
	}
	doc := mongoActiveConfigDoc{
		ID:      scopeKey(scope),
		Org:     scope.Org,
		Stream:  scope.Stream,
		Version: version,
	}
	_, err = s.active().ReplaceOne(ctx, bson.M{"_id": doc.ID}, doc, options.Replace().SetUpsert(true))
	if err != nil {
		return fmt.Errorf("org mongo active set: %w", err)
	}
	return nil
}

func (s *MongoConfigStore) ListStreams(ctx context.Context, org string) ([]string, error) {
	org = strings.TrimSpace(org)
	if org == "" {
		return nil, fmt.Errorf("org: org required")
	}
	cur, err := s.active().Find(ctx, bson.M{"org": org})
	if err != nil {
		return nil, fmt.Errorf("org mongo list streams: %w", err)
	}
	defer cur.Close(ctx)
	out := make([]string, 0)
	for cur.Next(ctx) {
		var doc mongoActiveConfigDoc
		if err := cur.Decode(&doc); err != nil {
			return nil, fmt.Errorf("org mongo list streams: decode: %w", err)
		}
		stream := strings.TrimSpace(doc.Stream)
		if stream == "" || strings.TrimSpace(doc.Version) == "" {
			continue
		}
		out = append(out, stream)
	}
	if err := cur.Err(); err != nil {
		return nil, fmt.Errorf("org mongo list streams: %w", err)
	}
	sort.Strings(out)
	return out, nil
}

func (s *MongoConfigStore) ListActive(ctx context.Context) ([]ActiveConfig, error) {
	var pointers []mongoActiveConfigDoc
	cur, err := s.active().Find(ctx, bson.M{})
	if err != nil {
		return nil, fmt.Errorf("org mongo list active: %w", err)
	}
	if err := cur.All(ctx, &pointers); err != nil {
		return nil, fmt.Errorf("org mongo list active: %w", err)
	}
	ids := make([]string, len(pointers))
	for i, p := range pointers {
		ids[i] = configKey(Scope{Org: p.Org, Stream: p.Stream}, p.Version)
	}
	var stored []mongoOrgConfigDoc
	cur, err = s.configs().Find(ctx, bson.M{"_id": bson.M{"$in": ids}}, options.Find().SetProjection(bson.M{"payload": 0}))
	if err != nil {
		return nil, fmt.Errorf("org mongo list active: digests: %w", err)
	}
	if err := cur.All(ctx, &stored); err != nil {
		return nil, fmt.Errorf("org mongo list active: digests: %w", err)
	}
	// A pointer whose Config was deleted between the two reads is left out.
	out := make([]ActiveConfig, 0, len(stored))
	for _, doc := range stored {
		// Without a digest, other content under a freed version would go unseen.
		if doc.Digest == "" {
			return nil, fmt.Errorf("org mongo list active: %s/%s version %s was stored without a digest: seed it again", doc.Org, doc.Stream, doc.Version)
		}
		out = append(out, ActiveConfig{Scope: Scope{Org: doc.Org, Stream: doc.Stream}, Version: doc.Version, Digest: doc.Digest})
	}
	sortActiveConfigs(out)
	return out, nil
}

func (s *MongoConfigStore) DeleteStream(ctx context.Context, scope Scope) error {
	scope, err := scope.Normalize()
	if err != nil {
		return err
	}
	filter := bson.M{"org": scope.Org, "stream": scope.Stream}
	if _, err := s.active().DeleteMany(ctx, filter); err != nil {
		return fmt.Errorf("org mongo active delete stream: %w", err)
	}
	if _, err := s.configs().DeleteMany(ctx, filter); err != nil {
		return fmt.Errorf("org mongo config delete stream: %w", err)
	}
	return nil
}

func (s *MongoConfigStore) DeleteExceptStream(ctx context.Context, org, keepStream string) error {
	org = strings.TrimSpace(org)
	keepStream = strings.TrimSpace(keepStream)
	if org == "" || keepStream == "" {
		return fmt.Errorf("org: DeleteExceptStream requires org and keepStream")
	}
	filter := bson.M{"org": org, "stream": bson.M{"$ne": keepStream}}
	if _, err := s.active().DeleteMany(ctx, filter); err != nil {
		return fmt.Errorf("org mongo active delete except stream: %w", err)
	}
	if _, err := s.configs().DeleteMany(ctx, filter); err != nil {
		return fmt.Errorf("org mongo config delete except stream: %w", err)
	}
	return nil
}
