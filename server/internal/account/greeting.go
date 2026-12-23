package account

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

const leavePath = "/my/leave-organization"

func (s Pages) AccountMenu(visitor identity.User) page.AccountMenu {
	ctx := context.Background()
	user := access.FromPage(visitor)
	menu := page.AccountMenu{ShowLogout: true}
	var err error
	if menu.ShowAdminLink, err = s.guards.MayOpenPlatformConsole(ctx, user); err != nil {
		log.Printf("cerbos check failed for platform admin navigation: %v", err)
	}
	if menu.ShowMyOrgLink, err = s.guards.MayOpenOrgConsole(ctx, user); err != nil {
		log.Printf("cerbos check failed for organization navigation: %v", err)
	}
	if !affiliation.IsAffiliated(visitor) {
		return menu
	}
	menu.ShowAccountSettings = true
	menu.LeavePath = leavePath
	menu.CanLeave = s.affiliation.CanLeave(ctx, visitor)
	if !menu.CanLeave {
		menu.LeaveReason = "admin_policy_sole_org_admin_leave"
	}
	menu.AccountOrgName = s.organizationName(ctx, visitor.OrgSlug)
	return menu
}

// organizationName is the slug when the name cannot be found.
func (s Pages) organizationName(ctx context.Context, orgSlug string) string {
	org, err := s.people.GetOrganizationBySlug(ctx, orgSlug)
	if err != nil || org == nil {
		return orgSlug
	}
	return cmp.Or(strings.TrimSpace(org.Name), orgSlug)
}

// Attention says which requests wait for the visitor's answer.
func (s Pages) Attention(ctx context.Context, visitor identity.User) (page.Attention, error) {
	switch {
	case visitor.IsPlatformAdmin:
		requests, err := s.affiliation.OrganizationCreationRequests(ctx)
		if err != nil {
			return page.Attention{}, fmt.Errorf("org-creation attention check failed for %s: %w", visitor.Email, err)
		}
		found := len(requests) > 0
		return page.Attention{HasAttention: found, HasOrgCreationAttention: found}, nil
	case visitor.ID == "": // an email is no key to memberships
		return page.Attention{}, nil
	case affiliation.IsAffiliated(visitor):
		requests, err := s.affiliation.JoinRequests(ctx, visitor)
		if err != nil {
			return page.Attention{}, fmt.Errorf("join attention check failed for %s: %w", visitor.Email, err)
		}
		found := len(requests) > 0
		return page.Attention{HasAttention: found, HasJoinRequestAttention: found}, nil
	default:
		invitations, err := s.affiliation.Invitations(ctx, visitor)
		if err != nil {
			return page.Attention{}, fmt.Errorf("attention check failed for %s: %w", visitor.Email, err)
		}
		return page.Attention{HasAttention: len(invitations) > 0}, nil
	}
}
