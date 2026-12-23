package taxonomy

import (
	"context"
	"maps"
	"sort"
	"strings"
	"sync"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/mongoport"
)

type Category struct {
	ID        primitive.ObjectID `bson:"_id,omitempty"`
	Names     localized.Text     `bson:"names"`
	Icon      string             `bson:"icon"`
	Slug      string             `bson:"slug"`
	SortOrder int                `bson:"sortOrder"`
}

type SubCategory struct {
	ID           primitive.ObjectID `bson:"_id,omitempty"`
	Names        localized.Text     `bson:"names"`
	Icon         string             `bson:"icon"`
	Slug         string             `bson:"slug"`
	SortOrder    int                `bson:"sortOrder"`
	Descriptions localized.Text     `bson:"descriptions,omitempty"`
	CategorySlug string             `bson:"categorySlug"`
}

// Store keeps the records as they are given: the rules are Taxonomy's. Lists are
// ordered by SortOrder, then by slug. Insert and Replace give an ID to a record that
// has none, and fail with ErrSlugExists for a second category with a slug, or a
// second sub-category with a slug within one category. Update and Delete fail with
// ErrNotFound.
type Store interface {
	ListCategories(ctx context.Context) ([]Category, error)
	// An empty categorySlug lists those of every category.
	ListSubCategories(ctx context.Context, categorySlug string) ([]SubCategory, error)
	InsertCategory(ctx context.Context, category Category) error
	InsertSubCategory(ctx context.Context, sub SubCategory) error
	// UpdateCategory writes the names and the icon of the category with that slug.
	UpdateCategory(ctx context.Context, category Category) error
	// UpdateSubCategory writes the names, the icon and the descriptions.
	UpdateSubCategory(ctx context.Context, sub SubCategory) error
	SetCategoryOrder(ctx context.Context, categorySlug string, order int) error
	SetSubCategoryOrder(ctx context.Context, categorySlug, subSlug string, order int) error
	DeleteCategory(ctx context.Context, categorySlug string) error
	DeleteSubCategory(ctx context.Context, categorySlug, subSlug string) error
	// Replace puts these records in the place of all the others. On failure the
	// old ones stay, except in Mongo once the new categories are in place: if the
	// sub-categories then fail to follow, the old ones stay under the new categories.
	Replace(ctx context.Context, categories []Category, subs []SubCategory) error
}

type memoryStore struct {
	mu         sync.RWMutex
	categories map[string]Category
	subs       map[subKey]SubCategory
}

type subKey struct{ category, slug string }

func NewMemoryStore() Store {
	return &memoryStore{categories: map[string]Category{}, subs: map[subKey]SubCategory{}}
}

func cloneCategory(category Category) Category {
	category.Names = maps.Clone(category.Names)
	return category
}

func cloneSubCategory(sub SubCategory) SubCategory {
	sub.Names, sub.Descriptions = maps.Clone(sub.Names), maps.Clone(sub.Descriptions)
	return sub
}

func (s *memoryStore) ListCategories(context.Context) ([]Category, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]Category, 0, len(s.categories))
	for _, category := range s.categories {
		items = append(items, cloneCategory(category))
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].SortOrder != items[j].SortOrder {
			return items[i].SortOrder < items[j].SortOrder
		}
		return items[i].Slug < items[j].Slug
	})
	return items, nil
}

func (s *memoryStore) ListSubCategories(_ context.Context, categorySlug string) ([]SubCategory, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	parent := strings.TrimSpace(categorySlug)
	items := make([]SubCategory, 0)
	for _, sub := range s.subs {
		if parent != "" && sub.CategorySlug != parent {
			continue
		}
		items = append(items, cloneSubCategory(sub))
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].SortOrder != items[j].SortOrder {
			return items[i].SortOrder < items[j].SortOrder
		}
		if items[i].CategorySlug != items[j].CategorySlug {
			return items[i].CategorySlug < items[j].CategorySlug
		}
		return items[i].Slug < items[j].Slug
	})
	return items, nil
}

func (s *memoryStore) InsertCategory(_ context.Context, category Category) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return insertCategory(s.categories, category)
}

func insertCategory(into map[string]Category, category Category) error {
	if _, exists := into[category.Slug]; exists {
		return ErrSlugExists
	}
	if category.ID.IsZero() {
		category.ID = primitive.NewObjectID()
	}
	into[category.Slug] = cloneCategory(category)
	return nil
}

func (s *memoryStore) InsertSubCategory(_ context.Context, sub SubCategory) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return insertSubCategory(s.subs, sub)
}

func insertSubCategory(into map[subKey]SubCategory, sub SubCategory) error {
	key := subKey{sub.CategorySlug, sub.Slug}
	if _, exists := into[key]; exists {
		return ErrSlugExists
	}
	if sub.ID.IsZero() {
		sub.ID = primitive.NewObjectID()
	}
	into[key] = cloneSubCategory(sub)
	return nil
}

func (s *memoryStore) changeCategory(slug string, change func(*Category)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	category, ok := s.categories[slug]
	if !ok {
		return ErrNotFound
	}
	change(&category)
	s.categories[slug] = cloneCategory(category)
	return nil
}

func (s *memoryStore) changeSubCategory(key subKey, change func(*SubCategory)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub, ok := s.subs[key]
	if !ok {
		return ErrNotFound
	}
	change(&sub)
	s.subs[key] = cloneSubCategory(sub)
	return nil
}

func (s *memoryStore) UpdateCategory(_ context.Context, category Category) error {
	return s.changeCategory(category.Slug, func(saved *Category) {
		saved.Names, saved.Icon = category.Names, category.Icon
	})
}

func (s *memoryStore) UpdateSubCategory(_ context.Context, sub SubCategory) error {
	return s.changeSubCategory(subKey{sub.CategorySlug, sub.Slug}, func(saved *SubCategory) {
		saved.Names, saved.Icon, saved.Descriptions = sub.Names, sub.Icon, sub.Descriptions
	})
}

func (s *memoryStore) SetCategoryOrder(_ context.Context, categorySlug string, order int) error {
	return s.changeCategory(categorySlug, func(saved *Category) { saved.SortOrder = order })
}

func (s *memoryStore) SetSubCategoryOrder(_ context.Context, categorySlug, subSlug string, order int) error {
	return s.changeSubCategory(subKey{categorySlug, subSlug}, func(saved *SubCategory) { saved.SortOrder = order })
}

func (s *memoryStore) DeleteCategory(_ context.Context, categorySlug string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.categories[categorySlug]; !ok {
		return ErrNotFound
	}
	delete(s.categories, categorySlug)
	return nil
}

func (s *memoryStore) DeleteSubCategory(_ context.Context, categorySlug, subSlug string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := subKey{categorySlug, subSlug}
	if _, ok := s.subs[key]; !ok {
		return ErrNotFound
	}
	delete(s.subs, key)
	return nil
}

func (s *memoryStore) Replace(_ context.Context, categories []Category, subs []SubCategory) error {
	nextCategories, nextSubs := map[string]Category{}, map[subKey]SubCategory{}
	for _, category := range categories {
		if err := insertCategory(nextCategories, category); err != nil {
			return err
		}
	}
	for _, sub := range subs {
		if err := insertSubCategory(nextSubs, sub); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.categories, s.subs = nextCategories, nextSubs
	return nil
}

const (
	collectionCategories           = "categories"
	collectionSubCategories        = "sub_categories"
	collectionCategoriesStaging    = "categories__next"
	collectionSubCategoriesStaging = "sub_categories__next"
)

var (
	categoryIndexes = []mongo.IndexModel{{
		Keys:    bson.D{{Key: "slug", Value: 1}},
		Options: options.Index().SetUnique(true).SetName("categories_slug_unique"),
	}}
	subCategoryIndexes = []mongo.IndexModel{{
		Keys:    bson.D{{Key: "categorySlug", Value: 1}, {Key: "slug", Value: 1}},
		Options: options.Index().SetUnique(true).SetName("sub_categories_parent_slug_unique"),
	}}
)

type mongoStore struct{ db mongoport.Database }

func NewMongoStore(db *mongo.Database) Store {
	return mongoStore{db: mongoport.New(db)}
}

func findAll[T any](ctx context.Context, collection mongoport.Collection, filter bson.M, order ...string) ([]T, error) {
	sortBy := bson.D{}
	for _, key := range order {
		sortBy = append(sortBy, bson.E{Key: key, Value: 1})
	}
	cursor, err := collection.Find(ctx, filter, options.Find().SetSort(sortBy))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	items := []T{}
	for cursor.Next(ctx) {
		var item T
		if err := cursor.Decode(&item); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := cursor.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (s mongoStore) ListCategories(ctx context.Context) ([]Category, error) {
	return findAll[Category](ctx, s.db.Collection(collectionCategories), bson.M{}, "sortOrder", "slug")
}

func (s mongoStore) ListSubCategories(ctx context.Context, categorySlug string) ([]SubCategory, error) {
	filter := bson.M{}
	if parent := strings.TrimSpace(categorySlug); parent != "" {
		filter["categorySlug"] = parent
	}
	return findAll[SubCategory](ctx, s.db.Collection(collectionSubCategories), filter, "sortOrder", "categorySlug", "slug")
}

// slugTaken gives ErrSlugExists for what a unique index refuses.
func slugTaken(err error) error {
	if mongo.IsDuplicateKeyError(err) {
		return ErrSlugExists
	}
	return err
}

func (s mongoStore) insert(ctx context.Context, collection string, record any) error {
	_, err := s.db.Collection(collection).InsertOne(ctx, record)
	return slugTaken(err)
}

func (s mongoStore) InsertCategory(ctx context.Context, category Category) error {
	if category.ID.IsZero() {
		category.ID = primitive.NewObjectID()
	}
	return s.insert(ctx, collectionCategories, category)
}

func (s mongoStore) InsertSubCategory(ctx context.Context, sub SubCategory) error {
	if sub.ID.IsZero() {
		sub.ID = primitive.NewObjectID()
	}
	return s.insert(ctx, collectionSubCategories, sub)
}

func (s mongoStore) set(ctx context.Context, collection string, filter, fields bson.M) error {
	result, err := s.db.Collection(collection).UpdateOne(ctx, filter, bson.M{"$set": fields})
	if err != nil {
		return err
	}
	if result.MatchedCount == 0 {
		return ErrNotFound
	}
	return nil
}

func (s mongoStore) UpdateCategory(ctx context.Context, category Category) error {
	return s.set(ctx, collectionCategories, bson.M{"slug": category.Slug},
		bson.M{"names": category.Names, "icon": category.Icon})
}

func (s mongoStore) UpdateSubCategory(ctx context.Context, sub SubCategory) error {
	return s.set(ctx, collectionSubCategories, bson.M{"categorySlug": sub.CategorySlug, "slug": sub.Slug},
		bson.M{"names": sub.Names, "icon": sub.Icon, "descriptions": sub.Descriptions})
}

func (s mongoStore) SetCategoryOrder(ctx context.Context, categorySlug string, order int) error {
	return s.set(ctx, collectionCategories, bson.M{"slug": categorySlug}, bson.M{"sortOrder": order})
}

func (s mongoStore) SetSubCategoryOrder(ctx context.Context, categorySlug, subSlug string, order int) error {
	return s.set(ctx, collectionSubCategories, bson.M{"categorySlug": categorySlug, "slug": subSlug}, bson.M{"sortOrder": order})
}

func (s mongoStore) delete(ctx context.Context, collection string, filter bson.M) error {
	result, err := s.db.Collection(collection).DeleteOne(ctx, filter)
	if err != nil {
		return err
	}
	if result.DeletedCount == 0 {
		return ErrNotFound
	}
	return nil
}

func (s mongoStore) DeleteCategory(ctx context.Context, categorySlug string) error {
	return s.delete(ctx, collectionCategories, bson.M{"slug": categorySlug})
}

func (s mongoStore) DeleteSubCategory(ctx context.Context, categorySlug, subSlug string) error {
	return s.delete(ctx, collectionSubCategories, bson.M{"categorySlug": categorySlug, "slug": subSlug})
}

// Replace builds both collections aside and renames them into place only when both
// are complete. The live ones are indexed first, so that slugs stay unique even if
// it then fails.
func (s mongoStore) Replace(ctx context.Context, categories []Category, subs []SubCategory) error {
	live := []struct {
		name    string
		indexes []mongo.IndexModel
	}{{collectionCategories, categoryIndexes}, {collectionSubCategories, subCategoryIndexes}}
	for _, collection := range live {
		if err := s.db.Collection(collection.name).CreateIndexes(ctx, collection.indexes); err != nil {
			return err
		}
	}

	for _, staging := range []string{collectionCategoriesStaging, collectionSubCategoriesStaging} {
		if _, err := s.db.Collection(staging).DeleteMany(ctx, bson.M{}); err != nil {
			return err
		}
	}
	for _, category := range categories {
		if category.ID.IsZero() {
			category.ID = primitive.NewObjectID()
		}
		if err := s.insert(ctx, collectionCategoriesStaging, category); err != nil {
			return err
		}
	}
	for _, sub := range subs {
		if sub.ID.IsZero() {
			sub.ID = primitive.NewObjectID()
		}
		if err := s.insert(ctx, collectionSubCategoriesStaging, sub); err != nil {
			return err
		}
	}
	if err := s.db.Collection(collectionCategoriesStaging).CreateIndexes(ctx, categoryIndexes); err != nil {
		return slugTaken(err)
	}
	if err := s.db.Collection(collectionSubCategoriesStaging).CreateIndexes(ctx, subCategoryIndexes); err != nil {
		return slugTaken(err)
	}

	if err := s.db.RenameCollection(ctx, collectionCategoriesStaging, collectionCategories, true); err != nil {
		return err
	}
	return s.db.RenameCollection(ctx, collectionSubCategoriesStaging, collectionSubCategories, true)
}
