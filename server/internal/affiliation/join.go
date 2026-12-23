package affiliation

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
	"github.com/CLOSERPROJECT/attesta/server/internal/slug"
)

const (
	mailKindJoinSubmitted = "affiliation.join.submitted"
	mailKindJoinApproved  = "affiliation.join.approved"
	mailKindJoinRejected  = "affiliation.join.rejected"
)

func (a *Affiliation) RequestToJoin(ctx context.Context, user identity.User, orgSlug string, roleSlugs []string) error {
	orgSlug = strings.TrimSpace(orgSlug)
	if orgSlug == "" {
		return ErrNotFound
	}
	if err := a.ensureFreeToAsk(ctx, user); err != nil {
		return err
	}
	org, err := a.organization(ctx, orgSlug)
	if err != nil {
		return err
	}
	roles, err := requestableRoles(org, roleSlugs)
	if err != nil {
		return err
	}
	request, err := a.store.InsertJoinRequest(ctx, JoinRequest{
		RequesterUserID: strings.TrimSpace(user.ID),
		RequesterEmail:  strings.TrimSpace(user.Email),
		OrgSlug:         org.Slug,
		RoleSlugs:       roles,
		Status:          statusPending,
	})
	if err != nil {
		return err
	}
	a.notifyJoinSubmitted(ctx, request, org)
	return nil
}

// JoinRequests lists what waits for this person's answer: nothing, unless they are an Org
// admin.
func (a *Affiliation) JoinRequests(ctx context.Context, user identity.User) ([]JoinRequest, error) {
	orgSlug := strings.TrimSpace(user.OrgSlug)
	if !user.IsOrgAdmin || orgSlug == "" {
		return nil, nil
	}
	return a.store.ListPendingJoinRequestsByOrg(ctx, orgSlug)
}

// ApproveJoin leaves the request pending when the person cannot be made a member.
func (a *Affiliation) ApproveJoin(ctx context.Context, requestID primitive.ObjectID, decidedBy identity.User) error {
	request, err := a.joinRequestFor(ctx, requestID, decidedBy)
	if err != nil {
		return err
	}
	if err := a.ensureStillUnaffiliated(ctx, request.RequesterUserID); err != nil {
		return err
	}
	org, err := a.organization(ctx, request.OrgSlug)
	if err != nil {
		return err
	}
	roles, err := requestableRoles(org, request.RoleSlugs)
	if err != nil {
		return err
	}

	request.RoleSlugs = roles
	request, err = a.decideJoin(ctx, request, statusApproved, decidedBy, "")
	if err != nil {
		return err
	}
	if err := a.grant(ctx, org.Slug, request.RequesterUserID, roles, false); err != nil {
		request.Status, request.DecidedByUserID, request.DecidedAt, request.UpdatedAt = statusPending, "", time.Time{}, a.now().UTC()
		_, _ = a.store.UpdateJoinRequest(ctx, request)
		return err
	}

	a.notifyRequester(ctx, request.RequesterEmail, mail.Message{
		Kind:    mailKindJoinApproved,
		Subject: "Join request approved: " + org.Name,
		Body: fmt.Sprintf(
			"Your request to join organization %q (slug %q) was approved.\n\nOpen: %s",
			org.Name, org.Slug, a.mailer.AbsoluteURL("/my/organization"),
		),
	})
	return nil
}

func (a *Affiliation) RejectJoin(ctx context.Context, requestID primitive.ObjectID, decidedBy identity.User, reason string) error {
	request, err := a.joinRequestFor(ctx, requestID, decidedBy)
	if err != nil {
		return err
	}
	request, err = a.decideJoin(ctx, request, statusRejected, decidedBy, strings.TrimSpace(reason))
	if err != nil {
		return err
	}

	body := fmt.Sprintf("Your request to join organization %q was rejected.", request.OrgSlug)
	if request.RejectReason != "" {
		body += " Reason: " + request.RejectReason
	}
	a.notifyRequester(ctx, request.RequesterEmail, mail.Message{
		Kind:    mailKindJoinRejected,
		Subject: "Join request rejected: " + request.OrgSlug,
		Body:    body + "\n\nOpen: " + a.mailer.AbsoluteURL("/my/onboarding"),
	})
	return nil
}

// joinRequestFor answers ErrNotFound for a request to another Organization. It does not
// ask whether decidedBy is an Org admin: the caller has to.
func (a *Affiliation) joinRequestFor(ctx context.Context, requestID primitive.ObjectID, decidedBy identity.User) (JoinRequest, error) {
	request, err := loadPending(ctx, a.store.LoadJoinRequestByID, requestID, func(r *JoinRequest) string { return r.Status })
	if err != nil {
		return JoinRequest{}, err
	}
	if IsAffiliated(decidedBy) && !strings.EqualFold(strings.TrimSpace(decidedBy.OrgSlug), strings.TrimSpace(request.OrgSlug)) {
		return JoinRequest{}, ErrNotFound
	}
	return request, nil
}

func (a *Affiliation) decideJoin(ctx context.Context, request JoinRequest, status string, decidedBy identity.User, reason string) (JoinRequest, error) {
	now := a.now().UTC()
	request.Status, request.RejectReason = status, reason
	request.DecidedByUserID, request.DecidedAt, request.UpdatedAt = strings.TrimSpace(decidedBy.ID), now, now
	return a.store.UpdateJoinRequest(ctx, request)
}

// requestableRoles cleans the asked roles, which must all be in the Organization's
// catalog. Org admin is standing, not a role: nobody can ask for it.
func requestableRoles(org identity.Org, asked []string) ([]string, error) {
	roles := slug.Unique(asked)
	if len(roles) == 0 {
		return nil, ErrInvalidRoles
	}
	catalog := make(map[string]bool, len(org.Roles))
	for _, role := range org.Roles {
		if name := strings.TrimSpace(role.Slug); name != "org-admin" && name != "org_admin" {
			catalog[slug.From(role.Slug)] = true
		}
	}
	for _, role := range roles {
		if !catalog[role] {
			return nil, ErrInvalidRoles
		}
	}
	return roles, nil
}

func (a *Affiliation) notifyJoinSubmitted(ctx context.Context, request JoinRequest, org identity.Org) {
	users, err := a.identity.ListOrganizationUsers(ctx, org.Slug)
	if err != nil {
		log.Printf("affiliation mail %s: list org admins for %s failed: %v", mailKindJoinSubmitted, org.Slug, err)
		return
	}
	to := orgAdminEmails(users, "")
	if len(to) == 0 {
		log.Printf("affiliation mail %s: no org admins for %s", mailKindJoinSubmitted, org.Slug)
		return
	}
	a.notify(ctx, mail.Message{
		Kind:    mailKindJoinSubmitted,
		To:      to,
		Subject: "Join request: " + org.Name,
		Body: fmt.Sprintf(
			"Requester %s submitted a join request for organization %q (slug %q) with roles %v.\n\nOpen: %s",
			strings.TrimSpace(request.RequesterEmail), org.Name, org.Slug, request.RoleSlugs, a.mailer.AbsoluteURL("/my/organization/members"),
		),
	})
}
