package main

import (
	"errors"
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func inviteAcceptParams(r *http.Request) (string, string, string, string) {
	query := r.URL.Query()
	return strings.TrimSpace(query.Get("teamId")),
		strings.TrimSpace(query.Get("membershipId")),
		strings.TrimSpace(query.Get("userId")),
		strings.TrimSpace(query.Get("secret"))
}

func (s accountPages) AcceptInvite(w http.ResponseWriter, r *http.Request) {
	if s.people == nil {
		http.NotFound(w, r)
		return
	}
	teamID, membershipID, userID, secret := inviteAcceptParams(r)
	if teamID == "" || membershipID == "" || userID == "" || secret == "" {
		http.Error(w, "invalid invite link", http.StatusBadRequest)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	session, needsPassword, err := s.affiliation.AcceptInvitationLink(r.Context(), affiliation.InvitationLink{
		TeamID:       teamID,
		MembershipID: membershipID,
		UserID:       userID,
		Secret:       secret,
	})
	if err != nil {
		switch {
		case errors.Is(err, affiliation.ErrAlreadyAffiliated):
			http.Error(w, "already belongs to another organization", http.StatusBadRequest)
		case errors.Is(err, affiliation.ErrInviteAcceptFailed):
			page.Fail(w, r, http.StatusBadRequest, "failed to accept invite", err, "failed to accept invite team=%s membership=%s user=%s", teamID, membershipID, userID)
		default:
			page.Fail(w, r, http.StatusInternalServerError, "failed to accept invite", err, "failed invite affiliation gate team=%s user=%s", teamID, userID)
		}
		return
	}
	established := s.establishMailboxProof(w, r, userID, mailboxProofInviteAccept, needsPassword)
	if !established.OK {
		return
	}
	if err := s.guards.StartSession(w, r, session); err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to login", err, "failed to write invite session cookie for user %s", userID)
		return
	}
	http.Redirect(w, r, established.RedirectPath, http.StatusSeeOther)
}

func (s accountPages) InvitePasswordForm(w http.ResponseWriter, r *http.Request, visitor access.SignedIn) {
	user := visitor.User
	view := InviteView{
		Base:  s.site.BaseFor(r, user.Person(), "invite_body"),
		Token: "password",
		Email: strings.TrimSpace(user.Email),
		Org:   strings.TrimSpace(user.OrgSlug),
		Roles: append([]string(nil), user.RoleSlugs...),
	}
	if err := s.site.Render(w, r, "invite.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s accountPages) SetInvitePassword(w http.ResponseWriter, r *http.Request, visitor access.SignedIn) {
	user, session := visitor.User, visitor.Session
	if err := r.ParseForm(); err != nil {
		page.Fail(w, r, http.StatusBadRequest, "invalid form", err, "failed to parse invite password form")
		return
	}
	password := strings.TrimSpace(r.FormValue("password"))
	confirmPassword := strings.TrimSpace(r.FormValue("confirm_password"))
	if password != confirmPassword {
		_ = s.site.RenderStatus(w, r, http.StatusBadRequest, "invite.html", InviteView{
			Base:     s.site.BaseFor(r, user.Person(), "invite_body"),
			Token:    "password",
			Email:    strings.TrimSpace(user.Email),
			Org:      strings.TrimSpace(user.OrgSlug),
			Roles:    append([]string(nil), user.RoleSlugs...),
			ErrorKey: "invite_error_password_mismatch",
		})
		return
	}
	if err := validatePassword(password); err != nil {
		_ = s.site.RenderStatus(w, r, http.StatusBadRequest, "invite.html", InviteView{
			Base:     s.site.BaseFor(r, user.Person(), "invite_body"),
			Token:    "password",
			Email:    strings.TrimSpace(user.Email),
			Org:      strings.TrimSpace(user.OrgSlug),
			Roles:    append([]string(nil), user.RoleSlugs...),
			ErrorKey: passwordPolicyErrorKey(err),
		})
		return
	}
	if err := s.people.UpdateCurrentPassword(r.Context(), session.Secret, password); err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to update password", err, "failed to update invited user password for %s", user.Email)
		return
	}
	http.Redirect(w, r, page.HomePath, http.StatusSeeOther)
}
