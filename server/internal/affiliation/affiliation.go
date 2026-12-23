// Package affiliation decides who belongs to which Organization. A person comes to
// belong by asking to join, by asking for a new Organization, or by an Invitation; they
// stop by leaving, by being removed, or when the Organization is deleted. Nobody
// belongs to two Organizations, and nobody waits for two answers.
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
)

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
	ErrWithdrawFailed         = errors.New("affiliation: withdraw failed")
)

type Affiliation struct {
	identity            identity.Store
	store               Store
	mailer              mail.Mailer
	now                 func() time.Time
	platformAdminEmails []string
}

// New takes in platformAdminEmails the addresses told about every Organization creation
// request; there may be none.
func New(people identity.Store, store Store, mailer mail.Mailer, now func() time.Time, platformAdminEmails []string) *Affiliation {
	a := &Affiliation{identity: people, store: store, mailer: mailer, now: now}
	for _, email := range platformAdminEmails {
		if email = strings.TrimSpace(email); email != "" {
			a.platformAdminEmails = append(a.platformAdminEmails, email)
		}
	}
	return a
}

func IsAffiliated(user identity.User) bool {
	return strings.TrimSpace(user.OrgSlug) != ""
}

// Waiting is the person's own request that somebody else has still to answer. At most
// one of the two is set.
type Waiting struct {
	Join         *JoinRequest
	Organization *OrganizationCreationRequest
}

func (w Waiting) Any() bool {
	return w.Join != nil || w.Organization != nil
}

func (a *Affiliation) Waiting(ctx context.Context, user identity.User) (Waiting, error) {
	join, err := a.store.FindPendingJoinRequestByUser(ctx, user.ID)
	if err != nil || join != nil {
		return Waiting{Join: join}, err
	}
	organization, err := a.store.FindPendingOrganizationCreationRequestByUser(ctx, user.ID)
	return Waiting{Organization: organization}, err
}

// Withdraw takes back what the person waits for, as if they had never asked, and does
// nothing when they wait for nothing. ErrWithdrawFailed means that the request was found
// but not deleted; ErrNotFound that somebody else deleted it first.
func (a *Affiliation) Withdraw(ctx context.Context, user identity.User) error {
	waiting, err := a.Waiting(ctx, user)
	if err != nil {
		return err
	}
	switch {
	case waiting.Join != nil:
		err = a.store.DeleteJoinRequest(ctx, waiting.Join.ID)
	case waiting.Organization != nil:
		err = a.store.DeleteOrganizationCreationRequest(ctx, waiting.Organization.ID)
	}
	switch {
	case err == nil:
		return nil
	case errors.Is(err, mongo.ErrNoDocuments):
		return ErrNotFound
	default:
		return fmt.Errorf("%w: %w", ErrWithdrawFailed, err)
	}
}

// forgetWaiting looks for both kinds, whatever happens to the first: who has just come to
// belong somewhere must not be approved elsewhere later.
func (a *Affiliation) forgetWaiting(ctx context.Context, user identity.User) {
	if join, err := a.store.FindPendingJoinRequestByUser(ctx, user.ID); err == nil && join != nil {
		_ = a.store.DeleteJoinRequest(ctx, join.ID)
	}
	if organization, err := a.store.FindPendingOrganizationCreationRequestByUser(ctx, user.ID); err == nil && organization != nil {
		_ = a.store.DeleteOrganizationCreationRequest(ctx, organization.ID)
	}
}

func (a *Affiliation) ensureFreeToAsk(ctx context.Context, user identity.User) error {
	if IsAffiliated(user) {
		return ErrAlreadyAffiliated
	}
	waiting, err := a.Waiting(ctx, user)
	if err != nil {
		return err
	}
	if waiting.Any() {
		return ErrPendingExists
	}
	return nil
}

func (a *Affiliation) ensureStillUnaffiliated(ctx context.Context, userID string) error {
	user, err := a.identity.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if IsAffiliated(user) {
		return ErrAlreadyAffiliated
	}
	return nil
}

// loadPending takes a request as its store gives it back.
func loadPending[R any](ctx context.Context, load func(context.Context, primitive.ObjectID) (*R, error), id primitive.ObjectID, status func(*R) string) (R, error) {
	var none R
	request, err := load(ctx, id)
	switch {
	case errors.Is(err, mongo.ErrNoDocuments):
		return none, ErrNotFound
	case err != nil:
		return none, err
	case status(request) != statusPending:
		return none, ErrNotPending
	default:
		return *request, nil
	}
}

func (a *Affiliation) organization(ctx context.Context, slug string) (identity.Org, error) {
	org, err := a.identity.GetOrganizationBySlug(ctx, strings.TrimSpace(slug))
	switch {
	case errors.Is(err, identity.ErrNotFound), err == nil && org == nil:
		return identity.Org{}, ErrNotFound
	case err != nil:
		return identity.Org{}, err
	default:
		return *org, nil
	}
}

// grant makes the person a member. The membership alone is not enough: what they may do
// is read from the labels on their account, so without labels the membership goes too.
func (a *Affiliation) grant(ctx context.Context, orgSlug, userID string, roles []string, isOrgAdmin bool) error {
	orgSlug, userID = strings.TrimSpace(orgSlug), strings.TrimSpace(userID)
	membership, err := a.identity.AddOrganizationUserByIDAsAdmin(ctx, orgSlug, userID, roles, isOrgAdmin)
	if err != nil {
		return err
	}
	user, err := a.identity.GetUserByID(ctx, userID)
	if err == nil {
		_, err = a.identity.SetUserRoles(ctx, user, roles, isOrgAdmin)
	}
	if err != nil {
		if id := strings.TrimSpace(membership.ID); id != "" {
			_ = a.identity.DeleteOrganizationMembershipAsAdmin(ctx, orgSlug, id)
		}
		return err
	}
	return nil
}

// stripRoles is needed after every lost membership: the labels do not go with it. An
// account that no longer exists has none.
func (a *Affiliation) stripRoles(ctx context.Context, userID string) error {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return nil
	}
	user, err := a.identity.GetUserByID(ctx, userID)
	if err == nil {
		_, err = a.identity.SetUserRoles(ctx, user, nil, false)
	}
	if errors.Is(err, identity.ErrNotFound) {
		return nil
	}
	return err
}

func orgAdminEmails(users []identity.User, exceptUserID string) []string {
	var to []string
	seen := map[string]bool{}
	except := strings.TrimSpace(exceptUserID)
	for _, user := range users {
		if !user.IsOrgAdmin || except != "" && strings.TrimSpace(user.ID) == except {
			continue
		}
		email := strings.TrimSpace(user.Email)
		if key := strings.ToLower(email); email != "" && !seen[key] {
			seen[key] = true
			to = append(to, email)
		}
	}
	return to
}

// notify never fails the caller: what the mail tells about has already happened.
func (a *Affiliation) notify(ctx context.Context, msg mail.Message) {
	if err := a.mailer.Send(ctx, msg); err != nil {
		log.Printf("affiliation mail %s failed: %v", msg.Kind, err)
	}
}

func (a *Affiliation) notifyRequester(ctx context.Context, email string, msg mail.Message) {
	if email = strings.TrimSpace(email); email != "" {
		msg.To = []string{email}
		a.notify(ctx, msg)
	}
}
