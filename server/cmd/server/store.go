package main

import (
	"context"
	"mime"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/mongoport"
	"github.com/CLOSERPROJECT/attesta/server/internal/slug"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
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
	ID               primitive.ObjectID
	Slug             string
	Name             string
	LogoAttachmentID string
	CreatedAt        time.Time
}

type Role struct {
	ID        primitive.ObjectID
	OrgID     primitive.ObjectID
	OrgSlug   string
	Slug      string
	Name      string
	Palette   string
	CreatedAt time.Time
}

type AccountUser struct {
	ID              primitive.ObjectID
	IdentityUserID  string
	OrgID           *primitive.ObjectID
	OrgSlug         string
	Email           string
	PasswordHash    string
	RoleSlugs       []string
	Status          string
	IsPlatformAdmin bool
	CreatedAt       time.Time
	LastLoginAt     *time.Time
	// Appwrite verification gate, set by accountUserFromIdentity.
	EmailVerified bool
}

type MongoStore struct {
	db     *mongo.Database
	dbPort mongoport.Database
}

func NewMongoStore(db *mongo.Database) *MongoStore {
	return &MongoStore{
		db:     db,
		dbPort: mongoport.New(db),
	}
}

func (s *MongoStore) database() mongoport.Database {
	if s.dbPort != nil {
		return s.dbPort
	}
	if s.db == nil {
		return nil
	}
	s.dbPort = mongoport.New(s.db)
	return s.dbPort
}

type MemoryStore struct {
	mu            sync.RWMutex
	categories    map[string]Category
	subCategories map[string]SubCategory
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		categories:    map[string]Category{},
		subCategories: map[string]SubCategory{},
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
