package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

// siteMembers answers what the pages ask about a visitor's Organization and account.
type siteMembers struct {
	people      identity.Store
	affiliation *affiliation.Affiliation
	guards      access.Guards
}

func (m siteMembers) AccountMenu(visitor identity.User) page.AccountMenu {
	ctx := context.Background()
	user := access.FromPage(visitor)
	menu := page.AccountMenu{ShowLogout: true}
	var err error
	if menu.ShowAdminLink, err = m.guards.MayOpenPlatformConsole(ctx, user); err != nil {
		logCapabilityCheckError(err, "cerbos check failed for platform admin navigation")
	}
	if menu.ShowMyOrgLink, err = m.guards.MayOpenOrgConsole(ctx, user); err != nil {
		logCapabilityCheckError(err, "cerbos check failed for organization navigation")
	}
	if !affiliation.IsAffiliated(visitor) {
		return menu
	}
	menu.ShowAccountSettings = true
	menu.LeavePath = leaveOrganizationPath()
	menu.CanLeave = m.affiliation.CanLeave(ctx, visitor)
	if !menu.CanLeave {
		menu.LeaveReason = adminPolicySoleOrgAdminLeave
	}
	menu.AccountOrgName = m.organizationName(ctx, visitor.OrgSlug)
	return menu
}

// organizationName is the slug when the name cannot be found.
func (m siteMembers) organizationName(ctx context.Context, orgSlug string) string {
	if m.people == nil {
		return orgSlug
	}
	org, err := m.people.GetOrganizationBySlug(ctx, orgSlug)
	if err != nil || org == nil {
		return orgSlug
	}
	return firstNonEmpty(strings.TrimSpace(org.Name), orgSlug)
}

func (m siteMembers) Attention(ctx context.Context, visitor identity.User) (page.Attention, error) {
	switch {
	case visitor.IsPlatformAdmin:
		requests, err := m.affiliation.OrganizationCreationRequests(ctx)
		if err != nil {
			return page.Attention{}, fmt.Errorf("org-creation attention check failed for %s: %w", visitor.Email, err)
		}
		found := len(requests) > 0
		return page.Attention{HasAttention: found, HasOrgCreationAttention: found}, nil
	case visitor.ID == "": // an email is no key to memberships
		return page.Attention{}, nil
	case affiliation.IsAffiliated(visitor):
		requests, err := m.affiliation.JoinRequests(ctx, visitor)
		if err != nil {
			return page.Attention{}, fmt.Errorf("join attention check failed for %s: %w", visitor.Email, err)
		}
		found := len(requests) > 0
		return page.Attention{HasAttention: found, HasJoinRequestAttention: found}, nil
	default:
		invitations, err := m.affiliation.Invitations(ctx, visitor)
		if err != nil {
			return page.Attention{}, fmt.Errorf("attention check failed for %s: %w", visitor.Email, err)
		}
		return page.Attention{HasAttention: len(invitations) > 0}, nil
	}
}

func leaveOrganizationPath() string {
	return "/my/leave-organization"
}
