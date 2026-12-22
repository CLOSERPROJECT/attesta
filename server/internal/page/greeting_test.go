package page_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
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
			site := pagetest.SiteOf("")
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

	shown := pagetest.SiteOf("").BaseFor(r, visitor, "home_body")
	if shown.UserEmail != "a@acme.test" || shown.AccountMenu != (page.AccountMenu{}) || shown.Attention != (page.Attention{}) {
		t.Fatalf("a site that nobody told about visitors shows %+v", shown)
	}
}
