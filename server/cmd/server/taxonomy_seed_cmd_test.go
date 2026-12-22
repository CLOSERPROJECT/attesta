package main

import "testing"

func TestCategoriesSeedPathFromArgs(t *testing.T) {
	for want, args := range map[string][]string{
		"":                 nil,
		"/tmp/custom.yaml": {"--file", "/tmp/custom.yaml"},
		"/tmp/eq.yaml":     {"--file=/tmp/eq.yaml"},
	} {
		if got := categoriesSeedPathFromArgs(args); got != want {
			t.Fatalf("%v gives %q, want %q", args, got, want)
		}
	}
}

func TestOpenMongoConnectError(t *testing.T) {
	t.Setenv("MONGODB_URI", "mongodb://127.0.0.1:1/?connectTimeoutMS=1&serverSelectionTimeoutMS=1")
	_, _, err := openMongo(t.Context())
	if err == nil {
		t.Fatal("expected openMongo error")
	}
}
