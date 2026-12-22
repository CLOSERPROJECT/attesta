package org

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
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

// StoreAlongside stores records together with a Domain write. ctx carries the write's
// transaction, so what it writes with ctx to the same database is stored with the Domain
// or not at all. It runs once per attempt.
type StoreAlongside func(ctx context.Context) error

type OpenDomainStore interface {
	// GetOpen returns the Open Domain: the records with no closing time, plus
	// every counter. ErrNotFound when no Domain is stored.
	GetOpen(ctx context.Context, scope Scope) (Domain, error)
	// GetInstance returns the records owned by Org stream instance id (carried
	// entities included), plus every entity its Submissions touched, closed or
	// not. Counters are not loaded. ErrNotFound when the instance owns none.
	GetInstance(ctx context.Context, scope Scope, instanceID string) (Domain, error)
	// Revision counts successful writes to scope: 0 when no Domain is stored, and
	// exactly +1 per successful Put or Update. Clients compare revisions to detect
	// writes they did not see, so the +1 step is part of the contract.
	Revision(ctx context.Context, scope Scope) (int64, error)
	// Put overwrites unconditionally (seeds, wipes). Commit-path writes use Update.
	Put(ctx context.Context, scope Scope, domain Domain) error
	// Update runs fn on the current Open Domain (EmptyDomain when missing) and
	// writes its result only if no other write landed in between. The result may
	// append records and stamp closings (zero to {S,·}, {S,0} to {S,t}); anything
	// else is an error. fn may run more than once and must not have side effects;
	// what else it looks up with its ctx is read as of the same state as the Domain.
	// Its error is returned unchanged, unless that ctx lost a race, which runs fn
	// again. A minted entity or appended Job instance
	// whose id a closed record holds fails with ErrClosedRecord, not a retry. An
	// appended Submission that lists a file which another Submission lists, open or
	// closed, fails with ErrFileTaken; of two concurrent writes only one can take it.
	// alongside, at most one, runs last, when nothing but the write itself is left; its
	// error is returned unchanged and leaves nothing written.
	// Returns the written Domain and the revision of this write, or
	// ErrDomainConflict when retries are exhausted.
	Update(ctx context.Context, scope Scope, fn func(context.Context, Domain) (Domain, error), alongside ...StoreAlongside) (Domain, int64, error)
	// DeleteExceptStream removes every Domain for org whose stream key is not keepStream.
	// Seed uses this to drop retired fixture stream keys while keeping keepStream.
	DeleteExceptStream(ctx context.Context, org, keepStream string) error
	// DeleteStream removes the Domain of one stream. Seed prunes streams that left a Config set.
	DeleteStream(ctx context.Context, scope Scope) error
}

type DomainEntityReader interface {
	// ListEntitiesByCreatedAt returns every entity of kind whose CreatedAt is in
	// [from, to) (half-open UTC instant range). Open and closed. ErrNotFound when
	// no Domain head exists for scope (same empty policy as GetOpen).
	ListEntitiesByCreatedAt(ctx context.Context, scope Scope, kind string, from, to time.Time) (EntityMap, map[string]EntityMeta, error)
	// ListEntitiesNewest returns up to limit entities of kind, open or closed,
	// strictly after cursor in (createdAt desc, id desc) order; the zero cursor
	// starts at the newest. The maps are unordered, so a caller restores the order
	// from EntityMeta. ErrNotFound when no Domain head exists for scope.
	ListEntitiesNewest(ctx context.Context, scope Scope, kind string, after EntityCursor, limit int) (EntityMap, map[string]EntityMeta, error)
	// ListEntitiesByKind returns every entity of kind in the stream, open or closed.
	ListEntitiesByKind(ctx context.Context, scope Scope, kind string) (EntityMap, map[string]EntityMeta, error)
	// ListEntitiesByRef returns entities of kind, open or closed, whose stored refs
	// hold field = one of ids. A record written before its kind declared field is
	// not found. Empty ids yield empty maps. ErrNotFound when no Domain head exists
	// for scope.
	ListEntitiesByRef(ctx context.Context, scope Scope, kind, field string, ids []string) (EntityMap, map[string]EntityMeta, error)
}

type ClosedJobInstancePager interface {
	// ListClosedJobInstances returns up to limit of jobID's closed Job instances,
	// newest first (by the revision that created them), skipping offset; total
	// counts closed instances only, and limit 0 counts them without loading any.
	// Open instances are omitted. ErrNotFound when no Domain head exists for scope.
	ListClosedJobInstances(ctx context.Context, scope Scope, jobID string, offset, limit int) (page []JobInstance, total int, err error)
}

type OutcomeReader interface {
	// AnyOutcome is whether an instance of the stream was ever ended with an Outcome.
	// A scope without a Domain has none.
	AnyOutcome(ctx context.Context, scope Scope) (bool, error)
}

type SubmissionFileReader interface {
	// FilesInSubmissions returns which of ids the Submissions of scope list, open and
	// closed. A scope without a Domain lists none. It never answers on partial data: the
	// clean-up deletes what is not in the result.
	FilesInSubmissions(ctx context.Context, scope Scope, ids []string) (map[string]bool, error)
}

// DomainStore persists the stream Domain: every record a Commit wrote, each
// stamped closed or not (ADR-0020). Only closing writes stamps; the store never
// evaluates Config.
type DomainStore interface {
	OpenDomainStore
	DomainEntityReader
	ClosedJobInstancePager
	OutcomeReader
	SubmissionFileReader
}

var _ DomainStore = (*MemoryDomainStore)(nil)

// LoadReferencing returns entities of kind that reference one of ids on target.
// Non-empty via selects that join field (JoinVia); empty via unions every refsTo(target) field.
// Reads the store's Meta.Refs index (ListEntitiesByRef), not live facts. Open Domain
// membership uses the same JoinVia field selection over facts instead — see
// idsByEntityFieldValue / resolveStreamMembers (dual path, ADR-0022).
func LoadReferencing(ctx context.Context, store DomainEntityReader, domain DomainConfig, scope Scope, kind, target, via string, ids []string) (EntityMap, map[string]EntityMeta, error) {
	kind, target, via = strings.TrimSpace(kind), strings.TrimSpace(target), strings.TrimSpace(via)
	var fields []string
	if via != "" {
		field, err := domain.JoinVia(kind, target, via)
		if err != nil {
			return EntityMap{}, map[string]EntityMeta{}, err
		}
		fields = []string{field}
	} else {
		fields = domain.Entities[kind].refsTo(target)
		if len(fields) == 0 {
			return EntityMap{}, map[string]EntityMeta{}, fmt.Errorf("%q declares no ref to %q (domain.entities.%s.refs)", kind, target, kind)
		}
	}
	out, outMeta := EntityMap{}, map[string]EntityMeta{}
	for _, field := range fields {
		byField, byFieldMeta, err := store.ListEntitiesByRef(ctx, scope, kind, field, ids)
		if err != nil {
			return EntityMap{}, map[string]EntityMeta{}, err
		}
		maps.Copy(out, byField)
		maps.Copy(outMeta, byFieldMeta)
	}
	return out, outMeta, nil
}

// EntityCursor is a position in a kind's newest-first order: the last entity a page
// returned. The zero value is before the newest.
type EntityCursor struct {
	CreatedAt time.Time
	ID        string
}

// after reports whether an entity sits strictly after the cursor, further down the
// newest-first order.
func (c EntityCursor) after(createdAt time.Time, id string) bool {
	if c == (EntityCursor{}) {
		return true
	}
	return createdAt.Before(c.CreatedAt) || (createdAt.Equal(c.CreatedAt) && id < c.ID)
}

// ErrConfigVersionTaken means Put met a stored version that holds other content.
var ErrConfigVersionTaken = errors.New("org: config version already holds other content; store the Config under a new version")

// ConfigStore persists versioned Org Config documents and the Active Config version pointer.
type ConfigStore interface {
	Get(ctx context.Context, scope Scope, version string) (OrgConfig, error)
	// Put refuses a Config that fails ValidateOrgConfig. A stored version never
	// changes: the same content again does nothing, other content is
	// ErrConfigVersionTaken.
	Put(ctx context.Context, scope Scope, version string, cfg OrgConfig) error
	ActiveVersion(ctx context.Context, scope Scope) (string, error)
	SetActiveVersion(ctx context.Context, scope Scope, version string) error
	// ListStreams returns stream keys that have an Active Config pointer for org.
	ListStreams(ctx context.Context, org string) ([]string, error)
	// ListActive returns the Active Config of every org, ordered by org then stream.
	ListActive(ctx context.Context) ([]ActiveConfig, error)
	// DeleteExceptStream removes Active Config pointers and versioned configs for
	// org whose stream key is not keepStream. Seed uses this to drop retired keys.
	DeleteExceptStream(ctx context.Context, org, keepStream string) error
	// DeleteStream removes the Active Config pointer and every version of one stream.
	DeleteStream(ctx context.Context, scope Scope) error
}

// LoadActiveConfig returns the Active Config of one stream. It returns ErrNotFound
// when the stream has none; any other error is a store failure.
func LoadActiveConfig(ctx context.Context, configs ConfigStore, scope Scope) (OrgConfig, error) {
	version, err := configs.ActiveVersion(ctx, scope)
	if err != nil {
		return OrgConfig{}, err
	}
	return configs.Get(ctx, scope, version)
}

// ActiveConfig says which Config is active without loading it. Two equal values
// mean equal content: DeleteStream frees a version for other content, so Version
// alone does not.
type ActiveConfig struct {
	Scope   Scope
	Version string
	Digest  string
}

func sortActiveConfigs(active []ActiveConfig) {
	slices.SortFunc(active, func(a, b ActiveConfig) int {
		return cmp.Or(strings.Compare(a.Scope.Org, b.Scope.Org), strings.Compare(a.Scope.Stream, b.Scope.Stream))
	})
}

// prepareConfig is the Config exactly as a store keeps it under scope and version.
func prepareConfig(scope Scope, version string, cfg OrgConfig) (Scope, OrgConfig, []byte, string, error) {
	fail := func(err error) (Scope, OrgConfig, []byte, string, error) {
		return Scope{}, OrgConfig{}, nil, "", err
	}
	scope, err := scope.Normalize()
	if err != nil {
		return fail(err)
	}
	version = strings.TrimSpace(version)
	if version == "" {
		return fail(fmt.Errorf("org: version required"))
	}
	cfg.Org = scope.Org
	cfg.Version = version
	var stream StreamConfig
	if cfg.Stream != nil {
		stream = *cfg.Stream
	}
	stream.Key = scope.Stream
	cfg.Stream = &stream
	if err := ValidateOrgConfig(cfg); err != nil {
		return fail(err)
	}
	payload, digest, err := encodeConfig(cfg)
	if err != nil {
		return fail(fmt.Errorf("org: config encode: %w", err))
	}
	return scope, cfg, payload, digest, nil
}

func encodeConfig(cfg OrgConfig) (payload []byte, digest string, err error) {
	payload, err = json.Marshal(cfg)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(payload)
	return payload, hex.EncodeToString(sum[:]), nil
}

// ErrNotFound is returned when a Domain or Org Config document is missing.
var ErrNotFound = fmt.Errorf("org: not found")

var ErrDomainConflict = fmt.Errorf("org: domain changed concurrently")

// ErrClosedRecord means a write used an id that a closed record holds.
var ErrClosedRecord = errors.New("org: id belongs to a closed record")

// ErrFileTaken means a write lists an upload that another Submission already took.
var ErrFileTaken = errors.New("org: file belongs to another submission")

// MemoryDomainStore is an in-memory DomainStore. It keeps the whole Domain and
// derives the Open Domain on read.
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
	return openDomain(domain), nil
}

func (s *MemoryDomainStore) GetInstance(_ context.Context, scope Scope, instanceID string) (Domain, error) {
	scope, err := scope.Normalize()
	if err != nil || instanceID == "" {
		return EmptyDomain(), ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	domain, ok := s.byKey[scopeKey(scope)]
	if !ok {
		return EmptyDomain(), ErrNotFound
	}
	out, owns := instanceDomain(domain, instanceID)
	if !owns {
		return EmptyDomain(), ErrNotFound
	}
	return out, nil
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

func (s *MemoryDomainStore) Update(ctx context.Context, scope Scope, fn func(context.Context, Domain) (Domain, error), alongside ...StoreAlongside) (Domain, int64, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return Domain{}, 0, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := scopeKey(scope)
	full, ok := s.byKey[key]
	if !ok {
		full = EmptyDomain()
	}
	open := openDomain(full)
	next, err := fn(ctx, cloneDomain(open))
	if err != nil {
		return Domain{}, 0, err
	}
	// The Mongo store persists only the derived write, so every Commit test through
	// this store also proves the derived write reproduces the callback's result.
	write, err := deriveDomainWrite(open, next)
	if err != nil {
		return Domain{}, 0, err
	}
	if err := derivedWriteMustMatch(open, next, write); err != nil {
		return Domain{}, 0, err
	}
	if len(filesListed(full.Submissions, write.files())) > 0 {
		return Domain{}, 0, ErrFileTaken
	}
	if write.reusesClosedID(full) {
		return Domain{}, 0, ErrClosedRecord
	}
	for _, store := range alongside {
		if err := store(ctx); err != nil {
			return Domain{}, 0, err
		}
	}
	write.apply(&full)
	s.byKey[key] = full
	s.revisions[key]++
	return next, s.revisions[key], nil
}

func (s *MemoryDomainStore) DeleteStream(_ context.Context, scope Scope) error {
	scope, err := scope.Normalize()
	if err != nil {
		return err
	}
	key := scopeKey(scope)
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.byKey, key)
	delete(s.revisions, key)
	return nil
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

func (s *MemoryDomainStore) ListEntitiesByCreatedAt(_ context.Context, scope Scope, kind string, from, to time.Time) (EntityMap, map[string]EntityMeta, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return EntityMap{}, map[string]EntityMeta{}, ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	domain, ok := s.byKey[scopeKey(scope)]
	if !ok {
		return EntityMap{}, map[string]EntityMeta{}, ErrNotFound
	}
	entities, meta := listDomainEntities(domain, kind, &from, &to, nil)
	return entities, meta, nil
}

func (s *MemoryDomainStore) ListEntitiesNewest(_ context.Context, scope Scope, kind string, after EntityCursor, limit int) (EntityMap, map[string]EntityMeta, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return EntityMap{}, map[string]EntityMeta{}, ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	domain, ok := s.byKey[scopeKey(scope)]
	if !ok {
		return EntityMap{}, map[string]EntityMeta{}, ErrNotFound
	}
	var ids []string
	for id := range domain.Entities[kind] {
		if after.after(domain.EntityMeta[kind][id].CreatedAt, id) {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := domain.EntityMeta[kind][ids[i]].CreatedAt, domain.EntityMeta[kind][ids[j]].CreatedAt
		if !a.Equal(b) {
			return a.After(b)
		}
		return ids[i] > ids[j]
	})
	entities, meta := EntityMap{}, map[string]EntityMeta{}
	for _, id := range ids[:max(0, min(limit, len(ids)))] {
		entities[id] = cloneFacts(domain.Entities[kind][id])
		meta[id] = domain.EntityMeta[kind][id]
	}
	return entities, meta, nil
}

func (s *MemoryDomainStore) ListEntitiesByKind(_ context.Context, scope Scope, kind string) (EntityMap, map[string]EntityMeta, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return EntityMap{}, map[string]EntityMeta{}, ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	domain, ok := s.byKey[scopeKey(scope)]
	if !ok {
		return EntityMap{}, map[string]EntityMeta{}, ErrNotFound
	}
	entities, meta := listDomainEntities(domain, kind, nil, nil, nil)
	return entities, meta, nil
}

func (s *MemoryDomainStore) ListEntitiesByRef(_ context.Context, scope Scope, kind, field string, ids []string) (EntityMap, map[string]EntityMeta, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return EntityMap{}, map[string]EntityMeta{}, ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	domain, ok := s.byKey[scopeKey(scope)]
	if !ok {
		return EntityMap{}, map[string]EntityMeta{}, ErrNotFound
	}
	want := refValueSet(field, ids)
	if len(want) == 0 {
		return EntityMap{}, map[string]EntityMeta{}, nil
	}
	entities, meta := listDomainEntities(domain, kind, nil, nil, want)
	return entities, meta, nil
}

func (s *MemoryDomainStore) ListClosedJobInstances(_ context.Context, scope Scope, jobID string, offset, limit int) ([]JobInstance, int, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return nil, 0, ErrNotFound
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	domain, ok := s.byKey[scopeKey(scope)]
	if !ok {
		return nil, 0, ErrNotFound
	}
	newestFirst := make([]JobInstance, 0)
	for i := len(domain.JobInstances) - 1; i >= 0; i-- {
		if inst := domain.JobInstances[i]; inst.JobID == jobID && inst.Closing.Closed() {
			newestFirst = append(newestFirst, inst)
		}
	}
	total := len(newestFirst)
	start := min(max(offset, 0), total)
	end := min(start+max(limit, 0), total)
	return newestFirst[start:end], total, nil
}

func (s *MemoryDomainStore) AnyOutcome(_ context.Context, scope Scope) (bool, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return false, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.ContainsFunc(s.byKey[scopeKey(scope)].JobInstances, func(inst JobInstance) bool { return !inst.Outcome.isZero() }), nil
}

func (s *MemoryDomainStore) FilesInSubmissions(_ context.Context, scope Scope, ids []string) (map[string]bool, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return filesListed(s.byKey[scopeKey(scope)].Submissions, ids), nil
}

func filesListed(subs []Submission, ids []string) map[string]bool {
	out := map[string]bool{}
	if len(ids) == 0 {
		return out
	}
	for _, sub := range subs {
		for _, id := range sub.Files {
			if slices.Contains(ids, id) {
				out[id] = true
			}
		}
	}
	return out
}

// refValueSet is the stored refs a record must hold one of; blank ids match nothing.
func refValueSet(field string, ids []string) map[string]struct{} {
	out := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if id != "" {
			out[refValue(field, id)] = struct{}{}
		}
	}
	return out
}

// listDomainEntities clones entities of kind; when from/to are set, keeps CreatedAt in [from, to).
// When refs is non-nil, keeps only entities whose stored refs hold one of its values.
func listDomainEntities(domain Domain, kind string, from, to *time.Time, refs map[string]struct{}) (EntityMap, map[string]EntityMeta) {
	entities := EntityMap{}
	meta := map[string]EntityMeta{}
	for id, facts := range domain.Entities[kind] {
		em := domain.EntityMeta[kind][id]
		if from != nil && to != nil {
			at := em.CreatedAt
			if at.Before(*from) || !at.Before(*to) {
				continue
			}
		}
		if refs != nil && !slices.ContainsFunc(em.Refs, func(r string) bool { _, hit := refs[r]; return hit }) {
			continue
		}
		entities[id] = cloneFacts(facts)
		meta[id] = em
	}
	return entities, meta
}

// MemoryConfigStore is an in-memory ConfigStore.
type MemoryConfigStore struct {
	mu       sync.RWMutex
	byOrgVer map[string]memoryConfig // key: org + "\x00" + stream + "\x00" + version
	active   map[string]string       // org + "\x00" + stream → active version
}

type memoryConfig struct {
	cfg    OrgConfig
	digest string
}

func NewMemoryConfigStore() *MemoryConfigStore {
	return &MemoryConfigStore{
		byOrgVer: map[string]memoryConfig{},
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
	stored, ok := s.byOrgVer[configKey(scope, version)]
	if !ok {
		return OrgConfig{}, ErrNotFound
	}
	return stored.cfg, nil
}

func (s *MemoryConfigStore) Put(_ context.Context, scope Scope, version string, cfg OrgConfig) error {
	scope, cfg, _, digest, err := prepareConfig(scope, version, cfg)
	if err != nil {
		return err
	}
	key := configKey(scope, cfg.Version)
	s.mu.Lock()
	defer s.mu.Unlock()
	if stored, ok := s.byOrgVer[key]; ok {
		if stored.digest != digest {
			return fmt.Errorf("%s/%s version %s: %w", scope.Org, scope.Stream, cfg.Version, ErrConfigVersionTaken)
		}
		return nil
	}
	s.byOrgVer[key] = memoryConfig{cfg: cfg, digest: digest}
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

func (s *MemoryConfigStore) ListActive(context.Context) ([]ActiveConfig, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]ActiveConfig, 0, len(s.active))
	for key, version := range s.active {
		org, stream, _ := strings.Cut(key, "\x00")
		scope := Scope{Org: org, Stream: stream}
		out = append(out, ActiveConfig{Scope: scope, Version: version, Digest: s.byOrgVer[configKey(scope, version)].digest})
	}
	sortActiveConfigs(out)
	return out, nil
}

func (s *MemoryConfigStore) DeleteStream(_ context.Context, scope Scope) error {
	scope, err := scope.Normalize()
	if err != nil {
		return err
	}
	key := scopeKey(scope)
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.active, key)
	for k := range s.byOrgVer {
		if strings.HasPrefix(k, key+"\x00") {
			delete(s.byOrgVer, k)
		}
	}
	return nil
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

// openDomain is the records of full that carry no closing time. A Submission is
// closed with its Job instance (ADR-0020). The result shares nothing with full.
func openDomain(full Domain) Domain {
	closedJobs := map[jobKey]struct{}{}
	for _, inst := range full.JobInstances {
		if inst.Closing.Closed() {
			closedJobs[inst.key()] = struct{}{}
		}
	}
	return filterDomain(full,
		func(kind, id string) bool { return !full.EntityMeta[kind][id].Closing.Closed() },
		func(inst JobInstance) bool { return !inst.Closing.Closed() },
		func(sub Submission) bool {
			_, closed := closedJobs[jobKey{sub.JobID, sub.JobInstanceID}]
			return !closed
		},
	)
}

// instanceDomain is the records Org stream instance id owns, plus every entity
// its Submissions touched. owns is false when the instance owns no record.
func instanceDomain(full Domain, id string) (out Domain, owns bool) {
	ownedJobs := map[jobKey]struct{}{}
	for _, inst := range full.JobInstances {
		if inst.Closing.Instance == id {
			ownedJobs[inst.key()] = struct{}{}
		}
	}
	ownedSub := func(sub Submission) bool { _, ok := ownedJobs[jobKey{sub.JobID, sub.JobInstanceID}]; return ok }
	keep := map[entityKey]struct{}{}
	for kind, byID := range full.EntityMeta {
		for entityID, meta := range byID {
			if meta.Closing.Instance == id {
				keep[entityKey{kind, entityID}] = struct{}{}
				owns = true
			}
		}
	}
	for _, sub := range full.Submissions {
		if !ownedSub(sub) {
			continue
		}
		owns = true
		for _, touch := range sub.EntitiesTouched {
			keep[entityKey{touch.Entity, touch.ID}] = struct{}{}
		}
	}
	owns = owns || len(ownedJobs) > 0
	out = filterDomain(full,
		func(kind, entityID string) bool { _, ok := keep[entityKey{kind, entityID}]; return ok },
		func(inst JobInstance) bool { _, ok := ownedJobs[inst.key()]; return ok },
		ownedSub,
	)
	out.Counters = nil
	return out, owns
}

// filterDomain clones the records the predicates keep, and every counter.
func filterDomain(full Domain, entity func(kind, id string) bool, job func(JobInstance) bool, submission func(Submission) bool) Domain {
	out := EmptyDomain()
	for kind, byID := range full.Entities {
		kept := EntityMap{}
		for id, facts := range byID {
			if !entity(kind, id) {
				continue
			}
			kept[id] = cloneFacts(facts)
			setEntityMeta(&out, kind, id, full.EntityMeta[kind][id])
		}
		out.Entities[kind] = kept
	}
	for _, inst := range full.JobInstances {
		if job(inst) {
			out.JobInstances = append(out.JobInstances, inst)
		}
	}
	for _, sub := range full.Submissions {
		if submission(sub) {
			sub.EntitiesTouched = append([]EntityTouch(nil), sub.EntitiesTouched...)
			sub.Files = slices.Clone(sub.Files)
			out.Submissions = append(out.Submissions, sub)
		}
	}
	for kind, buckets := range full.Counters {
		for bucket, n := range buckets {
			setCounter(&out, kind, bucket, n)
		}
	}
	return out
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
		out[i].Files = slices.Clone(s.Files)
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
