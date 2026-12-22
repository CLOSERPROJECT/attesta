package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/slug"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type Store interface {
	ListCategories(ctx context.Context) ([]Category, error)
	GetCategoryBySlug(ctx context.Context, slug string) (*Category, error)
	CreateCategory(ctx context.Context, category Category) (Category, error)
	UpdateCategory(ctx context.Context, slug string, names localized.Text, icon string) (Category, error)
	DeleteCategory(ctx context.Context, slug string) error
	ReorderCategory(ctx context.Context, slug, direction string) error
	ListSubCategories(ctx context.Context, categorySlug string) ([]SubCategory, error)
	GetSubCategoryBySlug(ctx context.Context, categorySlug, slug string) (*SubCategory, error)
	CreateSubCategory(ctx context.Context, sub SubCategory) (SubCategory, error)
	UpdateSubCategory(ctx context.Context, categorySlug, slug string, names localized.Text, icon string, descriptions localized.Text) (SubCategory, error)
	DeleteSubCategory(ctx context.Context, categorySlug, slug string) error
	ReorderSubCategory(ctx context.Context, categorySlug, slug, direction string) error
	EnsureTaxonomyIndexes(ctx context.Context) error
	ReplaceTaxonomy(ctx context.Context, categories []Category, subCategories []SubCategory) error
}

type Organization struct {
	ID               primitive.ObjectID `bson:"_id,omitempty"`
	Slug             string             `bson:"slug"`
	Name             string             `bson:"name"`
	LogoAttachmentID string             `bson:"logoAttachmentId,omitempty"`
	CreatedAt        time.Time          `bson:"createdAt"`
}

type Role struct {
	ID        primitive.ObjectID `bson:"_id,omitempty"`
	OrgID     primitive.ObjectID `bson:"orgId"`
	OrgSlug   string             `bson:"orgSlug"`
	Slug      string             `bson:"slug"`
	Name      string             `bson:"name"`
	Palette   string             `bson:"palette,omitempty"`
	CreatedAt time.Time          `bson:"createdAt"`
}

type AccountUser struct {
	ID              primitive.ObjectID  `bson:"_id,omitempty"`
	IdentityUserID  string              `bson:"identityUserId,omitempty"`
	OrgID           *primitive.ObjectID `bson:"orgId,omitempty"`
	OrgSlug         string              `bson:"orgSlug,omitempty"`
	Email           string              `bson:"email"`
	PasswordHash    string              `bson:"passwordHash"`
	RoleSlugs       []string            `bson:"roleSlugs"`
	Status          string              `bson:"status"`
	IsPlatformAdmin bool                `bson:"isPlatformAdmin,omitempty"`
	CreatedAt       time.Time           `bson:"createdAt"`
	LastLoginAt     *time.Time          `bson:"lastLoginAt,omitempty"`
	// Non-persisted Appwrite verification gate; set by accountUserFromIdentity.
	EmailVerified bool `bson:"-"`
}

type MongoStore struct {
	db     *mongo.Database
	dbPort mongoDatabasePort
}

type mongoDatabasePort interface {
	Collection(name string) mongoCollectionPort
	RenameCollection(ctx context.Context, from, to string, dropTarget bool) error
}

type mongoCollectionPort interface {
	InsertOne(ctx context.Context, document interface{}, opts ...*options.InsertOneOptions) (*mongo.InsertOneResult, error)
	FindOne(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoSingleResultPort
	Find(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoCursorPort, error)
	UpdateOne(ctx context.Context, filter interface{}, update interface{}, opts ...*options.UpdateOptions) (*mongo.UpdateResult, error)
	DeleteOne(ctx context.Context, filter interface{}, opts ...*options.DeleteOptions) (*mongo.DeleteResult, error)
	DeleteMany(ctx context.Context, filter interface{}, opts ...*options.DeleteOptions) (*mongo.DeleteResult, error)
	FindOneAndUpdate(ctx context.Context, filter interface{}, update interface{}, opts ...*options.FindOneAndUpdateOptions) mongoSingleResultPort
	CreateIndexes(ctx context.Context, models []mongo.IndexModel) error
}

type mongoSingleResultPort interface {
	Decode(v interface{}) error
}

type mongoCursorPort interface {
	Next(ctx context.Context) bool
	Decode(val interface{}) error
	Err() error
	Close(ctx context.Context) error
}

type mongoDriverDatabase struct {
	db *mongo.Database
}

func (d mongoDriverDatabase) Collection(name string) mongoCollectionPort {
	return mongoDriverCollection{collection: d.db.Collection(name)}
}

func (d mongoDriverDatabase) RenameCollection(ctx context.Context, from, to string, dropTarget bool) error {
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

type mongoDriverCollection struct {
	collection *mongo.Collection
}

func (c mongoDriverCollection) InsertOne(ctx context.Context, document interface{}, opts ...*options.InsertOneOptions) (*mongo.InsertOneResult, error) {
	return c.collection.InsertOne(ctx, document, opts...)
}

func (c mongoDriverCollection) FindOne(ctx context.Context, filter interface{}, opts ...*options.FindOneOptions) mongoSingleResultPort {
	return mongoDriverSingleResult{result: c.collection.FindOne(ctx, filter, opts...)}
}

func (c mongoDriverCollection) Find(ctx context.Context, filter interface{}, opts ...*options.FindOptions) (mongoCursorPort, error) {
	cursor, err := c.collection.Find(ctx, filter, opts...)
	if err != nil {
		return nil, err
	}
	return mongoDriverCursor{cursor: cursor}, nil
}

func (c mongoDriverCollection) UpdateOne(ctx context.Context, filter interface{}, update interface{}, opts ...*options.UpdateOptions) (*mongo.UpdateResult, error) {
	return c.collection.UpdateOne(ctx, filter, update, opts...)
}

func (c mongoDriverCollection) DeleteOne(ctx context.Context, filter interface{}, opts ...*options.DeleteOptions) (*mongo.DeleteResult, error) {
	return c.collection.DeleteOne(ctx, filter, opts...)
}

func (c mongoDriverCollection) DeleteMany(ctx context.Context, filter interface{}, opts ...*options.DeleteOptions) (*mongo.DeleteResult, error) {
	return c.collection.DeleteMany(ctx, filter, opts...)
}

func (c mongoDriverCollection) FindOneAndUpdate(ctx context.Context, filter interface{}, update interface{}, opts ...*options.FindOneAndUpdateOptions) mongoSingleResultPort {
	return mongoDriverSingleResult{result: c.collection.FindOneAndUpdate(ctx, filter, update, opts...)}
}

func (c mongoDriverCollection) CreateIndexes(ctx context.Context, models []mongo.IndexModel) error {
	_, err := c.collection.Indexes().CreateMany(ctx, models)
	return err
}

type mongoDriverSingleResult struct {
	result *mongo.SingleResult
}

func (r mongoDriverSingleResult) Decode(v interface{}) error {
	return r.result.Decode(v)
}

type mongoDriverCursor struct {
	cursor *mongo.Cursor
}

func (c mongoDriverCursor) Next(ctx context.Context) bool {
	return c.cursor.Next(ctx)
}

func (c mongoDriverCursor) Decode(val interface{}) error {
	return c.cursor.Decode(val)
}

func (c mongoDriverCursor) Err() error {
	return c.cursor.Err()
}

func (c mongoDriverCursor) Close(ctx context.Context) error {
	return c.cursor.Close(ctx)
}

func NewMongoStore(db *mongo.Database) *MongoStore {
	return &MongoStore{
		db:     db,
		dbPort: mongoDriverDatabase{db: db},
	}
}

func (s *MongoStore) database() mongoDatabasePort {
	if s.dbPort != nil {
		return s.dbPort
	}
	if s.db == nil {
		return nil
	}
	s.dbPort = mongoDriverDatabase{db: s.db}
	return s.dbPort
}

type MemoryStore struct {
	mu                           sync.RWMutex
	categories                   map[string]Category
	subCategories                map[string]SubCategory
	joinRequests                 map[primitive.ObjectID]JoinRequest
	organizationCreationRequests map[primitive.ObjectID]OrganizationCreationRequest
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		categories:                   map[string]Category{},
		subCategories:                map[string]SubCategory{},
		joinRequests:                 map[primitive.ObjectID]JoinRequest{},
		organizationCreationRequests: map[primitive.ObjectID]OrganizationCreationRequest{},
	}
}

func detectAttachmentContentType(filename string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == "" {
		return "application/octet-stream"
	}
	mimeType := mime.TypeByExtension(ext)
	if strings.TrimSpace(mimeType) == "" {
		return "application/octet-stream"
	}
	return mimeType
}

const maxIdentityRoleNameLen = 35

var nonIdentityRoleSlugPattern = regexp.MustCompile(`[^a-z0-9]+`)

func canonifyIdentityRoleSlug(input string) string {
	normalized := strings.ToLower(strings.TrimSpace(input))
	normalized = nonIdentityRoleSlugPattern.ReplaceAllString(normalized, "")
	if len(normalized) > maxIdentityRoleNameLen {
		normalized = normalized[:maxIdentityRoleNameLen]
	}
	return normalized
}

func canonifySlug(input string) string {
	return slug.From(input)
}

func canonifyRoleSlugs(roleSlugs []string) []string {
	canon := make([]string, 0, len(roleSlugs))
	seen := map[string]struct{}{}
	for _, roleSlug := range roleSlugs {
		slug := canonifySlug(roleSlug)
		if slug == "" {
			continue
		}
		if _, exists := seen[slug]; exists {
			continue
		}
		seen[slug] = struct{}{}
		canon = append(canon, slug)
	}
	return canon
}

func canonifyOptionalSlug(input string) string {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return ""
	}
	return canonifySlug(trimmed)
}

func hashLookupToken(token string) string {
	hash := sha256.Sum256([]byte(strings.TrimSpace(token)))
	return hex.EncodeToString(hash[:])
}
