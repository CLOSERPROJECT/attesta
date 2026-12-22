package main

import (
	"errors"
	"log"

	"go.mongodb.org/mongo-driver/mongo"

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
	oaErrorLogoTooLarge            = "oa_error_logo_too_large"
	oaErrorEmailRequired           = "oa_error_email_required"
	oaErrorInviteOrgAdminNotRole   = "oa_error_invite_org_admin_not_role"
	oaErrorInviteFailed            = "oa_error_invite_failed"
	oaErrorInviteLoadUsersFailed   = "oa_error_invite_load_users_failed"
	oaErrorInviteUpdateRolesFailed = "oa_error_invite_update_roles_failed"
	oaErrorInviteLoadUserFailed    = "oa_error_invite_load_user_failed"
	oaErrorEmailCrossOrg           = "oa_error_email_cross_org"
	oaErrorOrgNameRequired         = "oa_error_org_name_required"
	oaErrorOrgSlugExists           = "oa_error_org_slug_exists"
	oaErrorRoleNameRequired        = "oa_error_role_name_required"
	oaErrorRoleNameInvalid         = "oa_error_role_name_invalid"
	oaErrorRoleSlugExists          = "oa_error_role_slug_exists"
	oaErrorRoleNotFound            = "oa_error_role_not_found"
	oaErrorRoleCreateFailed        = "oa_error_role_create_failed"
	oaErrorRoleUpdateFailed        = "oa_error_role_update_failed"
	oaErrorRoleDeleteFailed        = "oa_error_role_delete_failed"
	oaErrorRoleUnsupported         = "oa_error_role_unsupported"
	oaErrorRoleLoadUsersFailed     = "oa_error_role_load_users_failed"
	oaErrorUserRequired            = "oa_error_user_required"
	oaErrorUserNotFound            = "oa_error_user_not_found"
	oaErrorUsersUnsupported        = "oa_error_users_unsupported"
	oaErrorInviteRequired          = "oa_error_invite_required"
	oaErrorInviteNotFound          = "oa_error_invite_not_found"
	oaErrorJoinRequestNotFound     = "oa_error_join_request_not_found"
	oaErrorLogoUploadFailed        = "oa_error_logo_upload_failed"
	oaErrorOrgUpdateFailed         = "oa_error_org_update_failed"
	oaErrorUsersUpdateRolesFailed  = "oa_error_users_update_roles_failed"
	oaErrorUsersDeleteFailed       = "oa_error_users_delete_failed"
	oaErrorUsersDeleteInviteFailed = "oa_error_users_delete_invite_failed"
	oaErrorJoinAlreadyAffiliated   = "oa_error_join_already_affiliated"
	oaErrorJoinNotFound            = "oa_error_join_not_found"
	oaErrorJoinNotPending          = "oa_error_join_not_pending"
	oaErrorJoinInvalidRoles        = "oa_error_join_invalid_roles"
	oaErrorJoinDefault             = "oa_error_join_default"
)

const (
	adminErrorLogoUploadSingle = "admin_error_logo_upload_single"
	adminErrorLogoEmpty        = "admin_error_logo_empty"
	adminErrorLogoInvalid      = "admin_error_logo_invalid"
	adminErrorLogoType         = "admin_error_logo_type"
)

const (
	adminPolicySelfDelete         = "admin_policy_self_delete"
	adminPolicyLastCatalogRole    = "admin_policy_last_catalog_role"
	adminPolicyRoleInUse          = "admin_policy_role_in_use"
	adminPolicySoleOrgAdminDemote = "admin_policy_sole_org_admin_demote"
	adminPolicySoleOrgAdminLeave  = "admin_policy_sole_org_admin_leave"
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

func platformOrgAdminStatusKey(accepted []string, pending []string) (string, string) {
	switch {
	case len(accepted) > 0:
		return paStatusOrgAdminAccepted, "accepted"
	case len(pending) > 0:
		return paStatusOrgAdminPending, "pending"
	default:
		return paStatusOrgAdminMissing, "missing"
	}
}

func affiliationJoinDecideErrorKey(err error) string {
	return mapAffiliationFormErrorKey(err, affiliationFormErrorKeys{
		AlreadyAffiliated: oaErrorJoinAlreadyAffiliated,
		NotFound:          oaErrorJoinNotFound,
		NotPending:        oaErrorJoinNotPending,
		InvalidRoles:      oaErrorJoinInvalidRoles,
		Default:           oaErrorJoinDefault,
	})
}

func taxonomyGroupMutationErrorKey(err error) string {
	if errors.Is(err, taxonomy.ErrCategoryHasSubCategories) {
		return adminTaxonomyErrorCategoryHasChildren
	}
	return taxonomyMutationErrorKey(err, adminTaxonomyErrorCategoryNotFound)
}

func taxonomyLeafMutationErrorKey(err error) string {
	var inUse subCategoryInUseError
	switch {
	case errors.As(err, &inUse):
		return subCategoryInUseKey(inUse.use)
	case errors.Is(err, errSubCategoryUseUnknown):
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
	case errors.Is(err, mongo.ErrNoDocuments):
		return notFoundKey
	default:
		log.Printf("taxonomy mutation failed: %v", err)
		return adminTaxonomyErrorSaveFailed
	}
}
