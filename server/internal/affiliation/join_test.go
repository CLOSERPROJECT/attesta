package affiliation_test

import (
	"context"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
)

// adaAsks returns the request of "ada" to join Acme, with the mail about it forgotten.
func adaAsks(t *testing.T, w *world) primitive.ObjectID {
	t.Helper()
	must(t, w.RequestToJoin(t.Context(), w.user("ada"), "acme", []string{"viewer", "editor"}))
	waiting, err := w.Waiting(t.Context(), w.user("ada"))
	must(t, err)
	*w.mail = mail.Recorder{BaseURL: w.mail.BaseURL}
	return waiting.Join.ID
}

func storedJoin(t *testing.T, w *world, id primitive.ObjectID) affiliation.JoinRequest {
	t.Helper()
	request, err := w.store.Store.LoadJoinRequestByID(t.Context(), id)
	must(t, err)
	return *request
}

func TestJoinAnOrganization(t *testing.T) {
	w := newWorld(t)
	w.addMember("acme", "owner2", true)
	twin := w.accounts["owner2"]
	twin.Email = "OWNER@example.com"
	w.accounts["owner2"] = twin
	w.addMember("acme", "silent", true)
	silent := w.accounts["silent"]
	silent.Email = " "
	w.accounts["silent"] = silent

	must(t, w.RequestToJoin(t.Context(), w.user("ada"), " acme ", []string{"viewer", "editor", "viewer"}))
	w.waits(t, "ada", "join acme")
	w.belongs(t, "ada", "")
	w.mailed(t, mail.Message{
		Kind: "affiliation.join.submitted", To: []string{"owner@example.com"}, Subject: "Join request: Acme",
		Body: `Requester ada@example.com submitted a join request for organization "Acme" (slug "acme") with roles [viewer editor].` + "\n\nOpen: https://attesta.example/my/organization/members",
	})

	queue, err := w.JoinRequests(t.Context(), w.user("owner"))
	must(t, err)
	if len(queue) != 1 || queue[0].RequesterEmail != "ada@example.com" || queue[0].RequesterUserID != "ada" || queue[0].Status != "pending" {
		t.Fatalf("the Org admin sees %+v", queue)
	}
	*w.mail = mail.Recorder{BaseURL: w.mail.BaseURL}
	must(t, w.ApproveJoin(t.Context(), queue[0].ID, w.user("owner")))
	w.belongs(t, "ada", "acme viewer,editor")
	w.waits(t, "ada", "")
	w.mailed(t, mail.Message{
		Kind: "affiliation.join.approved", To: []string{"ada@example.com"}, Subject: "Join request approved: Acme",
		Body: `Your request to join organization "Acme" (slug "acme") was approved.` + "\n\nOpen: https://attesta.example/my/organization",
	})
	if queue, err = w.JoinRequests(t.Context(), w.user("owner")); err != nil || len(queue) != 0 {
		t.Errorf("after the approval the Org admin sees %+v (%v)", queue, err)
	}
}

func TestDecidedJoinRequestIsKept(t *testing.T) {
	w := newWorld(t)
	approved := adaAsks(t, w)
	must(t, w.ApproveJoin(t.Context(), approved, w.user("owner")))
	got := storedJoin(t, w, approved)
	if got.Status != "approved" || got.DecidedByUserID != "owner" || !got.DecidedAt.Equal(decisionAt) || !got.UpdatedAt.Equal(decisionAt) || got.RejectReason != "" {
		t.Errorf("stored %+v", got)
	}
}

func TestJoinRequestsAreForTheOrgAdmin(t *testing.T) {
	w := newWorld(t)
	adaAsks(t, w)
	w.addOrg("other", "Other")
	w.addMember("other", "stranger", true)
	for name, user := range map[string]identity.User{
		"member": w.user("worker"), "requester": w.user("ada"), "other Organization": w.user("stranger"),
		"Org admin of nothing": {ID: "ghost", IsOrgAdmin: true, OrgSlug: " "}, "nobody": {},
	} {
		if queue, err := w.JoinRequests(t.Context(), user); err != nil || len(queue) != 0 {
			t.Errorf("%s sees %+v (%v)", name, queue, err)
		}
	}
}

func TestRequestToJoinRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		who, org string
		roles    []string
		before   func(*testing.T, *world)
		want     error
		waits    string
	}{
		"no Organization named":    {who: "worker", org: " ", want: affiliation.ErrNotFound},
		"already affiliated":       {who: "worker", org: "acme", roles: []string{"viewer"}, want: affiliation.ErrAlreadyAffiliated},
		"unknown Organization":     {who: "ada", org: "missing", roles: []string{"viewer"}, want: affiliation.ErrNotFound},
		"no roles":                 {who: "ada", org: "acme", want: affiliation.ErrInvalidRoles},
		"unknown role":             {who: "ada", org: "acme", roles: []string{"viewer", "pilot"}, want: affiliation.ErrInvalidRoles},
		"Org admin":                {who: "ada", org: "acme", roles: []string{"org-admin"}, want: affiliation.ErrInvalidRoles},
		"Org admin, other writing": {who: "ada", org: "acme", roles: []string{"org_admin"}, want: affiliation.ErrInvalidRoles},
		"waits to join": {who: "ada", org: "missing", want: affiliation.ErrPendingExists, waits: "join acme",
			before: func(t *testing.T, w *world) { adaAsks(t, w) }},
		"waits for an Organization": {who: "ada", org: "acme", roles: []string{"viewer"}, want: affiliation.ErrPendingExists, waits: "create new-org",
			before: func(t *testing.T, w *world) { adaFounds(t, w) }},
		"waiting unknown": {who: "ada", org: "acme", roles: []string{"viewer"}, want: errDown,
			before: func(_ *testing.T, w *world) { w.store.fails["find join"] = errDown }},
		"Organization cannot be loaded": {who: "ada", org: "acme", roles: []string{"viewer"}, want: errDown,
			before: func(_ *testing.T, w *world) {
				w.people.GetOrganizationBySlugFunc = func(context.Context, string) (*identity.Org, error) { return nil, errDown }
			}},
		"not stored": {who: "ada", org: "acme", roles: []string{"viewer"}, want: errDown,
			before: func(_ *testing.T, w *world) { w.store.fails["insert"] = errDown }},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			if tc.before != nil {
				tc.before(t, w)
			}
			refused(t, w.RequestToJoin(t.Context(), w.user(tc.who), tc.org, tc.roles), tc.want)
			clear(w.store.fails)
			w.waits(t, tc.who, tc.waits)
			w.mailed(t)
		})
	}
}

func TestRequestToJoinDoesNotNeedTheMail(t *testing.T) {
	for name, before := range map[string]func(*world){
		"mail down":          func(w *world) { w.mail.Err = errDown },
		"no Org admin":       func(w *world) { w.memberships = nil },
		"Org admins unknown": func(w *world) { w.people.ListOrganizationUsersFunc = failUsers },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			before(w)
			must(t, w.RequestToJoin(t.Context(), w.user("ada"), "acme", []string{"viewer"}))
			w.waits(t, "ada", "join acme")
		})
	}
}

func TestRejectJoin(t *testing.T) {
	for reason, body := range map[string]string{
		" not a fit ": `Your request to join organization "acme" was rejected. Reason: not a fit` + "\n\nOpen: https://attesta.example/my/onboarding",
		" ":           `Your request to join organization "acme" was rejected.` + "\n\nOpen: https://attesta.example/my/onboarding",
	} {
		w := newWorld(t)
		id := adaAsks(t, w)
		w.mail.Err = errDown
		must(t, w.RejectJoin(t.Context(), id, w.user("owner"), reason))
		w.belongs(t, "ada", "")
		w.waits(t, "ada", "")
		w.mailed(t, mail.Message{Kind: "affiliation.join.rejected", To: []string{"ada@example.com"}, Subject: "Join request rejected: acme", Body: body})
		if got := storedJoin(t, w, id); got.Status != "rejected" || got.DecidedByUserID != "owner" || !got.DecidedAt.Equal(decisionAt) {
			t.Errorf("stored %+v", got)
		}
		adaAsks(t, w)
	}
}

func TestDecideJoinRefused(t *testing.T) {
	type decide = func(*world, context.Context, primitive.ObjectID, identity.User) error
	approve := func(w *world, ctx context.Context, id primitive.ObjectID, by identity.User) error {
		return w.ApproveJoin(ctx, id, by)
	}
	reject := func(w *world, ctx context.Context, id primitive.ObjectID, by identity.User) error {
		return w.RejectJoin(ctx, id, by, "")
	}
	stranger := identity.User{ID: "stranger", OrgSlug: "other", IsOrgAdmin: true}
	for name, tc := range map[string]struct {
		decide decide
		by     identity.User
		before func(*world)
		want   error
	}{
		"approve for another Organization": {decide: approve, by: stranger, want: affiliation.ErrNotFound},
		"reject for another Organization":  {decide: reject, by: stranger, want: affiliation.ErrNotFound},
		"approve, request unreadable":      {decide: approve, before: func(w *world) { w.store.fails["load"] = errDown }, want: errDown},
		"approve, not stored":              {decide: approve, before: func(w *world) { w.store.fails["update"] = errDown }, want: errDown},
		"reject, not stored":               {decide: reject, before: func(w *world) { w.store.fails["update"] = errDown }, want: errDown},
		"approve who has joined elsewhere": {decide: approve, before: func(w *world) { w.addMembership("other", "ada", true, false, nil) }, want: affiliation.ErrAlreadyAffiliated},
		"approve who is gone":              {decide: approve, before: func(w *world) { delete(w.accounts, "ada") }, want: identity.ErrNotFound},
		"approve a role that is gone":      {decide: approve, before: func(w *world) { w.addOrg("acme", "Acme", "viewer") }, want: affiliation.ErrInvalidRoles},
		"approve into a gone Organization": {decide: approve, by: identity.User{ID: "owner"}, before: func(w *world) { delete(w.orgs, "acme") }, want: affiliation.ErrNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			id := adaAsks(t, w)
			if tc.by.ID == "" {
				tc.by = w.user("owner")
			}
			if tc.before != nil {
				tc.before(w)
			}
			refused(t, tc.decide(w, t.Context(), id, tc.by), tc.want)
			if got := storedJoin(t, w, id); got.Status != "pending" || got.DecidedByUserID != "" {
				t.Errorf("stored %+v", got)
			}
			w.mailed(t)
		})
	}
	for name, decide := range map[string]decide{"approve": approve, "reject": reject} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			refused(t, decide(w, t.Context(), primitive.NewObjectID(), w.user("owner")), affiliation.ErrNotFound)
			id := adaAsks(t, w)
			must(t, w.RejectJoin(t.Context(), id, w.user("owner"), ""))
			refused(t, decide(w, t.Context(), id, w.user("owner")), affiliation.ErrNotPending)
		})
	}
}

func TestFailedApprovalLeavesTheJoinRequestPending(t *testing.T) {
	for name, before := range map[string]func(*world){
		"no membership": func(w *world) {
			w.people.AddOrganizationUserByIDAsAdminFunc = func(context.Context, string, string, []string, bool) (identity.Membership, error) {
				return identity.Membership{}, errDown
			}
		},
		"no roles": func(w *world) { w.people.SetUserRolesFunc = failRoles },
		"account unreadable once a member": func(w *world) {
			w.people.GetUserByIDFunc = func(_ context.Context, id string) (identity.User, error) {
				if user := w.user(id); user.OrgSlug == "" {
					return user, nil
				}
				return identity.User{}, errDown
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			id := adaAsks(t, w)
			before(w)
			refused(t, w.ApproveJoin(t.Context(), id, w.user("owner")), errDown)
			w.belongs(t, "ada", "")
			w.waits(t, "ada", "join acme")
			w.mailed(t)
			if got := storedJoin(t, w, id); got.DecidedByUserID != "" || !got.DecidedAt.IsZero() {
				t.Errorf("stored %+v", got)
			}
		})
	}
}

func TestApproveJoinDoesNotNeedTheMail(t *testing.T) {
	w := newWorld(t)
	id := adaAsks(t, w)
	w.mail.Err = errDown
	must(t, w.ApproveJoin(t.Context(), id, w.user("owner")))
	w.belongs(t, "ada", "acme viewer,editor")
}

func failUsers(context.Context, string) ([]identity.User, error) { return nil, errDown }

func failRoles(context.Context, identity.User, []string, bool) (identity.User, error) {
	return identity.User{}, errDown
}

func failMemberships(context.Context, string) ([]identity.Membership, error) { return nil, errDown }

func TestDecideJoinByADeciderWithNoOrganization(t *testing.T) {
	w := newWorld(t)
	id := adaAsks(t, w)
	must(t, w.RejectJoin(t.Context(), id, identity.User{ID: "platform", OrgSlug: " "}, ""))
	if got := storedJoin(t, w, id); got.Status != "rejected" || got.DecidedByUserID != "platform" {
		t.Errorf("stored %+v", got)
	}
}
