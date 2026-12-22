package org

import (
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

// Kinds, ids and entitiesTouched are stored verbatim as field values. Only the
// top-level fact keys of entities and Submissions are map keys (weigh facts are
// keyed by pallet id), so they keep the progress-key `.`→`_` rewrite.
//
// Every record doc carries its closing stamp (ADR-0020): instance names the Org
// stream instance that owns it, closedAt is set once it closed. A carried entity
// has instance without closedAt. Open reads match `closedAt: null`, which also
// matches a missing field; BSON dates keep milliseconds.

type domainHeadDoc struct {
	ID       string `bson:"_id"`
	Org      string `bson:"org"`
	Stream   string `bson:"stream"`
	Revision int64  `bson:"revision"`
}

type domainEntityDoc struct {
	Org    string         `bson:"org"`
	Stream string         `bson:"stream"`
	Kind   string         `bson:"kind"`
	ID     string         `bson:"id"`
	Facts  map[string]any `bson:"facts"`
	// BSON dates keep milliseconds; Domain times are finer. Millisecond order is
	// what creation-day range queries need.
	CreatedAt time.Time `bson:"createdAt,omitempty"`
	Instance  string    `bson:"instance,omitempty"`
	ClosedAt  time.Time `bson:"closedAt,omitempty"`
	// Refs are the record's declared references (ADR-0022); a patch always sets
	// them as an array, never null.
	Refs []string `bson:"refs,omitempty"`
}

type domainSubmissionDoc struct {
	Org             string         `bson:"org"`
	Stream          string         `bson:"stream"`
	Rev             int64          `bson:"rev"`
	I               int            `bson:"i"`
	JobID           string         `bson:"jobId"`
	TaskID          string         `bson:"taskId"`
	JobInstanceID   string         `bson:"jobInstanceId,omitempty"`
	Timestamp       string         `bson:"timestamp"`
	UserID          string         `bson:"userId"`
	UserName        string         `bson:"userName,omitempty"`
	Role            string         `bson:"role"`
	ConfigVersion   string         `bson:"configVersion"`
	Facts           map[string]any `bson:"facts"`
	EntitiesTouched []EntityTouch  `bson:"entitiesTouched"`
	Files           []string       `bson:"files,omitempty"`
	Instance        string         `bson:"instance,omitempty"`
	ClosedAt        time.Time      `bson:"closedAt,omitempty"`
}

// domainCounterDoc is one counter (ADR-0021). Kind and bucket are field
// values, never map keys, so buckets may hold `.` and `/`.
type domainCounterDoc struct {
	Org    string `bson:"org"`
	Stream string `bson:"stream"`
	Kind   string `bson:"kind"`
	Bucket string `bson:"bucket"`
	N      int64  `bson:"n"`
}

type domainJobInstanceDoc struct {
	Org    string `bson:"org"`
	Stream string `bson:"stream"`
	Rev    int64  `bson:"rev"`
	I      int    `bson:"i"`
	JobID  string `bson:"jobId"`
	ID     string `bson:"id"`
	Label  string `bson:"label"`
	// Instance and ClosedAt are the closing stamp, as on the other records.
	Instance string    `bson:"instance,omitempty"`
	ClosedAt time.Time `bson:"closedAt,omitempty"`
	// Outcome is on the anchor's record of an instance ended early, and on no other.
	Outcome *outcomeDoc `bson:"outcome,omitempty"`
}

type outcomeDoc struct {
	Key      string `bson:"key"`
	Reason   string `bson:"reason"`
	UserName string `bson:"userName,omitempty"`
}

func outcomeDocOf(o Outcome) *outcomeDoc {
	if o.isZero() {
		return nil
	}
	doc := outcomeDoc(o)
	return &doc
}

func entityDoc(scope Scope, e entityWrite) domainEntityDoc {
	return domainEntityDoc{
		Org: scope.Org, Stream: scope.Stream,
		Kind: e.Kind, ID: e.ID,
		Facts:     encodeStringKeyedMap(e.Facts),
		CreatedAt: e.Meta.CreatedAt,
		Instance:  e.Meta.Closing.Instance,
		ClosedAt:  e.Meta.Closing.At,
		Refs:      e.Meta.Refs,
	}
}

func submissionDocs(scope Scope, rev int64, subs []Submission, closings map[jobKey]Closing) []domainSubmissionDoc {
	out := make([]domainSubmissionDoc, len(subs))
	for i, s := range subs {
		closing := closings[jobKey{s.JobID, s.JobInstanceID}]
		out[i] = domainSubmissionDoc{
			Org: scope.Org, Stream: scope.Stream, Rev: rev, I: i,
			JobID:           s.JobID,
			TaskID:          s.TaskID,
			JobInstanceID:   s.JobInstanceID,
			Timestamp:       s.Timestamp,
			UserID:          s.UserID,
			UserName:        s.UserName,
			Role:            s.Role,
			ConfigVersion:   s.ConfigVersion,
			Facts:           encodeStringKeyedMap(s.Facts),
			EntitiesTouched: append([]EntityTouch(nil), s.EntitiesTouched...),
			Files:           s.Files,
			Instance:        closing.Instance,
			ClosedAt:        closing.At,
		}
	}
	return out
}

func jobInstanceDocs(scope Scope, rev int64, insts []JobInstance) []domainJobInstanceDoc {
	out := make([]domainJobInstanceDoc, len(insts))
	for i, inst := range insts {
		out[i] = domainJobInstanceDoc{
			Org: scope.Org, Stream: scope.Stream, Rev: rev, I: i,
			JobID: inst.JobID, ID: inst.ID, Label: inst.Label,
			Instance: inst.Closing.Instance, ClosedAt: inst.Closing.At, Outcome: outcomeDocOf(inst.Outcome),
		}
	}
	return out
}

func counterDocs(scope Scope, counters []counterWrite) []domainCounterDoc {
	out := make([]domainCounterDoc, len(counters))
	for i, c := range counters {
		out[i] = domainCounterDoc{Org: scope.Org, Stream: scope.Stream, Kind: c.Kind, Bucket: c.Bucket, N: c.N}
	}
	return out
}

// domainRecords is every record a write inserts. Patches and closings of
// existing records are separate: they update a record in place. So are counters,
// except in a whole Put, which inserts them.
type domainRecords struct {
	Entities     []domainEntityDoc
	Submissions  []domainSubmissionDoc
	JobInstances []domainJobInstanceDoc
	Counters     []domainCounterDoc
}

func newDomainRecords(scope Scope, rev int64, w domainWrite) domainRecords {
	var recs domainRecords
	for _, e := range w.Entities {
		if e.Minted {
			recs.Entities = append(recs.Entities, entityDoc(scope, e))
		}
	}
	recs.Submissions = submissionDocs(scope, rev, w.Submissions, w.submissionClosings())
	recs.JobInstances = jobInstanceDocs(scope, rev, w.JobInstances)
	recs.Counters = counterDocs(scope, w.Counters)
	return recs
}

// wholeDomainWrite is the write that stores d from nothing: every entity minted.
func wholeDomainWrite(d Domain) domainWrite {
	w := domainWrite{Submissions: d.Submissions, JobInstances: d.JobInstances}
	for kind, buckets := range d.Counters {
		for bucket, n := range buckets {
			w.Counters = append(w.Counters, counterWrite{Kind: kind, Bucket: bucket, N: n})
		}
	}
	for kind, m := range d.Entities {
		for id, facts := range m {
			w.Entities = append(w.Entities, entityWrite{
				Kind: kind, ID: id, Minted: true, Facts: facts,
				Meta: d.EntityMeta[kind][id],
			})
		}
	}
	return w
}

// domainAssembler rebuilds a Domain from records, so a reader can stream them
// without holding a second copy.
type domainAssembler struct{ domain Domain }

func newDomainAssembler() *domainAssembler {
	return &domainAssembler{domain: EmptyDomain()}
}

func (a *domainAssembler) addEntity(doc domainEntityDoc) {
	m := a.domain.Entities[doc.Kind]
	if m == nil {
		m = EntityMap{}
		a.domain.Entities[doc.Kind] = m
	}
	m[doc.ID] = decodeStringKeyedMap(doc.Facts)
	setEntityMeta(&a.domain, doc.Kind, doc.ID, EntityMeta{
		CreatedAt: doc.CreatedAt.UTC(),
		Closing:   Closing{Instance: doc.Instance, At: doc.ClosedAt.UTC()},
		Refs:      nilIfEmpty(doc.Refs),
	})
}

func nilIfEmpty(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	return in
}

func (a *domainAssembler) addSubmission(doc domainSubmissionDoc) {
	a.domain.Submissions = append(a.domain.Submissions, Submission{
		JobID:           doc.JobID,
		TaskID:          doc.TaskID,
		JobInstanceID:   doc.JobInstanceID,
		Timestamp:       doc.Timestamp,
		UserID:          doc.UserID,
		UserName:        doc.UserName,
		Role:            doc.Role,
		ConfigVersion:   doc.ConfigVersion,
		Facts:           decodeStringKeyedMap(doc.Facts),
		EntitiesTouched: doc.EntitiesTouched,
		Files:           nilIfEmpty(doc.Files),
	})
}

func (a *domainAssembler) addCounter(doc domainCounterDoc) {
	setCounter(&a.domain, doc.Kind, doc.Bucket, doc.N)
}

func (a *domainAssembler) addJobInstance(doc domainJobInstanceDoc) {
	inst := JobInstance{
		JobID: doc.JobID, ID: doc.ID, Label: doc.Label,
		Closing: Closing{Instance: doc.Instance, At: doc.ClosedAt.UTC()},
	}
	if doc.Outcome != nil {
		inst.Outcome = Outcome(*doc.Outcome)
	}
	a.domain.JobInstances = append(a.domain.JobInstances, inst)
}

func encodeStringKeyedMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[encodeMongoKey(k)] = v
	}
	return out
}

func decodeStringKeyedMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[decodeMongoKey(k)] = plainBSON(v)
	}
	return out
}

// plainBSON turns the driver's named container types back into []any and
// map[string]any, so executors type-switch on one shape whether a Domain came
// from memory or from Mongo.
func plainBSON(v any) any {
	switch x := v.(type) {
	case bson.A:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = plainBSON(item)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = plainBSON(item)
		}
		return out
	case bson.M:
		return plainBSONMap(x)
	case map[string]any:
		return plainBSONMap(x)
	case bson.D:
		out := make(map[string]any, len(x))
		for _, e := range x {
			out[e.Key] = plainBSON(e.Value)
		}
		return out
	}
	return v
}

func plainBSONMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = plainBSON(v)
	}
	return out
}

// encodeMongoKey: Mongo reads a dot in a field name as a path.
func encodeMongoKey(key string) string {
	return strings.ReplaceAll(key, ".", "_")
}

func decodeMongoKey(key string) string {
	return strings.ReplaceAll(key, "_", ".")
}
