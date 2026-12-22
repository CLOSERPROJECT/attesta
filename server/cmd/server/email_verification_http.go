package main

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

func (s accountPages) WaitForEmail(w http.ResponseWriter, r *http.Request, visitor access.SignedIn) {
	s.renderEmailVerificationWaiting(w, r, visitor.User, s.site.FlashCode(r, "notice"), "")
}

func (s accountPages) SendEmailAgain(w http.ResponseWriter, r *http.Request, visitor access.SignedIn) {
	user, session := visitor.User, visitor.Session
	if err := r.ParseForm(); err != nil {
		page.Fail(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse email verification resend form")
		return
	}
	if session == nil || strings.TrimSpace(session.Secret) == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if s.emailVerificationResendTooSoon(r) {
		s.renderEmailVerificationWaiting(w, r, user, "", "verify_notice_resend_wait")
		return
	}
	if err := s.verification().Start(r.Context(), session.Secret, s.verifyRedirectURL(r)); err != nil {
		page.LogError(r, err, "failed to resend email verification for %s", user.Email)
		s.renderEmailVerificationWaiting(w, r, user, "", "verify_notice_send_failed")
		return
	}
	s.setEmailVerificationResendCookie(w, r)
	http.Redirect(w, r, page.VerifyEmailPath+"?notice="+url.QueryEscape("verify_notice_sent"), http.StatusSeeOther)
}

func (s accountPages) ConfirmEmail(w http.ResponseWriter, r *http.Request) {
	if s.people == nil {
		http.NotFound(w, r)
		return
	}
	userID, secret := emailVerificationConfirmParams(r)
	if userID == "" || secret == "" {
		s.redirectEmailVerificationFailure(w, r)
		return
	}
	if err := s.verification().Complete(r.Context(), userID, secret); err != nil {
		page.LogError(r, err, "failed to complete email verification for %s", userID)
		s.redirectEmailVerificationFailure(w, r)
		return
	}
	http.Redirect(w, r, s.mailboxProofSuccessPath(r, mailboxProofConfirm, userID, false), http.StatusSeeOther)
}

const (
	emailVerificationResendCookie   = "attesta_verify_resend"
	emailVerificationResendCooldown = 60 * time.Second
)

// mailboxProofKind selects the post-establish (or post-complete) success destination.
// Only confirm attaches home_notice_email_verified; invite accept and recovery do not.
type mailboxProofKind int

const (
	mailboxProofConfirm mailboxProofKind = iota
	mailboxProofInviteAccept
	mailboxProofPasswordRecovery
)

// mailboxProofEstablish is the fail-closed HTTP outcome of EstablishFromMailboxProof
// for invite accept and password recovery. When OK is false, an error response was
// already written; callers must not continue onto success redirects or session write.
type mailboxProofEstablish struct {
	OK           bool
	RedirectPath string
}

// establishMailboxProof calls EstablishFromMailboxProof and fail-closes on error
// (HTTP 500). Soft-log-and-continue onto /my or login-as-verified is intentionally forbidden.
func (s accountPages) establishMailboxProof(w http.ResponseWriter, r *http.Request, userID string, kind mailboxProofKind, inviteNeedsPassword bool) mailboxProofEstablish {
	action := mailboxProofAction(kind)
	if err := s.verification().EstablishFromMailboxProof(r.Context(), userID); err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to verify email", err,
			"failed to establish email verification after %s for %s", action, userID)
		return mailboxProofEstablish{}
	}
	return mailboxProofEstablish{
		OK:           true,
		RedirectPath: s.mailboxProofSuccessPath(r, kind, userID, inviteNeedsPassword),
	}
}

func mailboxProofAction(kind mailboxProofKind) string {
	switch kind {
	case mailboxProofInviteAccept:
		return "invite accept"
	case mailboxProofPasswordRecovery:
		return "password recovery"
	default:
		return "mailbox proof"
	}
}

// mailboxProofSuccessPath is the shared success destination after mailbox proof
// establishes verification (invite/recovery) or after confirm Completes.
func (s accountPages) mailboxProofSuccessPath(r *http.Request, kind mailboxProofKind, userID string, inviteNeedsPassword bool) string {
	switch kind {
	case mailboxProofConfirm:
		return page.WithNotice(s.postVerificationAppPathForUserID(r, userID), "home_notice_email_verified")
	case mailboxProofInviteAccept:
		if inviteNeedsPassword {
			return "/invite/password"
		}
		return page.HomePath
	case mailboxProofPasswordRecovery:
		return page.WithNotice("/login", "login_notice_password_reset_success")
	default:
		return page.HomePath
	}
}

func emailVerificationConfirmParams(r *http.Request) (string, string) {
	query := r.URL.Query()
	return strings.TrimSpace(query.Get("userId")), strings.TrimSpace(query.Get("secret"))
}

func (s accountPages) redirectEmailVerificationFailure(w http.ResponseWriter, r *http.Request) {
	notice := url.QueryEscape("verify_notice_failed")
	if _, err := s.guards.Visitor(r); err == nil {
		http.Redirect(w, r, page.VerifyEmailPath+"?notice="+notice, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/login?notice="+notice, http.StatusSeeOther)
}

func (s accountPages) renderEmailVerificationWaiting(w http.ResponseWriter, r *http.Request, user *access.User, confirmation, errorKey string) {
	resend := s.emailVerificationResendState(r)
	view := VerifyEmailView{
		Base:                   s.site.BaseFor(r, user.Person(), "verify_email_body"),
		Email:                  strings.TrimSpace(user.Email),
		Confirmation:           confirmation,
		ErrorKey:               errorKey,
		ResendDisabled:         resend.Disabled,
		ResendAvailableAt:      resend.AvailableAt,
		ResendRemainingSeconds: resend.RemainingSeconds,
	}
	if err := s.site.Render(w, r, "verify_email.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s accountPages) postVerificationAppPathForUserID(r *http.Request, userID string) string {
	if s.people == nil {
		return page.HomePath
	}
	user, err := s.people.GetUserByID(r.Context(), userID)
	if err != nil {
		return page.HomePath
	}
	user.EmailVerified = true // the link has just proven it
	return s.guards.Landing(access.FromIdentity(user), "")
}

type emailVerificationResendState struct {
	Disabled         bool
	AvailableAt      int64
	RemainingSeconds int
}

func (s accountPages) emailVerificationResendTooSoon(r *http.Request) bool {
	return s.emailVerificationResendState(r).Disabled
}

func (s accountPages) emailVerificationResendState(r *http.Request) emailVerificationResendState {
	cookie, err := r.Cookie(emailVerificationResendCookie)
	if err != nil || cookie == nil {
		return emailVerificationResendState{}
	}
	unix, err := strconv.ParseInt(strings.TrimSpace(cookie.Value), 10, 64)
	if err != nil || unix <= 0 {
		return emailVerificationResendState{}
	}
	availableAt := time.Unix(unix, 0).Add(emailVerificationResendCooldown)
	remaining := availableAt.Sub(s.now())
	if remaining <= 0 {
		return emailVerificationResendState{}
	}
	secs := int((remaining + time.Second - 1) / time.Second)
	if secs < 1 {
		secs = 1
	}
	return emailVerificationResendState{
		Disabled:         true,
		AvailableAt:      availableAt.Unix(),
		RemainingSeconds: secs,
	}
}

func (s accountPages) setEmailVerificationResendCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     emailVerificationResendCookie,
		Value:    strconv.FormatInt(s.now().Unix(), 10),
		Path:     "/",
		MaxAge:   int(emailVerificationResendCooldown.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   page.SecureCookie(r),
	})
}

func (s accountPages) verifyRedirectURL(r *http.Request) string {
	return s.site.Origin(r) + emailVerificationConfirmPath()
}

func emailVerificationConfirmPath() string {
	return "/verify/confirm"
}

type VerifyEmailView struct {
	page.Base
	Email                  string
	ErrorKey               string
	Confirmation           string
	ResendDisabled         bool
	ResendAvailableAt      int64
	ResendRemainingSeconds int
}
