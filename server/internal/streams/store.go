package streams

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
)

// ErrRecordChanged means that somebody else wrote first: load again, then retry.
var ErrRecordChanged = errors.New("streams: the record changed in the meantime")

type Records interface {
	// List returns the oldest record first.
	List(ctx context.Context) ([]Record, error)
	// Save adds a record whose Revision is zero and replaces any other, and returns
	// it with its new Revision. It fails with ErrRecordChanged when the stored
	// Revision is another one, or when another record has the Slug.
	Save(ctx context.Context, record Record) (Record, error)
	// Clear removes every record.
	Clear(ctx context.Context) error
}

var _ Records = (*MemoryRecords)(nil)

type MemoryRecords struct {
	mu   sync.RWMutex
	byID map[string]Record
}

func NewMemoryRecords() *MemoryRecords {
	return &MemoryRecords{byID: map[string]Record{}}
}

func (m *MemoryRecords) List(context.Context) ([]Record, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []Record
	for _, r := range m.byID {
		out = append(out, cloneText(r))
	}
	slices.SortFunc(out, func(a, b Record) int { return cmp.Compare(a.ID, b.ID) })
	return out, nil
}

func (m *MemoryRecords) Save(_ context.Context, record Record) (Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.byID[record.ID].Revision != record.Revision {
		return Record{}, ErrRecordChanged
	}
	for id, other := range m.byID {
		if id != record.ID && other.Slug == record.Slug {
			return Record{}, ErrRecordChanged
		}
	}
	record.Revision++
	m.byID[record.ID] = cloneText(record)
	return record, nil
}

func (m *MemoryRecords) Clear(context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.byID)
	return nil
}

// cloneText keeps an edit of a returned record's text out of the store.
func cloneText(r Record) Record {
	r.Names, r.Descriptions = maps.Clone(r.Names), maps.Clone(r.Descriptions)
	return r
}
