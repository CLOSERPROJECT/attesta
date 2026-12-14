package org

import (
	"context"
	"fmt"
	"maps"
	"sort"
	"strings"
	"sync"
)

// Scope identifies one stream of one org for Config, Domain, DPP, and link persistence.
type Scope struct {
	Org    string
	Stream string
}

// Normalize trims Org and Stream; both are required.
func (s Scope) Normalize() (Scope, error) {
	s.Org = strings.TrimSpace(s.Org)
	s.Stream = strings.TrimSpace(s.Stream)
	if s.Org == "" || s.Stream == "" {
		return Scope{}, fmt.Errorf("org: scope requires org and stream")
	}
	return s, nil
}

// ScopeFromConfig builds a Scope from an Org Config's org and stream.key.
func ScopeFromConfig(cfg OrgConfig) (Scope, error) {
	if cfg.Stream == nil {
		return Scope{}, fmt.Errorf("org: config missing stream")
	}
	return Scope{Org: cfg.Org, Stream: cfg.Stream.Key}.Normalize()
}

// DomainStore persists the stream Domain document.
type DomainStore interface {
	// GetOpen returns the Domain Config expressions bind (ADR-0020).
	GetOpen(ctx context.Context, scope Scope) (Domain, error)
	// Revision counts successful writes to scope: 0 when no Domain is stored, and
	// exactly +1 per successful Put or Update. Clients compare revisions to detect
	// writes they did not see, so the +1 step is part of the contract.
	Revision(ctx context.Context, scope Scope) (int64, error)
	// Put overwrites unconditionally (seeds, wipes). Commit-path writes use Update.
	Put(ctx context.Context, scope Scope, domain Domain) error
	// Update runs fn on the current Domain (EmptyDomain when missing) and writes
	// its result only if no other write landed in between. fn may run more than
	// once and must not have side effects; its error is returned unchanged.
	// Returns the written Domain and the revision of this write, or
	// ErrDomainConflict when retries are exhausted.
	Update(ctx context.Context, scope Scope, fn func(Domain) (Domain, error)) (Domain, int64, error)
	// DeleteExceptStream removes every Domain for org whose stream key is not keepStream.
	// Seed uses this to drop retired fixture stream keys while keeping keepStream.
	DeleteExceptStream(ctx context.Context, org, keepStream string) error
}

// ConfigStore persists versioned Org Config documents and the Active Config version pointer.
type ConfigStore interface {
	Get(ctx context.Context, scope Scope, version string) (OrgConfig, error)
	Put(ctx context.Context, scope Scope, version string, cfg OrgConfig) error
	ActiveVersion(ctx context.Context, scope Scope) (string, error)
	SetActiveVersion(ctx context.Context, scope Scope, version string) error
	// ListStreams returns stream keys that have an Active Config pointer for org.
	ListStreams(ctx context.Context, org string) ([]string, error)
	// DeleteExceptStream removes Active Config pointers and versioned configs for
	// org whose stream key is not keepStream. Seed uses this to drop retired keys.
	DeleteExceptStream(ctx context.Context, org, keepStream string) error
}

// ErrNotFound is returned when a Domain or Org Config document is missing.
var ErrNotFound = fmt.Errorf("org: not found")

var ErrDomainConflict = fmt.Errorf("org: domain changed concurrently")

// MemoryDomainStore is an in-memory DomainStore.
type MemoryDomainStore struct {
	mu        sync.RWMutex
	byKey     map[string]Domain
	revisions map[string]int64
}

func NewMemoryDomainStore() *MemoryDomainStore {
	return &MemoryDomainStore{
		byKey:     map[string]Domain{},
		revisions: map[string]int64{},
	}
}

func (s *MemoryDomainStore) GetOpen(_ context.Context, scope Scope) (Domain, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return EmptyDomain(), ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	domain, ok := s.byKey[scopeKey(scope)]
	if !ok {
		return EmptyDomain(), ErrNotFound
	}
	return cloneDomain(domain), nil
}

func (s *MemoryDomainStore) Revision(_ context.Context, scope Scope) (int64, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return 0, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.revisions[scopeKey(scope)], nil
}

func (s *MemoryDomainStore) Put(_ context.Context, scope Scope, domain Domain) error {
	scope, err := scope.Normalize()
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := scopeKey(scope)
	s.byKey[key] = cloneDomain(domain)
	s.revisions[key]++
	return nil
}

func (s *MemoryDomainStore) Update(_ context.Context, scope Scope, fn func(Domain) (Domain, error)) (Domain, int64, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return Domain{}, 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := scopeKey(scope)
	current, ok := s.byKey[key]
	if !ok {
		current = EmptyDomain()
	}
	next, err := fn(cloneDomain(current))
	if err != nil {
		return Domain{}, 0, err
	}
	// The Mongo store persists only the derived write, so every Commit test through
	// this store also proves the derived write reproduces the callback's result.
	write, err := deriveDomainWrite(current, next)
	if err != nil {
		return Domain{}, 0, err
	}
	if !domainsEquivalent(write.applyTo(current), next) {
		return Domain{}, 0, fmt.Errorf("org: update result differs from the write derived from its Submissions")
	}
	s.byKey[key] = cloneDomain(next)
	s.revisions[key]++
	return next, s.revisions[key], nil
}

func (s *MemoryDomainStore) DeleteExceptStream(_ context.Context, org, keepStream string) error {
	org = strings.TrimSpace(org)
	keepStream = strings.TrimSpace(keepStream)
	if org == "" || keepStream == "" {
		return fmt.Errorf("org: DeleteExceptStream requires org and keepStream")
	}
	prefix := org + "\x00"
	keepKey := scopeKey(Scope{Org: org, Stream: keepStream})
	s.mu.Lock()
	defer s.mu.Unlock()
	for key := range s.byKey {
		if !strings.HasPrefix(key, prefix) || key == keepKey {
			continue
		}
		stream := strings.TrimPrefix(key, prefix)
		if stream == "" || strings.Contains(stream, "\x00") {
			continue
		}
		delete(s.byKey, key)
		delete(s.revisions, key)
	}
	return nil
}

// MemoryConfigStore is an in-memory ConfigStore.
type MemoryConfigStore struct {
	mu       sync.RWMutex
	byOrgVer map[string]OrgConfig // key: org + "\x00" + stream + "\x00" + version
	active   map[string]string    // org + "\x00" + stream → active version
}

func NewMemoryConfigStore() *MemoryConfigStore {
	return &MemoryConfigStore{
		byOrgVer: map[string]OrgConfig{},
		active:   map[string]string{},
	}
}

func scopeKey(scope Scope) string {
	return scope.Org + "\x00" + scope.Stream
}

func configKey(scope Scope, version string) string {
	return scopeKey(scope) + "\x00" + version
}

func (s *MemoryConfigStore) Get(_ context.Context, scope Scope, version string) (OrgConfig, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return OrgConfig{}, ErrNotFound
	}
	version = strings.TrimSpace(version)
	if version == "" {
		return OrgConfig{}, ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	cfg, ok := s.byOrgVer[configKey(scope, version)]
	if !ok {
		return OrgConfig{}, ErrNotFound
	}
	return cfg, nil
}

func (s *MemoryConfigStore) Put(_ context.Context, scope Scope, version string, cfg OrgConfig) error {
	scope, err := scope.Normalize()
	if err != nil {
		return err
	}
	version = strings.TrimSpace(version)
	if version == "" {
		return fmt.Errorf("org: version required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg.Org = scope.Org
	cfg.Version = version
	if cfg.Stream == nil {
		cfg.Stream = &StreamConfig{Key: scope.Stream}
	} else {
		cfg.Stream.Key = scope.Stream
	}
	s.byOrgVer[configKey(scope, version)] = cfg
	return nil
}

func (s *MemoryConfigStore) ActiveVersion(_ context.Context, scope Scope) (string, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return "", ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	version, ok := s.active[scopeKey(scope)]
	if !ok || version == "" {
		return "", ErrNotFound
	}
	return version, nil
}

func (s *MemoryConfigStore) SetActiveVersion(_ context.Context, scope Scope, version string) error {
	scope, err := scope.Normalize()
	if err != nil {
		return err
	}
	version = strings.TrimSpace(version)
	if version == "" {
		return fmt.Errorf("org: version required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.byOrgVer[configKey(scope, version)]; !ok {
		return ErrNotFound
	}
	s.active[scopeKey(scope)] = version
	return nil
}

func (s *MemoryConfigStore) ListStreams(_ context.Context, org string) ([]string, error) {
	org = strings.TrimSpace(org)
	if org == "" {
		return nil, fmt.Errorf("org: org required")
	}
	prefix := org + "\x00"
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, 0)
	for key, version := range s.active {
		if version == "" || !strings.HasPrefix(key, prefix) {
			continue
		}
		stream := strings.TrimPrefix(key, prefix)
		if stream == "" || strings.Contains(stream, "\x00") {
			continue
		}
		out = append(out, stream)
	}
	sort.Strings(out)
	return out, nil
}

func (s *MemoryConfigStore) DeleteExceptStream(_ context.Context, org, keepStream string) error {
	org = strings.TrimSpace(org)
	keepStream = strings.TrimSpace(keepStream)
	if org == "" || keepStream == "" {
		return fmt.Errorf("org: DeleteExceptStream requires org and keepStream")
	}
	prefix := org + "\x00"
	keepActive := scopeKey(Scope{Org: org, Stream: keepStream})
	keepConfigPrefix := keepActive + "\x00"
	s.mu.Lock()
	defer s.mu.Unlock()
	for key := range s.active {
		if !strings.HasPrefix(key, prefix) || key == keepActive {
			continue
		}
		stream := strings.TrimPrefix(key, prefix)
		if stream == "" || strings.Contains(stream, "\x00") {
			continue
		}
		delete(s.active, key)
	}
	for key := range s.byOrgVer {
		if !strings.HasPrefix(key, prefix) || strings.HasPrefix(key, keepConfigPrefix) {
			continue
		}
		rest := strings.TrimPrefix(key, prefix)
		if rest == "" || !strings.Contains(rest, "\x00") {
			continue
		}
		delete(s.byOrgVer, key)
	}
	return nil
}

func cloneDomain(d Domain) Domain {
	ensureEntities(&d)
	out := Domain{
		Entities:     make(map[string]EntityMap, len(d.Entities)),
		Submissions:  cloneSubmissions(d.Submissions),
		JobInstances: append([]JobInstance(nil), d.JobInstances...),
	}
	for kind, m := range d.Entities {
		out.Entities[kind] = cloneEntityMap(m)
	}
	for kind, m := range d.EntityMeta {
		if out.EntityMeta == nil {
			out.EntityMeta = make(map[string]map[string]EntityMeta, len(d.EntityMeta))
		}
		out.EntityMeta[kind] = maps.Clone(m)
	}
	for kind, buckets := range d.Counters {
		for bucket, n := range buckets {
			setCounter(&out, kind, bucket, n)
		}
	}
	if out.JobInstances == nil {
		out.JobInstances = []JobInstance{}
	}
	return out
}

func cloneSubmissions(in []Submission) []Submission {
	if in == nil {
		return []Submission{}
	}
	out := make([]Submission, len(in))
	for i, s := range in {
		out[i] = s
		out[i].EntitiesTouched = append([]EntityTouch(nil), s.EntitiesTouched...)
	}
	return out
}

func cloneEntityMap(m EntityMap) EntityMap {
	if m == nil {
		return EntityMap{}
	}
	out := make(EntityMap, len(m))
	for id, facts := range m {
		copied := make(map[string]any, len(facts))
		for k, v := range facts {
			copied[k] = v
		}
		out[id] = copied
	}
	return out
}
