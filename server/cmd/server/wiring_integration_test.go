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
	records := orgRecordsIn(db)
	if _, ok := records.domains.(*org.MongoDomainStore); !ok {
		t.Fatalf("domains = %T, want *org.MongoDomainStore", records.domains)
	}
	if _, ok := records.configs.(*org.MongoConfigStore); !ok {
		t.Fatalf("configs = %T, want *org.MongoConfigStore", records.configs)
	}
	if _, ok := records.links.(*org.MongoLinkStore); !ok {
		t.Fatalf("links = %T, want *org.MongoLinkStore", records.links)
	}
	if _, ok := records.passports.(*org.MongoDPPStore); !ok {
		t.Fatalf("passports = %T, want *org.MongoDPPStore", records.passports)
	}
	if _, ok := records.files.(*org.MongoFileStore); !ok {
		t.Fatalf("files = %T, want *org.MongoFileStore", records.files)
	}
	_, err = records.configs.ActiveVersion(t.Context(), org.FeragameScope())
	if !errors.Is(err, org.ErrNotFound) {
		t.Fatalf("a database that nobody seeded has an active Config: %v", err)
	}

	makeIndexes(t.Context(), db)
	for _, name := range []string{"org_dpps", "org_uploads", "stream_records"} {
		// One index is Mongo's own.
		if indexes, err := db.Collection(name).Indexes().ListSpecifications(t.Context()); err != nil || len(indexes) < 2 {
			t.Errorf("%s has %d indexes: %v", name, len(indexes), err)
		}
	}
}
