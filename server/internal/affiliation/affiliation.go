// Package affiliation decides who belongs to which Organization: asking to join or
// to create one, invitations, leaving, and which of these wait for somebody.
package affiliation

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
	"github.com/CLOSERPROJECT/attesta/server/internal/slug"
)

// Domain errors for affiliation submit/approve/reject/leave flows.
var (
	ErrAlreadyAffiliated      = errors.New("affiliation: already affiliated")
	ErrPendingExists          = errors.New("affiliation: pending request exists")
	ErrNotFound               = errors.New("affiliation: request not found")
	ErrNotPending             = errors.New("affiliation: request is not pending")
	ErrInvalidName            = errors.New("affiliation: organization name is required")
	ErrInvalidRoles           = errors.New("affiliation: invalid roles")
	ErrOrganizationSlugExists = errors.New("affiliation: organization slug already exists")
	ErrNotAffiliated          = errors.New("affiliation: not affiliated")
	ErrSoleOrgAdmin           = errors.New("affiliation: sole organization admin")
	ErrInviteAcceptFailed     = errors.New("affiliation: invite accept failed")
)

const (
	mailKindOrgCreationSubmitted = "affiliation.organization_creation.submitted"
	mailKindOrgCreationApproved  = "affiliation.organization_creation.approved"
	mailKindOrgCreationRejected  = "affiliation.organization_creation.rejected"
	mailKindJoinSubmitted        = "affiliation.join.submitted"
	mailKindJoinApproved         = "affiliation.join.approved"
	mailKindJoinRejected         = "affiliation.join.rejected"
	mailKindMemberLeft           = "affiliation.member.left"
)

type Status string

const (
	StatusPending  Status = "pending"
	StatusApproved Status = "approved"
	StatusRejected Status = "rejected"
)

type JoinRequest struct {
	ID              primitive.ObjectID `bson:"_id,omitempty"`
	RequesterUserID string             `bson:"requesterUserId"`
	RequesterEmail  string             `bson:"requesterEmail"`
	OrgSlug         string             `bson:"orgSlug"`
	RoleSlugs       []string           `bson:"roleSlugs,omitempty"`
	Status          Status             `bson:"status"`
	RejectReason    string             `bson:"rejectReason,omitempty"`
	DecidedByUserID string             `bson:"decidedByUserId,omitempty"`
	CreatedAt       time.Time          `bson:"createdAt"`
	UpdatedAt       time.Time          `bson:"updatedAt"`
	DecidedAt       time.Time          `bson:"decidedAt,omitempty"`
}

type OrganizationCreationRequest struct {
	ID              primitive.ObjectID `bson:"_id,omitempty"`
	RequesterUserID string             `bson:"requesterUserId"`
	RequesterEmail  string             `bson:"requesterEmail"`
	ProposedName    string             `bson:"proposedName"`
	ProposedSlug    string             `bson:"proposedSlug"`
	Status          Status             `bson:"status"`
	RejectReason    string             `bson:"rejectReason,omitempty"`
	DecidedByUserID string             `bson:"decidedByUserId,omitempty"`
	CreatedAt       time.Time          `bson:"createdAt"`
	UpdatedAt       time.Time          `bson:"updatedAt"`
	DecidedAt       time.Time          `bson:"decidedAt,omitempty"`
}

// Store is the persistence port for join and organization-creation intents.
// Pending list methods return status==pending only; list-all is not part of this port.
type Store interface {
	InsertJoinRequest(ctx context.Context, req JoinRequest) (JoinRequest, error)
	LoadJoinRequestByID(ctx context.Context, id primitive.ObjectID) (*JoinRequest, error)
	UpdateJoinRequest(ctx context.Context, req JoinRequest) (JoinRequest, error)
	DeleteJoinRequest(ctx context.Context, id primitive.ObjectID) error
	FindPendingJoinRequestByUser(ctx context.Context, userID string) (*JoinRequest, error)
	ListPendingJoinRequestsByOrg(ctx context.Context, orgSlug string) ([]JoinRequest, error)

	InsertOrganizationCreationRequest(ctx context.Context, req OrganizationCreationRequest) (OrganizationCreationRequest, error)
	LoadOrganizationCreationRequestByID(ctx context.Context, id primitive.ObjectID) (*OrganizationCreationRequest, error)
	UpdateOrganizationCreationRequest(ctx context.Context, req OrganizationCreationRequest) (OrganizationCreationRequest, error)
	DeleteOrganizationCreationRequest(ctx context.Context, id primitive.ObjectID) error
	FindPendingOrganizationCreationRequestByUser(ctx context.Context, userID string) (*OrganizationCreationRequest, error)
	ListPendingOrganizationCreationRequests(ctx context.Context) ([]OrganizationCreationRequest, error)
}

// Affiliation owns affiliation-domain queries and join / organization-creation /
// leave / invitation commands.
type Affiliation struct {
	identity                  identity.Store
	store                     Store
	mailer                    mail.Mailer
	now                       func() time.Time
	platformAdminNotifyEmails []string
}

func New(identity identity.Store, store Store, mailer mail.Mailer, now func() time.Time, platformAdminNotifyEmails []string) *Affiliation {
	if mailer == nil {
		mailer = mail.Discard
	}
	if now == nil {
		now = time.Now
	}
	return &Affiliation{
		identity:                  identity,
		store:                     store,
		mailer:                    mailer,
		now:                       now,
		platformAdminNotifyEmails: normalizePlatformAdminNotifyEmails(platformAdminNotifyEmails),
	}
}

func normalizePlatformAdminNotifyEmails(emails []string) []string {
	if len(emails) == 0 {
		return nil
	}
	out := make([]string, 0, len(emails))
	for _, email := range emails {
		email = strings.TrimSpace(email)
		if email == "" {
			continue
		}
		out = append(out, email)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (a *Affiliation) IsAffiliated(user identity.User) bool {
	return strings.TrimSpace(user.OrgSlug) != ""
}

// ensureInviteOrgSlugCompatible returns nil when user may be invited into orgSlug.
// Unaffiliated users are always compatible; affiliated users must already match orgSlug.
func (a *Affiliation) ensureInviteOrgSlugCompatible(user identity.User, orgSlug string) error {
	if !a.IsAffiliated(user) {
		return nil
	}
	if strings.EqualFold(strings.TrimSpace(user.OrgSlug), strings.TrimSpace(orgSlug)) {
		return nil
	}
	return ErrAlreadyAffiliated
}

// ensureInviteAcceptCompatible blocks affiliated users from accepting invites into a different org.
// Unaffiliated users and GetUserByID not-found (new invitees) are allowed through.
func (a *Affiliation) ensureInviteAcceptCompatible(ctx context.Context, userID, teamID string) error {
	user, err := a.identity.GetUserByID(ctx, userID)
	switch {
	case err == nil:
		// continue
	case errors.Is(err, identity.ErrNotFound):
		return nil
	default:
		return err
	}
	if !a.IsAffiliated(user) {
		return nil
	}
	org, err := a.identity.GetOrganizationBySlug(ctx, user.OrgSlug)
	switch {
	case err == nil:
		// continue
	case errors.Is(err, identity.ErrNotFound):
		return ErrAlreadyAffiliated
	default:
		return err
	}
	if org == nil || strings.TrimSpace(org.ID) != teamID {
		return ErrAlreadyAffiliated
	}
	return nil
}

// DeleteOrganization removes an organization as platform admin and clears former
// members' managed labels. Appwrite deletes team memberships with the team; labels
// do not cascade, so without this step founders keep org-admin/role labels after
// delete. Ghost memberships (team gone, ListMemberships stale) can also leave
// OrgSlug set until identity resolve clears it.
func (a *Affiliation) DeleteOrganization(ctx context.Context, orgSlug string) error {
	orgSlug = strings.TrimSpace(orgSlug)
	if orgSlug == "" {
		return ErrNotFound
	}
	memberships, err := a.identity.ListOrganizationMembershipsLite(ctx, identity.Org{Slug: orgSlug})
	if err != nil {
		return err
	}
	userIDs := make([]string, 0, len(memberships))
	seen := map[string]struct{}{}
	for _, m := range memberships {
		uid := strings.TrimSpace(m.UserID)
		if uid == "" {
			continue
		}
		if _, ok := seen[uid]; ok {
			continue
		}
		seen[uid] = struct{}{}
		userIDs = append(userIDs, uid)
	}
	if err := a.identity.DeleteOrganizationAsAdmin(ctx, orgSlug); err != nil {
		return err
	}
	for _, userID := range userIDs {
		if err := a.stripManagedIdentityLabels(ctx, userID); err != nil && !errors.Is(err, identity.ErrNotFound) {
			log.Printf("affiliation: strip labels after deleting org %s user %s: %v", orgSlug, userID, err)
		}
	}
	return nil
}

func (a *Affiliation) PendingJoinRequestForUser(ctx context.Context, userID string) (*JoinRequest, error) {
	return a.store.FindPendingJoinRequestByUser(ctx, userID)
}

func (a *Affiliation) PendingOrganizationCreationRequestForUser(ctx context.Context, userID string) (*OrganizationCreationRequest, error) {
	return a.store.FindPendingOrganizationCreationRequestByUser(ctx, userID)
}

// WithdrawPendingJoinRequest deletes the caller's pending join request (as if never submitted).
func (a *Affiliation) WithdrawPendingJoinRequest(ctx context.Context, user identity.User) error {
	uid := strings.TrimSpace(user.ID)
	if uid == "" {
		return ErrNotFound
	}
	pending, err := a.PendingJoinRequestForUser(ctx, uid)
	if err != nil {
		return err
	}
	if pending == nil {
		return ErrNotFound
	}
	if pending.Status != StatusPending {
		return ErrNotPending
	}
	if err := a.store.DeleteJoinRequest(ctx, pending.ID); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

// WithdrawPendingOrganizationCreationRequest deletes the caller's pending org-creation request.
func (a *Affiliation) WithdrawPendingOrganizationCreationRequest(ctx context.Context, user identity.User) error {
	uid := strings.TrimSpace(user.ID)
	if uid == "" {
		return ErrNotFound
	}
	pending, err := a.PendingOrganizationCreationRequestForUser(ctx, uid)
	if err != nil {
		return err
	}
	if pending == nil {
		return ErrNotFound
	}
	if pending.Status != StatusPending {
		return ErrNotPending
	}
	if err := a.store.DeleteOrganizationCreationRequest(ctx, pending.ID); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return ErrNotFound
		}
		return err
	}
	return nil
}

func (a *Affiliation) HasPendingAffiliationIntent(ctx context.Context, userID string) (bool, error) {
	join, err := a.PendingJoinRequestForUser(ctx, userID)
	if err != nil {
		return false, err
	}
	if join != nil {
		return true, nil
	}
	orgReq, err := a.PendingOrganizationCreationRequestForUser(ctx, userID)
	if err != nil {
		return false, err
	}
	return orgReq != nil, nil
}

// PendingInvite is an unconfirmed Appwrite team membership offered to the user.
type PendingInvite struct {
	MembershipID string
	OrgSlug      string
	OrgName      string
	RoleSlugs    []string
	IsOrgAdmin   bool
	InvitedAt    time.Time
}

func (a *Affiliation) ListPendingInvitesForUser(ctx context.Context, userID string) ([]PendingInvite, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" || a.identity == nil {
		return nil, nil
	}
	memberships, err := a.identity.ListUserMemberships(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]PendingInvite, 0)
	for _, membership := range memberships {
		if membership.Confirmed {
			continue
		}
		orgSlug := strings.TrimSpace(membership.OrgSlug)
		if orgSlug == "" {
			orgSlug = strings.TrimSpace(membership.TeamID)
		}
		if orgSlug == "" || strings.TrimSpace(membership.ID) == "" {
			continue
		}
		orgName := strings.TrimSpace(membership.OrgName)
		if orgName == "" {
			orgName = orgSlug
		}
		out = append(out, PendingInvite{
			MembershipID: strings.TrimSpace(membership.ID),
			OrgSlug:      orgSlug,
			OrgName:      orgName,
			RoleSlugs:    append([]string(nil), membership.RoleSlugs...),
			IsOrgAdmin:   membership.IsOrgAdmin,
			InvitedAt:    membership.InvitedAt,
		})
	}
	return out, nil
}

func (a *Affiliation) findPendingInvite(ctx context.Context, userID, membershipID string) (PendingInvite, error) {
	membershipID = strings.TrimSpace(membershipID)
	if membershipID == "" {
		return PendingInvite{}, ErrNotFound
	}
	invites, err := a.ListPendingInvitesForUser(ctx, userID)
	if err != nil {
		return PendingInvite{}, err
	}
	for _, invite := range invites {
		if invite.MembershipID == membershipID {
			return invite, nil
		}
	}
	return PendingInvite{}, ErrNotFound
}

// RejectPendingInvite deletes an unconfirmed invite membership for the current user.
func (a *Affiliation) RejectPendingInvite(ctx context.Context, user identity.User, membershipID string) error {
	invite, err := a.findPendingInvite(ctx, user.ID, membershipID)
	if err != nil {
		return err
	}
	return a.identity.DeleteOrganizationMembershipAsAdmin(ctx, invite.OrgSlug, invite.MembershipID)
}

func (a *Affiliation) SubmitJoinRequest(ctx context.Context, user identity.User, orgSlug string, roleSlugs []string) (JoinRequest, error) {
	orgSlug = strings.TrimSpace(orgSlug)
	if orgSlug == "" {
		return JoinRequest{}, ErrNotFound
	}
	if a.IsAffiliated(user) {
		return JoinRequest{}, ErrAlreadyAffiliated
	}
	pending, err := a.HasPendingAffiliationIntent(ctx, user.ID)
	if err != nil {
		return JoinRequest{}, err
	}
	if pending {
		return JoinRequest{}, ErrPendingExists
	}

	org, err := a.loadOrganizationBySlug(ctx, orgSlug)
	if err != nil {
		return JoinRequest{}, err
	}
	roles, err := validateJoinRequestRoles(org, roleSlugs)
	if err != nil {
		return JoinRequest{}, err
	}

	saved, err := a.store.InsertJoinRequest(ctx, JoinRequest{
		RequesterUserID: strings.TrimSpace(user.ID),
		RequesterEmail:  strings.TrimSpace(user.Email),
		OrgSlug:         org.Slug,
		RoleSlugs:       roles,
		Status:          StatusPending,
	})
	if err != nil {
		return JoinRequest{}, err
	}

	a.notifyJoinSubmitted(ctx, saved, org)
	return saved, nil
}

func (a *Affiliation) ListPendingJoinRequests(ctx context.Context, orgSlug string) ([]JoinRequest, error) {
	return a.store.ListPendingJoinRequestsByOrg(ctx, strings.TrimSpace(orgSlug))
}

func (a *Affiliation) ApproveJoinRequest(ctx context.Context, requestID primitive.ObjectID, decidedBy identity.User) (JoinRequest, error) {
	req, err := a.loadPendingJoinRequest(ctx, requestID)
	if err != nil {
		return JoinRequest{}, err
	}
	if err := ensureDeciderOrgMatches(decidedBy, req.OrgSlug); err != nil {
		return JoinRequest{}, err
	}

	requester, err := a.identity.GetUserByID(ctx, req.RequesterUserID)
	if err != nil {
		return JoinRequest{}, err
	}
	if a.IsAffiliated(requester) {
		return JoinRequest{}, ErrAlreadyAffiliated
	}

	org, err := a.loadOrganizationBySlug(ctx, req.OrgSlug)
	if err != nil {
		return JoinRequest{}, err
	}
	roles, err := validateJoinRequestRoles(org, req.RoleSlugs)
	if err != nil {
		return JoinRequest{}, err
	}

	now := a.now().UTC()
	req.Status = StatusApproved
	req.RoleSlugs = roles
	req.RejectReason = ""
	req.DecidedByUserID = strings.TrimSpace(decidedBy.ID)
	req.DecidedAt = now
	req.UpdatedAt = now
	updated, err := a.store.UpdateJoinRequest(ctx, req)
	if err != nil {
		return JoinRequest{}, err
	}

	if err := a.grantOrganizationMembership(ctx, org.Slug, req.RequesterUserID, roles, false); err != nil {
		_ = a.compensateJoinRequestToPending(ctx, updated)
		return JoinRequest{}, err
	}

	if email := strings.TrimSpace(updated.RequesterEmail); email != "" {
		a.notify(ctx, mail.Message{
			Kind:    mailKindJoinApproved,
			To:      []string{email},
			Subject: "Join request approved: " + org.Name,
			Body: fmt.Sprintf(
				"Your request to join organization %q (slug %q) was approved.\n\nOpen: %s",
				org.Name, org.Slug, a.actionURL("/my/organization"),
			),
		})
	}
	return updated, nil
}

func (a *Affiliation) RejectJoinRequest(ctx context.Context, requestID primitive.ObjectID, decidedBy identity.User, reason string) (JoinRequest, error) {
	req, err := a.loadPendingJoinRequest(ctx, requestID)
	if err != nil {
		return JoinRequest{}, err
	}
	if err := ensureDeciderOrgMatches(decidedBy, req.OrgSlug); err != nil {
		return JoinRequest{}, err
	}

	now := a.now().UTC()
	req.Status = StatusRejected
	req.RejectReason = strings.TrimSpace(reason)
	req.DecidedByUserID = strings.TrimSpace(decidedBy.ID)
	req.DecidedAt = now
	req.UpdatedAt = now
	updated, err := a.store.UpdateJoinRequest(ctx, req)
	if err != nil {
		return JoinRequest{}, err
	}

	if email := strings.TrimSpace(updated.RequesterEmail); email != "" {
		body := fmt.Sprintf(
			"Your request to join organization %q was rejected.",
			updated.OrgSlug,
		)
		if updated.RejectReason != "" {
			body += " Reason: " + updated.RejectReason
		}
		body += "\n\nOpen: " + a.actionURL("/my/onboarding")
		a.notify(ctx, mail.Message{
			Kind:    mailKindJoinRejected,
			To:      []string{email},
			Subject: "Join request rejected: " + updated.OrgSlug,
			Body:    body,
		})
	}
	return updated, nil
}

func (a *Affiliation) SubmitOrganizationCreationRequest(ctx context.Context, user identity.User, name string) (OrganizationCreationRequest, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return OrganizationCreationRequest{}, ErrInvalidName
	}
	proposedSlug := slug.From(name)
	if proposedSlug == "" {
		return OrganizationCreationRequest{}, ErrInvalidName
	}
	if a.IsAffiliated(user) {
		return OrganizationCreationRequest{}, ErrAlreadyAffiliated
	}
	pending, err := a.HasPendingAffiliationIntent(ctx, user.ID)
	if err != nil {
		return OrganizationCreationRequest{}, err
	}
	if pending {
		return OrganizationCreationRequest{}, ErrPendingExists
	}
	if err := a.ensureOrganizationSlugAvailable(ctx, proposedSlug); err != nil {
		return OrganizationCreationRequest{}, err
	}

	saved, err := a.store.InsertOrganizationCreationRequest(ctx, OrganizationCreationRequest{
		RequesterUserID: strings.TrimSpace(user.ID),
		RequesterEmail:  strings.TrimSpace(user.Email),
		ProposedName:    name,
		ProposedSlug:    proposedSlug,
		Status:          StatusPending,
	})
	if err != nil {
		return OrganizationCreationRequest{}, err
	}

	if len(a.platformAdminNotifyEmails) > 0 {
		a.notify(ctx, mail.Message{
			Kind:    mailKindOrgCreationSubmitted,
			To:      append([]string(nil), a.platformAdminNotifyEmails...),
			Subject: "Organization creation request: " + name,
			Body: fmt.Sprintf(
				"Requester %s submitted an organization creation request for %q (slug %q).\n\nOpen: %s",
				strings.TrimSpace(user.Email), name, proposedSlug, a.actionURL("/admin/organizations"),
			),
		})
	}
	return saved, nil
}

func (a *Affiliation) ListPendingOrganizationCreationRequests(ctx context.Context) ([]OrganizationCreationRequest, error) {
	return a.store.ListPendingOrganizationCreationRequests(ctx)
}

func (a *Affiliation) ApproveOrganizationCreationRequest(ctx context.Context, requestID primitive.ObjectID, decidedBy identity.User) (OrganizationCreationRequest, identity.Org, error) {
	req, err := a.loadPendingOrganizationCreationRequest(ctx, requestID)
	if err != nil {
		return OrganizationCreationRequest{}, identity.Org{}, err
	}

	requester, err := a.identity.GetUserByID(ctx, req.RequesterUserID)
	if err != nil {
		return OrganizationCreationRequest{}, identity.Org{}, err
	}
	if a.IsAffiliated(requester) {
		return OrganizationCreationRequest{}, identity.Org{}, ErrAlreadyAffiliated
	}
	if err := a.ensureOrganizationSlugAvailable(ctx, req.ProposedSlug); err != nil {
		return OrganizationCreationRequest{}, identity.Org{}, err
	}

	now := a.now().UTC()
	req.Status = StatusApproved
	req.RejectReason = ""
	req.DecidedByUserID = strings.TrimSpace(decidedBy.ID)
	req.DecidedAt = now
	req.UpdatedAt = now
	updated, err := a.store.UpdateOrganizationCreationRequest(ctx, req)
	if err != nil {
		return OrganizationCreationRequest{}, identity.Org{}, err
	}

	org, err := a.identity.CreateOrganizationAsAdmin(ctx, req.ProposedName)
	if err != nil {
		_ = a.compensateOrganizationCreationRequestToPending(ctx, updated)
		return OrganizationCreationRequest{}, identity.Org{}, err
	}
	if err := a.grantOrganizationMembership(ctx, org.Slug, req.RequesterUserID, nil, true); err != nil {
		a.compensateOrganizationCreationAfterIdentity(ctx, updated, org)
		return OrganizationCreationRequest{}, identity.Org{}, err
	}

	if email := strings.TrimSpace(updated.RequesterEmail); email != "" {
		a.notify(ctx, mail.Message{
			Kind:    mailKindOrgCreationApproved,
			To:      []string{email},
			Subject: "Organization creation approved: " + updated.ProposedName,
			Body: fmt.Sprintf(
				"Your request to create organization %q (slug %q) was approved.\n\nOpen: %s",
				updated.ProposedName, updated.ProposedSlug, a.actionURL("/my/organization"),
			),
		})
	}
	return updated, org, nil
}

func (a *Affiliation) RejectOrganizationCreationRequest(ctx context.Context, requestID primitive.ObjectID, decidedBy identity.User, reason string) (OrganizationCreationRequest, error) {
	req, err := a.loadPendingOrganizationCreationRequest(ctx, requestID)
	if err != nil {
		return OrganizationCreationRequest{}, err
	}

	now := a.now().UTC()
	req.Status = StatusRejected
	req.RejectReason = strings.TrimSpace(reason)
	req.DecidedByUserID = strings.TrimSpace(decidedBy.ID)
	req.DecidedAt = now
	req.UpdatedAt = now
	updated, err := a.store.UpdateOrganizationCreationRequest(ctx, req)
	if err != nil {
		return OrganizationCreationRequest{}, err
	}

	if email := strings.TrimSpace(updated.RequesterEmail); email != "" {
		body := fmt.Sprintf(
			"Your request to create organization %q (slug %q) was rejected.",
			updated.ProposedName, updated.ProposedSlug,
		)
		if updated.RejectReason != "" {
			body += " Reason: " + updated.RejectReason
		}
		body += "\n\nOpen: " + a.actionURL("/my/onboarding")
		a.notify(ctx, mail.Message{
			Kind:    mailKindOrgCreationRejected,
			To:      []string{email},
			Subject: "Organization creation rejected: " + updated.ProposedName,
			Body:    body,
		})
	}
	return updated, nil
}

func (a *Affiliation) compensateJoinRequestToPending(ctx context.Context, req JoinRequest) error {
	req.Status, req.RejectReason, req.DecidedByUserID, req.DecidedAt, req.UpdatedAt = clearDecision(a.now().UTC())
	_, err := a.store.UpdateJoinRequest(ctx, req)
	return err
}

func (a *Affiliation) compensateOrganizationCreationRequestToPending(ctx context.Context, req OrganizationCreationRequest) error {
	req.Status, req.RejectReason, req.DecidedByUserID, req.DecidedAt, req.UpdatedAt = clearDecision(a.now().UTC())
	_, err := a.store.UpdateOrganizationCreationRequest(ctx, req)
	return err
}

// compensateOrganizationCreationAfterIdentity reverts the request to pending and best-effort
// deletes the org created during approve. If DeleteOrganizationAsAdmin fails or is unavailable,
// status is still reverted so the request can be retried after manual cleanup.
func (a *Affiliation) compensateOrganizationCreationAfterIdentity(ctx context.Context, req OrganizationCreationRequest, org identity.Org) {
	_ = a.compensateOrganizationCreationRequestToPending(ctx, req)
	if slug := strings.TrimSpace(org.Slug); slug != "" {
		_ = a.identity.DeleteOrganizationAsAdmin(ctx, slug)
	}
}

func clearDecision(now time.Time) (status Status, rejectReason, decidedByUserID string, decidedAt, updatedAt time.Time) {
	return StatusPending, "", "", time.Time{}, now
}

func mapPendingLoad(err error, found bool, status Status) error {
	switch {
	case err == nil && found:
		if status != StatusPending {
			return ErrNotPending
		}
		return nil
	case errors.Is(err, mongo.ErrNoDocuments), err == nil && !found:
		return ErrNotFound
	default:
		return err
	}
}

func (a *Affiliation) loadPendingOrganizationCreationRequest(ctx context.Context, requestID primitive.ObjectID) (OrganizationCreationRequest, error) {
	req, err := a.store.LoadOrganizationCreationRequestByID(ctx, requestID)
	var status Status
	if req != nil {
		status = req.Status
	}
	if mapErr := mapPendingLoad(err, req != nil, status); mapErr != nil {
		return OrganizationCreationRequest{}, mapErr
	}
	return *req, nil
}

func (a *Affiliation) loadPendingJoinRequest(ctx context.Context, requestID primitive.ObjectID) (JoinRequest, error) {
	req, err := a.store.LoadJoinRequestByID(ctx, requestID)
	var status Status
	if req != nil {
		status = req.Status
	}
	if mapErr := mapPendingLoad(err, req != nil, status); mapErr != nil {
		return JoinRequest{}, mapErr
	}
	return *req, nil
}

func (a *Affiliation) loadOrganizationBySlug(ctx context.Context, slug string) (identity.Org, error) {
	org, err := a.identity.GetOrganizationBySlug(ctx, strings.TrimSpace(slug))
	switch {
	case err == nil && org != nil:
		return *org, nil
	case errors.Is(err, identity.ErrNotFound), err == nil && org == nil:
		return identity.Org{}, ErrNotFound
	default:
		return identity.Org{}, err
	}
}

func (a *Affiliation) ensureOrganizationSlugAvailable(ctx context.Context, slug string) error {
	existing, err := a.identity.GetOrganizationBySlug(ctx, slug)
	switch {
	case err == nil && existing != nil:
		return ErrOrganizationSlugExists
	case errors.Is(err, identity.ErrNotFound), err == nil && existing == nil:
		return nil
	default:
		return err
	}
}

func ensureDeciderOrgMatches(decidedBy identity.User, orgSlug string) error {
	decidedOrg := strings.TrimSpace(decidedBy.OrgSlug)
	if decidedOrg == "" {
		return nil
	}
	if !strings.EqualFold(decidedOrg, strings.TrimSpace(orgSlug)) {
		return ErrNotFound
	}
	return nil
}

// Org admin is membership standing, not an Organization role, and is never requestable here.
func RequestableJoinRoles(org identity.Org) []identity.Role {
	roles := make([]identity.Role, 0, len(org.Roles))
	for _, role := range org.Roles {
		if slug := strings.TrimSpace(role.Slug); slug == "org-admin" || slug == "org_admin" {
			continue
		}
		roles = append(roles, role)
	}
	return roles
}

func validateJoinRequestRoles(org identity.Org, roleSlugs []string) ([]string, error) {
	roles := slug.Unique(roleSlugs)
	if len(roles) == 0 {
		return nil, ErrInvalidRoles
	}
	allowed := make(map[string]struct{}, len(org.Roles))
	for _, role := range RequestableJoinRoles(org) {
		allowed[slug.From(role.Slug)] = struct{}{}
	}
	for _, slug := range roles {
		if _, ok := allowed[slug]; !ok {
			return nil, ErrInvalidRoles
		}
	}
	return roles, nil
}

// grantOrganizationMembership adds the user to the organization and stamps managed labels
// (role labels and/or org-admin). On stamp failure it best-effort deletes the membership
// just created and returns the stamp error.
func (a *Affiliation) grantOrganizationMembership(ctx context.Context, orgSlug, userID string, roles []string, isOrgAdmin bool) error {
	orgSlug = strings.TrimSpace(orgSlug)
	userID = strings.TrimSpace(userID)
	membership, err := a.identity.AddOrganizationUserByIDAsAdmin(ctx, orgSlug, userID, roles, isOrgAdmin)
	if err != nil {
		return err
	}
	if err := a.stampManagedMembershipLabels(ctx, userID, roles, isOrgAdmin); err != nil {
		if id := strings.TrimSpace(membership.ID); id != "" {
			_ = a.identity.DeleteOrganizationMembershipAsAdmin(ctx, orgSlug, id)
		}
		return err
	}
	return nil
}

func (a *Affiliation) stampManagedMembershipLabels(ctx context.Context, userID string, roleSlugs []string, isOrgAdmin bool) error {
	user, err := a.identity.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	_, err = a.identity.SetUserRoles(ctx, user, roleSlugs, isOrgAdmin)
	return err
}

// stripManagedIdentityLabels removes role and org-admin labels from the user, leaving
// any non-managed labels in place. Missing users are treated as already cleaned.
func (a *Affiliation) stripManagedIdentityLabels(ctx context.Context, userID string) error {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil
	}
	targetUser, getErr := a.identity.GetUserByID(ctx, userID)
	if getErr != nil {
		if errors.Is(getErr, identity.ErrNotFound) {
			return nil
		}
		return getErr
	}
	_, err := a.identity.SetUserRoles(ctx, targetUser, nil, false)
	return err
}

func organizationAdminEmails(users []identity.User, excludeUserID string) []string {
	exclude := strings.TrimSpace(excludeUserID)
	to := make([]string, 0)
	seen := map[string]struct{}{}
	for _, user := range users {
		if !user.IsOrgAdmin {
			continue
		}
		if exclude != "" && strings.TrimSpace(user.ID) == exclude {
			continue
		}
		email := strings.TrimSpace(user.Email)
		if email == "" {
			continue
		}
		key := strings.ToLower(email)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		to = append(to, email)
	}
	return to
}

func (a *Affiliation) notifyJoinSubmitted(ctx context.Context, req JoinRequest, org identity.Org) {
	users, err := a.identity.ListOrganizationUsers(ctx, org.Slug)
	if err != nil {
		log.Printf("affiliation mail %s: list org admins for %s failed: %v", mailKindJoinSubmitted, org.Slug, err)
		return
	}
	to := organizationAdminEmails(users, "")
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
			strings.TrimSpace(req.RequesterEmail), org.Name, org.Slug, req.RoleSlugs, a.actionURL("/my/organization/members"),
		),
	})
}

func (a *Affiliation) actionURL(path string) string {
	if a.mailer == nil {
		return mail.Discard.AbsoluteURL(path)
	}
	return a.mailer.AbsoluteURL(path)
}

func (a *Affiliation) notify(ctx context.Context, msg mail.Message) {
	if a.mailer == nil {
		return
	}
	if err := a.mailer.Send(ctx, msg); err != nil {
		log.Printf("affiliation mail %s failed: %v", msg.Kind, err)
	}
}
