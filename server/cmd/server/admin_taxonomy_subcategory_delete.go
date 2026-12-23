package main

import (
	"context"

	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

// categories is the taxonomy, which asks the Stream catalog what names a sub-category.
func (s *Server) categories() *taxonomy.Taxonomy {
	return taxonomy.New(s.store, page.Languages, func(ctx context.Context) (map[streams.SubCategory]streams.Use, error) {
		s.ensureOrgStores()
		return s.streams.UsedSubCategories(ctx)
	})
}

// subCategoryInUseKey is the reason against a delete, empty when nothing is.
func subCategoryInUseKey(use streams.Use) string {
	switch {
	case use.Stage && use.Record:
		return adminTaxonomyInUseByBoth
	case use.Stage:
		return adminTaxonomyInUseByStage
	case use.Record:
		return adminTaxonomyInUseByStream
	}
	return ""
}
