package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"go.mongodb.org/mongo-driver/mongo"
)

func TestOpenSeedSessionNilOpenStore(t *testing.T) {
	t.Parallel()
	_, err := openSeedSession(t.Context(), nil, "config", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "store opener is required") {
		t.Fatalf("err = %v, want store opener required", err)
	}
}

func TestOpenSeedSessionStoreOpenError(t *testing.T) {
	t.Parallel()
	want := errors.New("mongo down")
	_, err := openSeedSession(t.Context(), nil, "config", func(context.Context) (*mongo.Database, func(), error) {
		return nil, nil, want
	}, nil)
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}

func TestOpenSeedSessionSuccessWithoutIdentity(t *testing.T) {
	t.Parallel()
	db := &mongo.Database{}
	var cleaned bool
	sess, err := openSeedSession(t.Context(), []string{"--file", "/tmp/cats.yaml"}, "cfg-dir", func(context.Context) (*mongo.Database, func(), error) {
		return db, func() { cleaned = true }, nil
	}, nil)
	if err != nil {
		t.Fatalf("openSeedSession: %v", err)
	}
	if sess.DB != db {
		t.Fatal("DB not set")
	}
	if sess.Identity != nil {
		t.Fatal("Identity should be unset when openIdentity is nil")
	}
	if sess.ConfigDir != "cfg-dir" {
		t.Fatalf("ConfigDir = %q", sess.ConfigDir)
	}
	if sess.CategoriesPath != "/tmp/cats.yaml" {
		t.Fatalf("CategoriesPath = %q", sess.CategoriesPath)
	}
	if sess.Cleanup == nil {
		t.Fatal("Cleanup should be set")
	}
	sess.Cleanup()
	if !cleaned {
		t.Fatal("Cleanup was not invoked")
	}
}

func TestOpenSeedSessionEmptyConfigDirUsesWorkflowConfigDir(t *testing.T) {
	db := &mongo.Database{}
	sess, err := openSeedSession(t.Context(), nil, "  ", func(context.Context) (*mongo.Database, func(), error) {
		return db, func() {}, nil
	}, nil)
	if err != nil {
		t.Fatalf("openSeedSession: %v", err)
	}
	if sess.ConfigDir != "config" {
		t.Fatalf("ConfigDir = %q, want %q", sess.ConfigDir, "config")
	}
}

func TestOpenSeedSessionIdentityOpenErrorRunsCleanup(t *testing.T) {
	t.Parallel()
	var cleaned bool
	want := errors.New("appwrite down")
	_, err := openSeedSession(t.Context(), nil, "cfg", func(context.Context) (*mongo.Database, func(), error) {
		return &mongo.Database{}, func() { cleaned = true }, nil
	}, func() (identity.Store, error) {
		return nil, want
	})
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
	if !cleaned {
		t.Fatal("Cleanup should run when identity open fails")
	}
}

func TestOpenSeedSessionIdentitySuccess(t *testing.T) {
	t.Parallel()
	idp := &identitytest.Store{}
	sess, err := openSeedSession(t.Context(), nil, "cfg", func(context.Context) (*mongo.Database, func(), error) {
		return &mongo.Database{}, func() {}, nil
	}, func() (identity.Store, error) {
		return idp, nil
	})
	if err != nil {
		t.Fatalf("openSeedSession: %v", err)
	}
	if sess.Identity != idp {
		t.Fatal("Identity not set")
	}
}

func TestWithSeedSessionPropagatesOpenError(t *testing.T) {
	t.Parallel()
	called := false
	err := withSeedSession(t.Context(), nil, "cfg", nil, nil, func(seedSession) error {
		called = true
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "store opener is required") {
		t.Fatalf("err = %v", err)
	}
	if called {
		t.Fatal("fn must not run on open error")
	}
}

func TestWithSeedSessionRunsFnAndCleanup(t *testing.T) {
	t.Parallel()
	var cleaned bool
	var sawDB *mongo.Database
	err := withSeedSession(t.Context(), nil, "cfg", func(context.Context) (*mongo.Database, func(), error) {
		return &mongo.Database{}, func() { cleaned = true }, nil
	}, nil, func(sess seedSession) error {
		sawDB = sess.DB
		return nil
	})
	if err != nil {
		t.Fatalf("withSeedSession: %v", err)
	}
	if sawDB == nil {
		t.Fatal("fn did not receive the database")
	}
	if !cleaned {
		t.Fatal("Cleanup should run after fn")
	}
}

func TestWithSeedSessionCleanupRunsOnFnError(t *testing.T) {
	t.Parallel()
	var cleaned bool
	want := errors.New("fn failed")
	err := withSeedSession(t.Context(), nil, "cfg", func(context.Context) (*mongo.Database, func(), error) {
		return &mongo.Database{}, func() { cleaned = true }, nil
	}, nil, func(seedSession) error {
		return want
	})
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
	if !cleaned {
		t.Fatal("Cleanup should run when fn returns error")
	}
}
