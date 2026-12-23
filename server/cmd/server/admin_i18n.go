package main

import (
	"errors"
	"log"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

const subCategoryUseUnknownKey = "admin_taxonomy_use_unknown"

func taxonomyGroupMutationErrorKey(err error) string {
	if errors.Is(err, taxonomy.ErrCategoryHasSubCategories) {
		return "admin_taxonomy_error_category_has_children"
	}
	return taxonomyMutationErrorKey(err, "admin_taxonomy_error_category_not_found")
}

func taxonomyLeafMutationErrorKey(err error) string {
	var inUse *taxonomy.InUseError
	switch {
	case errors.As(err, &inUse):
		return subCategoryInUseKey(inUse.Use)
	case errors.Is(err, taxonomy.ErrUseUnknown):
		return subCategoryUseUnknownKey
	}
	return taxonomyMutationErrorKey(err, "admin_taxonomy_error_subcategory_not_found")
}

func taxonomyMutationErrorKey(err error, notFoundKey string) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, taxonomy.ErrNameMissing):
		return englishNameMissingKey
	case errors.Is(err, taxonomy.ErrDescriptionMissing):
		return englishDescriptionMissingKey
	case errors.Is(err, taxonomy.ErrSlugExists):
		return "admin_taxonomy_error_slug_exists"
	case errors.Is(err, taxonomy.ErrInvalidIcon):
		return "admin_taxonomy_error_invalid_icon"
	case errors.Is(err, taxonomy.ErrReorderBoundary):
		return "admin_taxonomy_error_reorder_boundary"
	case errors.Is(err, taxonomy.ErrNotFound):
		return notFoundKey
	default:
		log.Printf("taxonomy mutation failed: %v", err)
		return "admin_taxonomy_error_save_failed"
	}
}

func organizationRequestErrorKey(err error) string {
	switch {
	case errors.Is(err, affiliation.ErrAlreadyAffiliated):
		return "onboarding_error_already_affiliated"
	case errors.Is(err, affiliation.ErrNotFound):
		return "onboarding_error_org_creation_not_found"
	case errors.Is(err, affiliation.ErrNotPending):
		return "onboarding_error_org_creation_not_pending"
	case errors.Is(err, affiliation.ErrOrganizationSlugExists):
		return "onboarding_error_slug_exists"
	default:
		return "onboarding_error_org_creation_default"
	}
}
