package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

type fakeMembers struct {
	marks page.Attention
	err   error
}

func (f fakeMembers) AccountMenu(visitor identity.User) page.AccountMenu {
	return page.AccountMenu{AccountOrgName: visitor.OrgSlug}
}

func (f fakeMembers) Attention(context.Context, identity.User) (page.Attention, error) {
	return f.marks, f.err
}

type fakeWorklist struct {
	hasWork bool
	err     error
	asked   int
}

func (f *fakeWorklist) HasWork(context.Context, identity.User) (bool, error) {
	f.asked++
	return f.hasWork, f.err
}

func TestSiteGreetsTheVisitor(t *testing.T) {
	down := errors.New("down")
	joins := page.Attention{HasAttention: true, HasJoinRequestAttention: true}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	visitor := identity.User{Email: "a@acme.test", OrgSlug: "acme"}
	for _, tc := range []struct {
		name     string
		members  fakeMembers
		worklist fakeWorklist
		want     page.Attention
		asked    int
	}{
		{name: "nothing waits", asked: 1},
		{name: "a request waits", members: fakeMembers{marks: joins}, want: joins, asked: 1},
		{name: "work waits", worklist: fakeWorklist{hasWork: true}, want: page.Attention{HasAttention: true}, asked: 1},
		{name: "requests fail", members: fakeMembers{marks: joins, err: down}, worklist: fakeWorklist{hasWork: true}},
		{name: "work fails", members: fakeMembers{marks: joins}, worklist: fakeWorklist{err: down}, want: joins, asked: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			site := siteOf("")
			site.Greet(tc.members, &tc.worklist)
			page := site.BaseFor(r, visitor, "home_body")
			if page.Attention != tc.want || tc.worklist.asked != tc.asked {
				t.Fatalf("marks = %+v after %d questions about work", page.Attention, tc.worklist.asked)
			}
			if page.AccountOrgName != "acme" || page.UserEmail != "a@acme.test" || page.Body != "home_body" {
				t.Fatalf("page = %+v", page)
			}
		})
	}

	shownPage := siteOf("").BaseFor(r, visitor, "home_body")
	if shownPage.UserEmail != "a@acme.test" || shownPage.AccountMenu != (page.AccountMenu{}) || shownPage.Attention != (page.Attention{}) {
		t.Fatalf("a site that nobody told about visitors shows %+v", shownPage)
	}
}

func TestMenuAsksCerbosAsTheVisitor(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	type principal struct {
		ID    string         `json:"id"`
		Roles []string       `json:"roles"`
		Attr  map[string]any `json:"attr"`
	}
	for _, tc := range []struct {
		name string
		user *AccountUser
		want principal
	}{
		{"Platform Admin", platformAdminAccountUser(), principal{
			ID: "platform-admin:admin@example.com", Roles: []string{"authenticated", "platform_admin"},
			Attr: map[string]any{
				"userId": "platform-admin:admin@example.com", "identityUserId": "", "orgSlug": "", "roleSlugs": nil,
				"isPlatformAdmin": true, "isOrgAdmin": false, "status": "active",
			},
		}},
		{"Org admin", accountUserFromIdentity(identity.User{ID: "u-1", Email: "a@acme.test", OrgSlug: "acme", RoleSlugs: []string{"operator"}, IsOrgAdmin: true}), principal{
			ID: "u-1", Roles: []string{"authenticated", "org_admin"},
			Attr: map[string]any{
				"userId": "u-1", "identityUserId": "u-1", "orgSlug": "acme", "roleSlugs": []any{"operator", "org-admin"},
				"isPlatformAdmin": false, "isOrgAdmin": true, "status": "active",
			},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var asked []string
			cerbos := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var question struct {
					Principal principal
					Resource  struct{ Kind string }
				}
				if err := json.NewDecoder(r.Body).Decode(&question); err != nil {
					t.Error(err)
				}
				if !reflect.DeepEqual(question.Principal, tc.want) {
					t.Errorf("asked as %+v, want %+v", question.Principal, tc.want)
				}
				asked = append(asked, question.Resource.Kind)
				_, _ = w.Write([]byte(`{}`))
			}))
			defer cerbos.Close()
			pageFor(&Server{identity: &identitytest.Store{}, authorizer: NewCerbosAuthorizer(cerbos.URL, nil, time.Now)}, tc.user)
			if want := []string{cerbosResourcePlatformAdminConsole, cerbosResourceOrgAdminConsole}; !reflect.DeepEqual(asked, want) {
				t.Fatalf("asked about %v, want %v", asked, want)
			}
		})
	}
}
