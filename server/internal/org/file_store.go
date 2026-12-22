package org

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

var ErrFileTooLarge = errors.New("org: file is too large")

// Upload is a file sent from a File field, and what it was sent for (ADR-0027). It does not
// say whether a Submission took it: the Submissions do.
type Upload struct {
	ID     string
	Org    string
	Stream string
	JobID  string
	// JobInstanceID is empty for a Task that starts one.
	JobInstanceID string
	TaskID        string
	// Field is the path of the File field (fileField.Path).
	Field      string
	UserID     string
	Name       string
	Type       string
	Size       int64
	SHA256     string
	UploadedAt time.Time
}

func (u Upload) scope() Scope { return Scope{Org: u.Org, Stream: u.Stream} }

// reference is the file value everywhere outside the store: facts, recap, Passport and wire.
// Size is a float64 like every other number in facts.
func (u Upload) reference() map[string]any {
	return map[string]any{fileIDKey: u.ID, "name": u.Name, "type": u.Type, "size": float64(u.Size), "sha256": u.SHA256}
}

// UploadCursor is a position in upload order; the zero value is before the oldest.
type UploadCursor struct {
	UploadedAt time.Time
	ID         string
}

func (u Upload) cursor() UploadCursor { return UploadCursor{UploadedAt: u.UploadedAt, ID: u.ID} }

// AdmitUpload decides whether one more upload is stored, given ListRecentOf its person. Save
// returns its error unchanged. The uploads of one person are decided one after the other, each
// seeing those stored before it. A store may ask again, and must not be called from here.
type AdmitUpload func(recent []Upload) error

type FileStore interface {
	// Save stores content under a new random id and returns upload with ID, Size and SHA256
	// filled in. Content over maxBytes fails with ErrFileTooLarge. A failed Save leaves
	// nothing behind, and returns content's own read error unchanged. admit, when given, has the
	// last word.
	Save(ctx context.Context, upload Upload, content io.Reader, maxBytes int64, admit AdmitUpload) (Upload, error)
	// Get and Open answer ErrNotFound for an upload that never finished.
	Get(ctx context.Context, id string) (Upload, error)
	Open(ctx context.Context, id string) (io.ReadCloser, error)
	// ListUploadedBefore returns up to limit uploads older than before, oldest first,
	// strictly after cursor. Uploads that never finished are listed too.
	ListUploadedBefore(ctx context.Context, before time.Time, after UploadCursor, limit int) ([]Upload, error)
	// ListRecentOf returns the finished uploads of a person that the clean-up may not have
	// judged yet at now, in any order.
	ListRecentOf(ctx context.Context, userID string, now time.Time) ([]Upload, error)
	// Delete of an id that is not stored is not an error.
	Delete(ctx context.Context, id string) error
}

var fileIDRE = regexp.MustCompile(`^[0-9a-f]{32}$`)

// newUpload checks and normalizes what every store needs before it reads a byte.
func newUpload(u Upload) (Upload, error) {
	scope, err := u.scope().Normalize()
	if err != nil {
		return Upload{}, err
	}
	if u.UploadedAt.IsZero() {
		return Upload{}, fmt.Errorf("org: an upload needs its time")
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return Upload{}, err
	}
	u.ID = hex.EncodeToString(id)
	u.Org, u.Stream = scope.Org, scope.Stream
	// BSON dates keep milliseconds, and the list order must not depend on the store.
	u.UploadedAt = u.UploadedAt.UTC().Truncate(time.Millisecond)
	u.Size, u.SHA256 = 0, ""
	return u, nil
}

type measuredReader struct {
	src  io.Reader
	max  int64
	size int64
	hash hash.Hash
}

func newMeasuredReader(src io.Reader, maxBytes int64) *measuredReader {
	return &measuredReader{src: src, max: maxBytes, hash: sha256.New()}
}

func (m *measuredReader) Read(p []byte) (int, error) {
	n, err := m.src.Read(p)
	m.size += int64(n)
	if m.size > m.max {
		return 0, ErrFileTooLarge
	}
	m.hash.Write(p[:n])
	return n, err
}

func (m *measuredReader) sum() string { return hex.EncodeToString(m.hash.Sum(nil)) }

type MemoryFileStore struct {
	admitting sync.Mutex
	mu        sync.RWMutex
	byID      map[string]memoryFile
}

type memoryFile struct {
	upload  Upload
	content []byte
}

func NewMemoryFileStore() *MemoryFileStore {
	return &MemoryFileStore{byID: map[string]memoryFile{}}
}

func (s *MemoryFileStore) Save(ctx context.Context, upload Upload, content io.Reader, maxBytes int64, admit AdmitUpload) (Upload, error) {
	upload, err := newUpload(upload)
	if err != nil {
		return Upload{}, err
	}
	measured := newMeasuredReader(content, maxBytes)
	raw, err := io.ReadAll(measured)
	if err != nil {
		return Upload{}, err
	}
	upload.Size, upload.SHA256 = measured.size, measured.sum()
	if admit != nil {
		s.admitting.Lock()
		defer s.admitting.Unlock()
		recent, err := s.ListRecentOf(ctx, upload.UserID, upload.UploadedAt)
		if err != nil {
			return Upload{}, err
		}
		if err := admit(recent); err != nil {
			return Upload{}, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byID[upload.ID] = memoryFile{upload: upload, content: raw}
	return upload, nil
}

func (s *MemoryFileStore) Get(_ context.Context, id string) (Upload, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	file, ok := s.byID[id]
	if !ok {
		return Upload{}, ErrNotFound
	}
	return file.upload, nil
}

func (s *MemoryFileStore) Open(_ context.Context, id string) (io.ReadCloser, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	file, ok := s.byID[id]
	if !ok {
		return nil, ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(file.content)), nil
}

func (s *MemoryFileStore) ListUploadedBefore(_ context.Context, before time.Time, after UploadCursor, limit int) ([]Upload, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []Upload
	for _, file := range s.byID {
		u := file.upload
		if u.UploadedAt.Before(before) && compareUploads(u.cursor(), after) > 0 {
			out = append(out, u)
		}
	}
	slices.SortFunc(out, func(a, b Upload) int { return compareUploads(a.cursor(), b.cursor()) })
	return out[:min(max(limit, 0), len(out))], nil
}

func (s *MemoryFileStore) ListRecentOf(_ context.Context, userID string, now time.Time) ([]Upload, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []Upload
	for _, file := range s.byID {
		if u := file.upload; u.UserID == userID && !u.UploadedAt.Before(now.Add(-uploadRecentFor)) {
			out = append(out, u)
		}
	}
	return out, nil
}

func compareUploads(a, b UploadCursor) int {
	if c := a.UploadedAt.Compare(b.UploadedAt); c != 0 {
		return c
	}
	return strings.Compare(a.ID, b.ID)
}

func (s *MemoryFileStore) Delete(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.byID, id)
	return nil
}
