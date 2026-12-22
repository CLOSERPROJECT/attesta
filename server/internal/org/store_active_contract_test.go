package org

import (
	"os"
	"slices"
	"testing"
)

func TestMemoryConfigStoreListActive(t *testing.T) {
	runListActiveContract(t, NewMemoryConfigStore())
}

func TestMongoConfigStoreListActive(t *testing.T) {
	if os.Getenv("MONGODB_URI") == "" {
		t.Skip("MONGODB_URI not set")
	}
	runListActiveContract(t, NewMongoConfigStore(contractMongoDB(t)))
}

func runListActiveContract(t *testing.T, s ConfigStore) {
	ctx := t.Context()
	list := func() []ActiveConfig {
		t.Helper()
		active, err := s.ListActive(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return active
	}
	put := func(scope Scope, version, title string) {
		t.Helper()
		cfg := OrgConfig{Stream: &StreamConfig{Title: title}, Catalogs: map[string]any{"b": title, "a": title}}
		if err := s.Put(ctx, scope, version, cfg); err != nil {
			t.Fatal(err)
		}
	}
	activate := func(scope Scope, version string) {
		t.Helper()
		if err := s.SetActiveVersion(ctx, scope, version); err != nil {
			t.Fatal(err)
		}
	}

	if active := list(); len(active) != 0 {
		t.Fatalf("empty store lists %+v", active)
	}

	mill, mine, mineB := Scope{Org: "mill", Stream: "grind"}, Scope{Org: "mine", Stream: "extract"}, Scope{Org: "mine", Stream: "wash"}
	put(mineB, "1", "Wash")
	put(mine, "1", "Extract")
	put(mine, "2", "Extract more")
	put(mill, "1", "Grind")
	activate(mineB, "1")
	activate(mine, "1")
	if active := list(); len(active) != 2 {
		t.Fatalf("a Config that was never made active is listed: %+v", active)
	}
	activate(mill, "1")

	first := list()
	var got []Scope
	for _, a := range first {
		got = append(got, a.Scope)
		if a.Version != "1" || a.Digest == "" {
			t.Errorf("active = %+v, want version 1 and a digest", a)
		}
	}
	if want := []Scope{mill, mine, mineB}; !slices.Equal(got, want) {
		t.Fatalf("scopes = %v, want %v", got, want)
	}

	put(mine, "1", "Extract")
	put(mine, "2", "Not active")
	if again := list(); !slices.Equal(again, first) {
		t.Errorf("an identical rewrite changed the list:\n%+v\n%+v", first, again)
	}

	put(mine, "1", "Extract deeper")
	rewritten := list()
	if rewritten[1].Digest == first[1].Digest {
		t.Error("a rewrite in place with other content kept its digest")
	}
	if rewritten[0] != first[0] || rewritten[2] != first[2] {
		t.Error("a rewrite changed the digest of another Config")
	}

	activate(mine, "2")
	if moved := list()[1]; moved.Version != "2" || moved.Digest == rewritten[1].Digest {
		t.Errorf("active = %+v, want version 2 with its own digest", moved)
	}

	if err := s.DeleteStream(ctx, mine); err != nil {
		t.Fatal(err)
	}
	if active := list(); len(active) != 2 || active[0].Scope != mill || active[1].Scope != mineB {
		t.Errorf("after delete = %+v", active)
	}
}

func TestMemoryConfigStorePutRefusesContentItCannotStore(t *testing.T) {
	err := NewMemoryConfigStore().Put(t.Context(), Scope{Org: "mine", Stream: "extract"}, "1", OrgConfig{Catalogs: map[string]any{"f": func() {}}})
	if err == nil {
		t.Fatal("want an error, as from the Mongo store")
	}
}
