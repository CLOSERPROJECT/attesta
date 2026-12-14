package org

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readconcern"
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
// conflict on the head is the concurrency check. Needs Mongo as a replica set.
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
	byRev := unique(bson.D{{Key: "org", Value: 1}, {Key: "stream", Value: 1}, {Key: "rev", Value: 1}, {Key: "i", Value: 1}})
	for coll, models := range map[*mongo.Collection][]mongo.IndexModel{
		s.entities():    {unique(bson.D{{Key: "org", Value: 1}, {Key: "stream", Value: 1}, {Key: "kind", Value: 1}, {Key: "id", Value: 1}})},
		s.submissions(): {byRev},
		s.counters():    {unique(bson.D{{Key: "org", Value: 1}, {Key: "stream", Value: 1}, {Key: "kind", Value: 1}, {Key: "bucket", Value: 1}})},
		s.jobInstances(): {
			byRev,
			unique(bson.D{{Key: "org", Value: 1}, {Key: "stream", Value: 1}, {Key: "jobId", Value: 1}, {Key: "id", Value: 1}}),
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

// readDomain assembles the stream's Domain. Call it inside a snapshot
// transaction so the reads see one revision.
func (s *MongoDomainStore) readDomain(sc context.Context, scope Scope) (Domain, int64, bool, error) {
	var head domainHeadDoc
	err := s.heads().FindOne(sc, bson.D{{Key: "_id", Value: scopeKey(scope)}}).Decode(&head)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return EmptyDomain(), 0, false, nil
	}
	if err != nil {
		return Domain{}, 0, false, err
	}

	asm := newDomainAssembler()
	filter := scopeFilter(scope)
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
	if err := streamDocs(sc, s.counters(), filter, nil, asm.addCounter); err != nil {
		return Domain{}, 0, false, err
	}
	return asm.domain, head.Revision, true, nil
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
	scope, err := scope.Normalize()
	if err != nil {
		return EmptyDomain(), ErrNotFound
	}
	if err := s.ensureIndexes(ctx); err != nil {
		return EmptyDomain(), err
	}
	sess, err := s.db.Client().StartSession()
	if err != nil {
		return EmptyDomain(), domainTxnError("get", err)
	}
	defer sess.EndSession(ctx)
	out, err := sess.WithTransaction(ctx, func(sc mongo.SessionContext) (any, error) {
		domain, _, found, err := s.readDomain(sc, scope)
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
		return EmptyDomain(), domainTxnError("get", err)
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
func (s *MongoDomainStore) Update(ctx context.Context, scope Scope, fn func(Domain) (Domain, error)) (Domain, int64, error) {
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
		next, revision, err := s.updateOnce(ctx, sess, scope, fn)
		if errors.Is(err, errDomainRetry) {
			// Without jitter, writers that lose together retry together and lose again.
			time.Sleep(rand.N(10 * time.Millisecond))
			continue
		}
		return next, revision, err
	}
	return Domain{}, 0, ErrDomainConflict
}

func (s *MongoDomainStore) updateOnce(ctx context.Context, sess mongo.Session, scope Scope, fn func(Domain) (Domain, error)) (Domain, int64, error) {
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

	current, revision, found, err := s.readDomain(sc, scope)
	if err != nil {
		return Domain{}, 0, domainWriteError(err)
	}
	next, err := fn(current)
	if err != nil {
		return Domain{}, 0, err
	}
	write, err := deriveDomainWrite(current, next)
	if err != nil {
		return Domain{}, 0, err
	}

	if err := s.advanceHead(sc, scope, revision, found); err != nil {
		return Domain{}, 0, domainWriteError(err)
	}
	if err := s.writeRecords(sc, scope, revision+1, write); err != nil {
		return Domain{}, 0, domainWriteError(err)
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
	if err := s.insertRecords(sc, domainRecords{Entities: recs.Entities}); err != nil {
		return err
	}
	var patches []mongo.WriteModel
	for _, e := range write.Entities {
		if e.Minted {
			continue
		}
		patches = append(patches, mongo.NewUpdateOneModel().
			SetFilter(bson.D{{Key: "org", Value: scope.Org}, {Key: "stream", Value: scope.Stream}, {Key: "kind", Value: e.Kind}, {Key: "id", Value: e.ID}}).
			SetUpdate(bson.D{{Key: "$set", Value: bson.D{{Key: "facts", Value: encodeStringKeyedMap(e.Facts)}}}}))
	}
	if len(patches) > 0 {
		res, err := s.entities().BulkWrite(sc, patches)
		if err != nil {
			return err
		}
		if res.MatchedCount != int64(len(patches)) {
			return fmt.Errorf("org mongo domain update: patched %d of %d entity records", res.MatchedCount, len(patches))
		}
	}
	if err := s.upsertCounters(sc, recs.Counters); err != nil {
		return err
	}
	return s.insertRecords(sc, domainRecords{Submissions: recs.Submissions, JobInstances: recs.JobInstances})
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
	if errors.Is(err, errDomainRetry) || mongo.IsDuplicateKeyError(err) {
		return errDomainRetry
	}
	var se mongo.ServerError
	if errors.As(err, &se) && (se.HasErrorLabel("TransientTransactionError") || se.HasErrorCode(codeWriteConflict)) {
		return errDomainRetry
	}
	return domainTxnError("update", err)
}

func (s *MongoDomainStore) DeleteExceptStream(ctx context.Context, org, keepStream string) error {
	org = strings.TrimSpace(org)
	keepStream = strings.TrimSpace(keepStream)
	if org == "" || keepStream == "" {
		return fmt.Errorf("org: DeleteExceptStream requires org and keepStream")
	}
	if err := s.ensureIndexes(ctx); err != nil {
		return err
	}
	sess, err := s.db.Client().StartSession()
	if err != nil {
		return domainTxnError("delete except stream", err)
	}
	defer sess.EndSession(ctx)
	filter := bson.D{{Key: "org", Value: org}, {Key: "stream", Value: bson.D{{Key: "$ne", Value: keepStream}}}}
	_, err = sess.WithTransaction(ctx, func(sc mongo.SessionContext) (any, error) {
		for _, coll := range []*mongo.Collection{s.heads(), s.entities(), s.submissions(), s.jobInstances(), s.counters()} {
			if _, err := coll.DeleteMany(sc, filter); err != nil {
				return nil, err
			}
		}
		return nil, nil
	}, domainTxnOptions())
	if err != nil {
		return domainTxnError("delete except stream", err)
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
