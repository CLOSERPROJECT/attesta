package main

import (
	"errors"
	"log"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

// Platform admin confirmations (also used in flash query params).
const (
	paConfirmationInviteSent               = "pa_confirmation_invite_sent"
	paConfirmationOrgAdminAccessUpdated    = "pa_confirmation_org_admin_access_updated"
	paConfirmationOrgAdminAccessAssigned   = "pa_confirmation_org_admin_access_assigned"
	paConfirmationOrganizationUpdated      = "pa_confirmation_organization_updated"
	paConfirmationOrganizationDeleted      = "pa_confirmation_organization_deleted"
	paConfirmationOrganizationCreated      = "pa_confirmation_organization_created"
	paConfirmationOrganizationCreatedNamed = "pa_confirmation_organization_created_named"
)

const (
	paErrorLogoTooLarge         = "pa_error_logo_too_large"
	paErrorEmailRequired        = "pa_error_email_required"
	paErrorOrganizationRequired = "pa_error_organization_required"
	paErrorOrganizationNotFound = "pa_error_organization_not_found"
	paErrorInviteFailed         = "pa_error_invite_failed"
	paErrorEmailCrossOrg        = "pa_error_email_cross_org"
	paErrorOrgCreationNotFound  = "pa_error_org_creation_not_found"
	paErrorOrgNameRequired      = "pa_error_org_name_required"
	paErrorOrgSlugExists        = "pa_error_org_slug_exists"
	paErrorOrgCreateFailed      = "pa_error_org_create_failed"
	paErrorLogoUploadFailed     = "pa_error_logo_upload_failed"
	paErrorOrgUpdateFailed      = "pa_error_org_update_failed"
	paErrorOrgDeleteFailed      = "pa_error_org_delete_failed"
	paErrorUnsupportedAction    = "pa_error_unsupported_action"
	paStatusOrgAdminAccepted    = "pa_status_org_admin_accepted"
	paStatusOrgAdminPending     = "pa_status_org_admin_pending"
	paStatusOrgAdminMissing     = "pa_status_org_admin_missing"
)

const (
	adminTaxonomyConfirmCategoryCreated      = "admin_taxonomy_confirm_category_created"
	adminTaxonomyConfirmCategoryUpdated      = "admin_taxonomy_confirm_category_updated"
	adminTaxonomyConfirmCategoryDeleted      = "admin_taxonomy_confirm_category_deleted"
	adminTaxonomyConfirmCategoryReordered    = "admin_taxonomy_confirm_category_reordered"
	adminTaxonomyConfirmSubcategoryCreated   = "admin_taxonomy_confirm_subcategory_created"
	adminTaxonomyConfirmSubcategoryUpdated   = "admin_taxonomy_confirm_subcategory_updated"
	adminTaxonomyConfirmSubcategoryDeleted   = "admin_taxonomy_confirm_subcategory_deleted"
	adminTaxonomyConfirmSubcategoryReordered = "admin_taxonomy_confirm_subcategory_reordered"
	adminTaxonomyErrorSlugExists             = "admin_taxonomy_error_slug_exists"
	adminTaxonomyErrorInvalidIcon            = "admin_taxonomy_error_invalid_icon"
	adminTaxonomyErrorCategoryHasChildren    = "admin_taxonomy_error_category_has_children"
	adminTaxonomyErrorReorderBoundary        = "admin_taxonomy_error_reorder_boundary"
	adminTaxonomyErrorCategoryNotFound       = "admin_taxonomy_error_category_not_found"
	adminTaxonomyErrorSubcategoryNotFound    = "admin_taxonomy_error_subcategory_not_found"
	adminTaxonomyErrorSaveFailed             = "admin_taxonomy_error_save_failed"
	adminTextErrorNameEnglish                = "admin_text_error_name_english"
	adminTaxonomyErrorDescriptionEnglish     = "admin_taxonomy_error_description_english"
	adminTaxonomyReasonHasSubcategories      = "admin_taxonomy_reason_has_subcategories"
	adminTaxonomyInUseByStage                = "admin_taxonomy_in_use_by_stage"
	adminTaxonomyInUseByStream               = "admin_taxonomy_in_use_by_stream"
	adminTaxonomyInUseByBoth                 = "admin_taxonomy_in_use_by_both"
	adminTaxonomyUseUnknown                  = "admin_taxonomy_use_unknown"
)

func taxonomyGroupMutationErrorKey(err error) string {
	if errors.Is(err, taxonomy.ErrCategoryHasSubCategories) {
		return adminTaxonomyErrorCategoryHasChildren
	}
	return taxonomyMutationErrorKey(err, adminTaxonomyErrorCategoryNotFound)
}

func taxonomyLeafMutationErrorKey(err error) string {
	var inUse *taxonomy.InUseError
	switch {
	case errors.As(err, &inUse):
		return subCategoryInUseKey(inUse.Use)
	case errors.Is(err, taxonomy.ErrUseUnknown):
		return adminTaxonomyUseUnknown
	}
	return taxonomyMutationErrorKey(err, adminTaxonomyErrorSubcategoryNotFound)
}

func taxonomyMutationErrorKey(err error, notFoundKey string) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, taxonomy.ErrNameMissing):
		return adminTextErrorNameEnglish
	case errors.Is(err, taxonomy.ErrDescriptionMissing):
		return adminTaxonomyErrorDescriptionEnglish
	case errors.Is(err, taxonomy.ErrSlugExists):
		return adminTaxonomyErrorSlugExists
	case errors.Is(err, taxonomy.ErrInvalidIcon):
		return adminTaxonomyErrorInvalidIcon
	case errors.Is(err, taxonomy.ErrReorderBoundary):
		return adminTaxonomyErrorReorderBoundary
	case errors.Is(err, taxonomy.ErrNotFound):
		return notFoundKey
	default:
		log.Printf("taxonomy mutation failed: %v", err)
		return adminTaxonomyErrorSaveFailed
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
