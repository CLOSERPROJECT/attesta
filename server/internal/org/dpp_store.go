package org

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
)

type PassportReader interface {
	Get(ctx context.Context, scope Scope, subjectID string) (DPPRecord, error)
}

const (
	defaultPassportPageLimit = 50
	maxPassportPageLimit     = 200
	maxPassportConsumers     = 200
)

// ErrPassportCursor means that PassportQuery.Cursor is not the Next of a page.
var ErrPassportCursor = errors.New("org: invalid passport cursor")

// PassportKey names one Passport across streams.
type PassportKey struct{ Org, Stream, SubjectID string }

// PassportSource selects a stream's Passports; an empty Kind matches every kind.
type PassportSource struct{ Org, Stream, Kind string }

func (s PassportSource) admits(rec DPPRecord) bool {
	return rec.Org == s.Org && rec.Stream == s.Stream && (s.Kind == "" || rec.Kind == s.Kind)
}

// PassportQuery lists Passports newest first. Sources are OR-ed.
type PassportQuery struct {
	Sources []PassportSource
	// Search is a case-insensitive prefix on lot, serial or subject id.
	Search string
	// Cursor is the opaque Next of the previous page.
	Cursor string
	// Limit defaults to 50 and is capped at 200.
	Limit int
}

type PassportPage struct {
	Items []DPPRecord
	Next  string
}

// DPPStore persists issued DPPs keyed by (org, stream, subject).
type DPPStore interface {
	PassportReader
	// GetByIdentity resolves a public Digital Link (gtin/lot/serial) to a locked Passport.
	// Identity lookup is global across streams so the shared Digital Link stays public.
	GetByIdentity(ctx context.Context, gtin, lot, serial string) (DPPRecord, error)
	// Create inserts once; returns ErrDPPExists when the subject is already locked in
	// this stream, or when the identity is already issued in any stream (fail closed).
	Create(ctx context.Context, record DPPRecord) error
	List(ctx context.Context, q PassportQuery) (PassportPage, error)
	// ListConsumers returns Passports whose Inputs name key, newest first (capped).
	ListConsumers(ctx context.Context, key PassportKey) ([]DPPRecord, error)
	// CountConsumers counts Passports whose Inputs name key, uncapped and without
	// decoding records.
	CountConsumers(ctx context.Context, key PassportKey) (int, error)
	// DeleteByScope removes one stream's Passports (seed --replace / Domain rebuild)
	// and leaves the org's other streams untouched.
	DeleteByScope(ctx context.Context, scope Scope) error
}

// passportCursor orders by issuedAt then storage key, both descending, so paging is
// stable when several Passports share a timestamp.
type passportCursor struct{ issuedAt, id string }

func (c passportCursor) encode() string {
	return base64.RawURLEncoding.EncodeToString([]byte(c.issuedAt + "\x00" + c.id))
}

func decodePassportCursor(raw string) (passportCursor, error) {
	if raw == "" {
		return passportCursor{}, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return passportCursor{}, ErrPassportCursor
	}
	issuedAt, id, ok := strings.Cut(string(b), "\x00")
	if !ok {
		return passportCursor{}, ErrPassportCursor
	}
	return passportCursor{issuedAt: issuedAt, id: id}, nil
}

// admits reports whether (issuedAt, id) sorts after the cursor in newest-first order.
func (c passportCursor) admits(issuedAt, id string) bool {
	if issuedAt != c.issuedAt {
		return issuedAt < c.issuedAt
	}
	return id < c.id
}

func normalizePassportQuery(q PassportQuery) (PassportQuery, passportCursor, error) {
	if len(q.Sources) == 0 {
		return q, passportCursor{}, fmt.Errorf("org: passport list requires a source")
	}
	sources := make([]PassportSource, 0, len(q.Sources))
	for _, src := range q.Sources {
		scope, err := Scope{Org: src.Org, Stream: src.Stream}.Normalize()
		if err != nil {
			return q, passportCursor{}, err
		}
		sources = append(sources, PassportSource{Org: scope.Org, Stream: scope.Stream, Kind: strings.TrimSpace(src.Kind)})
	}
	q.Sources = sources
	q.Search = strings.TrimSpace(q.Search)
	switch {
	case q.Limit <= 0:
		q.Limit = defaultPassportPageLimit
	case q.Limit > maxPassportPageLimit:
		q.Limit = maxPassportPageLimit
	}
	cur, err := decodePassportCursor(q.Cursor)
	return q, cur, err
}

func (q PassportQuery) matches(rec DPPRecord) bool {
	if !slices.ContainsFunc(q.Sources, func(src PassportSource) bool { return src.admits(rec) }) {
		return false
	}
	if q.Search == "" {
		return true
	}
	for _, v := range []string{rec.Lot, rec.Serial, rec.SubjectID} {
		if len(v) >= len(q.Search) && strings.EqualFold(v[:len(q.Search)], q.Search) {
			return true
		}
	}
	return false
}

func (in PassportInput) names(key PassportKey) bool {
	return in.Org == key.Org && in.Stream == key.Stream && in.SubjectID == key.SubjectID
}

var _ DPPStore = (*MemoryDPPStore)(nil)

// MemoryDPPStore is an in-memory DPPStore.
type MemoryDPPStore struct {
	mu    sync.RWMutex
	byKey map[string]DPPRecord
}

func NewMemoryDPPStore() *MemoryDPPStore {
	return &MemoryDPPStore{byKey: map[string]DPPRecord{}}
}

func passportStoreKey(scope Scope, subjectID string) (string, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return "", err
	}
	subjectID = strings.TrimSpace(subjectID)
	if subjectID == "" {
		return "", fmt.Errorf("org: passport store key requires subject id")
	}
	return scope.Org + "\x00" + scope.Stream + "\x00" + subjectID, nil
}

func (s *MemoryDPPStore) Get(_ context.Context, scope Scope, subjectID string) (DPPRecord, error) {
	key, err := passportStoreKey(scope, subjectID)
	if err != nil {
		return DPPRecord{}, ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.byKey[key]
	if !ok {
		return DPPRecord{}, ErrNotFound
	}
	return clonePassportRecord(rec), nil
}

func (s *MemoryDPPStore) GetByIdentity(_ context.Context, gtin, lot, serial string) (DPPRecord, error) {
	gtin = strings.TrimSpace(gtin)
	lot = strings.TrimSpace(lot)
	serial = strings.TrimSpace(serial)
	if gtin == "" || lot == "" || serial == "" {
		return DPPRecord{}, ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, rec := range s.byKey {
		if rec.GTIN == gtin && rec.Lot == lot && rec.Serial == serial {
			return clonePassportRecord(rec), nil
		}
	}
	return DPPRecord{}, ErrNotFound
}

func (s *MemoryDPPStore) Create(_ context.Context, record DPPRecord) error {
	scope, err := Scope{Org: record.Org, Stream: record.Stream}.Normalize()
	if err != nil {
		return err
	}
	key, err := passportStoreKey(scope, record.SubjectID)
	if err != nil {
		return err
	}
	gtin := strings.TrimSpace(record.GTIN)
	lot := strings.TrimSpace(record.Lot)
	serial := strings.TrimSpace(record.Serial)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.byKey[key]; exists {
		return ErrDPPExists
	}
	if gtin != "" && lot != "" && serial != "" {
		for _, rec := range s.byKey {
			if rec.GTIN == gtin && rec.Lot == lot && rec.Serial == serial {
				return ErrDPPExists
			}
		}
	}
	record.Org = scope.Org
	record.Stream = scope.Stream
	record.SubjectID = strings.TrimSpace(record.SubjectID)
	s.byKey[key] = clonePassportRecord(record)
	return nil
}

func (s *MemoryDPPStore) DeleteByScope(_ context.Context, scope Scope) error {
	scope, err := scope.Normalize()
	if err != nil {
		return err
	}
	prefix := scope.Org + "\x00" + scope.Stream + "\x00"
	s.mu.Lock()
	defer s.mu.Unlock()
	for key := range s.byKey {
		if strings.HasPrefix(key, prefix) {
			delete(s.byKey, key)
		}
	}
	return nil
}

func (s *MemoryDPPStore) List(_ context.Context, q PassportQuery) (PassportPage, error) {
	q, cur, err := normalizePassportQuery(q)
	if err != nil {
		return PassportPage{}, err
	}
	type row struct {
		id  string
		rec DPPRecord
	}
	s.mu.RLock()
	var rows []row
	for id, rec := range s.byKey {
		if !q.matches(rec) {
			continue
		}
		if q.Cursor != "" && !cur.admits(rec.IssuedAt, id) {
			continue
		}
		rows = append(rows, row{id: id, rec: clonePassportRecord(rec)})
	}
	s.mu.RUnlock()
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].rec.IssuedAt != rows[j].rec.IssuedAt {
			return rows[i].rec.IssuedAt > rows[j].rec.IssuedAt
		}
		return rows[i].id > rows[j].id
	})
	page := PassportPage{}
	if len(rows) > q.Limit {
		rows = rows[:q.Limit]
		last := rows[len(rows)-1]
		page.Next = passportCursor{issuedAt: last.rec.IssuedAt, id: last.id}.encode()
	}
	for _, r := range rows {
		page.Items = append(page.Items, r.rec)
	}
	return page, nil
}

func (s *MemoryDPPStore) CountConsumers(_ context.Context, key PassportKey) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n := 0
	for _, rec := range s.byKey {
		for _, in := range rec.Inputs {
			if in.names(key) {
				n++
				break
			}
		}
	}
	return n, nil
}

func (s *MemoryDPPStore) ListConsumers(_ context.Context, key PassportKey) ([]DPPRecord, error) {
	s.mu.RLock()
	var out []DPPRecord
	for _, rec := range s.byKey {
		for _, in := range rec.Inputs {
			if in.names(key) {
				out = append(out, clonePassportRecord(rec))
				break
			}
		}
	}
	s.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].IssuedAt != out[j].IssuedAt {
			return out[i].IssuedAt > out[j].IssuedAt
		}
		return out[i].SubjectID > out[j].SubjectID
	})
	if len(out) > maxPassportConsumers {
		out = out[:maxPassportConsumers]
	}
	return out, nil
}
