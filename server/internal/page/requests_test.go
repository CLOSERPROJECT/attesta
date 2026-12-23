package page_test

import (
	"net/url"
	"reflect"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestRoleOptionsLeaveOutOrgAdmin(t *testing.T) {
	got := page.RoleOptions([]identity.Role{
		{Slug: "org-admin", Name: "Org Admin"},
		{Slug: " viewer ", Name: " Viewer ", Palette: "sky"},
		{Slug: "org_admin", Name: "Org Admin"},
		{Slug: "packer", Name: "Packer", Color: "var(--role-emerald-bg)"},
	})
	want := []page.RoleOption{{Slug: "viewer", Name: "Viewer", Palette: "sky"}, {Slug: "packer", Name: "Packer", Palette: "emerald"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("RoleOptions = %#v, want %#v", got, want)
	}
}

func TestRoleOptionsForNamesWhatIsAsked(t *testing.T) {
	roles := []identity.Role{{Slug: " qa-reviewer ", Name: " QA Reviewer ", Palette: "emerald"}, {Slug: "nameless", Palette: "sky"}}
	got := page.RoleOptionsFor([]string{"QA Reviewer", "nameless", "gone", "org_admin", "qa-reviewer"}, roles)
	want := []page.RoleOption{
		{Slug: "qa-reviewer", Name: "QA Reviewer", Palette: "emerald"},
		{Slug: "nameless", Name: "nameless", Palette: "sky"},
		{Slug: "gone", Name: "gone"},
		{Slug: "org-admin", Name: "Org Admin"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("RoleOptionsFor = %#v, want %#v", got, want)
	}
}

func TestRequestRows(t *testing.T) {
	id := primitive.NewObjectID()
	asked := time.Date(2026, 3, 1, 13, 0, 0, 0, time.FixedZone("CET", 3600))

	joins := page.JoinRequestRows([]affiliation.JoinRequest{
		{ID: id, RequesterEmail: " a@acme.test ", RoleSlugs: []string{"viewer"}, CreatedAt: asked},
	}, []identity.Role{{Slug: "viewer", Name: "Viewer", Palette: "sky"}})
	if want := []page.JoinRequestRow{{
		ID: id.Hex(), RequesterEmail: "a@acme.test", CreatedAt: page.Timestamp(asked),
		Roles: []page.RoleOption{{Slug: "viewer", Name: "Viewer", Palette: "sky"}},
	}}; !reflect.DeepEqual(joins, want) {
		t.Fatalf("JoinRequestRows = %#v, want %#v", joins, want)
	}

	organizations := page.OrganizationRequestRows([]affiliation.OrganizationCreationRequest{
		{ID: id, RequesterEmail: " a@acme.test ", ProposedName: " Acme ", ProposedSlug: " acme ", CreatedAt: asked},
	})
	if want := []page.OrganizationRequestRow{{
		ID: id.Hex(), RequesterEmail: "a@acme.test", ProposedName: "Acme", ProposedSlug: "acme",
		CreatedAt: page.Timestamp(asked), CreatedAtISO: "2026-03-01T12:00:00Z",
	}}; !reflect.DeepEqual(organizations, want) {
		t.Fatalf("OrganizationRequestRows = %#v, want %#v", organizations, want)
	}
}

func TestCountPicksTheForm(t *testing.T) {
	for count, want := range map[int]string{0: "0 stages", 1: "1 stage", 2: "2 stages"} {
		if got := english(t).Message(page.Count("stream_stages", count)); got != want {
			t.Errorf("Count(%d) = %q, want %q", count, got, want)
		}
	}
}

func TestPickedRoles(t *testing.T) {
	form := url.Values{}
	form["roles"] = []string{" qa-reviewer ", "org-admin"}
	got := page.PickedRoles(form)
	if len(got) != 2 || got[0] != "qa-reviewer" || got[1] != "org-admin" {
		t.Fatalf("PickedRoles = %#v", got)
	}

	legacy := url.Values{}
	legacy.Set("role", " dep2 ")
	got = page.PickedRoles(legacy)
	if len(got) != 1 || got[0] != "dep2" {
		t.Fatalf("PickedRoles legacy role = %#v, want [dep2]", got)
	}
}
