package main

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func (s accountPages) resetRedirectURL(r *http.Request) string {
	return s.site.Origin(r) + "/reset/confirm"
}

func resetConfirmParams(r *http.Request) (string, string) {
	query := r.URL.Query()
	return strings.TrimSpace(query.Get("userId")), strings.TrimSpace(query.Get("secret"))
}

func (s accountPages) ResetForm(w http.ResponseWriter, r *http.Request) {
	view := ResetRequestView{
		Base:         s.site.Base(r, "reset_request_body"),
		Confirmation: s.site.FlashCode(r, "notice"),
	}
	if err := s.site.Render(w, r, "reset_request.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s accountPages) AskReset(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		page.Fail(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse reset request form")
		return
	}
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))

	if s.people != nil {
		if err := s.people.CreateRecovery(r.Context(), email, s.resetRedirectURL(r)); err != nil {
			if errors.Is(err, identity.ErrNotFound) {
				http.Redirect(w, r, "/reset?notice="+url.QueryEscape("reset_notice_request_sent"), http.StatusSeeOther)
				return
			}
			page.LogError(r, err, "failed to create password recovery for %s", email)
			_ = s.site.RenderStatus(w, r, http.StatusBadGateway, "reset_request.html", ResetRequestView{
				Base:     s.site.Base(r, "reset_request_body"),
				Email:    email,
				ErrorKey: "reset_request_error_send_failed",
			})
			return
		}
	}
	http.Redirect(w, r, "/reset?notice="+url.QueryEscape("reset_notice_request_sent"), http.StatusSeeOther)
}

func (s accountPages) SetPassword(w http.ResponseWriter, r *http.Request) {
	if s.people == nil {
		http.NotFound(w, r)
		return
	}
	userID, secret := resetConfirmParams(r)
	if userID == "" || secret == "" {
		http.Error(w, "invalid or expired reset link", http.StatusBadRequest)
		return
	}
	switch r.Method {
	case http.MethodGet:
		view := ResetSetView{
			Base:  s.site.Base(r, "reset_set_body"),
			Token: "confirm?userId=" + url.QueryEscape(userID) + "&secret=" + url.QueryEscape(secret),
		}
		if err := s.site.Render(w, r, "reset_set.html", view); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			page.Fail(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse reset confirmation form")
			return
		}
		password := strings.TrimSpace(r.FormValue("password"))
		confirmPassword := strings.TrimSpace(r.FormValue("confirm_password"))
		if password != confirmPassword {
			_ = s.site.RenderStatus(w, r, http.StatusBadRequest, "reset_set.html", ResetSetView{
				Base:     s.site.Base(r, "reset_set_body"),
				Token:    "confirm?userId=" + url.QueryEscape(userID) + "&secret=" + url.QueryEscape(secret),
				ErrorKey: "reset_set_error_password_mismatch",
			})
			return
		}
		if err := validatePassword(password); err != nil {
			_ = s.site.RenderStatus(w, r, http.StatusBadRequest, "reset_set.html", ResetSetView{
				Base:     s.site.Base(r, "reset_set_body"),
				Token:    "confirm?userId=" + url.QueryEscape(userID) + "&secret=" + url.QueryEscape(secret),
				ErrorKey: passwordPolicyErrorKey(err),
			})
			return
		}
		if err := s.people.CompleteRecovery(r.Context(), userID, secret, password); err != nil {
			page.Fail(w, r, http.StatusInternalServerError, "failed to reset password", err, "failed to complete password recovery for user %s", userID)
			return
		}
		established := s.establishMailboxProof(w, r, userID, mailboxProofPasswordRecovery, false)
		if !established.OK {
			return
		}
		http.Redirect(w, r, established.RedirectPath, http.StatusSeeOther)
		return
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
