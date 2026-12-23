package affiliation_test

import (
	"context"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
)

func TestMemberLeaves(t *testing.T) {
	w := newWorld(t)
	w.mail.Err = errDown
	must(t, w.Leave(t.Context(), "session of worker", w.user("worker")))
	w.belongs(t, "worker", "")
	w.belongs(t, "owner", "acme Org admin")
	w.mailed(t, mail.Message{
		Kind: "affiliation.member.left", To: []string{"owner@example.com"}, Subject: "Member left: Acme",
		Body: `worker@example.com left organization "Acme" (slug "acme").` + "\n\nOpen: https://attesta.example/my/organization/members",
	})
	must(t, w.RequestToJoin(t.Context(), w.user("worker"), "acme", []string{"editor"}))
}

func TestOrgAdminLeavesOnlyWhenAnotherStays(t *testing.T) {
	w := newWorld(t)
	w.addMember("acme", "platform", true)
	refused(t, w.Leave(t.Context(), "session of owner", w.user("owner")), affiliation.ErrSoleOrgAdmin)
	w.belongs(t, "owner", "acme Org admin")
	w.mailed(t)

	w.addMember("acme", "owner2", true)
	must(t, w.Leave(t.Context(), "session of owner", w.user("owner")))
	w.belongs(t, "owner", "")
	if got := w.mail.Messages(); len(got) != 1 || len(got[0].To) != 2 || got[0].To[0] != "platform@example.com" || got[0].To[1] != "owner2@example.com" {
		t.Errorf("mails sent %+v", got)
	}
	refused(t, w.Leave(t.Context(), "session of owner2", w.user("owner2")), affiliation.ErrSoleOrgAdmin)
}

// The standing in the session counts, not the one on the page that asked.
func TestLeaveBelievesTheSession(t *testing.T) {
	w := newWorld(t)
	stale := w.user("owner")
	stale.IsOrgAdmin = false
	refused(t, w.Leave(t.Context(), "session of owner", stale), affiliation.ErrSoleOrgAdmin)
}

func TestLeaveRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		who, session string
		before       func(*world)
		want         error
	}{
		"belongs nowhere":     {who: "ada", session: "session of ada", want: affiliation.ErrNotAffiliated},
		"another's session":   {who: "worker", session: "session of owner", want: identity.ErrUnauthorized},
		"no session":          {who: "worker", session: "none", want: identity.ErrNotFound},
		"members unknown":     {who: "owner", session: "session of owner", before: func(w *world) { w.people.ListOrganizationUsersFunc = failUsers }, want: errDown},
		"membership unknown":  {who: "worker", session: "session of worker", before: func(w *world) { w.memberships[1].ID = " " }, want: identity.ErrNotFound},
		"not deleted":         {who: "worker", session: "session of worker", before: func(w *world) { w.people.DeleteOrganizationMembershipFunc = failDelete }, want: errDown},
		"roles not taken":     {who: "worker", session: "session of worker", before: func(w *world) { w.people.SetUserRolesFunc = failRoles }, want: errDown},
		"account not to read": {who: "worker", session: "session of worker", before: func(w *world) { w.people.GetUserByIDFunc = failUser }, want: errDown},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			if tc.before != nil {
				tc.before(w)
			}
			refused(t, w.Leave(t.Context(), tc.session, w.user(tc.who)), tc.want)
			w.mailed(t)
		})
	}
	t.Run("has left since", func(t *testing.T) {
		w := newWorld(t)
		stale := w.user("worker")
		w.memberships = w.memberships[:1]
		refused(t, w.Leave(t.Context(), "session of worker", stale), affiliation.ErrNotAffiliated)
	})
}

func TestLeaveDoesNotNeedTheMail(t *testing.T) {
	w := newWorld(t)
	w.people.ListOrganizationUsersFunc = failUsers
	must(t, w.Leave(t.Context(), "session of worker", w.user("worker")))
	w.belongs(t, "worker", "")
	w.mailed(t)
}

func TestMemberLeftMailWithoutNames(t *testing.T) {
	w := newWorld(t)
	account := w.accounts["worker"]
	account.Email = ""
	w.accounts["worker"] = account
	delete(w.orgs, "acme")
	must(t, w.Leave(t.Context(), "session of worker", w.user("worker")))
	w.mailed(t, mail.Message{
		Kind: "affiliation.member.left", To: []string{"owner@example.com"}, Subject: "Member left: acme",
		Body: `worker left organization "acme" (slug "acme").` + "\n\nOpen: https://attesta.example/my/organization/members",
	})
}

func TestCanLeave(t *testing.T) {
	w := newWorld(t)
	can := func(id string, want bool) {
		t.Helper()
		if got := w.CanLeave(t.Context(), w.user(id)); got != want {
			t.Errorf("%s can leave: %v", id, got)
		}
	}
	can("worker", true)
	can("owner", false)
	w.addMember("acme", "owner2", true)
	can("owner", true)
	w.memberships = w.memberships[:2]
	w.people.ListOrganizationUsersFunc = failUsers
	can("owner", true)
}

func TestCanLoseOrgAdmin(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "platform@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	owner, member := identity.User{Email: "a@example.com", IsOrgAdmin: true}, identity.User{Email: "b@example.com"}
	platform := identity.User{Email: "platform@example.com", IsOrgAdmin: true}
	for name, tc := range map[string]struct {
		members []identity.User
		want    bool
	}{
		"nobody":         {nil, false},
		"one":            {[]identity.User{owner, member}, false},
		"Platform Admin": {[]identity.User{owner, platform}, false},
		"two":            {[]identity.User{owner, member, {Email: "c@example.com", IsOrgAdmin: true}}, true},
	} {
		if got := affiliation.CanLoseOrgAdmin(tc.members); got != tc.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestRemoveMember(t *testing.T) {
	w := newWorld(t)
	must(t, w.RemoveMember(t.Context(), "session of owner", "acme", "membership 2", " worker "))
	w.belongs(t, "worker", "")
	w.mailed(t)

	for name, tc := range map[string]struct {
		userID string
		before func(*world)
		want   error
	}{
		"account gone":           {userID: "worker", before: func(w *world) { delete(w.accounts, "worker") }},
		"account gone meanwhile": {userID: "worker", before: func(w *world) { w.people.SetUserRolesFunc = goneRoles }},
		"no account":             {userID: " ", before: func(w *world) { w.people.GetUserByIDFunc = failUser }},
		"not deleted":            {userID: "worker", before: func(w *world) { w.people.DeleteOrganizationMembershipFunc = failDelete }, want: errDown},
		"roles not taken":        {userID: "worker", before: func(w *world) { w.people.SetUserRolesFunc = failRoles }, want: errDown},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			tc.before(w)
			refused(t, w.RemoveMember(t.Context(), "session of owner", "acme", "membership 2", tc.userID), tc.want)
		})
	}
}

func failDelete(context.Context, string, string, string) error { return errDown }

func failUser(context.Context, string) (identity.User, error) { return identity.User{}, errDown }

func goneRoles(context.Context, identity.User, []string, bool) (identity.User, error) {
	return identity.User{}, identity.ErrNotFound
}
