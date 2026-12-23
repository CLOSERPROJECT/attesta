package main

import "github.com/CLOSERPROJECT/attesta/server/internal/streams"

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
