package affiliation

import (
	"context"
	"fmt"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
)

const mailKindMemberLeft = "affiliation.member.left"

// CanLoseOrgAdmin says whether one Org admin among these members may leave or become a
// plain member: only when another one stays. The Platform Admin does not count.
func CanLoseOrgAdmin(members []identity.User) bool {
	admins := 0
	for _, member := range members {
		if member.IsOrgAdmin && !identity.IsPlatformAdmin(member.Email) {
			admins++
		}
	}
	return admins > 1
}

// CanLeave is for showing the choice. It says yes when it cannot find out, because Leave
// checks again.
func (a *Affiliation) CanLeave(ctx context.Context, user identity.User) bool {
	if !user.IsOrgAdmin {
		return true
	}
	members, err := a.identity.ListOrganizationUsers(ctx, strings.TrimSpace(user.OrgSlug))
	return err != nil || CanLoseOrgAdmin(members)
}

// Leave believes the session, not user, about where the person belongs and as what: user
// may be out of date.
func (a *Affiliation) Leave(ctx context.Context, sessionSecret string, user identity.User) error {
	if !IsAffiliated(user) {
		return ErrNotAffiliated
	}
	current, err := a.identity.GetCurrentUser(ctx, sessionSecret)
	if err != nil {
		return err
	}
	if strings.TrimSpace(current.ID) != strings.TrimSpace(user.ID) {
		return identity.ErrUnauthorized
	}
	if !IsAffiliated(current) {
		return ErrNotAffiliated
	}

	orgSlug := strings.TrimSpace(current.OrgSlug)
	// For a plain member only the mail needs the list, so its error does not matter.
	members, listErr := a.identity.ListOrganizationUsers(ctx, orgSlug)
	if current.IsOrgAdmin && listErr != nil {
		return listErr
	}
	if current.IsOrgAdmin && !CanLoseOrgAdmin(members) {
		return ErrSoleOrgAdmin
	}

	membershipID := strings.TrimSpace(current.MembershipID)
	if membershipID == "" {
		return identity.ErrNotFound
	}
	if err := a.RemoveMember(ctx, sessionSecret, orgSlug, membershipID, current.ID); err != nil {
		return err
	}
	a.notifyMemberLeft(ctx, orgSlug, current, members)
	return nil
}

// RemoveMember does not ask whether the last Org admin goes. The session must be an Org
// admin's, or the member's own.
func (a *Affiliation) RemoveMember(ctx context.Context, sessionSecret, orgSlug, membershipID, userID string) error {
	if err := a.identity.DeleteOrganizationMembership(ctx, sessionSecret, orgSlug, membershipID); err != nil {
		return err
	}
	return a.stripRoles(ctx, userID)
}

func (a *Affiliation) notifyMemberLeft(ctx context.Context, orgSlug string, leaver identity.User, members []identity.User) {
	to := orgAdminEmails(members, leaver.ID)
	if len(to) == 0 {
		return
	}
	orgName := orgSlug
	if org, err := a.organization(ctx, orgSlug); err == nil {
		orgName = firstFilled(org.Name, orgSlug)
	}
	a.notify(ctx, mail.Message{
		Kind:    mailKindMemberLeft,
		To:      to,
		Subject: "Member left: " + orgName,
		Body: fmt.Sprintf(
			"%s left organization %q (slug %q).\n\nOpen: %s",
			firstFilled(leaver.Email, leaver.ID), orgName, orgSlug, a.mailer.AbsoluteURL("/my/organization/members"),
		),
	})
}
