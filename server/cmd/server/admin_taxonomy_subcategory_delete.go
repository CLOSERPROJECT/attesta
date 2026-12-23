package main

import "github.com/CLOSERPROJECT/attesta/server/internal/streams"

// subCategoryInUseKey is the reason against a delete, empty when nothing is.
func subCategoryInUseKey(use streams.Use) string {
	switch {
	case use.Stage && use.Record:
		return "admin_taxonomy_in_use_by_both"
	case use.Stage:
		return "admin_taxonomy_in_use_by_stage"
	case use.Record:
		return "admin_taxonomy_in_use_by_stream"
	}
	return ""
}
