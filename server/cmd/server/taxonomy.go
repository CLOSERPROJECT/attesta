package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sort"
	"strings"
	"sync"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/mongoport"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const (
	collectionCategories           = "categories"
	collectionSubCategories        = "sub_categories"
	collectionCategoriesStaging    = "categories__next"
	collectionSubCategoriesStaging = "sub_categories__next"
)

// ErrCategoryHasSubCategories is returned when DeleteCategory is refused because
// one or more Sub-categories still reference the Category slug.
var ErrCategoryHasSubCategories = errors.New("category has sub-categories")

// ErrTaxonomySlugExists is returned when a category or sub-category slug collides.
var ErrTaxonomySlugExists = errors.New("taxonomy slug already exists")

// ErrInvalidTaxonomyIcon is returned when an icon key is not in the allowlist.
var ErrInvalidTaxonomyIcon = errors.New("invalid taxonomy icon")

// ErrTaxonomyReorderBoundary is returned when a category or sub-category cannot move further in the given direction.
var ErrTaxonomyReorderBoundary = fmt.Errorf("cannot move further")

var (
	ErrTaxonomyNameMissing        = errors.New("taxonomy: an English name is required")
	ErrTaxonomyDescriptionMissing = errors.New("taxonomy: a description needs an English text")
)

// cleanTaxonomyText is the one rule for the text a Category or Sub-category is
// stored with: English is required wherever there is text at all, because every
// missing translation falls back to it.
func cleanTaxonomyText(names, descriptions localized.Text) (localized.Text, localized.Text, error) {
	names, descriptions = names.Clean(), descriptions.Clean()
	switch {
	case names[localized.Primary] == "":
		return nil, nil, ErrTaxonomyNameMissing
	case len(descriptions) > 0 && descriptions[localized.Primary] == "":
		return nil, nil, ErrTaxonomyDescriptionMissing
	}
	return names, descriptions, nil
}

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

// Category is a platform-global discovery bucket for browsing Streams.
type Category struct {
	ID        primitive.ObjectID `bson:"_id,omitempty"`
	Names     localized.Text     `bson:"names"`
	Icon      string             `bson:"icon"`
	Slug      string             `bson:"slug"`
	SortOrder int                `bson:"sortOrder"`
}

// SubCategory is a discovery leaf under exactly one Category.
type SubCategory struct {
	ID           primitive.ObjectID `bson:"_id,omitempty"`
	Names        localized.Text     `bson:"names"`
	Icon         string             `bson:"icon"`
	Slug         string             `bson:"slug"`
	SortOrder    int                `bson:"sortOrder"`
	Descriptions localized.Text     `bson:"descriptions,omitempty"`
	CategorySlug string             `bson:"categorySlug"`
}

// Taxonomy icon allowlist (24 keys from the Figma seed; unprefixed stems).
var taxonomyIconAllowlist = map[string]struct{}{
	"weee":                   {},
	"batch-traceability":     {},
	"quality-control":        {},
	"approval-workflow":      {},
	"photovoltaic-module":    {},
	"flat-screen":            {},
	"pcb":                    {},
	"led-lighting":           {},
	"power-electronics":      {},
	"shipment-tracking":      {},
	"supplier-onboarding":    {},
	"procurement-workflow":   {},
	"order-fulfillment":      {},
	"partner-onboarding":     {},
	"compliance-review":      {},
	"reporting-workflow":     {},
	"audit-workflow":         {},
	"certification-workflow": {},
	"inspection-workflow":    {},
	"data-verification":      {},
	"change-request":         {},
	"corrective-action":      {},
	"maintenance-workflow":   {},
	"issue-tracking":         {},
}

func validateTaxonomyIcon(icon string) error {
	key := strings.TrimSpace(icon)
	if _, ok := taxonomyIconAllowlist[key]; !ok {
		return fmt.Errorf("%w: %q", ErrInvalidTaxonomyIcon, icon)
	}
	return nil
}

func taxonomyNeighborIndex(index, length int, direction string) (int, error) {
	switch strings.TrimSpace(direction) {
	case "up":
		if index <= 0 {
			return 0, ErrTaxonomyReorderBoundary
		}
		return index - 1, nil
	case "down":
		if index >= length-1 {
			return 0, ErrTaxonomyReorderBoundary
		}
		return index + 1, nil
	default:
		return 0, fmt.Errorf("invalid reorder direction: %q", direction)
	}
}

func sortCategories(items []Category) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].SortOrder != items[j].SortOrder {
			return items[i].SortOrder < items[j].SortOrder
		}
		return items[i].Slug < items[j].Slug
	})
}

func sortSubCategories(items []SubCategory) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].SortOrder != items[j].SortOrder {
			return items[i].SortOrder < items[j].SortOrder
		}
		if items[i].CategorySlug != items[j].CategorySlug {
			return items[i].CategorySlug < items[j].CategorySlug
		}
		return items[i].Slug < items[j].Slug
	})
}

func cloneCategory(category Category) Category {
	category.Names = maps.Clone(category.Names)
	return category
}

func cloneSubCategory(sub SubCategory) SubCategory {
	sub.Names, sub.Descriptions = maps.Clone(sub.Names), maps.Clone(sub.Descriptions)
	return sub
}

func (s *MemoryStore) ensureTaxonomyMaps() {
	if s.categories == nil {
		s.categories = map[string]Category{}
	}
	if s.subCategories == nil {
		s.subCategories = map[string]SubCategory{}
	}
}

func subCategoryKey(categorySlug, slug string) string {
	return strings.TrimSpace(categorySlug) + "\x00" + strings.TrimSpace(slug)
}

func (s *MemoryStore) ListCategories(_ context.Context) ([]Category, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]Category, 0, len(s.categories))
	for _, category := range s.categories {
		items = append(items, cloneCategory(category))
	}
	sortCategories(items)
	return items, nil
}

func (s *MemoryStore) GetCategoryBySlug(_ context.Context, slug string) (*Category, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	category, ok := s.categories[strings.TrimSpace(slug)]
	if !ok {
		return nil, mongo.ErrNoDocuments
	}
	cloned := cloneCategory(category)
	return &cloned, nil
}

func (s *MemoryStore) CreateCategory(_ context.Context, category Category) (Category, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureTaxonomyMaps()
	names, _, err := cleanTaxonomyText(category.Names, nil)
	if err != nil {
		return Category{}, err
	}
	slug := strings.TrimSpace(category.Slug)
	icon := strings.TrimSpace(category.Icon)
	if slug == "" {
		return Category{}, fmt.Errorf("category slug is required")
	}
	if err := validateTaxonomyIcon(icon); err != nil {
		return Category{}, err
	}
	if _, exists := s.categories[slug]; exists {
		return Category{}, ErrTaxonomySlugExists
	}
	maxOrder := 0
	for _, c := range s.categories {
		if c.SortOrder > maxOrder {
			maxOrder = c.SortOrder
		}
	}
	if category.ID.IsZero() {
		category.ID = primitive.NewObjectID()
	}
	category.Slug, category.Names, category.Icon = slug, names, icon
	category.SortOrder = maxOrder + 1
	s.categories[slug] = cloneCategory(category)
	return cloneCategory(category), nil
}

func (s *MemoryStore) UpdateCategory(_ context.Context, slug string, names localized.Text, icon string) (Category, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureTaxonomyMaps()
	trimmed := strings.TrimSpace(slug)
	existing, ok := s.categories[trimmed]
	if !ok {
		return Category{}, mongo.ErrNoDocuments
	}
	names, _, err := cleanTaxonomyText(names, nil)
	if err != nil {
		return Category{}, err
	}
	icon = strings.TrimSpace(icon)
	if err := validateTaxonomyIcon(icon); err != nil {
		return Category{}, err
	}
	existing.Names, existing.Icon = names, icon
	s.categories[trimmed] = cloneCategory(existing)
	return cloneCategory(existing), nil
}

func (s *MemoryStore) DeleteCategory(_ context.Context, slug string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	trimmed := strings.TrimSpace(slug)
	if _, ok := s.categories[trimmed]; !ok {
		return mongo.ErrNoDocuments
	}
	for _, sub := range s.subCategories {
		if sub.CategorySlug == trimmed {
			return ErrCategoryHasSubCategories
		}
	}
	delete(s.categories, trimmed)
	return nil
}

func (s *MemoryStore) ReorderCategory(_ context.Context, slug, direction string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureTaxonomyMaps()
	trimmed := strings.TrimSpace(slug)
	if _, ok := s.categories[trimmed]; !ok {
		return mongo.ErrNoDocuments
	}
	items := make([]Category, 0, len(s.categories))
	for _, category := range s.categories {
		items = append(items, category)
	}
	sortCategories(items)
	index := -1
	for i, category := range items {
		if category.Slug == trimmed {
			index = i
			break
		}
	}
	neighbor, err := taxonomyNeighborIndex(index, len(items), direction)
	if err != nil {
		return err
	}
	aSlug := items[index].Slug
	bSlug := items[neighbor].Slug
	a := s.categories[aSlug]
	b := s.categories[bSlug]
	a.SortOrder, b.SortOrder = b.SortOrder, a.SortOrder
	s.categories[aSlug] = cloneCategory(a)
	s.categories[bSlug] = cloneCategory(b)
	return nil
}

func (s *MemoryStore) ListSubCategories(_ context.Context, categorySlug string) ([]SubCategory, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	parent := strings.TrimSpace(categorySlug)
	items := make([]SubCategory, 0)
	for _, sub := range s.subCategories {
		if parent != "" && sub.CategorySlug != parent {
			continue
		}
		items = append(items, cloneSubCategory(sub))
	}
	sortSubCategories(items)
	return items, nil
}

func (s *MemoryStore) GetSubCategoryBySlug(_ context.Context, categorySlug, slug string) (*SubCategory, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sub, ok := s.subCategories[subCategoryKey(categorySlug, slug)]
	if !ok {
		return nil, mongo.ErrNoDocuments
	}
	cloned := cloneSubCategory(sub)
	return &cloned, nil
}

func (s *MemoryStore) CreateSubCategory(_ context.Context, sub SubCategory) (SubCategory, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureTaxonomyMaps()
	parent := strings.TrimSpace(sub.CategorySlug)
	slug := strings.TrimSpace(sub.Slug)
	icon := strings.TrimSpace(sub.Icon)
	names, descriptions, err := cleanTaxonomyText(sub.Names, sub.Descriptions)
	if err != nil {
		return SubCategory{}, err
	}
	if parent == "" || slug == "" {
		return SubCategory{}, fmt.Errorf("sub-category categorySlug and slug are required")
	}
	if _, ok := s.categories[parent]; !ok {
		return SubCategory{}, mongo.ErrNoDocuments
	}
	if err := validateTaxonomyIcon(icon); err != nil {
		return SubCategory{}, err
	}
	key := subCategoryKey(parent, slug)
	if _, exists := s.subCategories[key]; exists {
		return SubCategory{}, ErrTaxonomySlugExists
	}
	maxOrder := 0
	for _, existing := range s.subCategories {
		if existing.CategorySlug == parent && existing.SortOrder > maxOrder {
			maxOrder = existing.SortOrder
		}
	}
	if sub.ID.IsZero() {
		sub.ID = primitive.NewObjectID()
	}
	sub.CategorySlug, sub.Slug, sub.Icon = parent, slug, icon
	sub.Names, sub.Descriptions = names, descriptions
	sub.SortOrder = maxOrder + 1
	s.subCategories[key] = cloneSubCategory(sub)
	return cloneSubCategory(sub), nil
}

func (s *MemoryStore) UpdateSubCategory(_ context.Context, categorySlug, slug string, names localized.Text, icon string, descriptions localized.Text) (SubCategory, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureTaxonomyMaps()
	key := subCategoryKey(categorySlug, slug)
	existing, ok := s.subCategories[key]
	if !ok {
		return SubCategory{}, mongo.ErrNoDocuments
	}
	names, descriptions, err := cleanTaxonomyText(names, descriptions)
	if err != nil {
		return SubCategory{}, err
	}
	icon = strings.TrimSpace(icon)
	if err := validateTaxonomyIcon(icon); err != nil {
		return SubCategory{}, err
	}
	existing.Names, existing.Icon, existing.Descriptions = names, icon, descriptions
	s.subCategories[key] = cloneSubCategory(existing)
	return cloneSubCategory(existing), nil
}

func (s *MemoryStore) DeleteSubCategory(_ context.Context, categorySlug, slug string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := subCategoryKey(categorySlug, slug)
	if _, ok := s.subCategories[key]; !ok {
		return mongo.ErrNoDocuments
	}
	delete(s.subCategories, key)
	return nil
}

func (s *MemoryStore) ReorderSubCategory(_ context.Context, categorySlug, slug, direction string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureTaxonomyMaps()
	parent := strings.TrimSpace(categorySlug)
	trimmed := strings.TrimSpace(slug)
	if _, ok := s.subCategories[subCategoryKey(parent, trimmed)]; !ok {
		return mongo.ErrNoDocuments
	}
	items := make([]SubCategory, 0)
	for _, sub := range s.subCategories {
		if sub.CategorySlug == parent {
			items = append(items, sub)
		}
	}
	sortSubCategories(items)
	index := -1
	for i, sub := range items {
		if sub.Slug == trimmed {
			index = i
			break
		}
	}
	neighbor, err := taxonomyNeighborIndex(index, len(items), direction)
	if err != nil {
		return err
	}
	aKey := subCategoryKey(parent, items[index].Slug)
	bKey := subCategoryKey(parent, items[neighbor].Slug)
	a := s.subCategories[aKey]
	b := s.subCategories[bKey]
	a.SortOrder, b.SortOrder = b.SortOrder, a.SortOrder
	s.subCategories[aKey] = cloneSubCategory(a)
	s.subCategories[bKey] = cloneSubCategory(b)
	return nil
}

func (s *MemoryStore) EnsureTaxonomyIndexes(_ context.Context) error {
	return nil
}

func (s *MemoryStore) ReplaceTaxonomy(_ context.Context, categories []Category, subCategories []SubCategory) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureTaxonomyMaps()

	nextCategories := make(map[string]Category, len(categories))
	for _, category := range categories {
		slug := strings.TrimSpace(category.Slug)
		if slug == "" {
			return fmt.Errorf("category slug is required")
		}
		if err := validateTaxonomyIcon(category.Icon); err != nil {
			return err
		}
		if category.ID.IsZero() {
			category.ID = primitive.NewObjectID()
		}
		category.Slug = slug
		names, _, err := cleanTaxonomyText(category.Names, nil)
		if err != nil {
			return fmt.Errorf("category %q: %w", slug, err)
		}
		category.Names = names
		category.Icon = strings.TrimSpace(category.Icon)
		nextCategories[slug] = cloneCategory(category)
	}

	nextSubs := make(map[string]SubCategory, len(subCategories))
	for _, sub := range subCategories {
		parent := strings.TrimSpace(sub.CategorySlug)
		slug := strings.TrimSpace(sub.Slug)
		if parent == "" || slug == "" {
			return fmt.Errorf("sub-category categorySlug and slug are required")
		}
		if err := validateTaxonomyIcon(sub.Icon); err != nil {
			return err
		}
		if sub.ID.IsZero() {
			sub.ID = primitive.NewObjectID()
		}
		sub.CategorySlug = parent
		sub.Slug = slug
		names, descriptions, err := cleanTaxonomyText(sub.Names, sub.Descriptions)
		if err != nil {
			return fmt.Errorf("sub-category %q/%q: %w", parent, slug, err)
		}
		sub.Names, sub.Descriptions = names, descriptions
		sub.Icon = strings.TrimSpace(sub.Icon)
		nextSubs[subCategoryKey(parent, slug)] = cloneSubCategory(sub)
	}

	s.categories = nextCategories
	s.subCategories = nextSubs
	return nil
}

func (s *MongoStore) ListCategories(ctx context.Context) ([]Category, error) {
	cursor, err := s.database().Collection(collectionCategories).Find(
		ctx,
		bson.M{},
		options.Find().SetSort(bson.D{{Key: "sortOrder", Value: 1}, {Key: "slug", Value: 1}}),
	)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	items := []Category{}
	for cursor.Next(ctx) {
		var category Category
		if err := cursor.Decode(&category); err != nil {
			return nil, err
		}
		items = append(items, category)
	}
	if err := cursor.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *MongoStore) GetCategoryBySlug(ctx context.Context, slug string) (*Category, error) {
	var category Category
	if err := s.database().Collection(collectionCategories).FindOne(
		ctx,
		bson.M{"slug": strings.TrimSpace(slug)},
	).Decode(&category); err != nil {
		return nil, err
	}
	return &category, nil
}

func (s *MongoStore) CreateCategory(ctx context.Context, category Category) (Category, error) {
	names, _, err := cleanTaxonomyText(category.Names, nil)
	if err != nil {
		return Category{}, err
	}
	slug := strings.TrimSpace(category.Slug)
	icon := strings.TrimSpace(category.Icon)
	if slug == "" {
		return Category{}, fmt.Errorf("category slug is required")
	}
	if err := validateTaxonomyIcon(icon); err != nil {
		return Category{}, err
	}

	maxOrder := 0
	var top Category
	err = s.database().Collection(collectionCategories).FindOne(
		ctx,
		bson.M{},
		options.FindOne().SetSort(bson.D{{Key: "sortOrder", Value: -1}}),
	).Decode(&top)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return Category{}, err
	}
	if err == nil {
		maxOrder = top.SortOrder
	}

	if category.ID.IsZero() {
		category.ID = primitive.NewObjectID()
	}
	category.Slug, category.Names, category.Icon = slug, names, icon
	category.SortOrder = maxOrder + 1

	if _, err := s.database().Collection(collectionCategories).InsertOne(ctx, category); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return Category{}, ErrTaxonomySlugExists
		}
		return Category{}, err
	}
	return category, nil
}

func (s *MongoStore) UpdateCategory(ctx context.Context, slug string, names localized.Text, icon string) (Category, error) {
	trimmed := strings.TrimSpace(slug)
	names, _, err := cleanTaxonomyText(names, nil)
	if err != nil {
		return Category{}, err
	}
	icon = strings.TrimSpace(icon)
	if err := validateTaxonomyIcon(icon); err != nil {
		return Category{}, err
	}

	var updated Category
	err = s.database().Collection(collectionCategories).FindOneAndUpdate(
		ctx,
		bson.M{"slug": trimmed},
		bson.M{"$set": bson.M{"names": names, "icon": icon}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return Category{}, mongo.ErrNoDocuments
	}
	if err != nil {
		return Category{}, err
	}
	return updated, nil
}

func (s *MongoStore) DeleteCategory(ctx context.Context, slug string) error {
	trimmed := strings.TrimSpace(slug)
	var child SubCategory
	err := s.database().Collection(collectionSubCategories).FindOne(
		ctx,
		bson.M{"categorySlug": trimmed},
	).Decode(&child)
	if err == nil {
		return ErrCategoryHasSubCategories
	}
	if !errors.Is(err, mongo.ErrNoDocuments) {
		return err
	}

	result, err := s.database().Collection(collectionCategories).DeleteOne(ctx, bson.M{"slug": trimmed})
	if err != nil {
		return err
	}
	if result != nil && result.DeletedCount == 0 {
		return mongo.ErrNoDocuments
	}
	return nil
}

func (s *MongoStore) ListSubCategories(ctx context.Context, categorySlug string) ([]SubCategory, error) {
	filter := bson.M{}
	if parent := strings.TrimSpace(categorySlug); parent != "" {
		filter["categorySlug"] = parent
	}
	cursor, err := s.database().Collection(collectionSubCategories).Find(
		ctx,
		filter,
		options.Find().SetSort(bson.D{
			{Key: "sortOrder", Value: 1},
			{Key: "categorySlug", Value: 1},
			{Key: "slug", Value: 1},
		}),
	)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	items := []SubCategory{}
	for cursor.Next(ctx) {
		var sub SubCategory
		if err := cursor.Decode(&sub); err != nil {
			return nil, err
		}
		items = append(items, sub)
	}
	if err := cursor.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (s *MongoStore) GetSubCategoryBySlug(ctx context.Context, categorySlug, slug string) (*SubCategory, error) {
	var sub SubCategory
	if err := s.database().Collection(collectionSubCategories).FindOne(
		ctx,
		bson.M{
			"categorySlug": strings.TrimSpace(categorySlug),
			"slug":         strings.TrimSpace(slug),
		},
	).Decode(&sub); err != nil {
		return nil, err
	}
	return &sub, nil
}

func (s *MongoStore) CreateSubCategory(ctx context.Context, sub SubCategory) (SubCategory, error) {
	parent := strings.TrimSpace(sub.CategorySlug)
	slug := strings.TrimSpace(sub.Slug)
	icon := strings.TrimSpace(sub.Icon)
	names, descriptions, err := cleanTaxonomyText(sub.Names, sub.Descriptions)
	if err != nil {
		return SubCategory{}, err
	}
	if parent == "" || slug == "" {
		return SubCategory{}, fmt.Errorf("sub-category categorySlug and slug are required")
	}
	if err := validateTaxonomyIcon(icon); err != nil {
		return SubCategory{}, err
	}

	if _, err := s.GetCategoryBySlug(ctx, parent); err != nil {
		return SubCategory{}, err
	}

	maxOrder := 0
	var top SubCategory
	err = s.database().Collection(collectionSubCategories).FindOne(
		ctx,
		bson.M{"categorySlug": parent},
		options.FindOne().SetSort(bson.D{{Key: "sortOrder", Value: -1}}),
	).Decode(&top)
	if err != nil && !errors.Is(err, mongo.ErrNoDocuments) {
		return SubCategory{}, err
	}
	if err == nil {
		maxOrder = top.SortOrder
	}

	if sub.ID.IsZero() {
		sub.ID = primitive.NewObjectID()
	}
	sub.CategorySlug, sub.Slug, sub.Icon = parent, slug, icon
	sub.Names, sub.Descriptions = names, descriptions
	sub.SortOrder = maxOrder + 1

	if _, err := s.database().Collection(collectionSubCategories).InsertOne(ctx, sub); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return SubCategory{}, ErrTaxonomySlugExists
		}
		return SubCategory{}, err
	}
	return sub, nil
}

func (s *MongoStore) UpdateSubCategory(ctx context.Context, categorySlug, slug string, names localized.Text, icon string, descriptions localized.Text) (SubCategory, error) {
	parent := strings.TrimSpace(categorySlug)
	trimmed := strings.TrimSpace(slug)
	names, descriptions, err := cleanTaxonomyText(names, descriptions)
	if err != nil {
		return SubCategory{}, err
	}
	icon = strings.TrimSpace(icon)
	if err := validateTaxonomyIcon(icon); err != nil {
		return SubCategory{}, err
	}

	var updated SubCategory
	err = s.database().Collection(collectionSubCategories).FindOneAndUpdate(
		ctx,
		bson.M{"categorySlug": parent, "slug": trimmed},
		bson.M{"$set": bson.M{"names": names, "icon": icon, "descriptions": descriptions}},
		options.FindOneAndUpdate().SetReturnDocument(options.After),
	).Decode(&updated)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return SubCategory{}, mongo.ErrNoDocuments
	}
	if err != nil {
		return SubCategory{}, err
	}
	return updated, nil
}

func (s *MongoStore) DeleteSubCategory(ctx context.Context, categorySlug, slug string) error {
	result, err := s.database().Collection(collectionSubCategories).DeleteOne(ctx, bson.M{
		"categorySlug": strings.TrimSpace(categorySlug),
		"slug":         strings.TrimSpace(slug),
	})
	if err != nil {
		return err
	}
	if result != nil && result.DeletedCount == 0 {
		return mongo.ErrNoDocuments
	}
	return nil
}

func (s *MongoStore) ReorderCategory(ctx context.Context, slug, direction string) error {
	trimmed := strings.TrimSpace(slug)
	items, err := s.ListCategories(ctx)
	if err != nil {
		return err
	}
	index := -1
	for i, category := range items {
		if category.Slug == trimmed {
			index = i
			break
		}
	}
	if index < 0 {
		return mongo.ErrNoDocuments
	}
	neighbor, err := taxonomyNeighborIndex(index, len(items), direction)
	if err != nil {
		return err
	}
	a, b := items[index], items[neighbor]
	coll := s.database().Collection(collectionCategories)
	if _, err := coll.UpdateOne(ctx, bson.M{"slug": a.Slug}, bson.M{"$set": bson.M{"sortOrder": b.SortOrder}}); err != nil {
		return err
	}
	if _, err := coll.UpdateOne(ctx, bson.M{"slug": b.Slug}, bson.M{"$set": bson.M{"sortOrder": a.SortOrder}}); err != nil {
		return err
	}
	return nil
}

func (s *MongoStore) ReorderSubCategory(ctx context.Context, categorySlug, slug, direction string) error {
	parent := strings.TrimSpace(categorySlug)
	trimmed := strings.TrimSpace(slug)
	items, err := s.ListSubCategories(ctx, parent)
	if err != nil {
		return err
	}
	index := -1
	for i, sub := range items {
		if sub.Slug == trimmed {
			index = i
			break
		}
	}
	if index < 0 {
		return mongo.ErrNoDocuments
	}
	neighbor, err := taxonomyNeighborIndex(index, len(items), direction)
	if err != nil {
		return err
	}
	a, b := items[index], items[neighbor]
	coll := s.database().Collection(collectionSubCategories)
	if _, err := coll.UpdateOne(ctx, bson.M{"categorySlug": parent, "slug": a.Slug}, bson.M{"$set": bson.M{"sortOrder": b.SortOrder}}); err != nil {
		return err
	}
	if _, err := coll.UpdateOne(ctx, bson.M{"categorySlug": parent, "slug": b.Slug}, bson.M{"$set": bson.M{"sortOrder": a.SortOrder}}); err != nil {
		return err
	}
	return nil
}

func (s *MongoStore) EnsureTaxonomyIndexes(ctx context.Context) error {
	if err := s.database().Collection(collectionCategories).CreateIndexes(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "slug", Value: 1}},
			Options: options.Index().SetUnique(true).SetName("categories_slug_unique"),
		},
	}); err != nil {
		return err
	}
	return s.database().Collection(collectionSubCategories).CreateIndexes(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "categorySlug", Value: 1}, {Key: "slug", Value: 1}},
			Options: options.Index().SetUnique(true).SetName("sub_categories_parent_slug_unique"),
		},
	})
}

func (s *MongoStore) ReplaceTaxonomy(ctx context.Context, categories []Category, subCategories []SubCategory) error {
	preparedCategories := make([]Category, 0, len(categories))
	for _, category := range categories {
		slug := strings.TrimSpace(category.Slug)
		if slug == "" {
			return fmt.Errorf("category slug is required")
		}
		if err := validateTaxonomyIcon(category.Icon); err != nil {
			return err
		}
		if category.ID.IsZero() {
			category.ID = primitive.NewObjectID()
		}
		category.Slug = slug
		names, _, err := cleanTaxonomyText(category.Names, nil)
		if err != nil {
			return fmt.Errorf("category %q: %w", slug, err)
		}
		category.Names = names
		category.Icon = strings.TrimSpace(category.Icon)
		preparedCategories = append(preparedCategories, category)
	}

	preparedSubs := make([]SubCategory, 0, len(subCategories))
	for _, sub := range subCategories {
		parent := strings.TrimSpace(sub.CategorySlug)
		slug := strings.TrimSpace(sub.Slug)
		if parent == "" || slug == "" {
			return fmt.Errorf("sub-category categorySlug and slug are required")
		}
		if err := validateTaxonomyIcon(sub.Icon); err != nil {
			return err
		}
		if sub.ID.IsZero() {
			sub.ID = primitive.NewObjectID()
		}
		sub.CategorySlug = parent
		sub.Slug = slug
		names, descriptions, err := cleanTaxonomyText(sub.Names, sub.Descriptions)
		if err != nil {
			return fmt.Errorf("sub-category %q/%q: %w", parent, slug, err)
		}
		sub.Names, sub.Descriptions = names, descriptions
		sub.Icon = strings.TrimSpace(sub.Icon)
		preparedSubs = append(preparedSubs, sub)
	}

	db := s.database()
	stagingCats := db.Collection(collectionCategoriesStaging)
	stagingSubs := db.Collection(collectionSubCategoriesStaging)

	if _, err := stagingCats.DeleteMany(ctx, bson.M{}); err != nil {
		return err
	}
	if _, err := stagingSubs.DeleteMany(ctx, bson.M{}); err != nil {
		return err
	}
	for _, category := range preparedCategories {
		if _, err := stagingCats.InsertOne(ctx, category); err != nil {
			return err
		}
	}
	for _, sub := range preparedSubs {
		if _, err := stagingSubs.InsertOne(ctx, sub); err != nil {
			return err
		}
	}
	if err := stagingCats.CreateIndexes(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "slug", Value: 1}},
			Options: options.Index().SetUnique(true).SetName("categories_slug_unique"),
		},
	}); err != nil {
		return err
	}
	if err := stagingSubs.CreateIndexes(ctx, []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "categorySlug", Value: 1}, {Key: "slug", Value: 1}},
			Options: options.Index().SetUnique(true).SetName("sub_categories_parent_slug_unique"),
		},
	}); err != nil {
		return err
	}

	// Promote staging only after both collections are fully written.
	if err := db.RenameCollection(ctx, collectionCategoriesStaging, collectionCategories, true); err != nil {
		return err
	}
	return db.RenameCollection(ctx, collectionSubCategoriesStaging, collectionSubCategories, true)
}
