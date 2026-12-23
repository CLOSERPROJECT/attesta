package account

import (
	"context"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
)

// emailVerification owns the email-verification commands:
// start (send), complete (link), and establish-from-mailbox-proof (invite accept / recovery).
type emailVerification struct {
	identity identity.Store
}

func newEmailVerification(identity identity.Store) *emailVerification {
	return &emailVerification{identity: identity}
}

func (e *emailVerification) Start(ctx context.Context, sessionSecret, redirectURL string) error {
	return e.identity.CreateEmailVerification(ctx, sessionSecret, redirectURL)
}

// Complete succeeds for a user who is verified already, whatever the secret.
func (e *emailVerification) Complete(ctx context.Context, userID, secret string) error {
	user, err := e.identity.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if user.EmailVerified {
		return nil
	}
	return e.identity.CompleteEmailVerification(ctx, userID, secret)
}

func (e *emailVerification) EstablishFromMailboxProof(ctx context.Context, userID string) error {
	return e.identity.UpdateEmailVerification(ctx, userID, true)
}
