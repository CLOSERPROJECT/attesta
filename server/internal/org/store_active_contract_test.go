package org

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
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
		cfg := titledConfig(title)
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
	put(mine, "2", "Extract more")
	if again := list(); !slices.Equal(again, first) {
		t.Errorf("putting the same content again changed the list:\n%+v\n%+v", first, again)
	}

	// A deleted stream frees its versions, so one can come back with other content.
	if err := s.DeleteStream(ctx, mine); err != nil {
		t.Fatal(err)
	}
	put(mine, "1", "Extract deeper")
	put(mine, "2", "Extract more")
	activate(mine, "1")
	rewritten := list()
	if rewritten[1].Digest == first[1].Digest {
		t.Error("other content under a freed version kept its digest")
	}
	if rewritten[0] != first[0] || rewritten[2] != first[2] {
		t.Error("it changed the digest of another Config")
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

// titledConfig is a small Config a store accepts.
func titledConfig(title string) OrgConfig {
	cfg := submitCardinalityConfig()
	stream := *cfg.Stream
	stream.Title = title
	cfg.Stream = &stream
	cfg.Catalogs = map[string]any{"b": title, "a": title}
	return cfg
}

func TestMemoryConfigStorePut(t *testing.T) {
	runConfigPutContract(t, NewMemoryConfigStore())
}

func TestMongoConfigStorePut(t *testing.T) {
	if os.Getenv("MONGODB_URI") == "" {
		t.Skip("MONGODB_URI not set")
	}
	runConfigPutContract(t, NewMongoConfigStore(contractMongoDB(t)))
}

func runConfigPutContract(t *testing.T, s ConfigStore) {
	ctx := t.Context()
	scope := Scope{Org: "mine", Stream: "extract"}
	storedTitle := func(t *testing.T, version string) string {
		t.Helper()
		cfg, err := s.Get(ctx, scope, version)
		if err != nil {
			t.Fatal(err)
		}
		return cfg.Stream.Title
	}

	t.Run("invalid Config is refused and not stored", func(t *testing.T) {
		cfg := titledConfig("Extract")
		cfg.Timezone = ""
		if err := s.Put(ctx, scope, "invalid", cfg); err == nil {
			t.Fatal("want a refusal")
		}
		if _, err := s.Get(ctx, scope, "invalid"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("Get = %v, want ErrNotFound", err)
		}
	})

	t.Run("a stored version never changes", func(t *testing.T) {
		for range 2 {
			if err := s.Put(ctx, scope, "1", titledConfig("Extract")); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.Put(ctx, scope, "1", titledConfig("Extract deeper")); !errors.Is(err, ErrConfigVersionTaken) {
			t.Fatalf("Put = %v, want ErrConfigVersionTaken", err)
		}
		if got := storedTitle(t, "1"); got != "Extract" {
			t.Fatalf("stored title = %q", got)
		}
	})

	t.Run("two Puts together keep one of them", func(t *testing.T) {
		titles := []string{"Left", "Right"}
		for round := range 20 {
			version := fmt.Sprintf("race-%d", round)
			errs := make([]error, len(titles))
			start := make(chan struct{})
			var wg sync.WaitGroup
			for i, title := range titles {
				cfg := titledConfig(title)
				wg.Go(func() {
					<-start
					errs[i] = s.Put(ctx, scope, version, cfg)
				})
			}
			close(start)
			wg.Wait()
			winner := slices.Index(errs, nil)
			if winner < 0 || !errors.Is(errs[1-winner], ErrConfigVersionTaken) {
				t.Fatalf("errors = %v, want one nil and one ErrConfigVersionTaken", errs)
			}
			if got := storedTitle(t, version); got != titles[winner] {
				t.Fatalf("stored %q, but the Put of %q succeeded", got, titles[winner])
			}
		}
	})
}

func TestMemoryConfigStorePutRefusesContentItCannotStore(t *testing.T) {
	cfg := titledConfig("Extract")
	cfg.Catalogs = map[string]any{"f": func() {}}
	err := NewMemoryConfigStore().Put(t.Context(), Scope{Org: "mine", Stream: "extract"}, "1", cfg)
	if err == nil {
		t.Fatal("want an error, as from the Mongo store")
	}
}
