package affiliation_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
)

const acceptURL = "https://attesta.example/invite"

func invite(t *testing.T, w *world, id string) affiliation.Invitation {
	t.Helper()
	must(t, w.Invite(t.Context(), "session of owner", affiliation.Invitation{OrgSlug: "acme", Email: id + "@example.com", RoleSlugs: []string{"viewer"}, IsOrgAdmin: true}, acceptURL))
	invitations, err := w.Invitations(t.Context(), identity.User{ID: id})
	must(t, err)
	if len(invitations) != 1 {
		t.Fatalf("%s is offered %+v", id, invitations)
	}
	return invitations[0]
}

func link(invitation affiliation.Invitation, id string) affiliation.InvitationLink {
	return affiliation.InvitationLink{TeamID: "team acme", MembershipID: invitation.MembershipID, UserID: id, Secret: "right"}
}

func (w *world) offered(t *testing.T, id string, want int) {
	t.Helper()
	if invitations, err := w.Invitations(t.Context(), identity.User{ID: id}); err != nil || len(invitations) != want {
		t.Errorf("%s is offered %+v (%v), want %d", id, invitations, err, want)
	}
}

func TestInviteAndAcceptSignedIn(t *testing.T) {
	w := newWorld(t)
	adaAsks(t, w)
	invitation := invite(t, w, "ada")
	want := affiliation.Invitation{
		MembershipID: invitation.MembershipID, OrgSlug: "acme", OrgName: "Acme", Email: "ada@example.com",
		RoleSlugs: []string{"viewer"}, IsOrgAdmin: true, InvitedAt: decisionAt,
	}
	if !reflect.DeepEqual(invitation, want) {
		t.Errorf("offered %+v", invitation)
	}
	w.belongs(t, "ada", "")

	must(t, w.AcceptInvitation(t.Context(), w.user("ada"), invitation.MembershipID, acceptURL))
	w.belongs(t, "ada", "acme Org admin viewer")
	w.offered(t, "ada", 0)
	w.waits(t, "ada", "")
	if w.sent != 1 {
		t.Errorf("%d invitations sent", w.sent)
	}
}

func TestAcceptedInvitationForgetsBothRequests(t *testing.T) {
	w := newWorld(t)
	_, err := w.store.InsertJoinRequest(t.Context(), affiliation.JoinRequest{RequesterUserID: "ada", OrgSlug: "acme"})
	must(t, err)
	_, err = w.store.InsertOrganizationCreationRequest(t.Context(), affiliation.OrganizationCreationRequest{RequesterUserID: "ada", ProposedSlug: "new-org"})
	must(t, err)
	must(t, w.AcceptInvitation(t.Context(), w.user("ada"), invite(t, w, "ada").MembershipID, acceptURL))
	w.waits(t, "ada", "")
}

func TestInvitationAcceptedWhenTheRequestStays(t *testing.T) {
	w := newWorld(t)
	adaAsks(t, w)
	w.store.fails["delete"] = errDown
	must(t, w.AcceptInvitation(t.Context(), w.user("ada"), invite(t, w, "ada").MembershipID, acceptURL))
	w.belongs(t, "ada", "acme Org admin viewer")
}

func TestInvite(t *testing.T) {
	for name, tc := range map[string]struct {
		org, email, session string
		before              func(*world)
		want                error
	}{
		"newcomer":              {org: "acme", email: "ada@example.com", session: "session of owner"},
		"address tidied up":     {org: " acme ", email: " ADA@example.com ", session: " session of owner "},
		"no account yet":        {org: "acme", email: "new@example.com", session: "session of owner"},
		"already a member":      {org: "ACME", email: "worker@example.com", session: "session of owner"},
		"belongs elsewhere":     {org: "other", email: "worker@example.com", session: "session of owner", want: affiliation.ErrAlreadyAffiliated},
		"no Organization named": {org: " ", email: "ada@example.com", session: "session of owner", want: affiliation.ErrNotFound},
		"no address":            {org: "acme", email: " ", session: "session of owner", want: affiliation.ErrNotFound},
		"no session":            {org: "acme", email: "ada@example.com", want: identity.ErrUnauthorized},
		"account unknown": {org: "acme", email: "ada@example.com", session: "session of owner", want: errDown, before: func(w *world) {
			w.people.GetUserByEmailFunc = func(context.Context, string) (identity.User, error) { return identity.User{}, errDown }
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			if tc.before != nil {
				tc.before(w)
			}
			err := w.Invite(t.Context(), tc.session, affiliation.Invitation{OrgSlug: tc.org, Email: tc.email}, " "+acceptURL+" ")
			refused(t, err, tc.want)
			if (w.sent == 1) != (tc.want == nil) {
				t.Errorf("%d invitations sent", w.sent)
			}
		})
	}
}

func TestInvitationsLeaveOutWhatCannotBeAnswered(t *testing.T) {
	w := newWorld(t)
	w.people.ListUserMembershipsFunc = func(context.Context, string) ([]identity.Membership, error) {
		return []identity.Membership{
			{ID: "confirmed", OrgSlug: "acme", Confirmed: true},
			{ID: " ", OrgSlug: "acme"},
			{ID: "of nothing"},
			{ID: " by slug ", OrgSlug: " acme ", OrgName: " "},
			{ID: "by team", TeamID: " team "},
		}, nil
	}
	got, err := w.Invitations(t.Context(), w.user("ada"))
	must(t, err)
	want := []affiliation.Invitation{
		{MembershipID: "by slug", OrgSlug: "acme", OrgName: "acme"},
		{MembershipID: "by team", OrgSlug: "team", OrgName: "team"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("offered %+v", got)
	}
	w.offered(t, " ", 0)
}

func TestAcceptInvitationRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		who, membership string
		before          func(*world)
		want            error
	}{
		"belongs somewhere": {who: "worker", membership: "membership 3", want: affiliation.ErrAlreadyAffiliated},
		"none named":        {who: "ada", membership: " ", want: affiliation.ErrNotFound},
		"another's":         {who: "ada", membership: "membership 2", want: affiliation.ErrNotFound},
		"list unknown": {who: "ada", membership: "membership 3", want: errDown,
			before: func(w *world) { w.people.ListUserMembershipsFunc = failMemberships }},
		"not replaced": {who: "ada", membership: "membership 3", want: errDown, before: func(w *world) {
			w.people.DeleteOrganizationMembershipAsAdminFunc = func(context.Context, string, string) error { return errDown }
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			invite(t, w, "ada")
			before := w.user(tc.who)
			if tc.before != nil {
				tc.before(w)
			}
			refused(t, w.AcceptInvitation(t.Context(), w.user(tc.who), tc.membership, acceptURL), tc.want)
			if !reflect.DeepEqual(w.user(tc.who), before) {
				t.Errorf("%s became %+v", tc.who, w.user(tc.who))
			}
		})
	}
}

func TestFailedAcceptInvitesAgain(t *testing.T) {
	w := newWorld(t)
	invitation := invite(t, w, "ada")
	w.people.SetUserRolesFunc = failRoles
	refused(t, w.AcceptInvitation(t.Context(), w.user("ada"), invitation.MembershipID, acceptURL), errDown)
	w.belongs(t, "ada", "")
	again, err := w.Invitations(t.Context(), w.user("ada"))
	must(t, err)
	if w.sent != 2 || len(again) != 1 || again[0].OrgSlug != "acme" || !again[0].IsOrgAdmin || !reflect.DeepEqual(again[0].RoleSlugs, []string{"viewer"}) {
		t.Errorf("%d invitations sent, offered %+v", w.sent, again)
	}

	nowhere := w.user("ada")
	nowhere.Email = " "
	refused(t, w.AcceptInvitation(t.Context(), nowhere, again[0].MembershipID, acceptURL), errDown)
	if w.sent != 2 {
		t.Error("invited without an address")
	}
}

func TestAcceptInvitationLink(t *testing.T) {
	for name, passwordSet := range map[string]bool{"new account": false, "known account": true} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			account := w.accounts["ada"]
			account.PasswordSet = passwordSet
			w.accounts["ada"] = account
			adaFounds(t, w)
			session, needsPassword, err := w.AcceptInvitationLink(t.Context(), link(invite(t, w, "ada"), "ada"))
			must(t, err)
			if session.Secret != "session of ada" || needsPassword == passwordSet {
				t.Errorf("session %+v, needs a password: %v", session, needsPassword)
			}
			if got := w.user("ada").OrgSlug; got != "acme" {
				t.Errorf("belongs to %q", got)
			}
			w.waits(t, "ada", "")
		})
	}
}

func TestAcceptInvitationLinkWithoutReadableAccount(t *testing.T) {
	w := newWorld(t)
	delete(w.accounts, "ada")
	session, needsPassword, err := w.AcceptInvitationLink(t.Context(), link(invite(t, w, "ada"), "ada"))
	must(t, err)
	if session.Secret != "session of ada" || needsPassword {
		t.Errorf("session %+v, needs a password: %v", session, needsPassword)
	}
}

func TestAcceptInvitationLinkOfOwnOrganization(t *testing.T) {
	w := newWorld(t)
	_, _, err := w.AcceptInvitationLink(t.Context(), affiliation.InvitationLink{TeamID: "team acme", MembershipID: "membership 2", UserID: "worker", Secret: "right"})
	must(t, err)
}

func TestAcceptInvitationLinkRefused(t *testing.T) {
	elsewhere := func(w *world) {
		w.addOrg("other", "Other")
		w.addMembership("other", "ada", true, false, nil)
	}
	for name, tc := range map[string]struct {
		spoil  func(*affiliation.InvitationLink)
		before func(*world)
		want   error
	}{
		"no team":           {spoil: func(l *affiliation.InvitationLink) { l.TeamID = " " }, want: affiliation.ErrNotFound},
		"no membership":     {spoil: func(l *affiliation.InvitationLink) { l.MembershipID = " " }, want: affiliation.ErrNotFound},
		"no user":           {spoil: func(l *affiliation.InvitationLink) { l.UserID = " " }, want: affiliation.ErrNotFound},
		"no secret":         {spoil: func(l *affiliation.InvitationLink) { l.Secret = " " }, want: affiliation.ErrNotFound},
		"wrong secret":      {spoil: func(l *affiliation.InvitationLink) { l.Secret = "wrong" }, want: affiliation.ErrInviteAcceptFailed},
		"belongs elsewhere": {before: elsewhere, want: affiliation.ErrAlreadyAffiliated},
		"belongs to a gone Organization": {want: affiliation.ErrAlreadyAffiliated, before: func(w *world) {
			elsewhere(w)
			delete(w.orgs, "other")
		}},
		"own Organization unknown": {want: errDown, before: func(w *world) {
			elsewhere(w)
			w.people.GetOrganizationBySlugFunc = func(context.Context, string) (*identity.Org, error) { return nil, errDown }
		}},
		"account unknown": {want: errDown, before: func(w *world) {
			w.people.GetUserByIDFunc = func(context.Context, string) (identity.User, error) { return identity.User{}, errDown }
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			link := link(invite(t, w, "ada"), "ada")
			if tc.spoil != nil {
				tc.spoil(&link)
			}
			if tc.before != nil {
				tc.before(w)
			}
			session, _, err := w.AcceptInvitationLink(t.Context(), link)
			refused(t, err, tc.want)
			if session.Secret != "" {
				t.Errorf("signed in with %+v", session)
			}
			w.offered(t, "ada", 1)
		})
	}
}

func TestRejectInvitation(t *testing.T) {
	w := newWorld(t)
	invitation := invite(t, w, "ada")
	refused(t, w.RejectInvitation(t.Context(), w.user("worker"), invitation.MembershipID), affiliation.ErrNotFound)
	refused(t, w.RejectInvitation(t.Context(), w.user("ada"), "membership 2"), affiliation.ErrNotFound)
	w.offered(t, "ada", 1)
	must(t, w.RejectInvitation(t.Context(), w.user("ada"), " "+invitation.MembershipID+" "))
	w.offered(t, "ada", 0)
	w.belongs(t, "ada", "")
	w.belongs(t, "worker", "acme viewer")
}

func TestCancelInvitation(t *testing.T) {
	w := newWorld(t)
	account := w.accounts["ada"]
	account.RoleSlugs = []string{"viewer"}
	w.accounts["ada"] = account
	must(t, w.CancelInvitation(t.Context(), "session of owner", " acme ", invite(t, w, "ada").MembershipID))
	w.offered(t, "ada", 0)
	w.belongs(t, "ada", "")

	must(t, w.CancelInvitation(t.Context(), "session of owner", "acme", invite(t, w, "new").MembershipID))
	w.offered(t, "new", 0)
}

func TestCancelInvitationRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		session, org, membership string
		before                   func(*world)
		want                     error
	}{
		"no session":            {org: "acme", membership: "membership 3", want: affiliation.ErrNotFound},
		"no Organization named": {session: "session of owner", membership: "membership 3", want: affiliation.ErrNotFound},
		"none named":            {session: "session of owner", org: "acme", membership: " ", want: affiliation.ErrNotFound},
		"unknown":               {session: "session of owner", org: "acme", membership: "missing", want: affiliation.ErrNotFound},
		"of another":            {session: "session of owner", org: "other", membership: "membership 3", want: affiliation.ErrNotFound},
		"already accepted":      {session: "session of owner", org: "acme", membership: "membership 2", want: affiliation.ErrNotFound},
		"Platform Admin's": {session: "session of owner", org: "acme", membership: "membership 3", want: affiliation.ErrNotFound,
			before: func(w *world) { w.memberships[2].Email = "platform@example.com" }},
		"list unknown": {session: "session of owner", org: "acme", membership: "membership 3", want: errDown,
			before: func(w *world) { w.people.ListOrganizationMembershipsFunc = failMemberships }},
		"not deleted": {session: "a stranger's", org: "acme", membership: "membership 3", want: identity.ErrUnauthorized},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			invite(t, w, "ada")
			if tc.before != nil {
				tc.before(w)
			}
			refused(t, w.CancelInvitation(t.Context(), tc.session, tc.org, tc.membership), tc.want)
			w.offered(t, "ada", 1)
			w.belongs(t, "worker", "acme viewer")
		})
	}
}
