package page

import "strings"

func orgPendingRowFromJoinRequest(row JoinRequestRow) PendingRow {
	return PendingRow{
		Email:        strings.TrimSpace(row.RequesterEmail),
		Roles:        RolePills(row.Roles, "sm"),
		DateLabelKey: "org_admin_requested_on",
		Date:         strings.TrimSpace(row.CreatedAt),
	}
}
