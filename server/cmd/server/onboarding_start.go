package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

const (
	pendingJoin         = "join"
	pendingOrganization = "org_creation"
)

type startView struct {
	page.Base
	JoinHref           string
	RequestOrgHref     string
	Pending            bool
	PendingKind        string
	PendingOrgName     string
	PendingRoles       string
	PendingName        string
	PendingCreated     string
	WithdrawActionHref string
	Invites            []invitationView
	InviteActionHref   string
	ErrorKey           string
	Confirmation       string
}

type invitationView struct {
	MembershipID string
	OrgName      string
	Roles        string
	InvitedAt    string
	InvitedAtISO string
	DialogAccept string
	DialogReject string
}

func (s onboardingPages) Start(w http.ResponseWriter, r *http.Request, visitor access.Verified) {
	s.renderStart(w, r, visitor.User, "")
}

func (s onboardingPages) Decide(w http.ResponseWriter, r *http.Request, visitor access.Verified) {
	if err := r.ParseForm(); err != nil {
		page.Fail(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse onboarding hub form")
		return
	}
	user, person := visitor.User, access.ForAffiliation(visitor.User)
	membershipID := strings.TrimSpace(r.FormValue("membership_id"))
	switch strings.TrimSpace(r.FormValue("intent")) {
	case "accept_invite":
		if err := s.affiliation.AcceptInvitation(r.Context(), person, membershipID, s.site.InviteURL(r)); err != nil {
			s.renderStart(w, r, user, invitationErrorKey(err))
			return
		}
		http.Redirect(w, r, page.HomePath, http.StatusSeeOther)
	case "reject_invite":
		if err := s.affiliation.RejectInvitation(r.Context(), person, membershipID); err != nil {
			s.renderStart(w, r, user, invitationErrorKey(err))
			return
		}
		http.Redirect(w, r, page.OnboardingPath, http.StatusSeeOther)
	case "withdraw":
		err := s.affiliation.Withdraw(r.Context(), person)
		switch {
		case err == nil:
			http.Redirect(w, r, page.OnboardingPath, http.StatusSeeOther)
		case errors.Is(err, affiliation.ErrNotFound):
			s.renderStart(w, r, user, "onboarding_error_withdraw_not_found")
		case errors.Is(err, affiliation.ErrWithdrawFailed):
			s.renderStart(w, r, user, "onboarding_error_withdraw_default")
		default:
			page.Fail(w, r, http.StatusInternalServerError, "failed to withdraw", err, "failed to load the pending request to withdraw for %s", user.Email)
		}
	default:
		http.Error(w, "unsupported intent", http.StatusBadRequest)
	}
}

func invitationErrorKey(err error) string {
	switch {
	case errors.Is(err, affiliation.ErrAlreadyAffiliated):
		return "onboarding_error_already_affiliated"
	case errors.Is(err, affiliation.ErrNotFound):
		return "onboarding_error_invite_not_found"
	default:
		return "onboarding_error_invite_default"
	}
}

func (s onboardingPages) renderStart(w http.ResponseWriter, r *http.Request, user *access.User, errorKey string) {
	view := startView{
		Base:               s.site.BaseFor(r, user.Person(), "onboarding_body"),
		JoinHref:           joinPath,
		RequestOrgHref:     requestPath,
		WithdrawActionHref: page.OnboardingPath,
		InviteActionHref:   page.OnboardingPath,
		ErrorKey:           errorKey,
		Confirmation:       s.site.FlashCode(r, "notice"),
	}
	person := access.ForAffiliation(user)

	invitations, err := s.affiliation.Invitations(r.Context(), person)
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load onboarding status", err, "failed to load pending invites for %s", user.Email)
		return
	}
	for i, invitation := range invitations {
		view.Invites = append(view.Invites, s.invitationView(r, i, invitation))
	}

	waiting, err := s.affiliation.Waiting(r.Context(), person)
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load onboarding status", err, "failed to load the pending request of %s", user.Email)
		return
	}
	switch {
	case waiting.Join != nil:
		org := s.organizationIfAny(r.Context(), waiting.Join.OrgSlug)
		view.Pending, view.PendingKind = true, pendingJoin
		view.PendingCreated = page.Timestamp(waiting.Join.CreatedAt)
		view.PendingRoles = roleLabels(org.Roles, waiting.Join.RoleSlugs)
		view.PendingOrgName = strings.TrimSpace(org.Name)
		if view.PendingOrgName == "" {
			view.PendingOrgName = waiting.Join.OrgSlug
		}
	case waiting.Organization != nil:
		view.Pending, view.PendingKind = true, pendingOrganization
		view.PendingCreated = page.Timestamp(waiting.Organization.CreatedAt)
		view.PendingName = waiting.Organization.ProposedName
	}

	if err := s.site.Render(w, r, "onboarding.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s onboardingPages) invitationView(r *http.Request, number int, invitation affiliation.Invitation) invitationView {
	roles := roleLabels(s.organizationIfAny(r.Context(), invitation.OrgSlug).Roles, invitation.RoleSlugs)
	if invitation.IsOrgAdmin {
		orgAdmin := s.site.Text(r, "onboarding_role_org_admin")
		if roles != "" {
			orgAdmin += ", "
		}
		roles = orgAdmin + roles
	}
	return invitationView{
		MembershipID: invitation.MembershipID,
		OrgName:      invitation.OrgName,
		Roles:        roles,
		InvitedAt:    page.Timestamp(invitation.InvitedAt),
		InvitedAtISO: untp.FormatRFC3339UTC(invitation.InvitedAt),
		DialogAccept: fmt.Sprintf("accept-invite-dialog-%d", number),
		DialogReject: fmt.Sprintf("reject-invite-dialog-%d", number),
	}
}

// organizationIfAny is only for names: without the Organization the page shows slugs, so
// no error may stop it.
func (s onboardingPages) organizationIfAny(ctx context.Context, slug string) identity.Org {
	org, err := s.organization(ctx, slug)
	if err != nil || org == nil {
		return identity.Org{}
	}
	return *org
}

func roleLabels(roles []identity.Role, slugs []string) string {
	names := make(map[string]string, len(roles))
	for _, role := range roles {
		names[strings.TrimSpace(role.Slug)] = strings.TrimSpace(role.Name)
	}
	var labels []string
	for _, slug := range slugs {
		slug = strings.TrimSpace(slug)
		if slug == "" {
			continue
		}
		label := names[slug]
		if label == "" {
			label = slug
		}
		labels = append(labels, label)
	}
	return strings.Join(labels, ", ")
}
