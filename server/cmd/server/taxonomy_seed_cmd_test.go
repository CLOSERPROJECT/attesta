package main

import (
	"path/filepath"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestCategoriesSeedPathFromArgsResolved(t *testing.T) {
	got := taxonomy.ResolveSeedPath(categoriesSeedPathFromArgs(nil), workflowConfigDir())
	want := filepath.Join("config", "categories.yaml")
	if got != want {
		t.Fatalf("default path = %q, want %q", got, want)
	}

	got = taxonomy.ResolveSeedPath(categoriesSeedPathFromArgs([]string{"--file", "/tmp/custom.yaml"}), workflowConfigDir())
	if got != "/tmp/custom.yaml" {
		t.Fatalf("--file path = %q", got)
	}

	got = taxonomy.ResolveSeedPath(categoriesSeedPathFromArgs([]string{"--file=/tmp/eq.yaml"}), workflowConfigDir())
	if got != "/tmp/eq.yaml" {
		t.Fatalf("--file= path = %q", got)
	}
}

func TestOpenMongoConnectError(t *testing.T) {
	t.Setenv("MONGODB_URI", "mongodb://127.0.0.1:1/?connectTimeoutMS=1&serverSelectionTimeoutMS=1")
	_, _, err := openMongo(t.Context())
	if err == nil {
		t.Fatal("expected openMongo error")
	}
}
