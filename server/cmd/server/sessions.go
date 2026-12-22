package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func sessionTTLDays() int {
	days := intEnvOr("SESSION_TTL_DAYS", 30)
	if days <= 0 {
		return 30
	}
	return days
}

// sessionCookieBaseName is the production/default cookie when the request Host has no
// port (typical reverse-proxy deployments). Local worktrees listen on distinct
// localhost ports; browsers do not isolate cookies by port, so the name is suffixed
// with the request port to keep parallel checkouts from sharing sessions.
const sessionCookieBaseName = "attesta_session"

func requestHostPort(r *http.Request) string {
	if r == nil {
		return ""
	}
	host := strings.TrimSpace(r.Host)
	if host == "" && r.URL != nil {
		host = strings.TrimSpace(r.URL.Host)
	}
	if host == "" {
		return ""
	}
	_, port, err := net.SplitHostPort(host)
	if err != nil {
		return ""
	}
	return port
}

func sessionCookieName(r *http.Request) string {
	if port := requestHostPort(r); port != "" {
		return sessionCookieBaseName + "_" + port
	}
	return sessionCookieBaseName
}

func clearSessionCookies(w http.ResponseWriter, r *http.Request) {
	name := sessionCookieName(r)
	clearCookie(w, r, name)
	// Drop the legacy unscoped name so an older shared localhost cookie cannot linger.
	if name != sessionCookieBaseName {
		clearCookie(w, r, sessionCookieBaseName)
	}
}

func clearCookie(w http.ResponseWriter, r *http.Request, name string) {
	http.SetCookie(w, &http.Cookie{
		Name:     strings.TrimSpace(name),
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   page.SecureCookie(r),
	})
}

const platformAdminSessionPrefix = "platform-admin:"

func platformAdminSessionValue() string {
	email, password, ok := identity.PlatformAdmin()
	if !ok {
		return ""
	}
	sum := sha256.Sum256([]byte(email + "\n" + password))
	return platformAdminSessionPrefix + hex.EncodeToString(sum[:])
}

func isPlatformAdminSessionValue(value string) bool {
	expected := platformAdminSessionValue()
	actual := strings.TrimSpace(value)
	if expected == "" || actual == "" || len(expected) != len(actual) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(actual)) == 1
}

func platformAdminAccountUser() *AccountUser {
	email, _, ok := identity.PlatformAdmin()
	if !ok {
		return nil
	}
	return &AccountUser{
		ID:              stableObjectID("platform-admin:" + email),
		Email:           email,
		IsPlatformAdmin: true,
		Status:          "active",
	}
}

func platformAdminUserID() string {
	if user := platformAdminAccountUser(); user != nil {
		email := strings.TrimSpace(user.Email)
		if email != "" {
			return "platform-admin:" + email
		}
	}
	return "platform-admin"
}

func (s *Server) platformAdminSession() (*identity.Session, *AccountUser, bool) {
	user := platformAdminAccountUser()
	if user == nil {
		return nil, nil, false
	}
	session := &identity.Session{
		Secret:    platformAdminSessionValue(),
		UserID:    platformAdminUserID(),
		ExpiresAt: s.nowUTC().Add(time.Duration(sessionTTLDays()) * 24 * time.Hour),
	}
	return session, user, true
}

func (s *Server) readSession(r *http.Request) (*identity.Session, error) {
	cookie, err := r.Cookie(sessionCookieName(r))
	if err != nil {
		return nil, err
	}
	sessionID := strings.TrimSpace(cookie.Value)
	if sessionID == "" {
		return nil, identity.ErrUnauthorized
	}
	if isPlatformAdminSessionValue(sessionID) {
		session, _, ok := s.platformAdminSession()
		if ok {
			return session, nil
		}
		return nil, identity.ErrUnauthorized
	}
	if s.identity == nil {
		return nil, identity.ErrUnauthorized
	}
	session, err := s.identity.GetSession(r.Context(), sessionID)
	if err != nil {
		return nil, err
	}
	if session.ExpiresAt.Before(s.nowUTC()) {
		_ = s.identity.DeleteSession(r.Context(), sessionID)
		return nil, identity.ErrUnauthorized
	}
	return &session, nil
}

func sessionSecretFromRequest(r *http.Request) (string, error) {
	cookie, err := r.Cookie(sessionCookieName(r))
	if err != nil {
		return "", err
	}
	secret := strings.TrimSpace(cookie.Value)
	if secret == "" {
		return "", identity.ErrUnauthorized
	}
	return secret, nil
}

func (s *Server) currentUser(r *http.Request) (*AccountUser, *identity.Session, error) {
	session, err := s.readSession(r)
	if err != nil {
		return nil, nil, err
	}
	if isPlatformAdminSessionValue(session.Secret) {
		if _, user, ok := s.platformAdminSession(); ok {
			return user, session, nil
		}
		return nil, nil, identity.ErrUnauthorized
	}
	if s.identity == nil {
		return nil, nil, identity.ErrUnauthorized
	}
	identityUser, err := s.identity.GetCurrentUser(r.Context(), session.Secret)
	if err != nil {
		return nil, nil, err
	}
	return accountUserFromIdentity(identityUser), session, nil
}

func (s *Server) writeSessionCookie(w http.ResponseWriter, r *http.Request, session identity.Session) error {
	if strings.TrimSpace(session.Secret) == "" {
		return errors.New("session secret required")
	}
	name := sessionCookieName(r)
	if name != sessionCookieBaseName {
		clearCookie(w, r, sessionCookieBaseName)
	}
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    session.Secret,
		Path:     "/",
		Expires:  session.ExpiresAt,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   page.SecureCookie(r),
	})
	return nil
}
