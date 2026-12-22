package org

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readconcern"
	"go.mongodb.org/mongo-driver/mongo/readpref"
	"go.mongodb.org/mongo-driver/mongo/writeconcern"
)

const (
	collectionOrgDomainHeads        = "org_domain_heads"
	collectionOrgDomainEntities     = "org_domain_entities"
	collectionOrgDomainSubmissions  = "org_domain_submissions"
	collectionOrgDomainJobInstances = "org_domain_job_instances"
	collectionOrgDomainCounters     = "org_domain_counters"
)

const maxDomainUpdateAttempts = 5

// codeWriteConflict is the server's WriteConflict: another transaction changed a
// document this one wrote.
const codeWriteConflict = 112

var _ DomainStore = (*MongoDomainStore)(nil)

// MongoDomainStore persists each stream's Domain as records (ADR-0019): one per
// entity, Submission and Job instance, plus a head holding the revision. Every
// write is one transaction that moves the head from r to r+1, so Mongo's write
// conflict on the head is the concurrency check. Records carry their closing
// stamp (ADR-0020) and open reads filter on it. Needs Mongo as a replica set.
type MongoDomainStore struct {
	db *mongo.Database

	indexMu sync.Mutex
	indexed bool
}

func NewMongoDomainStore(db *mongo.Database) *MongoDomainStore {
	return &MongoDomainStore{db: db}
}

func (s *MongoDomainStore) heads() *mongo.Collection {
	return s.db.Collection(collectionOrgDomainHeads)
}

func (s *MongoDomainStore) entities() *mongo.Collection {
	return s.db.Collection(collectionOrgDomainEntities)
}

func (s *MongoDomainStore) submissions() *mongo.Collection {
	return s.db.Collection(collectionOrgDomainSubmissions)
}

func (s *MongoDomainStore) jobInstances() *mongo.Collection {
	return s.db.Collection(collectionOrgDomainJobInstances)
}

func (s *MongoDomainStore) counters() *mongo.Collection {
	return s.db.Collection(collectionOrgDomainCounters)
}

func domainTxnOptions() *options.TransactionOptions {
	return options.Transaction().
		SetReadConcern(readconcern.Snapshot()).
		SetWriteConcern(writeconcern.Majority())
}

// ensureIndexes runs before the first read or write rather than at construction,
// so NewMongoDomainStore keeps its signature. Creating an index while a snapshot
// transaction reads the collection fails that transaction.
func (s *MongoDomainStore) ensureIndexes(ctx context.Context) error {
	s.indexMu.Lock()
	defer s.indexMu.Unlock()
	if s.indexed {
		return nil
	}
	unique := func(keys bson.D) mongo.IndexModel {
		return mongo.IndexModel{Keys: keys, Options: options.Index().SetUnique(true)}
	}
	plain := func(keys bson.D) mongo.IndexModel { return mongo.IndexModel{Keys: keys} }
	scoped := func(fields ...string) bson.D {
		keys := bson.D{{Key: "org", Value: 1}, {Key: "stream", Value: 1}}
		for _, f := range fields {
			keys = append(keys, bson.E{Key: f, Value: 1})
		}
		return keys
	}
	byRev := unique(scoped("rev", "i"))
	// Open reads match closedAt: null and sort by write order.
	openOrdered := plain(scoped("closedAt", "rev", "i"))
	byInstance := plain(scoped("instance"))
	for coll, models := range map[*mongo.Collection][]mongo.IndexModel{
		s.entities(): {
			unique(scoped("kind", "id")),
			plain(scoped("closedAt")),
			byInstance,
			// The id breaks creation-time ties, so newest-first pages walk the index.
			plain(scoped("kind", "createdAt", "id")),
			plain(scoped("kind", "refs")),
		},
		s.submissions(): {byRev, openOrdered, byInstance, plain(scoped("files"))},
		s.counters():    {unique(scoped("kind", "bucket"))},
		s.jobInstances(): {
			byRev, openOrdered, byInstance,
			unique(scoped("jobId", "id")),
			plain(scoped("jobId", "rev", "i")),
			plain(scoped("outcome.key")),
		},
	} {
		if _, err := coll.Indexes().CreateMany(ctx, models); err != nil {
			return fmt.Errorf("org mongo domain indexes: %w", err)
		}
	}
	s.indexed = true
	return nil
}

func scopeFilter(scope Scope) bson.D {
	return bson.D{{Key: "org", Value: scope.Org}, {Key: "stream", Value: scope.Stream}}
}

// domainSelector picks the records a read assembles.
type domainSelector struct {
	// match narrows each record collection beyond the scope.
	match bson.D
	// counters loads every counter.
	counters bool
	// touched also fetches, by address, the entities the Submissions read touched.
	touched bool
}

// openSelector reads the Open Domain; `closedAt: null` also matches records
// that were never stamped.
var openSelector = domainSelector{match: bson.D{{Key: "closedAt", Value: nil}}, counters: true}

func instanceSelector(id string) domainSelector {
	return domainSelector{match: bson.D{{Key: "instance", Value: id}}, touched: true}
}

// readDomain assembles the records sel picks. Call it inside a snapshot
// transaction so the reads see one revision.
func (s *MongoDomainStore) readDomain(sc context.Context, scope Scope, sel domainSelector) (Domain, int64, bool, error) {
	var head domainHeadDoc
	err := s.heads().FindOne(sc, bson.D{{Key: "_id", Value: scopeKey(scope)}}).Decode(&head)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return EmptyDomain(), 0, false, nil
	}
	if err != nil {
		return Domain{}, 0, false, err
	}

	asm := newDomainAssembler()
	filter := append(scopeFilter(scope), sel.match...)
	ordered := options.Find().SetSort(bson.D{{Key: "rev", Value: 1}, {Key: "i", Value: 1}})
	if err := streamDocs(sc, s.entities(), filter, nil, asm.addEntity); err != nil {
		return Domain{}, 0, false, err
	}
	if err := streamDocs(sc, s.submissions(), filter, ordered, asm.addSubmission); err != nil {
		return Domain{}, 0, false, err
	}
	if err := streamDocs(sc, s.jobInstances(), filter, ordered, asm.addJobInstance); err != nil {
		return Domain{}, 0, false, err
	}
	if sel.counters {
		if err := streamDocs(sc, s.counters(), scopeFilter(scope), nil, asm.addCounter); err != nil {
			return Domain{}, 0, false, err
		}
	}
	if sel.touched {
		if err := s.readTouchedEntities(sc, scope, asm); err != nil {
			return Domain{}, 0, false, err
		}
	}
	return asm.domain, head.Revision, true, nil
}

// readTouchedEntities adds the entities the assembled Submissions touched that
// the read did not already match: another instance, or the plant, owns them.
func (s *MongoDomainStore) readTouchedEntities(sc context.Context, scope Scope, asm *domainAssembler) error {
	missing := map[string][]string{}
	seen := map[entityKey]struct{}{}
	for _, sub := range asm.domain.Submissions {
		for _, touch := range sub.EntitiesTouched {
			key := entityKey{touch.Entity, touch.ID}
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			if _, have := asm.domain.Entities[touch.Entity][touch.ID]; !have {
				missing[touch.Entity] = append(missing[touch.Entity], touch.ID)
			}
		}
	}
	if len(missing) == 0 {
		return nil
	}
	clauses := make(bson.A, 0, len(missing))
	for kind, ids := range missing {
		clauses = append(clauses, bson.D{{Key: "kind", Value: kind}, {Key: "id", Value: bson.D{{Key: "$in", Value: ids}}}})
	}
	filter := append(scopeFilter(scope), bson.E{Key: "$or", Value: clauses})
	return streamDocs(sc, s.entities(), filter, nil, asm.addEntity)
}

func streamDocs[T any](ctx context.Context, coll *mongo.Collection, filter bson.D, opts *options.FindOptions, add func(T)) error {
	cur, err := coll.Find(ctx, filter, opts)
	if err != nil {
		return err
	}
	defer cur.Close(ctx)
	for cur.Next(ctx) {
		var doc T
		if err := cur.Decode(&doc); err != nil {
			return err
		}
		add(doc)
	}
	return cur.Err()
}

func (s *MongoDomainStore) GetOpen(ctx context.Context, scope Scope) (Domain, error) {
	return s.read(ctx, scope, openSelector, "get")
}

func (s *MongoDomainStore) GetInstance(ctx context.Context, scope Scope, instanceID string) (Domain, error) {
	if instanceID == "" {
		return EmptyDomain(), ErrNotFound
	}
	domain, err := s.read(ctx, scope, instanceSelector(instanceID), "get instance")
	if err != nil {
		return EmptyDomain(), err
	}
	if !domainHasRecords(domain) {
		return EmptyDomain(), ErrNotFound
	}
	return domain, nil
}

func domainHasRecords(d Domain) bool {
	if len(d.JobInstances) > 0 || len(d.Submissions) > 0 {
		return true
	}
	for _, byID := range d.Entities {
		if len(byID) > 0 {
			return true
		}
	}
	return false
}

func (s *MongoDomainStore) read(ctx context.Context, scope Scope, sel domainSelector, op string) (Domain, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return EmptyDomain(), ErrNotFound
	}
	if err := s.ensureIndexes(ctx); err != nil {
		return EmptyDomain(), err
	}
	sess, err := s.db.Client().StartSession()
	if err != nil {
		return EmptyDomain(), domainTxnError(op, err)
	}
	defer sess.EndSession(ctx)
	out, err := sess.WithTransaction(ctx, func(sc mongo.SessionContext) (any, error) {
		domain, _, found, err := s.readDomain(sc, scope, sel)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, ErrNotFound
		}
		return domain, nil
	}, domainTxnOptions())
	if errors.Is(err, ErrNotFound) {
		return EmptyDomain(), ErrNotFound
	}
	if err != nil {
		return EmptyDomain(), domainTxnError(op, err)
	}
	return out.(Domain), nil
}

func (s *MongoDomainStore) Revision(ctx context.Context, scope Scope) (int64, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return 0, fmt.Errorf("org mongo domain revision: %w", err)
	}
	var head domainHeadDoc
	err = s.heads().FindOne(ctx, bson.D{{Key: "_id", Value: scopeKey(scope)}}, options.FindOne().SetProjection(bson.D{{Key: "revision", Value: 1}})).Decode(&head)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("org mongo domain revision: %w", err)
	}
	return head.Revision, nil
}

func (s *MongoDomainStore) Put(ctx context.Context, scope Scope, domain Domain) error {
	scope, err := scope.Normalize()
	if err != nil {
		return fmt.Errorf("org mongo domain put: %w", err)
	}
	if err := s.ensureIndexes(ctx); err != nil {
		return err
	}
	sess, err := s.db.Client().StartSession()
	if err != nil {
		return domainTxnError("put", err)
	}
	defer sess.EndSession(ctx)
	_, err = sess.WithTransaction(ctx, func(sc mongo.SessionContext) (any, error) {
		var head domainHeadDoc
		err := s.heads().FindOneAndUpdate(sc,
			bson.D{{Key: "_id", Value: scopeKey(scope)}},
			bson.D{
				{Key: "$set", Value: bson.D{{Key: "org", Value: scope.Org}, {Key: "stream", Value: scope.Stream}}},
				{Key: "$inc", Value: bson.D{{Key: "revision", Value: int64(1)}}},
			},
			options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After),
		).Decode(&head)
		if err != nil {
			return nil, err
		}
		for _, coll := range []*mongo.Collection{s.entities(), s.submissions(), s.jobInstances(), s.counters()} {
			if _, err := coll.DeleteMany(sc, scopeFilter(scope)); err != nil {
				return nil, err
			}
		}
		return nil, s.insertRecords(sc, newDomainRecords(scope, head.Revision, wholeDomainWrite(domain)))
	}, domainTxnOptions())
	if err != nil {
		return domainTxnError("put", err)
	}
	return nil
}

func (s *MongoDomainStore) insertRecords(sc context.Context, recs domainRecords) error {
	if len(recs.Entities) > 0 {
		if _, err := s.entities().InsertMany(sc, anySlice(recs.Entities)); err != nil {
			return err
		}
	}
	if len(recs.Submissions) > 0 {
		if _, err := s.submissions().InsertMany(sc, anySlice(recs.Submissions)); err != nil {
			return err
		}
	}
	if len(recs.JobInstances) > 0 {
		if _, err := s.jobInstances().InsertMany(sc, anySlice(recs.JobInstances)); err != nil {
			return err
		}
	}
	if len(recs.Counters) > 0 {
		if _, err := s.counters().InsertMany(sc, anySlice(recs.Counters)); err != nil {
			return err
		}
	}
	return nil
}

func anySlice[T any](in []T) []any {
	out := make([]any, len(in))
	for i, v := range in {
		out[i] = v
	}
	return out
}

// errDomainRetry marks an attempt that lost a race and may run again.
var errDomainRetry = errors.New("org: domain update attempt lost a race")

// Update does not use sess.WithTransaction: its automatic callback retry would
// re-run fn (Commit's gates) without bound and never surface ErrDomainConflict.
func (s *MongoDomainStore) Update(ctx context.Context, scope Scope, fn func(context.Context, Domain) (Domain, error), alongside ...StoreAlongside) (Domain, int64, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return Domain{}, 0, fmt.Errorf("org mongo domain update: %w", err)
	}
	if err := s.ensureIndexes(ctx); err != nil {
		return Domain{}, 0, err
	}
	sess, err := s.db.Client().StartSession()
	if err != nil {
		return Domain{}, 0, domainTxnError("update", err)
	}
	defer sess.EndSession(ctx)
	for range maxDomainUpdateAttempts {
		next, revision, err := s.updateOnce(ctx, sess, scope, fn, alongside)
		if errors.Is(err, errDomainRetry) {
			// Without jitter, writers that lose together retry together and lose again.
			time.Sleep(rand.N(10 * time.Millisecond))
			continue
		}
		return next, revision, err
	}
	return Domain{}, 0, ErrDomainConflict
}

func (s *MongoDomainStore) updateOnce(ctx context.Context, sess mongo.Session, scope Scope, fn func(context.Context, Domain) (Domain, error), alongside []StoreAlongside) (Domain, int64, error) {
	if err := sess.StartTransaction(domainTxnOptions()); err != nil {
		return Domain{}, 0, domainTxnError("update", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = sess.AbortTransaction(context.WithoutCancel(ctx))
		}
	}()
	sc := mongo.NewSessionContext(ctx, sess)

	current, revision, found, err := s.readDomain(sc, scope, openSelector)
	if err != nil {
		return Domain{}, 0, domainWriteError(err)
	}
	// deriveDomainWrite needs current untouched, so fn gets a copy.
	next, err := fn(sc, cloneDomain(current))
	if err != nil {
		if lostDomainRace(err) {
			return Domain{}, 0, errDomainRetry
		}
		return Domain{}, 0, err
	}
	write, err := deriveDomainWrite(current, next)
	if err != nil {
		return Domain{}, 0, err
	}
	if err := derivedWriteMustMatch(current, next, write); err != nil {
		return Domain{}, 0, err
	}

	if err := s.advanceHead(sc, scope, revision, found); err != nil {
		return Domain{}, 0, domainWriteError(err)
	}
	// The snapshot is enough: a concurrent write that took the same file moved the head too,
	// so one of the two loses there and runs again against the other's Submission.
	taken, err := s.filesInSubmissions(sc, scope, write.files())
	if err != nil {
		return Domain{}, 0, domainWriteError(err)
	}
	if len(taken) > 0 {
		return Domain{}, 0, ErrFileTaken
	}
	if err := s.writeRecords(sc, scope, revision+1, write); err != nil {
		return Domain{}, 0, domainWriteError(err)
	}
	for _, store := range alongside {
		if err := store(sc); err != nil {
			if lostDomainRace(err) {
				return Domain{}, 0, errDomainRetry
			}
			return Domain{}, 0, err
		}
	}
	if err := commitDomainTxn(ctx, sc, sess); err != nil {
		return Domain{}, 0, domainWriteError(err)
	}
	committed = true
	return next, revision + 1, nil
}

// advanceHead writes the head first: the conflict with any concurrent write
// surfaces here, before the records are spent.
func (s *MongoDomainStore) advanceHead(sc context.Context, scope Scope, revision int64, found bool) error {
	id := scopeKey(scope)
	if !found {
		_, err := s.heads().InsertOne(sc, domainHeadDoc{ID: id, Org: scope.Org, Stream: scope.Stream, Revision: 1})
		return err
	}
	res, err := s.heads().UpdateOne(sc,
		bson.D{{Key: "_id", Value: id}, {Key: "revision", Value: revision}},
		bson.D{{Key: "$set", Value: bson.D{{Key: "revision", Value: revision + 1}}}},
	)
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return errDomainRetry
	}
	return nil
}

func (s *MongoDomainStore) writeRecords(sc context.Context, scope Scope, rev int64, write domainWrite) error {
	recs := newDomainRecords(scope, rev, write)
	// The head compare-and-swap already ordered this write after every other, so a
	// duplicate here is an id that a closed record, which this read never saw, holds.
	if err := s.insertRecords(sc, domainRecords{Entities: recs.Entities}); err != nil {
		return closedRecordError(err)
	}
	if err := s.patchEntities(sc, scope, write); err != nil {
		return err
	}
	if err := s.closeEntities(sc, scope, write.ClosedEntities); err != nil {
		return err
	}
	if err := s.upsertCounters(sc, recs.Counters); err != nil {
		return err
	}
	if err := s.insertRecords(sc, domainRecords{Submissions: recs.Submissions}); err != nil {
		return err
	}
	if err := s.insertRecords(sc, domainRecords{JobInstances: recs.JobInstances}); err != nil {
		return closedRecordError(err)
	}
	if err := s.closeJobInstances(sc, scope, write.ClosedJobInstances); err != nil {
		return err
	}
	return s.closeSubmissions(sc, scope, write.ClosedJobInstances)
}

func closedRecordError(err error) error {
	if mongo.IsDuplicateKeyError(err) {
		return fmt.Errorf("%w: %v", ErrClosedRecord, err)
	}
	return err
}

// openRecordFilter selects one open record, so a write never reaches a closed one.
func openRecordFilter(scope Scope, fields ...bson.E) bson.D {
	return append(scopeFilter(scope), append(fields, bson.E{Key: "closedAt", Value: nil})...)
}

func (s *MongoDomainStore) patchEntities(sc context.Context, scope Scope, write domainWrite) error {
	var patches []mongo.WriteModel
	for _, e := range write.Entities {
		if e.Minted {
			continue
		}
		patches = append(patches, mongo.NewUpdateOneModel().
			SetFilter(openRecordFilter(scope, bson.E{Key: "kind", Value: e.Kind}, bson.E{Key: "id", Value: e.ID})).
			SetUpdate(bson.D{{Key: "$set", Value: bson.D{
				{Key: "facts", Value: encodeStringKeyedMap(e.Facts)},
				{Key: "refs", Value: append([]string{}, e.Meta.Refs...)},
			}}}))
	}
	return bulkUpdateAll(sc, s.entities(), patches, "patched")
}

// closingSet is the $set that stamps a record. A carried record has an owner and
// no closing time.
func closingSet(c Closing, more ...bson.E) bson.D {
	set := bson.D{{Key: "instance", Value: c.Instance}}
	if c.Closed() {
		set = append(set, bson.E{Key: "closedAt", Value: c.At})
	}
	set = append(set, more...)
	return bson.D{{Key: "$set", Value: set}}
}

func (s *MongoDomainStore) closeEntities(sc context.Context, scope Scope, closes []entityClose) error {
	models := make([]mongo.WriteModel, len(closes))
	for i, c := range closes {
		models[i] = mongo.NewUpdateOneModel().
			SetFilter(openRecordFilter(scope, bson.E{Key: "kind", Value: c.Kind}, bson.E{Key: "id", Value: c.ID})).
			SetUpdate(closingSet(c.Closing))
	}
	return bulkUpdateAll(sc, s.entities(), models, "closed")
}

func (s *MongoDomainStore) closeJobInstances(sc context.Context, scope Scope, closes []jobInstanceClose) error {
	models := make([]mongo.WriteModel, len(closes))
	for i, c := range closes {
		var outcome []bson.E
		if doc := outcomeDocOf(c.Outcome); doc != nil {
			outcome = append(outcome, bson.E{Key: "outcome", Value: doc})
		}
		models[i] = mongo.NewUpdateOneModel().
			SetFilter(openRecordFilter(scope, bson.E{Key: "jobId", Value: c.JobID}, bson.E{Key: "id", Value: c.ID})).
			SetUpdate(closingSet(c.Closing, outcome...))
	}
	return bulkUpdateAll(sc, s.jobInstances(), models, "closed")
}

// closeSubmissions stamps the Submissions already stored for each Job instance
// this write closes. Run it after the inserts so the Commit's own Submission is
// stamped too (it is also stamped when inserted).
func (s *MongoDomainStore) closeSubmissions(sc context.Context, scope Scope, closes []jobInstanceClose) error {
	type stamp struct {
		instance string
		at       int64
	}
	byStamp := map[stamp]map[string][]string{}
	closing := map[stamp]Closing{}
	for _, c := range closes {
		k := stamp{c.Closing.Instance, c.Closing.At.UnixNano()}
		if byStamp[k] == nil {
			byStamp[k] = map[string][]string{}
		}
		byStamp[k][c.JobID] = append(byStamp[k][c.JobID], c.ID)
		closing[k] = c.Closing
	}
	for k, jobs := range byStamp {
		clauses := make(bson.A, 0, len(jobs))
		for jobID, ids := range jobs {
			clauses = append(clauses, bson.D{{Key: "jobId", Value: jobID}, {Key: "jobInstanceId", Value: bson.D{{Key: "$in", Value: ids}}}})
		}
		if _, err := s.submissions().UpdateMany(sc, openRecordFilter(scope, bson.E{Key: "$or", Value: clauses}), closingSet(closing[k])); err != nil {
			return err
		}
	}
	return nil
}

// bulkUpdateAll runs one UpdateOne per record and requires each to match: a
// record the filter cannot reach is closed or missing.
func bulkUpdateAll(sc context.Context, coll *mongo.Collection, models []mongo.WriteModel, verb string) error {
	if len(models) == 0 {
		return nil
	}
	res, err := coll.BulkWrite(sc, models)
	if err != nil {
		return err
	}
	if res.MatchedCount != int64(len(models)) {
		return fmt.Errorf("org mongo domain update: %s %d of %d %s records", verb, res.MatchedCount, len(models), coll.Name())
	}
	return nil
}

// upsertCounters sets each counter whole. The head's compare-and-swap already
// proves no other write moved them since this transaction read them.
func (s *MongoDomainStore) upsertCounters(sc context.Context, docs []domainCounterDoc) error {
	if len(docs) == 0 {
		return nil
	}
	models := make([]mongo.WriteModel, len(docs))
	for i, doc := range docs {
		models[i] = mongo.NewUpdateOneModel().
			SetFilter(bson.D{{Key: "org", Value: doc.Org}, {Key: "stream", Value: doc.Stream}, {Key: "kind", Value: doc.Kind}, {Key: "bucket", Value: doc.Bucket}}).
			SetUpdate(bson.D{{Key: "$set", Value: bson.D{{Key: "n", Value: doc.N}}}}).
			SetUpsert(true)
	}
	_, err := s.counters().BulkWrite(sc, models)
	return err
}

// commitDomainTxn retries only the commit when its outcome is unknown.
func commitDomainTxn(ctx context.Context, sc mongo.SessionContext, sess mongo.Session) error {
	for {
		err := sess.CommitTransaction(sc)
		var se mongo.ServerError
		if errors.As(err, &se) && se.HasErrorLabel("UnknownTransactionCommitResult") && ctx.Err() == nil {
			continue
		}
		return err
	}
}

// domainWriteError turns the races a Domain write can lose into errDomainRetry.
func domainWriteError(err error) error {
	if errors.Is(err, ErrClosedRecord) {
		return err
	}
	if lostDomainRace(err) || mongo.IsDuplicateKeyError(err) {
		return errDomainRetry
	}
	return domainTxnError("update", err)
}

func lostDomainRace(err error) bool {
	if errors.Is(err, errDomainRetry) {
		return true
	}
	var se mongo.ServerError
	return errors.As(err, &se) && (se.HasErrorLabel("TransientTransactionError") || se.HasErrorCode(codeWriteConflict))
}

func (s *MongoDomainStore) ListEntitiesByCreatedAt(ctx context.Context, scope Scope, kind string, from, to time.Time) (EntityMap, map[string]EntityMeta, error) {
	return s.listEntities(ctx, scope, kind, &from, &to, nil)
}

func (s *MongoDomainStore) ListEntitiesByKind(ctx context.Context, scope Scope, kind string) (EntityMap, map[string]EntityMeta, error) {
	return s.listEntities(ctx, scope, kind, nil, nil, nil)
}

func (s *MongoDomainStore) ListEntitiesByRef(ctx context.Context, scope Scope, kind, field string, ids []string) (EntityMap, map[string]EntityMeta, error) {
	refs := make([]string, 0, len(ids))
	for _, id := range ids {
		if id != "" {
			refs = append(refs, refValue(field, id))
		}
	}
	return s.listEntities(ctx, scope, kind, nil, nil, refs)
}

func (s *MongoDomainStore) ListEntitiesNewest(ctx context.Context, scope Scope, kind string, after EntityCursor, limit int) (EntityMap, map[string]EntityMeta, error) {
	scope, err := s.listScope(ctx, scope)
	if err != nil {
		return EntityMap{}, map[string]EntityMeta{}, err
	}
	if limit <= 0 {
		return EntityMap{}, map[string]EntityMeta{}, nil
	}
	filter := append(scopeFilter(scope), bson.E{Key: "kind", Value: kind})
	if after != (EntityCursor{}) {
		filter = append(filter, bson.E{Key: "$or", Value: bson.A{
			bson.D{{Key: "createdAt", Value: bson.D{{Key: "$lt", Value: after.CreatedAt}}}},
			bson.D{{Key: "createdAt", Value: after.CreatedAt}, {Key: "id", Value: bson.D{{Key: "$lt", Value: after.ID}}}},
		}})
	}
	opts := options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "id", Value: -1}}).SetLimit(int64(limit))
	return s.findEntities(ctx, filter, opts, kind)
}

func (s *MongoDomainStore) listEntities(ctx context.Context, scope Scope, kind string, from, to *time.Time, refs []string) (EntityMap, map[string]EntityMeta, error) {
	scope, err := s.listScope(ctx, scope)
	if err != nil {
		return EntityMap{}, map[string]EntityMeta{}, err
	}
	if refs != nil && len(refs) == 0 {
		return EntityMap{}, map[string]EntityMeta{}, nil
	}
	filter := append(scopeFilter(scope), bson.E{Key: "kind", Value: kind})
	if from != nil && to != nil {
		filter = append(filter, bson.E{Key: "createdAt", Value: bson.D{
			{Key: "$gte", Value: *from},
			{Key: "$lt", Value: *to},
		}})
	}
	if refs != nil {
		filter = append(filter, bson.E{Key: "refs", Value: bson.D{{Key: "$in", Value: refs}}})
	}
	return s.findEntities(ctx, filter, nil, kind)
}

// listScope is the normalized scope of an entity read, once the store is indexed and
// the scope has a Domain head (ErrNotFound otherwise, as GetOpen).
func (s *MongoDomainStore) listScope(ctx context.Context, scope Scope) (Scope, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return Scope{}, ErrNotFound
	}
	if err := s.ensureIndexes(ctx); err != nil {
		return Scope{}, err
	}
	var head domainHeadDoc
	err = s.heads().FindOne(ctx, bson.D{{Key: "_id", Value: scopeKey(scope)}}).Decode(&head)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return Scope{}, ErrNotFound
	}
	if err != nil {
		return Scope{}, fmt.Errorf("org mongo domain list entities: %w", err)
	}
	return scope, nil
}

func (s *MongoDomainStore) findEntities(ctx context.Context, filter bson.D, opts *options.FindOptions, kind string) (EntityMap, map[string]EntityMeta, error) {
	asm := newDomainAssembler()
	if err := streamDocs(ctx, s.entities(), filter, opts, asm.addEntity); err != nil {
		return EntityMap{}, map[string]EntityMeta{}, fmt.Errorf("org mongo domain list entities: %w", err)
	}
	entities := asm.domain.Entities[kind]
	if entities == nil {
		entities = EntityMap{}
	}
	meta := asm.domain.EntityMeta[kind]
	if meta == nil {
		meta = map[string]EntityMeta{}
	}
	return cloneEntityMap(entities), maps.Clone(meta), nil
}

func (s *MongoDomainStore) ListClosedJobInstances(ctx context.Context, scope Scope, jobID string, offset, limit int) ([]JobInstance, int, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return nil, 0, ErrNotFound
	}
	if err := s.ensureIndexes(ctx); err != nil {
		return nil, 0, err
	}
	err = s.heads().FindOne(ctx, bson.D{{Key: "_id", Value: scopeKey(scope)}}).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, 0, ErrNotFound
	}
	if err != nil {
		return nil, 0, fmt.Errorf("org mongo domain list closed job instances: %w", err)
	}
	// closedAt:null is the Open Domain; this method lists closed stamps only.
	filter := append(scopeFilter(scope), bson.E{Key: "jobId", Value: jobID}, bson.E{Key: "closedAt", Value: bson.D{{Key: "$ne", Value: nil}}})
	total, err := s.jobInstances().CountDocuments(ctx, filter)
	if err != nil {
		return nil, 0, fmt.Errorf("org mongo domain list closed job instances: %w", err)
	}
	if limit <= 0 {
		return []JobInstance{}, int(total), nil
	}
	opts := options.Find().
		SetSort(bson.D{{Key: "rev", Value: -1}, {Key: "i", Value: -1}}).
		SetSkip(int64(max(offset, 0))).
		SetLimit(int64(limit))
	asm := newDomainAssembler()
	if err := streamDocs(ctx, s.jobInstances(), filter, opts, asm.addJobInstance); err != nil {
		return nil, 0, fmt.Errorf("org mongo domain list closed job instances: %w", err)
	}
	return asm.domain.JobInstances, int(total), nil
}

func (s *MongoDomainStore) AnyOutcome(ctx context.Context, scope Scope) (bool, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return false, err
	}
	if err := s.ensureIndexes(ctx); err != nil {
		return false, err
	}
	filter := append(scopeFilter(scope), bson.E{Key: "outcome.key", Value: bson.D{{Key: "$gt", Value: ""}}})
	err = s.jobInstances().FindOne(ctx, filter, options.FindOne().SetProjection(bson.D{{Key: "_id", Value: 1}})).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("org mongo domain any outcome: %w", err)
	}
	return true, nil
}

func (s *MongoDomainStore) FilesInSubmissions(ctx context.Context, scope Scope, ids []string) (map[string]bool, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return nil, err
	}
	if err := s.ensureIndexes(ctx); err != nil {
		return nil, err
	}
	listed, err := s.filesInSubmissions(ctx, scope, ids)
	if err != nil {
		return nil, fmt.Errorf("org mongo domain files in submissions: %w", err)
	}
	return listed, nil
}

func (s *MongoDomainStore) filesInSubmissions(ctx context.Context, scope Scope, ids []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	want := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		want[id] = struct{}{}
	}
	filter := append(scopeFilter(scope), bson.E{Key: "files", Value: bson.D{{Key: "$in", Value: ids}}})
	// A secondary may lag, and a missing Submission would look like a file nobody uses.
	coll, err := s.submissions().Clone(options.Collection().SetReadPreference(readpref.Primary()))
	if err != nil {
		return nil, err
	}
	err = streamDocs(ctx, coll, filter, options.Find().SetProjection(bson.D{{Key: "files", Value: 1}}), func(doc domainSubmissionDoc) {
		for _, id := range doc.Files {
			if _, ok := want[id]; ok {
				out[id] = true
			}
		}
	})
	return out, err
}

func (s *MongoDomainStore) DeleteExceptStream(ctx context.Context, org, keepStream string) error {
	org = strings.TrimSpace(org)
	keepStream = strings.TrimSpace(keepStream)
	if org == "" || keepStream == "" {
		return fmt.Errorf("org: DeleteExceptStream requires org and keepStream")
	}
	filter := bson.D{{Key: "org", Value: org}, {Key: "stream", Value: bson.D{{Key: "$ne", Value: keepStream}}}}
	return s.deleteMatching(ctx, "delete except stream", filter)
}

func (s *MongoDomainStore) DeleteStream(ctx context.Context, scope Scope) error {
	scope, err := scope.Normalize()
	if err != nil {
		return err
	}
	filter := bson.D{{Key: "org", Value: scope.Org}, {Key: "stream", Value: scope.Stream}}
	return s.deleteMatching(ctx, "delete stream", filter)
}

func (s *MongoDomainStore) deleteMatching(ctx context.Context, op string, filter bson.D) error {
	if err := s.ensureIndexes(ctx); err != nil {
		return err
	}
	sess, err := s.db.Client().StartSession()
	if err != nil {
		return domainTxnError(op, err)
	}
	defer sess.EndSession(ctx)
	_, err = sess.WithTransaction(ctx, func(sc mongo.SessionContext) (any, error) {
		for _, coll := range []*mongo.Collection{s.heads(), s.entities(), s.submissions(), s.jobInstances(), s.counters()} {
			if _, err := coll.DeleteMany(sc, filter); err != nil {
				return nil, err
			}
		}
		return nil, nil
	}, domainTxnOptions())
	if err != nil {
		return domainTxnError(op, err)
	}
	return nil
}

// domainTxnError names the replica-set requirement: a standalone mongod rejects
// transactions with an error that does not say what to change.
func domainTxnError(op string, err error) error {
	var ce mongo.CommandError
	if errors.As(err, &ce) && ce.Code == 20 && strings.Contains(ce.Message, "replica set") {
		return fmt.Errorf("org mongo domain %s: Domain storage needs Mongo running as a replica set (one node is enough): %w", op, err)
	}
	return fmt.Errorf("org mongo domain %s: %w", op, err)
}
