package identity

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// PlatformAdmin reads the one account that administers the platform, from
// ADMIN_EMAIL (lower-cased) and ADMIN_PASSWORD; ok is false unless both are set.
func PlatformAdmin() (email, password string, ok bool) {
	email = strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL")))
	password = strings.TrimSpace(os.Getenv("ADMIN_PASSWORD"))
	if email == "" || password == "" {
		return "", "", false
	}
	return email, password, true
}

func IsPlatformAdmin(email string) bool {
	adminEmail, _, ok := PlatformAdmin()
	return ok && strings.EqualFold(strings.TrimSpace(email), adminEmail)
}

// SignInPlatformAdmin gives ErrUnauthorized when there is no Store or no
// Platform Admin configured.
func SignInPlatformAdmin(ctx context.Context, store Store) (*Session, error) {
	if store == nil {
		return nil, ErrUnauthorized
	}
	email, password, ok := PlatformAdmin()
	if !ok {
		return nil, ErrUnauthorized
	}
	session, err := store.CreateEmailPasswordSession(ctx, email, password)
	if err != nil {
		return nil, err
	}
	return &session, nil
}

// Overridable in tests so deadline / cancel paths do not sleep for a minute.
var (
	platformAdminTimeout = 60 * time.Second
	platformAdminRetry   = 500 * time.Millisecond
)

// EnsurePlatformAdmin creates or updates the Platform Admin's account, waiting
// up to a minute for an Appwrite that is still starting. Without a Store or a
// configured Platform Admin it does nothing.
func EnsurePlatformAdmin(ctx context.Context, store Store) error {
	if store == nil {
		return nil
	}
	email, password, ok := PlatformAdmin()
	if !ok {
		return nil
	}
	deadline := time.Now().Add(platformAdminTimeout)
	var err error
	for {
		err = store.EnsurePlatformAdminAccount(ctx, email, password)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// EnsurePlatformAdminAccount only surfaces ErrNotFound when Appwrite
		// answered 404 on create/update (user-missing is handled inside it).
		// During early Appwrite boot the Users API can still return 404/5xx
		// even though the container is reachable.
		if !errors.Is(err, ErrNotFound) && !isRetriableBootError(err) {
			return err
		}
		if !time.Now().Before(deadline) {
			return err
		}
		log.Printf("platform admin identity bootstrap: retrying after %v", err)
		timer := time.NewTimer(platformAdminRetry)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func isRetriableBootError(err error) bool {
	if err == nil {
		return false
	}
	type statusCoder interface {
		GetStatusCode() int
	}
	var sc statusCoder
	if errors.As(err, &sc) {
		switch sc.GetStatusCode() {
		case http.StatusInternalServerError, http.StatusBadGateway,
			http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			return true
		default:
			return false
		}
	}
	// *url.Error implements net.Error; unwrap so malformed endpoints fail fast.
	for {
		var urlErr *url.Error
		if !errors.As(err, &urlErr) || urlErr.Err == nil || urlErr.Err == err {
			break
		}
		err = urlErr.Err
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return true
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "i/o timeout") ||
		strings.Contains(msg, "no such host") ||
		strings.Contains(msg, "temporary failure")
}

// JoinPlatformAdmin signs the Platform Admin in as an admin of the Organization,
// which Appwrite needs before that session may invite into it. The session is
// the caller's to delete; on error none is left behind.
func JoinPlatformAdmin(ctx context.Context, store Store, orgSlug, redirectURL string) (*Session, error) {
	session, err := SignInPlatformAdmin(ctx, store)
	if err != nil {
		return nil, err
	}
	if err := joinAsAdmin(ctx, store, session.Secret, orgSlug, redirectURL); err != nil {
		_ = store.DeleteSession(ctx, session.Secret)
		return nil, err
	}
	return session, nil
}

func joinAsAdmin(ctx context.Context, store Store, sessionSecret, orgSlug, redirectURL string) error {
	user, err := store.GetCurrentUser(ctx, sessionSecret)
	if err != nil {
		return err
	}
	memberships, err := store.ListOrganizationMemberships(ctx, orgSlug)
	if err != nil {
		return err
	}
	for _, membership := range memberships {
		sameID := user.ID != "" && strings.TrimSpace(membership.UserID) == strings.TrimSpace(user.ID)
		if !sameID && !strings.EqualFold(strings.TrimSpace(membership.Email), strings.TrimSpace(user.Email)) {
			continue
		}
		if membership.IsOrgAdmin {
			return nil
		}
		_, err := store.UpdateOrganizationMembershipAsAdmin(ctx, orgSlug, membership.ID, membership.RoleSlugs, true)
		return err
	}
	switch {
	case strings.TrimSpace(user.ID) != "":
		_, err = store.AddOrganizationUserByIDAsAdmin(ctx, orgSlug, user.ID, nil, true)
	case strings.TrimSpace(user.Email) != "":
		_, err = store.InviteOrganizationUserAsAdmin(ctx, orgSlug, user.Email, redirectURL, nil, true)
	default:
		return ErrUnauthorized
	}
	return err
}
