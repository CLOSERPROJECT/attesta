package affiliation

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/CLOSERPROJECT/attesta/server/internal/mongoport"
)

const (
	collectionJoinRequests                 = "join_requests"
	collectionOrganizationCreationRequests = "organization_creation_requests"
)

const (
	statusPending  = "pending"
	statusApproved = "approved"
	statusRejected = "rejected"
)

// JoinRequest has Status "pending", "approved" or "rejected"; the Decided fields and
// RejectReason are empty while it is pending.
type JoinRequest struct {
	ID              primitive.ObjectID `bson:"_id,omitempty"`
	RequesterUserID string             `bson:"requesterUserId"`
	RequesterEmail  string             `bson:"requesterEmail"`
	OrgSlug         string             `bson:"orgSlug"`
	RoleSlugs       []string           `bson:"roleSlugs,omitempty"`
	Status          string             `bson:"status"`
	RejectReason    string             `bson:"rejectReason,omitempty"`
	DecidedByUserID string             `bson:"decidedByUserId,omitempty"`
	CreatedAt       time.Time          `bson:"createdAt"`
	UpdatedAt       time.Time          `bson:"updatedAt"`
	DecidedAt       time.Time          `bson:"decidedAt,omitempty"`
}

// OrganizationCreationRequest goes through the same states as a JoinRequest.
type OrganizationCreationRequest struct {
	ID              primitive.ObjectID `bson:"_id,omitempty"`
	RequesterUserID string             `bson:"requesterUserId"`
	RequesterEmail  string             `bson:"requesterEmail"`
	ProposedName    string             `bson:"proposedName"`
	ProposedSlug    string             `bson:"proposedSlug"`
	Status          string             `bson:"status"`
	RejectReason    string             `bson:"rejectReason,omitempty"`
	DecidedByUserID string             `bson:"decidedByUserId,omitempty"`
	CreatedAt       time.Time          `bson:"createdAt"`
	UpdatedAt       time.Time          `bson:"updatedAt"`
	DecidedAt       time.Time          `bson:"decidedAt,omitempty"`
}

// Store keeps both kinds of request. Load, Update and Delete answer
// mongo.ErrNoDocuments for a request that is not there; Find answers nil. Insert fills
// in what is missing: the ID, the times and the pending status. Lists start with the
// newest.
type Store interface {
	InsertJoinRequest(ctx context.Context, req JoinRequest) (JoinRequest, error)
	LoadJoinRequestByID(ctx context.Context, id primitive.ObjectID) (*JoinRequest, error)
	UpdateJoinRequest(ctx context.Context, req JoinRequest) (JoinRequest, error)
	DeleteJoinRequest(ctx context.Context, id primitive.ObjectID) error
	FindPendingJoinRequestByUser(ctx context.Context, userID string) (*JoinRequest, error)
	ListPendingJoinRequestsByOrg(ctx context.Context, orgSlug string) ([]JoinRequest, error)

	InsertOrganizationCreationRequest(ctx context.Context, req OrganizationCreationRequest) (OrganizationCreationRequest, error)
	LoadOrganizationCreationRequestByID(ctx context.Context, id primitive.ObjectID) (*OrganizationCreationRequest, error)
	UpdateOrganizationCreationRequest(ctx context.Context, req OrganizationCreationRequest) (OrganizationCreationRequest, error)
	DeleteOrganizationCreationRequest(ctx context.Context, id primitive.ObjectID) error
	FindPendingOrganizationCreationRequestByUser(ctx context.Context, userID string) (*OrganizationCreationRequest, error)
	ListPendingOrganizationCreationRequests(ctx context.Context) ([]OrganizationCreationRequest, error)
}

type memoryStore struct {
	mu                           sync.RWMutex
	joinRequests                 map[primitive.ObjectID]JoinRequest
	organizationCreationRequests map[primitive.ObjectID]OrganizationCreationRequest
}

func NewMemoryStore() Store {
	return &memoryStore{
		joinRequests:                 map[primitive.ObjectID]JoinRequest{},
		organizationCreationRequests: map[primitive.ObjectID]OrganizationCreationRequest{},
	}
}

type mongoStore struct {
	db mongoport.Database
}

func NewMongoStore(db *mongo.Database) Store {
	return &mongoStore{db: mongoport.New(db)}
}

func cloneJoinRequest(req JoinRequest) JoinRequest {
	cloned := req
	if req.RoleSlugs != nil {
		cloned.RoleSlugs = append([]string(nil), req.RoleSlugs...)
	}
	return cloned
}

func prepareJoinRequestForInsert(req JoinRequest, now time.Time) JoinRequest {
	if req.ID.IsZero() {
		req.ID = primitive.NewObjectID()
	}
	if req.CreatedAt.IsZero() {
		req.CreatedAt = now
	}
	if req.UpdatedAt.IsZero() {
		req.UpdatedAt = req.CreatedAt
	}
	if req.Status == "" {
		req.Status = statusPending
	}
	if req.RoleSlugs != nil {
		req.RoleSlugs = append([]string(nil), req.RoleSlugs...)
	}
	return req
}

func prepareOrganizationCreationRequestForInsert(req OrganizationCreationRequest, now time.Time) OrganizationCreationRequest {
	if req.ID.IsZero() {
		req.ID = primitive.NewObjectID()
	}
	if req.CreatedAt.IsZero() {
		req.CreatedAt = now
	}
	if req.UpdatedAt.IsZero() {
		req.UpdatedAt = req.CreatedAt
	}
	if req.Status == "" {
		req.Status = statusPending
	}
	return req
}

func (s *memoryStore) InsertJoinRequest(_ context.Context, req JoinRequest) (JoinRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	req = prepareJoinRequestForInsert(req, time.Now().UTC())
	s.joinRequests[req.ID] = cloneJoinRequest(req)
	return cloneJoinRequest(req), nil
}

func (s *memoryStore) LoadJoinRequestByID(_ context.Context, id primitive.ObjectID) (*JoinRequest, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	req, ok := s.joinRequests[id]
	if !ok {
		return nil, mongo.ErrNoDocuments
	}
	cloned := cloneJoinRequest(req)
	return &cloned, nil
}

func (s *memoryStore) UpdateJoinRequest(_ context.Context, req JoinRequest) (JoinRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if req.ID.IsZero() {
		return JoinRequest{}, mongo.ErrNoDocuments
	}
	if _, ok := s.joinRequests[req.ID]; !ok {
		return JoinRequest{}, mongo.ErrNoDocuments
	}
	if req.UpdatedAt.IsZero() {
		req.UpdatedAt = time.Now().UTC()
	}
	s.joinRequests[req.ID] = cloneJoinRequest(req)
	return cloneJoinRequest(req), nil
}

func (s *memoryStore) DeleteJoinRequest(_ context.Context, id primitive.ObjectID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id.IsZero() {
		return mongo.ErrNoDocuments
	}
	if _, ok := s.joinRequests[id]; !ok {
		return mongo.ErrNoDocuments
	}
	delete(s.joinRequests, id)
	return nil
}

func (s *memoryStore) ListPendingJoinRequestsByOrg(_ context.Context, orgSlug string) ([]JoinRequest, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	slug := strings.TrimSpace(orgSlug)
	items := make([]JoinRequest, 0)
	for _, req := range s.joinRequests {
		if req.Status != statusPending {
			continue
		}
		if slug != "" && req.OrgSlug != slug {
			continue
		}
		items = append(items, cloneJoinRequest(req))
	}
	sort.SliceStable(items, func(i, j int) bool {
		if !items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].CreatedAt.After(items[j].CreatedAt)
		}
		return items[i].ID.Hex() > items[j].ID.Hex()
	})
	return items, nil
}

func (s *memoryStore) FindPendingJoinRequestByUser(_ context.Context, userID string) (*JoinRequest, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	uid := strings.TrimSpace(userID)
	if uid == "" {
		return nil, nil
	}
	var found *JoinRequest
	for _, req := range s.joinRequests {
		if req.RequesterUserID != uid || req.Status != statusPending {
			continue
		}
		cloned := cloneJoinRequest(req)
		if found == nil || cloned.CreatedAt.After(found.CreatedAt) ||
			(cloned.CreatedAt.Equal(found.CreatedAt) && cloned.ID.Hex() > found.ID.Hex()) {
			found = &cloned
		}
	}
	return found, nil
}

func (s *memoryStore) InsertOrganizationCreationRequest(_ context.Context, req OrganizationCreationRequest) (OrganizationCreationRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	req = prepareOrganizationCreationRequestForInsert(req, time.Now().UTC())
	s.organizationCreationRequests[req.ID] = req
	return req, nil
}

func (s *memoryStore) LoadOrganizationCreationRequestByID(_ context.Context, id primitive.ObjectID) (*OrganizationCreationRequest, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	req, ok := s.organizationCreationRequests[id]
	if !ok {
		return nil, mongo.ErrNoDocuments
	}
	return &req, nil
}

func (s *memoryStore) UpdateOrganizationCreationRequest(_ context.Context, req OrganizationCreationRequest) (OrganizationCreationRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if req.ID.IsZero() {
		return OrganizationCreationRequest{}, mongo.ErrNoDocuments
	}
	if _, ok := s.organizationCreationRequests[req.ID]; !ok {
		return OrganizationCreationRequest{}, mongo.ErrNoDocuments
	}
	if req.UpdatedAt.IsZero() {
		req.UpdatedAt = time.Now().UTC()
	}
	s.organizationCreationRequests[req.ID] = req
	return req, nil
}

func (s *memoryStore) DeleteOrganizationCreationRequest(_ context.Context, id primitive.ObjectID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id.IsZero() {
		return mongo.ErrNoDocuments
	}
	if _, ok := s.organizationCreationRequests[id]; !ok {
		return mongo.ErrNoDocuments
	}
	delete(s.organizationCreationRequests, id)
	return nil
}

func (s *memoryStore) ListPendingOrganizationCreationRequests(_ context.Context) ([]OrganizationCreationRequest, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]OrganizationCreationRequest, 0)
	for _, req := range s.organizationCreationRequests {
		if req.Status != statusPending {
			continue
		}
		items = append(items, req)
	}
	sort.SliceStable(items, func(i, j int) bool {
		if !items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].CreatedAt.After(items[j].CreatedAt)
		}
		return items[i].ID.Hex() > items[j].ID.Hex()
	})
	return items, nil
}

func (s *memoryStore) FindPendingOrganizationCreationRequestByUser(_ context.Context, userID string) (*OrganizationCreationRequest, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	uid := strings.TrimSpace(userID)
	if uid == "" {
		return nil, nil
	}
	var found *OrganizationCreationRequest
	for _, req := range s.organizationCreationRequests {
		if req.RequesterUserID != uid || req.Status != statusPending {
			continue
		}
		cloned := req
		if found == nil || cloned.CreatedAt.After(found.CreatedAt) ||
			(cloned.CreatedAt.Equal(found.CreatedAt) && cloned.ID.Hex() > found.ID.Hex()) {
			found = &cloned
		}
	}
	return found, nil
}

func (s *mongoStore) InsertJoinRequest(ctx context.Context, req JoinRequest) (JoinRequest, error) {
	req = prepareJoinRequestForInsert(req, time.Now().UTC())
	if _, err := s.db.Collection(collectionJoinRequests).InsertOne(ctx, req); err != nil {
		return JoinRequest{}, err
	}
	return req, nil
}

func (s *mongoStore) LoadJoinRequestByID(ctx context.Context, id primitive.ObjectID) (*JoinRequest, error) {
	var req JoinRequest
	if err := s.db.Collection(collectionJoinRequests).FindOne(ctx, bson.M{"_id": id}).Decode(&req); err != nil {
		return nil, err
	}
	return &req, nil
}

func (s *mongoStore) UpdateJoinRequest(ctx context.Context, req JoinRequest) (JoinRequest, error) {
	if req.ID.IsZero() {
		return JoinRequest{}, mongo.ErrNoDocuments
	}
	if req.UpdatedAt.IsZero() {
		req.UpdatedAt = time.Now().UTC()
	}
	result, err := s.db.Collection(collectionJoinRequests).UpdateOne(
		ctx,
		bson.M{"_id": req.ID},
		bson.M{"$set": bson.M{
			"requesterUserId": req.RequesterUserID,
			"requesterEmail":  req.RequesterEmail,
			"orgSlug":         req.OrgSlug,
			"roleSlugs":       req.RoleSlugs,
			"status":          req.Status,
			"rejectReason":    req.RejectReason,
			"decidedByUserId": req.DecidedByUserID,
			"createdAt":       req.CreatedAt,
			"updatedAt":       req.UpdatedAt,
			"decidedAt":       req.DecidedAt,
		}},
	)
	if err != nil {
		return JoinRequest{}, err
	}
	if result != nil && result.MatchedCount == 0 {
		return JoinRequest{}, mongo.ErrNoDocuments
	}
	return req, nil
}

func (s *mongoStore) DeleteJoinRequest(ctx context.Context, id primitive.ObjectID) error {
	if id.IsZero() {
		return mongo.ErrNoDocuments
	}
	result, err := s.db.Collection(collectionJoinRequests).DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		return err
	}
	if result != nil && result.DeletedCount == 0 {
		return mongo.ErrNoDocuments
	}
	return nil
}

func (s *mongoStore) ListPendingJoinRequestsByOrg(ctx context.Context, orgSlug string) ([]JoinRequest, error) {
	filter := bson.M{"status": statusPending}
	if slug := strings.TrimSpace(orgSlug); slug != "" {
		filter["orgSlug"] = slug
	}
	opts := options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "_id", Value: -1}})
	cursor, err := s.db.Collection(collectionJoinRequests).Find(ctx, filter, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	items := make([]JoinRequest, 0)
	for cursor.Next(ctx) {
		var req JoinRequest
		if err := cursor.Decode(&req); err != nil {
			continue
		}
		items = append(items, req)
	}
	return items, cursor.Err()
}

func (s *mongoStore) FindPendingJoinRequestByUser(ctx context.Context, userID string) (*JoinRequest, error) {
	uid := strings.TrimSpace(userID)
	if uid == "" {
		return nil, nil
	}
	var req JoinRequest
	err := s.db.Collection(collectionJoinRequests).FindOne(
		ctx,
		bson.M{"requesterUserId": uid, "status": statusPending},
		options.FindOne().SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "_id", Value: -1}}),
	).Decode(&req)
	switch {
	case err == nil:
		return &req, nil
	case err == mongo.ErrNoDocuments:
		return nil, nil
	default:
		return nil, err
	}
}

func (s *mongoStore) InsertOrganizationCreationRequest(ctx context.Context, req OrganizationCreationRequest) (OrganizationCreationRequest, error) {
	req = prepareOrganizationCreationRequestForInsert(req, time.Now().UTC())
	if _, err := s.db.Collection(collectionOrganizationCreationRequests).InsertOne(ctx, req); err != nil {
		return OrganizationCreationRequest{}, err
	}
	return req, nil
}

func (s *mongoStore) LoadOrganizationCreationRequestByID(ctx context.Context, id primitive.ObjectID) (*OrganizationCreationRequest, error) {
	var req OrganizationCreationRequest
	if err := s.db.Collection(collectionOrganizationCreationRequests).FindOne(ctx, bson.M{"_id": id}).Decode(&req); err != nil {
		return nil, err
	}
	return &req, nil
}

func (s *mongoStore) UpdateOrganizationCreationRequest(ctx context.Context, req OrganizationCreationRequest) (OrganizationCreationRequest, error) {
	if req.ID.IsZero() {
		return OrganizationCreationRequest{}, mongo.ErrNoDocuments
	}
	if req.UpdatedAt.IsZero() {
		req.UpdatedAt = time.Now().UTC()
	}
	result, err := s.db.Collection(collectionOrganizationCreationRequests).UpdateOne(
		ctx,
		bson.M{"_id": req.ID},
		bson.M{"$set": bson.M{
			"requesterUserId": req.RequesterUserID,
			"requesterEmail":  req.RequesterEmail,
			"proposedName":    req.ProposedName,
			"proposedSlug":    req.ProposedSlug,
			"status":          req.Status,
			"rejectReason":    req.RejectReason,
			"decidedByUserId": req.DecidedByUserID,
			"createdAt":       req.CreatedAt,
			"updatedAt":       req.UpdatedAt,
			"decidedAt":       req.DecidedAt,
		}},
	)
	if err != nil {
		return OrganizationCreationRequest{}, err
	}
	if result != nil && result.MatchedCount == 0 {
		return OrganizationCreationRequest{}, mongo.ErrNoDocuments
	}
	return req, nil
}

func (s *mongoStore) DeleteOrganizationCreationRequest(ctx context.Context, id primitive.ObjectID) error {
	if id.IsZero() {
		return mongo.ErrNoDocuments
	}
	result, err := s.db.Collection(collectionOrganizationCreationRequests).DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		return err
	}
	if result != nil && result.DeletedCount == 0 {
		return mongo.ErrNoDocuments
	}
	return nil
}

func (s *mongoStore) ListPendingOrganizationCreationRequests(ctx context.Context) ([]OrganizationCreationRequest, error) {
	opts := options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "_id", Value: -1}})
	cursor, err := s.db.Collection(collectionOrganizationCreationRequests).Find(
		ctx,
		bson.M{"status": statusPending},
		opts,
	)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	items := make([]OrganizationCreationRequest, 0)
	for cursor.Next(ctx) {
		var req OrganizationCreationRequest
		if err := cursor.Decode(&req); err != nil {
			continue
		}
		items = append(items, req)
	}
	return items, cursor.Err()
}

func (s *mongoStore) FindPendingOrganizationCreationRequestByUser(ctx context.Context, userID string) (*OrganizationCreationRequest, error) {
	uid := strings.TrimSpace(userID)
	if uid == "" {
		return nil, nil
	}
	var req OrganizationCreationRequest
	err := s.db.Collection(collectionOrganizationCreationRequests).FindOne(
		ctx,
		bson.M{"requesterUserId": uid, "status": statusPending},
		options.FindOne().SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "_id", Value: -1}}),
	).Decode(&req)
	switch {
	case err == nil:
		return &req, nil
	case err == mongo.ErrNoDocuments:
		return nil, nil
	default:
		return nil, err
	}
}
