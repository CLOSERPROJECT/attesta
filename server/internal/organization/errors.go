package organization

import (
	"errors"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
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

func joinDecisionErrorKey(err error) string {
	switch {
	case errors.Is(err, affiliation.ErrAlreadyAffiliated):
		return oaErrorJoinAlreadyAffiliated
	case errors.Is(err, affiliation.ErrNotFound):
		return oaErrorJoinNotFound
	case errors.Is(err, affiliation.ErrNotPending):
		return oaErrorJoinNotPending
	case errors.Is(err, affiliation.ErrInvalidRoles):
		return oaErrorJoinInvalidRoles
	default:
		return oaErrorJoinDefault
	}
}
