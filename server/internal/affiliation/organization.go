package affiliation

import (
	"context"
	"errors"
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
	mailKindOrgCreationSubmitted = "affiliation.organization_creation.submitted"
	mailKindOrgCreationApproved  = "affiliation.organization_creation.approved"
	mailKindOrgCreationRejected  = "affiliation.organization_creation.rejected"
)

func (a *Affiliation) RequestOrganization(ctx context.Context, user identity.User, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return ErrInvalidName
	}
	proposedSlug := slug.From(name)
	if err := a.ensureFreeToAsk(ctx, user); err != nil {
		return err
	}
	if err := a.ensureSlugFree(ctx, proposedSlug); err != nil {
		return err
	}
	if _, err := a.store.InsertOrganizationCreationRequest(ctx, OrganizationCreationRequest{
		RequesterUserID: strings.TrimSpace(user.ID),
		RequesterEmail:  strings.TrimSpace(user.Email),
		ProposedName:    name,
		ProposedSlug:    proposedSlug,
		Status:          statusPending,
	}); err != nil {
		return err
	}

	if len(a.platformAdminEmails) > 0 {
		a.notify(ctx, mail.Message{
			Kind:    mailKindOrgCreationSubmitted,
			To:      append([]string(nil), a.platformAdminEmails...),
			Subject: "Organization creation request: " + name,
			Body: fmt.Sprintf(
				"Requester %s submitted an organization creation request for %q (slug %q).\n\nOpen: %s",
				strings.TrimSpace(user.Email), name, proposedSlug, a.mailer.AbsoluteURL("/admin/organizations"),
			),
		})
	}
	return nil
}

// OrganizationCreationRequests lists what waits for the Platform Admin's answer.
func (a *Affiliation) OrganizationCreationRequests(ctx context.Context) ([]OrganizationCreationRequest, error) {
	return a.store.ListPendingOrganizationCreationRequests(ctx)
}

// ApproveOrganization creates the Organization with the person who asked as its Org
// admin. When either fails, the request is pending again and no Organization is left
// behind.
func (a *Affiliation) ApproveOrganization(ctx context.Context, requestID primitive.ObjectID, decidedBy identity.User) error {
	request, err := a.creationRequest(ctx, requestID)
	if err != nil {
		return err
	}
	if err := a.ensureStillUnaffiliated(ctx, request.RequesterUserID); err != nil {
		return err
	}
	if err := a.ensureSlugFree(ctx, request.ProposedSlug); err != nil {
		return err
	}
	request, err = a.decideOrganization(ctx, request, statusApproved, decidedBy, "")
	if err != nil {
		return err
	}

	org, err := a.identity.CreateOrganizationAsAdmin(ctx, request.ProposedName)
	if err != nil {
		a.reopenOrganization(ctx, request)
		return err
	}
	if err := a.grant(ctx, org.Slug, request.RequesterUserID, nil, true); err != nil {
		a.reopenOrganization(ctx, request)
		if created := strings.TrimSpace(org.Slug); created != "" {
			_ = a.identity.DeleteOrganizationAsAdmin(ctx, created)
		}
		return err
	}

	a.notifyRequester(ctx, request.RequesterEmail, mail.Message{
		Kind:    mailKindOrgCreationApproved,
		Subject: "Organization creation approved: " + request.ProposedName,
		Body: fmt.Sprintf(
			"Your request to create organization %q (slug %q) was approved.\n\nOpen: %s",
			request.ProposedName, request.ProposedSlug, a.mailer.AbsoluteURL("/my/organization"),
		),
	})
	return nil
}

func (a *Affiliation) RejectOrganization(ctx context.Context, requestID primitive.ObjectID, decidedBy identity.User, reason string) error {
	request, err := a.creationRequest(ctx, requestID)
	if err != nil {
		return err
	}
	request, err = a.decideOrganization(ctx, request, statusRejected, decidedBy, strings.TrimSpace(reason))
	if err != nil {
		return err
	}

	body := fmt.Sprintf(
		"Your request to create organization %q (slug %q) was rejected.",
		request.ProposedName, request.ProposedSlug,
	)
	if request.RejectReason != "" {
		body += " Reason: " + request.RejectReason
	}
	a.notifyRequester(ctx, request.RequesterEmail, mail.Message{
		Kind:    mailKindOrgCreationRejected,
		Subject: "Organization creation rejected: " + request.ProposedName,
		Body:    body + "\n\nOpen: " + a.mailer.AbsoluteURL("/my/onboarding"),
	})
	return nil
}

// DeleteOrganization ends every member's affiliation too. Appwrite deletes the
// memberships with the Organization but leaves the roles on the accounts, so they are
// taken away here; an account where that fails is logged and does not stop the rest.
func (a *Affiliation) DeleteOrganization(ctx context.Context, orgSlug string) error {
	orgSlug = strings.TrimSpace(orgSlug)
	if orgSlug == "" {
		return ErrNotFound
	}
	memberships, err := a.identity.ListOrganizationMembershipsLite(ctx, identity.Org{Slug: orgSlug})
	if err != nil {
		return err
	}
	if err := a.identity.DeleteOrganizationAsAdmin(ctx, orgSlug); err != nil {
		return err
	}
	done := map[string]bool{"": true}
	for _, membership := range memberships {
		userID := strings.TrimSpace(membership.UserID)
		if done[userID] {
			continue
		}
		done[userID] = true
		if err := a.stripRoles(ctx, userID); err != nil {
			log.Printf("affiliation: strip labels after deleting org %s user %s: %v", orgSlug, userID, err)
		}
	}
	return nil
}

func (a *Affiliation) creationRequest(ctx context.Context, requestID primitive.ObjectID) (OrganizationCreationRequest, error) {
	return loadPending(ctx, a.store.LoadOrganizationCreationRequestByID, requestID, func(r *OrganizationCreationRequest) string { return r.Status })
}

func (a *Affiliation) decideOrganization(ctx context.Context, request OrganizationCreationRequest, status string, decidedBy identity.User, reason string) (OrganizationCreationRequest, error) {
	now := a.now().UTC()
	request.Status, request.RejectReason = status, reason
	request.DecidedByUserID, request.DecidedAt, request.UpdatedAt = strings.TrimSpace(decidedBy.ID), now, now
	return a.store.UpdateOrganizationCreationRequest(ctx, request)
}

func (a *Affiliation) reopenOrganization(ctx context.Context, request OrganizationCreationRequest) {
	request.Status, request.DecidedByUserID, request.DecidedAt, request.UpdatedAt = statusPending, "", time.Time{}, a.now().UTC()
	_, _ = a.store.UpdateOrganizationCreationRequest(ctx, request)
}

func (a *Affiliation) ensureSlugFree(ctx context.Context, orgSlug string) error {
	switch _, err := a.organization(ctx, orgSlug); {
	case err == nil:
		return ErrOrganizationSlugExists
	case errors.Is(err, ErrNotFound):
		return nil
	default:
		return err
	}
}
