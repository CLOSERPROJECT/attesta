package streams

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/slug"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

var (
	ErrNotFound = errors.New("streams: not found")
	// ErrStreamChanged means that the calculation is not what the admin saw.
	ErrStreamChanged = errors.New("streams: the stream changed in the meantime")
	// ErrWrongState means that the record's State does not allow the action. A split
	// is settled before a merge, and both before anything else.
	ErrWrongState         = errors.New("streams: not possible in this state")
	ErrNameMissing        = errors.New("streams: English name missing")
	ErrSubCategoryMissing = errors.New("streams: sub-category missing")
)

// reservedSlugs are other pages under /streams/.
var reservedSlugs = []string{"public"}

// Configs is the part of org.ConfigStore that a Catalog reads.
type Configs interface {
	ListActive(ctx context.Context) ([]org.ActiveConfig, error)
	Get(ctx context.Context, scope org.Scope, version string) (org.OrgConfig, error)
}

// Catalog is every Stream next to what the Platform Admin says about it. Reading
// never writes. Values it returns share the calculation: treat Streams and Stages
// as read-only.
//
// Publish, Confirm, SettleSplit and SettleMerge show Organizations in public. The
// caller must have asked the admin whether every Organization of the Stream agreed,
// and passes what was on screen then.
type Catalog struct {
	configs Configs
	records Records
	now     func() time.Time

	// writes keeps two first saves from naming one Stream twice.
	writes sync.Mutex

	loading sync.Mutex
	cached  *calculation
}

type calculation struct {
	active []org.ActiveConfig
	result Result
}

func NewCatalog(configs Configs, records Records) *Catalog {
	return &Catalog{configs: configs, records: records, now: time.Now}
}

type Overview struct {
	// Reviews lists records first, the oldest first, then new Streams by key.
	Reviews []Review
	// Unplaced and Missing are those of Result.
	Unplaced []Stage
	Missing  []org.BrokenPassportLink
}

func (c *Catalog) Overview(ctx context.Context) (Overview, error) {
	result, err := c.calculate(ctx)
	if err != nil {
		return Overview{}, err
	}
	records, err := c.records.List(ctx)
	if err != nil {
		return Overview{}, err
	}
	return Overview{Reviews: Compare(result, records), Unplaced: result.Unplaced, Missing: result.Missing}, nil
}

// Find takes a record ID or the key of a Stream. A Stream that a record continues
// gives the review of that record.
func (o Overview) Find(ref string) (Review, error) {
	for _, r := range o.Reviews {
		if r.Ref() == ref || slices.ContainsFunc(r.Streams, func(s Stream) bool { return s.Key() == ref }) {
			return r, nil
		}
	}
	return Review{}, fmt.Errorf("%w: %q", ErrNotFound, ref)
}

// Published lists the Stream that was named first at the top.
func (c *Catalog) Published(ctx context.Context) ([]PublicStream, error) {
	overview, err := c.Overview(ctx)
	if err != nil {
		return nil, err
	}
	var out []PublicStream
	for _, r := range overview.Reviews {
		if p, ok := r.Public(); ok {
			out = append(out, p)
		}
	}
	return out, nil
}

// PublishedBySlug fails with ErrNotFound for a draft as for an unknown slug.
func (c *Catalog) PublishedBySlug(ctx context.Context, slug string) (PublicStream, error) {
	published, err := c.Published(ctx)
	if err != nil {
		return PublicStream{}, err
	}
	for _, p := range published {
		if p.Slug == slug {
			return p, nil
		}
	}
	return PublicStream{}, fmt.Errorf("%w: %q", ErrNotFound, slug)
}

// Use says what names a sub-category.
type Use struct{ Stage, Record bool }

// UsedSubCategories covers every stage of every active Config, and the records of
// every status and state. A sub-category that nothing names is not in the map.
func (c *Catalog) UsedSubCategories(ctx context.Context) (map[SubCategory]Use, error) {
	result, err := c.calculate(ctx)
	if err != nil {
		return nil, err
	}
	records, err := c.records.List(ctx)
	if err != nil {
		return nil, err
	}
	used := map[SubCategory]Use{}
	for _, stage := range result.stages() {
		if at := (SubCategory{Category: stage.CategorySlug, Slug: stage.SubCategorySlug}); at.Category != "" && at.Slug != "" {
			use := used[at]
			use.Stage = true
			used[at] = use
		}
	}
	for _, r := range records {
		if at := r.SubCategory; at != (SubCategory{}) {
			use := used[at]
			use.Record = true
			used[at] = use
		}
	}
	return used, nil
}

// Clear forgets every name and publication, for a demo that starts over.
func (c *Catalog) Clear(ctx context.Context) error {
	c.writes.Lock()
	defer c.writes.Unlock()
	return c.records.Clear(ctx)
}

// SaveText replaces the whole text of ref, which is a Review.Ref. For a Stream
// without a record it creates a draft, with revision zero. The text of a published
// Stream is public at once. It confirms no Organization.
func (c *Catalog) SaveText(ctx context.Context, ref string, revision int64, text Text) (Record, error) {
	text.Names, text.Descriptions = text.Names.Clean(), text.Descriptions.Clean()
	if text.Names[localized.Primary] == "" {
		return Record{}, ErrNameMissing
	}
	c.writes.Lock()
	defer c.writes.Unlock()
	overview, review, err := c.at(ctx, ref, revision)
	if err != nil {
		return Record{}, err
	}
	record := review.Record
	if review.State == New {
		record = Record{
			ID:        primitive.NewObjectID().Hex(),
			Slug:      overview.freeSlug(text.Names[localized.Primary]),
			Status:    Draft,
			Confirmed: review.Streams[0].confirmed(),
		}
	}
	record.Text = text
	return c.save(ctx, record)
}

func (o Overview) freeSlug(name string) string {
	taken := slices.Clone(reservedSlugs)
	for _, r := range o.Reviews {
		taken = append(taken, r.Record.Slug)
	}
	base := slug.From(name)
	free := base
	for n := 2; slices.Contains(taken, free); n++ {
		free = base + "-" + strconv.Itoa(n)
	}
	return free
}

// Publish confirms the Stream and makes it public. The caller checks that the
// sub-category exists.
func (c *Catalog) Publish(ctx context.Context, id string, seen Seen) (Record, error) {
	return c.confirm(ctx, id, seen, Matched, func(r Review) (Record, error) {
		if r.Record.SubCategory.Category == "" || r.Record.SubCategory.Slug == "" {
			return Record{}, ErrSubCategoryMissing
		}
		r.Record.Status = Published
		return c.saveAs(ctx, r.Record, r.Streams[0])
	})
}

// Confirm accepts the stages that came and went.
func (c *Catalog) Confirm(ctx context.Context, id string, seen Seen) (Record, error) {
	return c.confirm(ctx, id, seen, Matched, func(r Review) (Record, error) {
		return c.saveAs(ctx, r.Record, r.Streams[0])
	})
}

// SettleSplit continues the record as one of its Streams. Each other one becomes new,
// unless another record continues it.
func (c *Catalog) SettleSplit(ctx context.Context, id, streamKey string, seen Seen) (Record, error) {
	return c.confirm(ctx, id, seen, Split, func(r Review) (Record, error) {
		for _, s := range r.Streams {
			if s.Key() == streamKey {
				return c.saveAs(ctx, r.Record, s)
			}
		}
		return Record{}, fmt.Errorf("%w: %q", ErrNotFound, streamKey)
	})
}

// SettleMerge keeps one record for the Stream. The others hold no Stream any more
// and become drafts, with their text.
func (c *Catalog) SettleMerge(ctx context.Context, keepID string, seen Seen) (Record, error) {
	return c.confirm(ctx, keepID, seen, Merged, func(r Review) (Record, error) {
		if r.SplitFirst {
			return Record{}, fmt.Errorf("%w: a merged record is also split", ErrWrongState)
		}
		// Kept record first: if a later write fails, the merge is still there to settle,
		// and two admins who choose differently cannot drop both.
		kept, err := c.saveAs(ctx, r.Record, r.Streams[0])
		if err != nil {
			return Record{}, err
		}
		for _, other := range r.MergedWith {
			other.Status, other.Confirmed = Draft, Map{}
			if _, err := c.save(ctx, other); err != nil {
				return Record{}, err
			}
		}
		return kept, nil
	})
}

func (c *Catalog) Unpublish(ctx context.Context, id string, revision int64) (Record, error) {
	c.writes.Lock()
	defer c.writes.Unlock()
	_, review, err := c.at(ctx, id, revision)
	if err != nil {
		return Record{}, err
	}
	if review.State == New {
		return Record{}, fmt.Errorf("%w: record %q", ErrNotFound, id)
	}
	review.Record.Status = Draft
	return c.save(ctx, review.Record)
}

// confirm runs write only when the record is in state and exactly as seen.
func (c *Catalog) confirm(ctx context.Context, id string, seen Seen, state State, write func(Review) (Record, error)) (Record, error) {
	c.writes.Lock()
	defer c.writes.Unlock()
	_, review, err := c.at(ctx, id, seen.Revision)
	switch {
	case err != nil:
		return Record{}, err
	case review.Seen() != seen:
		return Record{}, ErrStreamChanged
	case review.State != state:
		return Record{}, fmt.Errorf("%w: %s", ErrWrongState, review.State)
	}
	return write(review)
}

func (c *Catalog) at(ctx context.Context, ref string, revision int64) (Overview, Review, error) {
	overview, err := c.Overview(ctx)
	if err != nil {
		return Overview{}, Review{}, err
	}
	review, err := overview.Find(ref)
	if err == nil && review.Record.Revision != revision {
		err = ErrRecordChanged
	}
	return overview, review, err
}

func (c *Catalog) saveAs(ctx context.Context, record Record, s Stream) (Record, error) {
	record.Confirmed = s.confirmed()
	return c.save(ctx, record)
}

func (c *Catalog) save(ctx context.Context, record Record) (Record, error) {
	// Mongo keeps milliseconds.
	record.UpdatedAt = c.now().UTC().Truncate(time.Millisecond)
	return c.records.Save(ctx, record)
}

// calculate loads the Configs again only when the list of active ones changed.
func (c *Catalog) calculate(ctx context.Context) (Result, error) {
	active, err := c.configs.ListActive(ctx)
	if err != nil {
		return Result{}, err
	}
	c.loading.Lock()
	defer c.loading.Unlock()
	if c.cached != nil && slices.Equal(c.cached.active, active) {
		return c.cached.result, nil
	}
	var configs []org.OrgConfig
	for _, a := range active {
		cfg, err := c.configs.Get(ctx, a.Scope, a.Version)
		if errors.Is(err, org.ErrNotFound) {
			continue
		}
		if err != nil {
			return Result{}, fmt.Errorf("streams: load %s/%s: %w", a.Scope.Org, a.Scope.Stream, err)
		}
		configs = append(configs, cfg)
	}
	result := Calculate(configs)
	// A Config deleted or rewritten while loading does not match its digest in active.
	after, err := c.configs.ListActive(ctx)
	if err != nil {
		return Result{}, err
	}
	if slices.Equal(active, after) {
		c.cached = &calculation{active: active, result: result}
	}
	return result, nil
}
