package page

import (
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
)

// JoinRequestRow is a request to join an Organization, in its console and on /my.
type JoinRequestRow struct {
	ID             string
	RequesterEmail string
	Roles          []RoleOption
	CreatedAt      string
}

func JoinRequestRows(requests []affiliation.JoinRequest, roles []identity.Role) []JoinRequestRow {
	rows := make([]JoinRequestRow, 0, len(requests))
	for _, request := range requests {
		rows = append(rows, JoinRequestRow{
			ID:             request.ID.Hex(),
			RequesterEmail: strings.TrimSpace(request.RequesterEmail),
			Roles:          RoleOptionsFor(request.RoleSlugs, roles),
			CreatedAt:      Timestamp(request.CreatedAt),
		})
	}
	return rows
}

// OrganizationRequestRow is a request for a new Organization, in the Platform Admin console
// and on /my.
type OrganizationRequestRow struct {
	ID             string
	RequesterEmail string
	ProposedName   string
	ProposedSlug   string
	CreatedAt      string
	CreatedAtISO   string
}

func OrganizationRequestRows(requests []affiliation.OrganizationCreationRequest) []OrganizationRequestRow {
	rows := make([]OrganizationRequestRow, 0, len(requests))
	for _, request := range requests {
		rows = append(rows, OrganizationRequestRow{
			ID:             request.ID.Hex(),
			RequesterEmail: strings.TrimSpace(request.RequesterEmail),
			ProposedName:   strings.TrimSpace(request.ProposedName),
			ProposedSlug:   strings.TrimSpace(request.ProposedSlug),
			CreatedAt:      Timestamp(request.CreatedAt),
			CreatedAtISO:   request.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	return rows
}
