package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

// Visitor fails for somebody who is signed out.
func (g Guards) Visitor(r *http.Request) (Visitor, error) {
	secret, err := sessionSecretFromRequest(r)
	if err != nil {
		return Visitor{}, err
	}
	if isPlatformAdminSessionValue(secret) {
		return g.platformAdminVisitor()
	}
	if g.people == nil {
		return Visitor{}, identity.ErrUnauthorized
	}
	session, err := g.people.GetSession(r.Context(), secret)
	if err != nil {
		return Visitor{}, err
	}
	if session.ExpiresAt.Before(g.now()) {
		_ = g.people.DeleteSession(r.Context(), secret)
		return Visitor{}, identity.ErrUnauthorized
	}
	person, err := g.people.GetCurrentUser(r.Context(), session.Secret)
	if err != nil {
		return Visitor{}, err
	}
	return Visitor{User: accountUserFromIdentity(person), Session: &session}, nil
}

// StartSession signs the visitor in with a session that identity made for them.
func (g Guards) StartSession(w http.ResponseWriter, r *http.Request, session identity.Session) error {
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

// StartPlatformAdminSession asks for no proof: the caller has checked the password.
// identity knows nothing of this session.
func (g Guards) StartPlatformAdminSession(w http.ResponseWriter, r *http.Request) error {
	visitor, err := g.platformAdminVisitor()
	if err != nil {
		return err
	}
	return g.StartSession(w, r, *visitor.Session)
}

// EndSession signs the visitor out here even when identity cannot forget the session.
func (g Guards) EndSession(w http.ResponseWriter, r *http.Request) {
	secret, err := sessionSecretFromRequest(r)
	if err == nil && g.people != nil && !isPlatformAdminSessionValue(secret) {
		if err := g.people.DeleteSession(r.Context(), secret); err != nil {
			page.LogError(r, err, "failed to delete session during logout")
		}
	}
	clearSessionCookies(w, r)
}

func sessionTTLDays() int {
	days, err := strconv.Atoi(strings.TrimSpace(os.Getenv("SESSION_TTL_DAYS")))
	if err != nil || days <= 0 {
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

// platformAdminVisitor fails while the server has no Platform Admin.
func (g Guards) platformAdminVisitor() (Visitor, error) {
	user := platformAdminAccountUser()
	if user == nil {
		return Visitor{}, identity.ErrUnauthorized
	}
	return Visitor{User: user, Session: &identity.Session{
		Secret:    platformAdminSessionValue(),
		UserID:    platformAdminUserID(),
		ExpiresAt: g.now().Add(time.Duration(sessionTTLDays()) * 24 * time.Hour),
	}}, nil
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
