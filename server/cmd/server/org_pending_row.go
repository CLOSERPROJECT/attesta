package main

import "strings"

func orgPendingRowFromJoinRequest(row OrgAdminJoinRequestRow) OrgPendingRowView {
	return OrgPendingRowView{
		Email:        strings.TrimSpace(row.RequesterEmail),
		Roles:        rolePillRowFromOrgAdminOptions(row.Roles, "sm"),
		DateLabelKey: "org_admin_requested_on",
		Date:         strings.TrimSpace(row.CreatedAt),
	}
}
