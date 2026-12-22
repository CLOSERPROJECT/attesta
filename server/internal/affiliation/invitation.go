package affiliation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
)

// Invitation offers a membership to an email address. MembershipID, OrgName and InvitedAt
// are known only once it has been sent.
type Invitation struct {
	MembershipID string
	OrgSlug      string
	OrgName      string
	Email        string
	RoleSlugs    []string
	IsOrgAdmin   bool
	InvitedAt    time.Time
}

// InvitationLink is what the link in the invitation mail carries.
type InvitationLink struct {
	TeamID       string
	MembershipID string
	UserID       string
	Secret       string
}

// Invite sends the mail with a link to acceptURL, in the name of whoever holds the
// session. Who belongs to another Organization is refused with ErrAlreadyAffiliated.
func (a *Affiliation) Invite(ctx context.Context, sessionSecret string, invitation Invitation, acceptURL string) error {
	orgSlug := strings.TrimSpace(invitation.OrgSlug)
	email := strings.ToLower(strings.TrimSpace(invitation.Email))
	if orgSlug == "" || email == "" {
		return ErrNotFound
	}
	invitee, err := a.identity.GetUserByEmail(ctx, email)
	switch {
	case errors.Is(err, identity.ErrNotFound):
		// The invitation creates the account.
	case err != nil:
		return err
	case IsAffiliated(invitee) && !strings.EqualFold(strings.TrimSpace(invitee.OrgSlug), orgSlug):
		return ErrAlreadyAffiliated
	}
	_, err = a.identity.InviteOrganizationUser(ctx, strings.TrimSpace(sessionSecret), orgSlug, email, strings.TrimSpace(acceptURL), invitation.RoleSlugs, invitation.IsOrgAdmin)
	return err
}

// Invitations lists those this person has not answered yet.
func (a *Affiliation) Invitations(ctx context.Context, user identity.User) ([]Invitation, error) {
	userID := strings.TrimSpace(user.ID)
	if userID == "" {
		return nil, nil
	}
	memberships, err := a.identity.ListUserMemberships(ctx, userID)
	if err != nil {
		return nil, err
	}
	var invitations []Invitation
	for _, membership := range memberships {
		invitation := Invitation{
			MembershipID: strings.TrimSpace(membership.ID),
			OrgSlug:      firstFilled(membership.OrgSlug, membership.TeamID),
			Email:        membership.Email,
			RoleSlugs:    membership.RoleSlugs,
			IsOrgAdmin:   membership.IsOrgAdmin,
			InvitedAt:    membership.InvitedAt,
		}
		invitation.OrgName = firstFilled(membership.OrgName, invitation.OrgSlug)
		if membership.Confirmed || invitation.MembershipID == "" || invitation.OrgSlug == "" {
			continue
		}
		invitations = append(invitations, invitation)
	}
	return invitations, nil
}

// AcceptInvitation is for someone signed in, who needs no link. The identity store can
// confirm an invitation only with the secret of its link, so this one is replaced by a
// plain membership; when that fails, the person is invited again with a link to acceptURL.
func (a *Affiliation) AcceptInvitation(ctx context.Context, user identity.User, membershipID, acceptURL string) error {
	if IsAffiliated(user) {
		return ErrAlreadyAffiliated
	}
	invitation, err := a.invitation(ctx, user, membershipID)
	if err != nil {
		return err
	}
	if err := a.identity.DeleteOrganizationMembershipAsAdmin(ctx, invitation.OrgSlug, invitation.MembershipID); err != nil {
		return err
	}
	if err := a.grant(ctx, invitation.OrgSlug, user.ID, invitation.RoleSlugs, invitation.IsOrgAdmin); err != nil {
		if email := strings.TrimSpace(user.Email); email != "" {
			_, _ = a.identity.InviteOrganizationUserAsAdmin(ctx, invitation.OrgSlug, email, strings.TrimSpace(acceptURL), invitation.RoleSlugs, invitation.IsOrgAdmin)
		}
		return err
	}
	a.forgetWaiting(ctx, user)
	return nil
}

// AcceptInvitationLink also signs the person in, and says whether they have still to
// choose a password. A link that the identity store refuses is ErrInviteAcceptFailed.
func (a *Affiliation) AcceptInvitationLink(ctx context.Context, link InvitationLink) (session identity.Session, needsPassword bool, err error) {
	teamID, membershipID := strings.TrimSpace(link.TeamID), strings.TrimSpace(link.MembershipID)
	userID, secret := strings.TrimSpace(link.UserID), strings.TrimSpace(link.Secret)
	if teamID == "" || membershipID == "" || userID == "" || secret == "" {
		return identity.Session{}, false, ErrNotFound
	}
	if err := a.ensureMayEnter(ctx, userID, teamID); err != nil {
		return identity.Session{}, false, err
	}
	session, err = a.identity.AcceptInvite(ctx, teamID, membershipID, userID, secret)
	if err != nil {
		return identity.Session{}, false, fmt.Errorf("%w: %w", ErrInviteAcceptFailed, err)
	}
	user, err := a.identity.GetCurrentUser(ctx, session.Secret)
	if err != nil {
		return session, false, nil
	}
	a.forgetWaiting(ctx, user)
	return session, !user.PasswordSet, nil
}

func (a *Affiliation) RejectInvitation(ctx context.Context, user identity.User, membershipID string) error {
	invitation, err := a.invitation(ctx, user, membershipID)
	if err != nil {
		return err
	}
	return a.identity.DeleteOrganizationMembershipAsAdmin(ctx, invitation.OrgSlug, invitation.MembershipID)
}

// CancelInvitation takes back an invitation of the Organization that nobody has accepted
// yet; the session must be an Org admin's.
func (a *Affiliation) CancelInvitation(ctx context.Context, sessionSecret, orgSlug, membershipID string) error {
	sessionSecret, orgSlug, membershipID = strings.TrimSpace(sessionSecret), strings.TrimSpace(orgSlug), strings.TrimSpace(membershipID)
	if sessionSecret == "" || orgSlug == "" || membershipID == "" {
		return ErrNotFound
	}
	memberships, err := a.identity.ListOrganizationMemberships(ctx, orgSlug)
	if err != nil {
		return err
	}
	for _, membership := range memberships {
		if strings.TrimSpace(membership.ID) != membershipID {
			continue
		}
		if membership.Confirmed || identity.IsPlatformAdmin(membership.Email) {
			return ErrNotFound
		}
		return a.RemoveMember(ctx, sessionSecret, orgSlug, membership.ID, membership.UserID)
	}
	return ErrNotFound
}

func (a *Affiliation) invitation(ctx context.Context, user identity.User, membershipID string) (Invitation, error) {
	membershipID = strings.TrimSpace(membershipID)
	if membershipID == "" {
		return Invitation{}, ErrNotFound
	}
	invitations, err := a.Invitations(ctx, user)
	if err != nil {
		return Invitation{}, err
	}
	for _, invitation := range invitations {
		if invitation.MembershipID == membershipID {
			return invitation, nil
		}
	}
	return Invitation{}, ErrNotFound
}

// ensureMayEnter lets through accounts that the identity store does not know yet.
func (a *Affiliation) ensureMayEnter(ctx context.Context, userID, teamID string) error {
	user, err := a.identity.GetUserByID(ctx, userID)
	if errors.Is(err, identity.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !IsAffiliated(user) {
		return nil
	}
	org, err := a.organization(ctx, user.OrgSlug)
	if errors.Is(err, ErrNotFound) || err == nil && strings.TrimSpace(org.ID) != teamID {
		return ErrAlreadyAffiliated
	}
	return err
}

func firstFilled(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}
