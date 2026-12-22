package main

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

// sentInside answers the request of somebody who is signed in already.
func (s accountPages) sentInside(w http.ResponseWriter, r *http.Request) bool {
	visitor, err := s.guards.Visitor(r)
	if err != nil {
		return false
	}
	if visitor.MayUseApp() {
		http.Redirect(w, r, page.HomePath, http.StatusSeeOther)
	} else {
		http.Redirect(w, r, page.VerifyEmailPath, http.StatusSeeOther)
	}
	return true
}

func (s accountPages) LoginForm(w http.ResponseWriter, r *http.Request) {
	if s.sentInside(w, r) {
		return
	}
	view := LoginView{
		Base:         s.site.Base(r, "login_body"),
		Next:         page.NextPath(r, page.HomePath),
		Confirmation: s.site.FlashCode(r, "notice"),
		ShowSignup:   access.SignupIsOpen(),
	}
	if err := s.site.Render(w, r, "login.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s accountPages) Login(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		page.Fail(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse login form")
		return
	}
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	password := strings.TrimSpace(r.FormValue("password"))
	next := page.NextPath(r, page.HomePath)
	if err := s.turnstile.Verify(r); err != nil {
		page.LogError(r, err, "failed to verify login turnstile response")
		view := LoginView{
			Base:       s.site.Base(r, "login_body"),
			Email:      email,
			Next:       next,
			ErrorKey:   "login_error_verification_failed",
			ShowSignup: access.SignupIsOpen(),
		}
		_ = s.site.RenderStatus(w, r, http.StatusBadRequest, "login.html", view)
		return
	}

	if adminEmail, adminPassword, ok := identity.PlatformAdmin(); ok && strings.EqualFold(email, adminEmail) {
		if subtle.ConstantTimeCompare([]byte(password), []byte(adminPassword)) != 1 {
			view := LoginView{
				Base:       s.site.Base(r, "login_body"),
				Email:      email,
				Next:       next,
				ErrorKey:   "login_error_invalid_credentials",
				ShowSignup: access.SignupIsOpen(),
			}
			_ = s.site.RenderStatus(w, r, http.StatusUnauthorized, "login.html", view)
			return
		}
		if err := s.guards.StartPlatformAdminSession(w, r); err != nil {
			page.Fail(w, r, http.StatusInternalServerError, "login failed", err, "failed to write platform admin session cookie")
			return
		}
		http.Redirect(w, r, next, http.StatusSeeOther)
		return
	}

	if s.people == nil {
		http.Error(w, "login unavailable", http.StatusServiceUnavailable)
		return
	}
	session, err := s.people.CreateEmailPasswordSession(r.Context(), email, password)
	if isLoginCredentialError(err) {
		view := LoginView{
			Base:       s.site.Base(r, "login_body"),
			Email:      email,
			Next:       next,
			ErrorKey:   "login_error_invalid_credentials",
			ShowSignup: access.SignupIsOpen(),
		}
		_ = s.site.RenderStatus(w, r, http.StatusUnauthorized, "login.html", view)
		return
	}
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "login failed", err, "failed to create email/password session for %s", email)
		return
	}
	if err := s.guards.StartSession(w, r, session); err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "login failed", err, "failed to write session cookie for %s", email)
		return
	}
	redirectTarget := next
	if identityUser, userErr := s.people.GetCurrentUser(r.Context(), session.Secret); userErr == nil {
		redirectTarget = s.guards.Landing(access.FromIdentity(identityUser), next)
	}
	http.Redirect(w, r, redirectTarget, http.StatusSeeOther)
}

func (s accountPages) SignupForm(w http.ResponseWriter, r *http.Request) {
	if s.sentInside(w, r) {
		return
	}
	view := SignupView{Base: s.site.Base(r, "signup_body")}
	if err := s.site.Render(w, r, "signup.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s accountPages) Signup(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		page.Fail(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse signup form")
		return
	}
	if s.people == nil {
		http.Error(w, "signup unavailable", http.StatusServiceUnavailable)
		return
	}
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	name := strings.TrimSpace(r.FormValue("name"))
	password := strings.TrimSpace(r.FormValue("password"))
	confirmPassword := strings.TrimSpace(r.FormValue("confirm_password"))
	if name == "" {
		_ = s.site.RenderStatus(w, r, http.StatusBadRequest, "signup.html", SignupView{
			Base:     s.site.Base(r, "signup_body"),
			Email:    email,
			Name:     name,
			ErrorKey: "signup_error_name_required",
		})
		return
	}
	if len(name) > 128 {
		_ = s.site.RenderStatus(w, r, http.StatusBadRequest, "signup.html", SignupView{
			Base:     s.site.Base(r, "signup_body"),
			Email:    email,
			Name:     name,
			ErrorKey: "signup_error_name_too_long",
		})
		return
	}
	if password != confirmPassword {
		_ = s.site.RenderStatus(w, r, http.StatusBadRequest, "signup.html", SignupView{
			Base:     s.site.Base(r, "signup_body"),
			Email:    email,
			Name:     name,
			ErrorKey: "signup_error_password_mismatch",
		})
		return
	}
	if err := validatePassword(password); err != nil {
		_ = s.site.RenderStatus(w, r, http.StatusBadRequest, "signup.html", SignupView{
			Base:     s.site.Base(r, "signup_body"),
			Email:    email,
			Name:     name,
			ErrorKey: passwordPolicyErrorKey(err),
		})
		return
	}
	if err := s.turnstile.Verify(r); err != nil {
		page.LogError(r, err, "failed to verify signup turnstile response")
		_ = s.site.RenderStatus(w, r, http.StatusBadRequest, "signup.html", SignupView{
			Base:     s.site.Base(r, "signup_body"),
			Email:    email,
			Name:     name,
			ErrorKey: "signup_error_verification_failed",
		})
		return
	}
	if _, err := s.people.CreateAccount(r.Context(), email, password, name); err != nil && !errors.Is(err, identity.ErrUnauthorized) {
		page.Fail(w, r, http.StatusInternalServerError, "signup failed", err, "failed to create account for %s", email)
		return
	}
	session, err := s.people.CreateEmailPasswordSession(r.Context(), email, password)
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "signup failed", err, "failed to create session after signup for %s", email)
		return
	}
	if err := s.guards.StartSession(w, r, session); err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "signup failed", err, "failed to write signup session cookie for %s", email)
		return
	}
	if _, err := s.people.GetCurrentUser(r.Context(), session.Secret); err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "signup failed", err, "failed to load signed up user %s", email)
		return
	}
	redirectTarget := page.VerifyEmailPath
	if err := s.verification().Start(r.Context(), session.Secret, s.verifyRedirectURL(r)); err != nil {
		page.LogError(r, err, "failed to start email verification after signup for %s", email)
		redirectTarget = page.VerifyEmailPath + "?notice=" + url.QueryEscape("verify_notice_send_failed")
	} else {
		s.setEmailVerificationResendCookie(w, r)
	}
	http.Redirect(w, r, redirectTarget, http.StatusSeeOther)
}

func (s accountPages) Logout(w http.ResponseWriter, r *http.Request) {
	s.guards.EndSession(w, r)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func isLoginCredentialError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, identity.ErrUnauthorized) || errors.Is(err, identity.ErrNotFound) {
		return true
	}
	type statusCoder interface {
		GetStatusCode() int
	}
	var appErr statusCoder
	if errors.As(err, &appErr) {
		switch appErr.GetStatusCode() {
		case http.StatusBadRequest, http.StatusUnauthorized, http.StatusNotFound:
			return true
		}
	}
	return false
}

func validatePassword(value string) error {
	password := strings.TrimSpace(value)
	if len(password) < 12 {
		return errors.New("password must be at least 12 characters")
	}
	return nil
}

func passwordPolicyErrorKey(err error) string {
	if err == nil {
		return ""
	}
	if strings.Contains(strings.ToLower(err.Error()), "12 characters") {
		return "auth_error_password_min_length"
	}
	return "auth_error_generic"
}
