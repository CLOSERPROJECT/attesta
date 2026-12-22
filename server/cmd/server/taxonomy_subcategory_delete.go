package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
)

// ErrSubCategoryInUse matches every subCategoryInUseError.
var ErrSubCategoryInUse = errors.New("sub-category in use")

var errSubCategoryUseUnknown = errors.New("cannot check what uses the sub-category")

type subCategoryInUseError struct{ use streams.Use }

func (e subCategoryInUseError) Error() string {
	return fmt.Sprintf("%v: %+v", ErrSubCategoryInUse, e.use)
}

func (e subCategoryInUseError) Is(target error) bool { return target == ErrSubCategoryInUse }

// subCategoryUses is what the delete button and the delete itself both go by.
func (s *Server) subCategoryUses(ctx context.Context) (map[streams.SubCategory]streams.Use, error) {
	s.ensureOrgStores()
	uses, err := s.streams.UsedSubCategories(ctx)
	if err == nil {
		err = s.addFormataSubCategoryUses(uses)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errSubCategoryUseUnknown, err)
	}
	return uses, nil
}

// A Formata stream counts as a stage: what has to change is its Config.
func (s *Server) addFormataSubCategoryUses(uses map[streams.SubCategory]streams.Use) error {
	catalog, err := s.listableFormataStreams()
	if err != nil {
		return err
	}
	for _, cfg := range catalog {
		at := streams.SubCategory{
			Category: strings.TrimSpace(cfg.Workflow.CategorySlug),
			Slug:     strings.TrimSpace(cfg.Workflow.SubCategorySlug),
		}
		if at.Category != "" && at.Slug != "" {
			use := uses[at]
			use.Stage = true
			uses[at] = use
		}
	}
	return nil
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

// DeleteSubCategory refuses while the sub-category is used, or when that cannot be checked.
func (s *Server) DeleteSubCategory(ctx context.Context, categorySlug, slug string) error {
	at := streams.SubCategory{Category: strings.TrimSpace(categorySlug), Slug: strings.TrimSpace(slug)}
	uses, err := s.subCategoryUses(ctx)
	if err != nil {
		return err
	}
	if use := uses[at]; use != (streams.Use{}) {
		return subCategoryInUseError{use: use}
	}
	return s.store.DeleteSubCategory(ctx, at.Category, at.Slug)
}
