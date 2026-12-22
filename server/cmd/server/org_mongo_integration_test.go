//go:build integration
// +build integration

package main

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/mongoenv"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestEnsureLivingStoresUsesMongoWhenAvailable(t *testing.T) {
	// Only a missing Mongo that nobody named is a reason to skip.
	unavailable := t.Skipf
	if os.Getenv("MONGODB_URI") != "" {
		unavailable = t.Fatalf
	}
	uri := mongoenv.URI()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		unavailable("mongo unavailable: %v", err)
	}
	t.Cleanup(func() { _ = client.Disconnect(context.Background()) })
	if err := client.Ping(ctx, nil); err != nil {
		unavailable("mongo ping failed: %v", err)
	}
	db := client.Database("living_wiring_test")
	t.Cleanup(func() { _ = db.Drop(context.Background()) })
	server := &Server{db: db, store: taxonomy.NewMongoStore(db)}
	server.ensureOrgStores()
	if _, ok := server.orgDomains.(*org.MongoDomainStore); !ok {
		t.Fatalf("domains = %T, want *org.MongoDomainStore", server.orgDomains)
	}
	if _, ok := server.orgConfigs.(*org.MongoConfigStore); !ok {
		t.Fatalf("configs = %T, want *org.MongoConfigStore", server.orgConfigs)
	}
	if _, ok := server.orgLinks.(*org.MongoLinkStore); !ok {
		t.Fatalf("links = %T, want *org.MongoLinkStore", server.orgLinks)
	}
	if _, ok := server.orgDPPs.(*org.MongoDPPStore); !ok {
		t.Fatalf("passports = %T, want *org.MongoDPPStore", server.orgDPPs)
	}
	if _, ok := server.orgFiles.(*org.MongoFileStore); !ok {
		t.Fatalf("files = %T, want *org.MongoFileStore", server.orgFiles)
	}
	_, err = server.orgConfigs.ActiveVersion(t.Context(), org.FeragameScope())
	if !errors.Is(err, org.ErrNotFound) {
		t.Fatalf("expected no Active Config from ensureOrgStores, got %v", err)
	}
}
