package org

import (
	"context"
	"testing"
	"time"
)

type countingOpenStore struct {
	DomainStore
	opens int
}

func (s *countingOpenStore) GetOpen(ctx context.Context, scope Scope) (Domain, error) {
	s.opens++
	return s.DomainStore.GetOpen(ctx, scope)
}

func TestPresentBoardLoadsOpenOnceAndReturnsBoth(t *testing.T) {
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	if _, err := SeedDemo(t.Context(), domains, configs, SeedOptions{WipeDomain: true}); err != nil {
		t.Fatal(err)
	}
	version, err := configs.ActiveVersion(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := configs.Get(t.Context(), FeragameScope(), version)
	if err != nil {
		t.Fatal(err)
	}
	store := &countingOpenStore{DomainStore: domains}
	now := time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)

	board, err := PresentBoard(t.Context(), store, cfg, FeragameScope(), OperatorIdentity{
		Org: "feragame", Roles: []string{"administration"},
	}, now, HistoryQuery{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if store.opens != 1 {
		t.Fatalf("GetOpen calls = %d, want 1", store.opens)
	}
	if len(board.ActNow.Cards) == 0 {
		t.Fatalf("ActNow empty: %#v", board.ActNow)
	}
	if !actNowHas(board.ActNow, "intake", "weightCheck", SeedTruckBID) {
		t.Fatalf("ActNow missing weightCheck@%s: %#v", SeedTruckBID, board.ActNow)
	}
	if board.History.Zoom == "" || board.History.From == "" || board.History.To == "" {
		t.Fatalf("History query unresolved: %#v", board.History)
	}
	if len(board.History.Cards) == 0 {
		t.Fatalf("History cards empty: %#v", board.History)
	}
}

func TestPresentBoardNilStoreEmptyBoards(t *testing.T) {
	cfg := OrgConfig{}
	board, err := PresentBoard(context.Background(), nil, cfg, Scope{}, OperatorIdentity{}, time.Now(), HistoryQuery{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(board.ActNow.Cards) != 0 {
		t.Fatalf("ActNow = %#v", board.ActNow)
	}
	if len(board.History.Cards) != 0 {
		t.Fatalf("History = %#v", board.History)
	}
}
