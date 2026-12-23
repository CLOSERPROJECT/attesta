package org

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

const collectionOrgDPPs = "org_dpps"

var _ DPPStore = (*MongoDPPStore)(nil)

// MongoDPPStore persists DPPs in MongoDB (one doc per org+stream+subject).
type MongoDPPStore struct {
	db *mongo.Database
}

func NewMongoDPPStore(db *mongo.Database) *MongoDPPStore {
	return &MongoDPPStore{db: db}
}

type mongoDPPDoc struct {
	ID            string          `bson:"_id"`
	Org           string          `bson:"org"`
	Stream        string          `bson:"stream"`
	SubjectID     string          `bson:"subjectId"`
	GTIN          string          `bson:"gtin"`
	Lot           string          `bson:"lot"`
	Serial        string          `bson:"serial"`
	ProductName   string          `bson:"productName,omitempty"`
	Description   string          `bson:"description,omitempty"`
	Snapshot      map[string]any  `bson:"snapshot"`
	Title         string          `bson:"title,omitempty"`
	Facts         []PassportFact  `bson:"facts,omitempty"`
	Files         []PassportFile  `bson:"files,omitempty"`
	UNTP          *DPPUNTPConfig  `bson:"untp,omitempty"`
	ConfigVersion string          `bson:"configVersion,omitempty"`
	IssuedAt      string          `bson:"issuedAt"`
	DigitalLink   string          `bson:"digitalLink"`
	Kind          string          `bson:"kind,omitempty"`
	Inputs        []PassportInput `bson:"inputs,omitempty"`
	Signed        string          `bson:"signed,omitempty"`
}

func (s *MongoDPPStore) coll() *mongo.Collection {
	return s.db.Collection(collectionOrgDPPs)
}

func (s *MongoDPPStore) Get(ctx context.Context, scope Scope, subjectID string) (DPPRecord, error) {
	key, err := passportStoreKey(scope, subjectID)
	if err != nil {
		return DPPRecord{}, ErrNotFound
	}
	var doc mongoDPPDoc
	err = s.coll().FindOne(ctx, bson.M{"_id": key}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return DPPRecord{}, ErrNotFound
	}
	if err != nil {
		return DPPRecord{}, fmt.Errorf("org mongo passport get: %w", err)
	}
	return dppFromMongoDoc(doc), nil
}

func (s *MongoDPPStore) GetByIdentity(ctx context.Context, gtin, lot, serial string) (DPPRecord, error) {
	gtin = strings.TrimSpace(gtin)
	lot = strings.TrimSpace(lot)
	serial = strings.TrimSpace(serial)
	if gtin == "" || lot == "" || serial == "" {
		return DPPRecord{}, ErrNotFound
	}
	var doc mongoDPPDoc
	err := s.coll().FindOne(ctx, bson.M{"gtin": gtin, "lot": lot, "serial": serial}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return DPPRecord{}, ErrNotFound
	}
	if err != nil {
		return DPPRecord{}, fmt.Errorf("org mongo passport get by identity: %w", err)
	}
	return dppFromMongoDoc(doc), nil
}

func (s *MongoDPPStore) Create(ctx context.Context, record DPPRecord) error {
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
	if gtin != "" && lot != "" && serial != "" {
		if _, err := s.GetByIdentity(ctx, gtin, lot, serial); err == nil {
			return ErrDPPExists
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	doc := mongoDPPDoc{
		ID:            key,
		Org:           scope.Org,
		Stream:        scope.Stream,
		SubjectID:     strings.TrimSpace(record.SubjectID),
		GTIN:          record.GTIN,
		Lot:           record.Lot,
		Serial:        record.Serial,
		ProductName:   record.ProductName,
		Description:   record.Description,
		Snapshot:      cloneAnyMap(record.Snapshot),
		Title:         record.Title,
		Facts:         slices.Clone(record.Facts),
		Files:         slices.Clone(record.Files),
		UNTP:          record.UNTP,
		ConfigVersion: record.ConfigVersion,
		IssuedAt:      record.IssuedAt,
		DigitalLink:   record.DigitalLink,
		Kind:          record.Kind,
		Inputs:        slices.Clone(record.Inputs),
		Signed:        record.Signed,
	}
	if doc.Snapshot == nil {
		doc.Snapshot = map[string]any{}
	}
	_, err = s.coll().InsertOne(ctx, doc)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return ErrDPPExists
		}
		return fmt.Errorf("org mongo passport create: %w", err)
	}
	return nil
}

func (s *MongoDPPStore) DeleteByScope(ctx context.Context, scope Scope) error {
	scope, err := scope.Normalize()
	if err != nil {
		return err
	}
	if _, err := s.coll().DeleteMany(ctx, bson.M{"org": scope.Org, "stream": scope.Stream}); err != nil {
		return fmt.Errorf("org mongo passport delete by scope: %w", err)
	}
	return nil
}

// EnsureIndexes is idempotent. The identity index is partial so a Passport without a
// full identity, which no Commit creates, cannot collide on empty strings.
func (s *MongoDPPStore) EnsureIndexes(ctx context.Context) error {
	nonEmpty := bson.M{"$gt": ""}
	_, err := s.coll().Indexes().CreateMany(ctx, []mongo.IndexModel{
		{
			Keys: bson.D{{Key: "gtin", Value: 1}, {Key: "lot", Value: 1}, {Key: "serial", Value: 1}},
			Options: options.Index().SetUnique(true).
				SetPartialFilterExpression(bson.M{"gtin": nonEmpty, "lot": nonEmpty, "serial": nonEmpty}),
		},
		{Keys: bson.D{
			{Key: "org", Value: 1}, {Key: "stream", Value: 1}, {Key: "kind", Value: 1},
			{Key: "issuedAt", Value: -1}, {Key: "_id", Value: -1},
		}},
		{Keys: bson.D{
			{Key: "inputs.org", Value: 1}, {Key: "inputs.stream", Value: 1}, {Key: "inputs.subjectId", Value: 1},
		}},
	})
	if err != nil {
		return fmt.Errorf("org mongo passport indexes: %w", err)
	}
	return nil
}

func (s *MongoDPPStore) List(ctx context.Context, q PassportQuery) (PassportPage, error) {
	q, cur, err := normalizePassportQuery(q)
	if err != nil {
		return PassportPage{}, err
	}
	sources := make(bson.A, 0, len(q.Sources))
	for _, src := range q.Sources {
		f := bson.M{"org": src.Org, "stream": src.Stream}
		if src.Kind != "" {
			f["kind"] = src.Kind
		}
		sources = append(sources, f)
	}
	and := bson.A{bson.M{"$or": sources}}
	if q.Search != "" {
		prefix := bson.M{"$regex": "^" + regexp.QuoteMeta(q.Search), "$options": "i"}
		and = append(and, bson.M{"$or": bson.A{
			bson.M{"lot": prefix}, bson.M{"serial": prefix}, bson.M{"subjectId": prefix},
		}})
	}
	if q.Cursor != "" {
		and = append(and, bson.M{"$or": bson.A{
			bson.M{"issuedAt": bson.M{"$lt": cur.issuedAt}},
			bson.M{"issuedAt": cur.issuedAt, "_id": bson.M{"$lt": cur.id}},
		}})
	}
	opts := options.Find().
		SetSort(bson.D{{Key: "issuedAt", Value: -1}, {Key: "_id", Value: -1}}).
		SetLimit(int64(q.Limit + 1))
	c, err := s.coll().Find(ctx, bson.M{"$and": and}, opts)
	if err != nil {
		return PassportPage{}, fmt.Errorf("org mongo passport list: %w", err)
	}
	var docs []mongoDPPDoc
	if err := c.All(ctx, &docs); err != nil {
		return PassportPage{}, fmt.Errorf("org mongo passport list: %w", err)
	}
	page := PassportPage{}
	if len(docs) > q.Limit {
		docs = docs[:q.Limit]
		last := docs[len(docs)-1]
		page.Next = passportCursor{issuedAt: last.IssuedAt, id: last.ID}.encode()
	}
	for _, d := range docs {
		page.Items = append(page.Items, dppFromMongoDoc(d))
	}
	return page, nil
}

func consumersFilter(key PassportKey) bson.M {
	return bson.M{"inputs": bson.M{"$elemMatch": bson.M{
		"org": key.Org, "stream": key.Stream, "subjectId": key.SubjectID,
	}}}
}

func (s *MongoDPPStore) CountConsumers(ctx context.Context, key PassportKey) (int, error) {
	n, err := s.coll().CountDocuments(ctx, consumersFilter(key))
	if err != nil {
		return 0, fmt.Errorf("org mongo passport consumer count: %w", err)
	}
	return int(n), nil
}

func (s *MongoDPPStore) ListConsumers(ctx context.Context, key PassportKey) ([]DPPRecord, error) {
	opts := options.Find().
		SetSort(bson.D{{Key: "issuedAt", Value: -1}, {Key: "_id", Value: -1}}).
		SetLimit(maxPassportConsumers)
	c, err := s.coll().Find(ctx, consumersFilter(key), opts)
	if err != nil {
		return nil, fmt.Errorf("org mongo passport consumers: %w", err)
	}
	var docs []mongoDPPDoc
	if err := c.All(ctx, &docs); err != nil {
		return nil, fmt.Errorf("org mongo passport consumers: %w", err)
	}
	out := make([]DPPRecord, 0, len(docs))
	for _, d := range docs {
		out = append(out, dppFromMongoDoc(d))
	}
	return out, nil
}

func dppFromMongoDoc(doc mongoDPPDoc) DPPRecord {
	return DPPRecord{
		Org:           doc.Org,
		Stream:        doc.Stream,
		SubjectID:     doc.SubjectID,
		GTIN:          doc.GTIN,
		Lot:           doc.Lot,
		Serial:        doc.Serial,
		ProductName:   doc.ProductName,
		Description:   doc.Description,
		Snapshot:      cloneAnyMap(doc.Snapshot),
		Title:         doc.Title,
		Facts:         slices.Clone(doc.Facts),
		Files:         slices.Clone(doc.Files),
		UNTP:          doc.UNTP,
		ConfigVersion: doc.ConfigVersion,
		IssuedAt:      doc.IssuedAt,
		DigitalLink:   doc.DigitalLink,
		Kind:          doc.Kind,
		Inputs:        slices.Clone(doc.Inputs),
		Signed:        doc.Signed,
	}
}
