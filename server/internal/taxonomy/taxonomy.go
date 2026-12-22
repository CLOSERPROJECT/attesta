// Package taxonomy keeps the platform-global categories under which Streams are
// found: each Category holds Sub-categories, in the order the Platform Admin gives
// them.
package taxonomy

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/slug"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
)

var (
	ErrNotFound                 = errors.New("taxonomy: no such category")
	ErrSlugExists               = errors.New("taxonomy slug already exists")
	ErrInvalidIcon              = errors.New("invalid taxonomy icon")
	ErrNameMissing              = errors.New("taxonomy: an English name is required")
	ErrDescriptionMissing       = errors.New("taxonomy: a description needs an English text")
	ErrReorderBoundary          = errors.New("cannot move further")
	ErrCategoryHasSubCategories = errors.New("category has sub-categories")
	ErrUseUnknown               = errors.New("cannot check what uses the sub-category")
)

// InUseError refuses to delete a sub-category that is still named.
type InUseError struct{ Use streams.Use }

func (e *InUseError) Error() string { return fmt.Sprintf("sub-category in use: %+v", e.Use) }

// Taxonomy takes slugs and texts as typed: it trims them and drops empty texts.
// Every text needs its English, on which the other languages fall back. A method
// that names a record that is not there fails with ErrNotFound.
type Taxonomy struct {
	store     Store
	languages []string
	uses      func(context.Context) (map[streams.SubCategory]streams.Use, error)
}

// New takes the languages that a seed file may use. uses says what names each
// sub-category; with nil, that is unknown and no sub-category can be deleted.
func New(store Store, languages []string, uses func(context.Context) (map[streams.SubCategory]streams.Use, error)) *Taxonomy {
	return &Taxonomy{store: store, languages: languages, uses: uses}
}

// Category has the texts in every language, unlike its CategoryNode.
func (t *Taxonomy) Category(ctx context.Context, categorySlug string) (Category, error) {
	items, err := t.store.ListCategories(ctx)
	if err != nil {
		return Category{}, err
	}
	i, err := categoryIndex(items, categorySlug)
	if err != nil {
		return Category{}, err
	}
	return items[i], nil
}

func (t *Taxonomy) SubCategory(ctx context.Context, categorySlug, subSlug string) (SubCategory, error) {
	items, i, err := t.siblings(ctx, categorySlug, subSlug)
	if err != nil {
		return SubCategory{}, err
	}
	return items[i], nil
}

// AddCategory puts the category last. Its slug comes from the English name and
// stays when the name changes.
func (t *Taxonomy) AddCategory(ctx context.Context, names localized.Text, icon string) error {
	added := Category{Slug: slug.From(names[localized.Primary])}
	var err error
	if added.Names, _, err = cleanText(names, nil); err != nil {
		return err
	}
	if added.Icon, err = cleanIcon(icon); err != nil {
		return err
	}
	items, err := t.store.ListCategories(ctx)
	if err != nil {
		return err
	}
	added.SortOrder = 1
	if len(items) > 0 {
		added.SortOrder = items[len(items)-1].SortOrder + 1
	}
	return t.store.InsertCategory(ctx, added)
}

// AddSubCategory is AddCategory within a category, where alone the slug is unique.
func (t *Taxonomy) AddSubCategory(ctx context.Context, categorySlug string, names, descriptions localized.Text, icon string) error {
	added := SubCategory{CategorySlug: strings.TrimSpace(categorySlug), Slug: slug.From(names[localized.Primary])}
	var err error
	if added.Names, added.Descriptions, err = cleanText(names, descriptions); err != nil {
		return err
	}
	if added.Icon, err = cleanIcon(icon); err != nil {
		return err
	}
	if _, err := t.Category(ctx, added.CategorySlug); err != nil {
		return err
	}
	items, err := t.store.ListSubCategories(ctx, added.CategorySlug)
	if err != nil {
		return err
	}
	added.SortOrder = 1
	if len(items) > 0 {
		added.SortOrder = items[len(items)-1].SortOrder + 1
	}
	return t.store.InsertSubCategory(ctx, added)
}

// EditCategory replaces the icon and the names in the languages given; the other
// languages stay, and a language given empty is removed.
func (t *Taxonomy) EditCategory(ctx context.Context, categorySlug string, names localized.Text, icon string) error {
	saved, err := t.Category(ctx, categorySlug)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	saved.Slug = strings.TrimSpace(categorySlug)
	if saved.Names, _, err = cleanText(over(saved.Names, names), nil); err != nil {
		return err
	}
	if saved.Icon, err = cleanIcon(icon); err != nil {
		return err
	}
	return t.store.UpdateCategory(ctx, saved)
}

// EditSubCategory is EditCategory with descriptions, which follow the same rule.
func (t *Taxonomy) EditSubCategory(ctx context.Context, categorySlug, subSlug string, names, descriptions localized.Text, icon string) error {
	saved, err := t.SubCategory(ctx, categorySlug, subSlug)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	saved.CategorySlug, saved.Slug = strings.TrimSpace(categorySlug), strings.TrimSpace(subSlug)
	if saved.Names, saved.Descriptions, err = cleanText(over(saved.Names, names), over(saved.Descriptions, descriptions)); err != nil {
		return err
	}
	if saved.Icon, err = cleanIcon(icon); err != nil {
		return err
	}
	return t.store.UpdateSubCategory(ctx, saved)
}

// MoveCategory swaps the category with its neighbour; direction is "up" or "down".
func (t *Taxonomy) MoveCategory(ctx context.Context, categorySlug, direction string) error {
	items, err := t.store.ListCategories(ctx)
	if err != nil {
		return err
	}
	i, err := categoryIndex(items, categorySlug)
	if err != nil {
		return err
	}
	j, err := neighbor(i, len(items), direction)
	if err != nil {
		return err
	}
	if err := t.store.SetCategoryOrder(ctx, items[i].Slug, items[j].SortOrder); err != nil {
		return err
	}
	return t.store.SetCategoryOrder(ctx, items[j].Slug, items[i].SortOrder)
}

// MoveSubCategory is MoveCategory among the sub-categories of one category.
func (t *Taxonomy) MoveSubCategory(ctx context.Context, categorySlug, subSlug, direction string) error {
	items, i, err := t.siblings(ctx, categorySlug, subSlug)
	if err != nil {
		return err
	}
	j, err := neighbor(i, len(items), direction)
	if err != nil {
		return err
	}
	parent := items[i].CategorySlug
	if err := t.store.SetSubCategoryOrder(ctx, parent, items[i].Slug, items[j].SortOrder); err != nil {
		return err
	}
	return t.store.SetSubCategoryOrder(ctx, parent, items[j].Slug, items[i].SortOrder)
}

// DeleteCategory fails with ErrCategoryHasSubCategories while it has any.
func (t *Taxonomy) DeleteCategory(ctx context.Context, categorySlug string) error {
	categorySlug = strings.TrimSpace(categorySlug)
	if categorySlug != "" {
		subs, err := t.store.ListSubCategories(ctx, categorySlug)
		if err != nil {
			return err
		}
		if len(subs) > 0 {
			return ErrCategoryHasSubCategories
		}
	}
	return t.store.DeleteCategory(ctx, categorySlug)
}

// DeleteSubCategory fails with an InUseError while the sub-category is named, and
// with ErrUseUnknown when that cannot be checked. Seed does not ask.
func (t *Taxonomy) DeleteSubCategory(ctx context.Context, categorySlug, subSlug string) error {
	at := streams.SubCategory{Category: strings.TrimSpace(categorySlug), Slug: strings.TrimSpace(subSlug)}
	uses, err := t.InUse(ctx)
	if err != nil {
		return err
	}
	if use := uses[at]; use != (streams.Use{}) {
		return &InUseError{Use: use}
	}
	return t.store.DeleteSubCategory(ctx, at.Category, at.Slug)
}

// InUse has only the sub-categories that something names. It fails with ErrUseUnknown.
func (t *Taxonomy) InUse(ctx context.Context) (map[streams.SubCategory]streams.Use, error) {
	if t.uses == nil {
		return nil, ErrUseUnknown
	}
	uses, err := t.uses(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUseUnknown, err)
	}
	return uses, nil
}

// siblings is every sub-category of the category, and the place of one among them.
func (t *Taxonomy) siblings(ctx context.Context, categorySlug, subSlug string) ([]SubCategory, int, error) {
	categorySlug, subSlug = strings.TrimSpace(categorySlug), strings.TrimSpace(subSlug)
	if categorySlug == "" {
		return nil, 0, ErrNotFound
	}
	items, err := t.store.ListSubCategories(ctx, categorySlug)
	if err != nil {
		return nil, 0, err
	}
	i := slices.IndexFunc(items, func(sub SubCategory) bool { return sub.Slug == subSlug })
	if i < 0 {
		return nil, 0, ErrNotFound
	}
	return items, i, nil
}

func categoryIndex(items []Category, categorySlug string) (int, error) {
	categorySlug = strings.TrimSpace(categorySlug)
	i := slices.IndexFunc(items, func(c Category) bool { return c.Slug == categorySlug })
	if i < 0 {
		return 0, ErrNotFound
	}
	return i, nil
}

func neighbor(index, length int, direction string) (int, error) {
	switch strings.TrimSpace(direction) {
	case "up":
		if index <= 0 {
			return 0, ErrReorderBoundary
		}
		return index - 1, nil
	case "down":
		if index >= length-1 {
			return 0, ErrReorderBoundary
		}
		return index + 1, nil
	default:
		return 0, fmt.Errorf("invalid reorder direction: %q", direction)
	}
}

func over(saved, given localized.Text) localized.Text {
	text := localized.Text{}
	maps.Copy(text, saved)
	maps.Copy(text, given)
	return text
}

// cleanText is the one rule for the text a Category or Sub-category is stored with.
func cleanText(names, descriptions localized.Text) (localized.Text, localized.Text, error) {
	names, descriptions = names.Clean(), descriptions.Clean()
	switch {
	case names[localized.Primary] == "":
		return nil, nil, ErrNameMissing
	case len(descriptions) > 0 && descriptions[localized.Primary] == "":
		return nil, nil, ErrDescriptionMissing
	}
	return names, descriptions, nil
}

// 24 keys from the Figma seed, unprefixed.
var iconAllowlist = map[string]struct{}{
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

// IconKeys lists the icons a category or sub-category may have, sorted.
func IconKeys() []string {
	keys := make([]string, 0, len(iconAllowlist))
	for key := range iconAllowlist {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func cleanIcon(icon string) (string, error) {
	key := strings.TrimSpace(icon)
	if _, ok := iconAllowlist[key]; !ok {
		return "", fmt.Errorf("%w: %q", ErrInvalidIcon, icon)
	}
	return key, nil
}
