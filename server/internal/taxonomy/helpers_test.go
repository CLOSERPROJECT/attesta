package taxonomy

import (
	"context"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
)

var testLanguages = []string{"en", "it"}

func english(name string) localized.Text { return localized.Text{"en": name} }

type brokenListStore struct {
	*MemoryStore
	err error
}

func (s *brokenListStore) ListCategories(_ context.Context) ([]Category, error) {
	return nil, s.err
}

type brokenSubListStore struct {
	*MemoryStore
	err error
}

func (s *brokenSubListStore) ListSubCategories(_ context.Context, _ string) ([]SubCategory, error) {
	return nil, s.err
}
