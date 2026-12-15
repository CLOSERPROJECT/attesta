package org

import (
	"strings"
	"time"
)

// Kinds, ids and entitiesTouched are stored verbatim as field values. Only the
// top-level fact keys of entities and Submissions are map keys (weigh facts are
// keyed by pallet id), so they keep the progress-key `.`→`_` rewrite.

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
	Facts           map[string]any `bson:"facts"`
	EntitiesTouched []EntityTouch  `bson:"entitiesTouched"`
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
}

func entityDoc(scope Scope, e entityWrite) domainEntityDoc {
	return domainEntityDoc{
		Org: scope.Org, Stream: scope.Stream,
		Kind: e.Kind, ID: e.ID,
		Facts:     encodeStringKeyedMap(e.Facts),
		CreatedAt: e.Meta.CreatedAt,
	}
}

func submissionDocs(scope Scope, rev int64, subs []Submission) []domainSubmissionDoc {
	out := make([]domainSubmissionDoc, len(subs))
	for i, s := range subs {
		out[i] = domainSubmissionDoc{
			Org: scope.Org, Stream: scope.Stream, Rev: rev, I: i,
			JobID:           s.JobID,
			TaskID:          s.TaskID,
			JobInstanceID:   s.JobInstanceID,
			Timestamp:       s.Timestamp,
			UserID:          s.UserID,
			UserName:        s.UserName,
			Facts:           encodeStringKeyedMap(s.Facts),
			EntitiesTouched: append([]EntityTouch(nil), s.EntitiesTouched...),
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

// domainRecords is every record a write inserts. Patches are separate: they
// update an existing entity record in place. So are counters, except in a whole
// Put, which inserts them.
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
	recs.Submissions = submissionDocs(scope, rev, w.Submissions)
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
	if !doc.CreatedAt.IsZero() {
		stampEntity(&a.domain, doc.Kind, doc.ID, doc.CreatedAt.UTC())
	}
}

func (a *domainAssembler) addSubmission(doc domainSubmissionDoc) {
	a.domain.Submissions = append(a.domain.Submissions, Submission{
		JobID:           doc.JobID,
		TaskID:          doc.TaskID,
		JobInstanceID:   doc.JobInstanceID,
		Timestamp:       doc.Timestamp,
		UserID:          doc.UserID,
		UserName:        doc.UserName,
		Facts:           decodeStringKeyedMap(doc.Facts),
		EntitiesTouched: doc.EntitiesTouched,
	})
}

func (a *domainAssembler) addCounter(doc domainCounterDoc) {
	setCounter(&a.domain, doc.Kind, doc.Bucket, doc.N)
}

func (a *domainAssembler) addJobInstance(doc domainJobInstanceDoc) {
	a.domain.JobInstances = append(a.domain.JobInstances, JobInstance{JobID: doc.JobID, ID: doc.ID, Label: doc.Label})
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
		out[decodeMongoKey(k)] = v
	}
	return out
}

// encodeMongoKey mirrors Process progress key encoding for Mongo field names.
func encodeMongoKey(key string) string {
	return strings.ReplaceAll(key, ".", "_")
}

func decodeMongoKey(key string) string {
	return strings.ReplaceAll(key, "_", ".")
}
