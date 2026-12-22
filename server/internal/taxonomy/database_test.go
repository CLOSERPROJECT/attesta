package taxonomy

import (
	"testing"

	"go.mongodb.org/mongo-driver/mongo"

	"github.com/CLOSERPROJECT/attesta/server/internal/mongoport/mongotest"
)

func TestMongoStoreDatabaseHelperBranches(t *testing.T) {
	storeWithPort := &MongoStore{dbPort: &mongotest.Database{}}
	if storeWithPort.database() == nil {
		t.Fatal("expected existing dbPort to be returned")
	}

	storeWithoutDB := &MongoStore{}
	if storeWithoutDB.database() != nil {
		t.Fatal("expected nil when both db and dbPort are missing")
	}

	driverStore := NewMongoStore(&mongo.Database{})
	if driverStore.database() == nil {
		t.Fatal("expected database helper to lazily return driver adapter")
	}

	lazyStore := &MongoStore{db: &mongo.Database{}}
	if lazyStore.dbPort != nil {
		t.Fatal("expected lazy store to start without dbPort")
	}
	if lazyStore.database() == nil {
		t.Fatal("expected lazy store database() to initialize dbPort")
	}
	if lazyStore.dbPort == nil {
		t.Fatal("expected lazy store dbPort to be set after database() call")
	}
}
