package affiliation_test

import (
	"context"
	"testing"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
)

var platformAdmin = identity.User{ID: "platform", Email: "platform@example.com", IsPlatformAdmin: true}

func adaFounds(t *testing.T, w *world) primitive.ObjectID {
	t.Helper()
	must(t, w.RequestOrganization(t.Context(), w.user("ada"), "New Org"))
	waiting, err := w.Waiting(t.Context(), w.user("ada"))
	must(t, err)
	*w.mail = mail.Recorder{BaseURL: w.mail.BaseURL}
	return waiting.Organization.ID
}

func storedCreation(t *testing.T, w *world, id primitive.ObjectID) affiliation.OrganizationCreationRequest {
	t.Helper()
	request, err := w.store.Store.LoadOrganizationCreationRequestByID(t.Context(), id)
	must(t, err)
	return *request
}

func TestFoundAnOrganization(t *testing.T) {
	w := newWorld(t)
	must(t, w.RequestOrganization(t.Context(), w.user("ada"), " New Org "))
	w.waits(t, "ada", "create new-org")
	w.mailed(t, mail.Message{
		Kind: "affiliation.organization_creation.submitted", To: []string{"platform@example.com"}, Subject: "Organization creation request: New Org",
		Body: `Requester ada@example.com submitted an organization creation request for "New Org" (slug "new-org").` + "\n\nOpen: https://attesta.example/admin/organizations",
	})

	queue, err := w.OrganizationCreationRequests(t.Context())
	must(t, err)
	if len(queue) != 1 || queue[0].RequesterEmail != "ada@example.com" || queue[0].RequesterUserID != "ada" || queue[0].ProposedName != "New Org" || queue[0].Status != "pending" {
		t.Fatalf("the Platform Admin sees %+v", queue)
	}
	*w.mail = mail.Recorder{BaseURL: w.mail.BaseURL, Err: errDown}
	must(t, w.ApproveOrganization(t.Context(), queue[0].ID, platformAdmin))
	w.belongs(t, "ada", "new-org Org admin")
	w.waits(t, "ada", "")
	w.mailed(t, mail.Message{
		Kind: "affiliation.organization_creation.approved", To: []string{"ada@example.com"}, Subject: "Organization creation approved: New Org",
		Body: `Your request to create organization "New Org" (slug "new-org") was approved.` + "\n\nOpen: https://attesta.example/my/organization",
	})
	if got := storedCreation(t, w, queue[0].ID); got.Status != "approved" || got.DecidedByUserID != "platform" || !got.DecidedAt.Equal(decisionAt) || !got.UpdatedAt.Equal(decisionAt) {
		t.Errorf("stored %+v", got)
	}
	if queue, err = w.OrganizationCreationRequests(t.Context()); err != nil || len(queue) != 0 {
		t.Errorf("after the approval the Platform Admin sees %+v (%v)", queue, err)
	}
}

func TestRequestOrganizationRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		who, asks string
		before    func(*testing.T, *world)
		want      error
		waits     string
	}{
		"no name":            {who: "worker", asks: " ", want: affiliation.ErrInvalidName},
		"already affiliated": {who: "worker", asks: "New Org", want: affiliation.ErrAlreadyAffiliated},
		"name taken":         {who: "ada", asks: "ACME", want: affiliation.ErrOrganizationSlugExists},
		"waits to join": {who: "ada", asks: "Acme", want: affiliation.ErrPendingExists, waits: "join acme",
			before: func(t *testing.T, w *world) { adaAsks(t, w) }},
		"waits for an Organization": {who: "ada", asks: "Another", want: affiliation.ErrPendingExists, waits: "create new-org",
			before: func(t *testing.T, w *world) { adaFounds(t, w) }},
		"waiting unknown": {who: "ada", asks: "New Org", want: errDown,
			before: func(_ *testing.T, w *world) { w.store.fails["find organization"] = errDown }},
		"names unknown": {who: "ada", asks: "New Org", want: errDown,
			before: func(_ *testing.T, w *world) {
				w.people.GetOrganizationBySlugFunc = func(context.Context, string) (*identity.Org, error) { return nil, errDown }
			}},
		"not stored": {who: "ada", asks: "New Org", want: errDown,
			before: func(_ *testing.T, w *world) { w.store.fails["insert"] = errDown }},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			if tc.before != nil {
				tc.before(t, w)
			}
			refused(t, w.RequestOrganization(t.Context(), w.user(tc.who), tc.asks), tc.want)
			clear(w.store.fails)
			w.waits(t, tc.who, tc.waits)
			w.mailed(t)
		})
	}
}

func TestRequestOrganizationDoesNotNeedTheMail(t *testing.T) {
	w := newWorld(t)
	w.mail.Err = errDown
	must(t, w.RequestOrganization(t.Context(), w.user("ada"), "New Org"))
	w.waits(t, "ada", "create new-org")

	quiet := newWorld(t)
	quiet.Affiliation = affiliation.New(quiet.people, quiet.store, quiet.mail, nil, nil)
	must(t, quiet.RequestOrganization(t.Context(), quiet.user("ada"), "New Org"))
	quiet.waits(t, "ada", "create new-org")
	quiet.mailed(t)
}

func TestRejectOrganization(t *testing.T) {
	for reason, body := range map[string]string{
		" duplicate ": `Your request to create organization "New Org" (slug "new-org") was rejected. Reason: duplicate` + "\n\nOpen: https://attesta.example/my/onboarding",
		"":            `Your request to create organization "New Org" (slug "new-org") was rejected.` + "\n\nOpen: https://attesta.example/my/onboarding",
	} {
		w := newWorld(t)
		id := adaFounds(t, w)
		w.mail.Err = errDown
		must(t, w.RejectOrganization(t.Context(), id, platformAdmin, reason))
		w.belongs(t, "ada", "")
		w.waits(t, "ada", "")
		w.mailed(t, mail.Message{Kind: "affiliation.organization_creation.rejected", To: []string{"ada@example.com"}, Subject: "Organization creation rejected: New Org", Body: body})
		if got := storedCreation(t, w, id); got.Status != "rejected" || got.DecidedByUserID != "platform" || !got.DecidedAt.Equal(decisionAt) {
			t.Errorf("stored %+v", got)
		}
		adaFounds(t, w)
	}
}

func TestDecideOrganizationRefused(t *testing.T) {
	type decide = func(*world, context.Context, primitive.ObjectID) error
	approve := func(w *world, ctx context.Context, id primitive.ObjectID) error {
		return w.ApproveOrganization(ctx, id, platformAdmin)
	}
	reject := func(w *world, ctx context.Context, id primitive.ObjectID) error {
		return w.RejectOrganization(ctx, id, platformAdmin, "")
	}
	for name, tc := range map[string]struct {
		decide decide
		before func(*world)
		want   error
	}{
		"approve, request unreadable":      {approve, func(w *world) { w.store.fails["load"] = errDown }, errDown},
		"approve, not stored":              {approve, func(w *world) { w.store.fails["update"] = errDown }, errDown},
		"reject, not stored":               {reject, func(w *world) { w.store.fails["update"] = errDown }, errDown},
		"approve who has joined elsewhere": {approve, func(w *world) { w.addMembership("acme", "ada", true, false, nil) }, affiliation.ErrAlreadyAffiliated},
		"approve who is gone":              {approve, func(w *world) { delete(w.accounts, "ada") }, identity.ErrNotFound},
		"approve a name taken since":       {approve, func(w *world) { w.addOrg("new-org", "New Org") }, affiliation.ErrOrganizationSlugExists},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			id := adaFounds(t, w)
			tc.before(w)
			refused(t, tc.decide(w, t.Context(), id), tc.want)
			if got := storedCreation(t, w, id); got.Status != "pending" || got.DecidedByUserID != "" {
				t.Errorf("stored %+v", got)
			}
			w.mailed(t)
		})
	}
	for name, decide := range map[string]decide{"approve": approve, "reject": reject} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			refused(t, decide(w, t.Context(), primitive.NewObjectID()), affiliation.ErrNotFound)
			id := adaFounds(t, w)
			must(t, w.RejectOrganization(t.Context(), id, platformAdmin, ""))
			refused(t, decide(w, t.Context(), id), affiliation.ErrNotPending)
		})
	}
}

func TestFailedApprovalLeavesNoOrganization(t *testing.T) {
	for name, before := range map[string]func(*world){
		"no Organization": func(w *world) {
			w.people.CreateOrganizationAsAdminFunc = func(context.Context, string) (identity.Org, error) { return identity.Org{}, errDown }
		},
		"no membership": func(w *world) {
			w.people.AddOrganizationUserByIDAsAdminFunc = func(context.Context, string, string, []string, bool) (identity.Membership, error) {
				return identity.Membership{}, errDown
			}
		},
		"no standing": func(w *world) { w.people.SetUserRolesFunc = failRoles },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			id := adaFounds(t, w)
			before(w)
			refused(t, w.ApproveOrganization(t.Context(), id, platformAdmin), errDown)
			if _, exists := w.orgs["new-org"]; exists {
				t.Error("the Organization is still there")
			}
			w.belongs(t, "ada", "")
			w.waits(t, "ada", "create new-org")
			w.mailed(t)
			if got := storedCreation(t, w, id); got.DecidedByUserID != "" || !got.DecidedAt.IsZero() {
				t.Errorf("stored %+v", got)
			}
		})
	}
}

func TestDeleteOrganization(t *testing.T) {
	w := newWorld(t)
	w.addOrg("other", "Other")
	w.addMember("other", "stranger", true, "pilot")
	w.addMembership("acme", "worker", true, false, nil)
	w.addMembership("acme", "", false, false, nil)
	w.addMembership("acme", "gone", true, false, nil)
	setRoles, cleared := w.people.SetUserRolesFunc, map[string]int{}
	w.people.SetUserRolesFunc = func(ctx context.Context, user identity.User, roles []string, isOrgAdmin bool) (identity.User, error) {
		cleared[user.ID]++
		return setRoles(ctx, user, roles, isOrgAdmin)
	}

	must(t, w.DeleteOrganization(t.Context(), " acme "))
	if _, exists := w.orgs["acme"]; exists {
		t.Error("the Organization is still there")
	}
	w.belongs(t, "owner", "")
	w.belongs(t, "worker", "")
	w.belongs(t, "stranger", "other Org admin pilot")
	if len(cleared) != 2 || cleared["owner"] != 1 || cleared["worker"] != 1 {
		t.Errorf("roles cleared %v", cleared)
	}
	w.mailed(t)
}

func TestDeleteOrganizationGoesOnAfterAnAccountThatFails(t *testing.T) {
	w := newWorld(t)
	getUser := w.people.GetUserByIDFunc
	w.people.GetUserByIDFunc = func(ctx context.Context, id string) (identity.User, error) {
		if id == "owner" {
			return identity.User{}, errDown
		}
		return getUser(ctx, id)
	}
	must(t, w.DeleteOrganization(t.Context(), "acme"))
	w.belongs(t, "worker", "")
	w.belongs(t, "owner", " Org admin")
}

func TestDeleteOrganizationRefused(t *testing.T) {
	for name, tc := range map[string]struct {
		slug   string
		before func(*world)
		want   error
	}{
		"no name":         {slug: " ", before: func(*world) {}, want: affiliation.ErrNotFound},
		"members unknown": {slug: "acme", before: func(w *world) { w.people.ListOrganizationMembershipsFunc = failMemberships }, want: errDown},
		"not deleted": {slug: "acme", before: func(w *world) {
			w.people.DeleteOrganizationAsAdminFunc = func(context.Context, string) error { return errDown }
		}, want: errDown},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			tc.before(w)
			refused(t, w.DeleteOrganization(t.Context(), tc.slug), tc.want)
			w.belongs(t, "owner", "acme Org admin")
			w.belongs(t, "worker", "acme viewer")
		})
	}
}
