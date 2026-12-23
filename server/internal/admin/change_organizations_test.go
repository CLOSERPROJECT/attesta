package admin

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

// changeTemplates shows what the console says, the dialog it opens again with what was
// typed, and where in the list the Platform Admin is.
const changeTemplates = `{{define "platform_admin.html"}}{{with .Confirmation}}{{.}} {{end}}{{with .OrganizationError}}organization {{.}} {{end}}{{with .InviteError}}invite {{.}} {{end}}{{with .OrganizationDialogAction}}{{.}}[{{$.OrganizationDialogSlug}}|{{$.OrganizationDialogName}}|{{$.InviteDialogEmail}}] {{end}}at {{.SearchQuery}} {{.CurrentPage}}{{end}}`

// change is one form posted to the console, and all that it does. Every form is sent from
// the second page of the search for "a".
type change struct {
	name     string
	form     string
	logo     string // the name of a file to send with it
	media    string // the content type, when it is not the one of the form
	with     func(*identitytest.Store)
	breaks   string // the method of the identity store whose first call fails
	err      error
	status   int // 200 when left out, 303 with a location
	location string
	says     string
	logs     string
	writes   []string
}

func TestChangeOrganizations(t *testing.T) {
	const (
		signIn  = "CreateEmailPasswordSession platform@example.com change-me"
		signOut = "DeleteSession platform-session"
		create  = "CreateOrganization platform-session Fresh"
		upload  = "UploadOrganizationLogo fresh logo.png"
		attach  = "UpdateOrganizationAsAdmin fresh Fresh logo-new []"
		rename  = "UpdateOrganizationAsAdmin acme Fresh logo-old [approver]"
		created = "/admin/organizations?confirmation=pa_confirmation_organization_created"
		here    = "&page=2&q=a"
		asAdmin = "http://example.com/invite/accept [] true"
	)
	noOrganization := func(s *identitytest.Store) {
		s.GetOrganizationBySlugFunc = func(context.Context, string) (*identity.Org, error) { return nil, nil }
	}
	entersAnother := func(s *identitytest.Store) {
		s.GetUserByEmailFunc = func(context.Context, string) (identity.User, error) {
			return identity.User{ID: "user-new", OrgSlug: "other"}, nil
		}
	}
	duplicate := errors.New("slug already exists")

	for _, tc := range []change{
		{name: "a form that cannot be read", form: "intent=%zz", status: http.StatusBadRequest, says: "invalid form", logs: "failed to parse platform admin form: "},
		{name: "a form with files that cannot be read", form: "intent=x", media: "multipart/form-data", status: http.StatusBadRequest, says: "invalid form", logs: "failed to parse platform admin multipart form: "},

		{name: "invite without an address", form: "intent=invite_org_admin&email=+", says: "invite pa_error_email_required invite[||]"},
		{name: "invite without an Organization", form: "intent=invite_org_admin&email=New%40example.com", says: "invite pa_error_organization_required invite[||new@example.com]"},
		{name: "invite when the Organization cannot be read", form: "intent=invite_org_admin&email=new%40example.com&org_slug=acme", breaks: "GetOrganizationBySlug", says: "invite " + organizationNotFoundKey + " invite[acme||new@example.com]", logs: "failed to load organization acme for platform admin invite: boom"},
		{name: "invite when there is no Organization", form: "intent=invite_org_admin&email=new%40example.com&org_slug=acme", with: noOrganization, says: "invite " + organizationNotFoundKey + " invite[acme||new@example.com]"},
		{name: "invite when the Platform Admin cannot join", form: "intent=invite_org_admin&email=new%40example.com&org_slug=acme", breaks: "CreateEmailPasswordSession", says: "invite " + inviteFailedKey + " invite[acme||new@example.com]", logs: "failed to ensure platform admin owns organization acme for invite new@example.com: boom", writes: []string{signIn}},
		{name: "invite when the members cannot be read", form: "intent=invite_org_admin&email=new%40example.com&org_slug=acme", with: func(s *identitytest.Store) {
			joined := s.ListOrganizationMembershipsFunc
			s.ListOrganizationMembershipsFunc = func(ctx context.Context, slug string) ([]identity.Membership, error) {
				s.ListOrganizationMembershipsFunc = func(context.Context, string) ([]identity.Membership, error) { return nil, errors.New("boom") }
				return joined(ctx, slug)
			}
		}, says: "invite " + inviteFailedKey + " invite[acme||new@example.com]", logs: "failed to create org admin invite for new@example.com in acme: boom", writes: []string{signIn, signOut}},
		{name: "invite somebody of another Organization", form: "intent=invite_org_admin&email=new%40example.com&org_slug=acme", with: entersAnother, says: "invite " + emailInOtherOrgKey + " invite[acme||new@example.com]", writes: []string{signIn, signOut}},
		{name: "invite that cannot be sent", form: "intent=invite_org_admin&email=new%40example.com&org_slug=acme", breaks: "InviteOrganizationUser", says: "invite " + inviteFailedKey + " invite[acme||new@example.com]", logs: "failed to create org admin invite for new@example.com in acme: boom", writes: []string{signIn, "InviteOrganizationUser platform-session acme new@example.com " + asAdmin, signOut}},
		{name: "invite a member who cannot be made Organization admin", form: "intent=invite_org_admin&email=member%40example.com&org_slug=acme", breaks: "UpdateOrganizationMembershipAsAdmin", says: "invite " + inviteFailedKey + " invite[acme||member@example.com]", logs: "failed to create org admin invite for member@example.com in acme: boom", writes: []string{signIn, "UpdateOrganizationMembershipAsAdmin acme membership-2 [] true", signOut}},
		{name: "invite a member", form: "intent=invite_org_admin&email=member%40example.com&org_slug=acme", says: "pa_confirmation_org_admin_access_updated", writes: []string{signIn, "UpdateOrganizationMembershipAsAdmin acme membership-2 [] true", signOut}},
		{name: "invite", form: "intent=invite_org_admin&email=new%40example.com&org_slug=acme", says: "pa_confirmation_invite_sent", writes: []string{signIn, "InviteOrganizationUser platform-session acme new@example.com " + asAdmin, signOut}},

		{name: "approve no request", form: "intent=approve_org_creation&request_id=nothing", says: "organization " + requestNotFoundKey},
		{name: "approve an unknown request", form: "intent=approve_org_creation&request_id=65a000000000000000000001", says: "organization onboarding_error_org_creation_not_found"},
		{name: "approve that fails", form: "intent=approve_org_creation&request_id=REQUEST", breaks: "CreateOrganizationAsAdmin", says: "organization onboarding_error_org_creation_default", writes: []string{"CreateOrganizationAsAdmin Asked"}},
		{name: "approve", form: "intent=approve_org_creation&request_id=REQUEST", location: "/admin/organizations?confirmation=pa_confirmation_org_creation_approved" + here, writes: []string{"CreateOrganizationAsAdmin Asked", "AddOrganizationUserByIDAsAdmin asked user-asks [] true", "SetUserRoles user-asks [] true"}},
		{name: "reject no request", form: "intent=reject_org_creation&request_id=nothing", says: "organization " + requestNotFoundKey},
		{name: "reject an unknown request", form: "intent=reject_org_creation&request_id=65a000000000000000000001", says: "organization onboarding_error_org_creation_not_found"},
		{name: "reject", form: "intent=reject_org_creation&request_id=REQUEST&reason=no", location: "/admin/organizations?confirmation=pa_confirmation_org_creation_rejected" + here},
		{name: "reject from the dashboard", form: "intent=reject_org_creation&request_id=REQUEST&next=%2Fmy", location: "/my"},

		{name: "create without a name", form: "intent=create_org&name=+&invite_email=New%40example.com", logo: "logo.txt", says: "organization " + organizationNameRequiredKey + " create[||new@example.com]"},
		{name: "create with a taken name", form: "intent=create_org&name=Acme&invite_email=new%40example.com", logo: "logo.txt", says: "organization " + organizationSlugExistsKey + " create[|Acme|new@example.com]"},
		{name: "create with a logo of the wrong type", form: "intent=create_org&name=Fresh", logo: "logo.txt", says: "organization admin_error_logo_type create[|Fresh|]"},
		{name: "create when the Platform Admin cannot sign in", form: "intent=create_org&name=Fresh", breaks: "CreateEmailPasswordSession", says: "organization " + organizationCreateFailedKey + " create[|Fresh|]", logs: "failed to create platform admin session for organization creation: boom", writes: []string{signIn}},
		{name: "create with a name that turns out taken", form: "intent=create_org&name=Fresh", breaks: "CreateOrganization", err: duplicate, says: "organization " + organizationSlugExistsKey + " create[|Fresh|]", writes: []string{signIn, create, signOut}},
		{name: "create that fails", form: "intent=create_org&name=Fresh", breaks: "CreateOrganization", says: "organization " + organizationCreateFailedKey + " create[|Fresh|]", logs: "failed to create organization Fresh: boom", writes: []string{signIn, create, signOut}},
		{name: "create with a logo that cannot be stored", form: "intent=create_org&name=Fresh&invite_email=new%40example.com", logo: "logo.png", breaks: "UploadOrganizationLogo", says: "organization " + logoUploadFailedKey + " create[|Fresh|new@example.com]", logs: "failed to upload logo for organization fresh: boom", writes: []string{signIn, create, upload, signOut}},
		{name: "create with a logo that cannot be attached", form: "intent=create_org&name=Fresh&invite_email=new%40example.com", logo: "logo.png", breaks: "UpdateOrganizationAsAdmin", says: "organization " + organizationUpdateFailedKey + " create[|Fresh|new@example.com]", logs: "failed to attach logo to organization fresh: boom", writes: []string{signIn, create, upload, attach, signOut}},
		{name: "create and invite somebody of another Organization", form: "intent=create_org&name=Fresh&invite_email=new%40example.com", with: entersAnother, says: organizationCreatedKey + " invite " + emailInOtherOrgKey + " invite[fresh||new@example.com]", writes: []string{signIn, create, signOut}},
		{name: "create with an invite that cannot be sent", form: "intent=create_org&name=Fresh&invite_email=new%40example.com", breaks: "InviteOrganizationUser", says: organizationCreatedKey + " invite " + inviteFailedKey + " invite[fresh||new@example.com]", logs: "failed to create org admin invite for new organization fresh: boom", writes: []string{signIn, create, "InviteOrganizationUser platform-session fresh new@example.com " + asAdmin, signOut}},
		{name: "create with everything", form: "intent=create_org&name=Fresh&invite_email=new%40example.com", logo: "logo.png", location: created + "_named&flash_detail=pa_confirmation_invite_sent" + here, writes: []string{signIn, create, upload, attach, "InviteOrganizationUser platform-session fresh new@example.com " + asAdmin, signOut}},
		{name: "create is what a form without intent asks", form: "name=Fresh", location: created + here, writes: []string{signIn, create, signOut}},

		{name: "edit no Organization", form: "intent=set_org&name=Fresh", says: "organization " + organizationNotFoundKey + " edit[||]"},
		{name: "edit without a name", form: "intent=set_org&org_slug=acme", logo: "logo.txt", says: "organization " + organizationNameRequiredKey + " edit[acme||]"},
		{name: "edit when the Organization cannot be read", form: "intent=set_org&org_slug=acme&name=Fresh", breaks: "GetOrganizationBySlug", says: "organization " + organizationNotFoundKey + " edit[acme|Fresh|]", logs: "failed to load organization acme for platform admin update: boom"},
		{name: "edit when there is no Organization", form: "intent=set_org&org_slug=acme&name=Fresh", with: noOrganization, says: "organization " + organizationNotFoundKey + " edit[acme|Fresh|]"},
		{name: "edit to a taken name", form: "intent=set_org&org_slug=acme&name=Other", logo: "logo.txt", says: "organization " + organizationSlugExistsKey + " edit[acme|Other|]"},
		{name: "edit with a logo of the wrong type", form: "intent=set_org&org_slug=acme&name=Fresh", logo: "logo.txt", says: "organization admin_error_logo_type edit[acme|Fresh|]"},
		{name: "edit with a logo that cannot be stored", form: "intent=set_org&org_slug=acme&name=Fresh", logo: "logo.png", breaks: "UploadOrganizationLogo", says: "organization " + logoUploadFailedKey + " edit[acme|Fresh|]", logs: "failed to upload updated logo for organization fresh: boom", writes: []string{upload}},
		{name: "edit to a name that turns out taken", form: "intent=set_org&org_slug=acme&name=Fresh", breaks: "UpdateOrganizationAsAdmin", err: duplicate, says: "organization " + organizationSlugExistsKey + " edit[acme|Fresh|]", writes: []string{rename}},
		{name: "edit that fails", form: "intent=set_org&org_slug=acme&name=Fresh", breaks: "UpdateOrganizationAsAdmin", says: "organization " + organizationUpdateFailedKey + " edit[acme|Fresh|]", logs: "failed to update organization acme: boom", writes: []string{rename}},
		{name: "edit", form: "intent=set_org&org_slug=acme&name=Fresh", says: "pa_confirmation_organization_updated", writes: []string{rename}},
		{name: "edit with a logo", form: "intent=set_org&org_slug=acme&name=Fresh", logo: "logo.png", says: "pa_confirmation_organization_updated", writes: []string{upload, "UpdateOrganizationAsAdmin acme Fresh logo-new [approver]", "DeleteOrganizationLogo logo-old"}},
		{name: "edit with a logo whose predecessor stays", form: "intent=set_org&org_slug=acme&name=Fresh", logo: "logo.png", breaks: "DeleteOrganizationLogo", says: "pa_confirmation_organization_updated", logs: `failed to delete previous organization logo "logo-old": boom`, writes: []string{upload, "UpdateOrganizationAsAdmin acme Fresh logo-new [approver]", "DeleteOrganizationLogo logo-old"}},
		{name: "edit with a logo whose predecessor is gone", form: "intent=set_org&org_slug=acme&name=Fresh", logo: "logo.png", breaks: "DeleteOrganizationLogo", err: identity.ErrNotFound, says: "pa_confirmation_organization_updated", writes: []string{upload, "UpdateOrganizationAsAdmin acme Fresh logo-new [approver]", "DeleteOrganizationLogo logo-old"}},

		{name: "delete no Organization", form: "intent=delete_org", says: "organization " + organizationNotFoundKey + " delete[||]"},
		{name: "delete when the Organization cannot be read", form: "intent=delete_org&org_slug=acme", breaks: "GetOrganizationBySlug", says: "organization " + organizationNotFoundKey + " delete[acme||]", logs: "failed to load organization acme for platform admin deletion: boom"},
		{name: "delete when there is no Organization", form: "intent=delete_org&org_slug=acme", with: noOrganization, says: "organization " + organizationNotFoundKey + " delete[acme||]"},
		{name: "delete that fails", form: "intent=delete_org&org_slug=acme", breaks: "DeleteOrganizationAsAdmin", says: "organization pa_error_org_delete_failed delete[acme|Acme|]", logs: "failed to delete organization acme: boom", writes: []string{"DeleteOrganizationAsAdmin acme"}},
		{name: "delete", form: "intent=delete_org&org_slug=acme", says: "pa_confirmation_organization_deleted", writes: []string{"DeleteOrganizationAsAdmin acme", "SetUserRoles user-2 [] false", "DeleteOrganizationLogo logo-old"}},
		{name: "delete that leaves the logo", form: "intent=delete_org&org_slug=acme", breaks: "DeleteOrganizationLogo", says: "pa_confirmation_organization_deleted", logs: `failed to delete organization logo "logo-old" after deleting org acme: boom`, writes: []string{"DeleteOrganizationAsAdmin acme", "SetUserRoles user-2 [] false", "DeleteOrganizationLogo logo-old"}},
		{name: "delete whose logo is gone", form: "intent=delete_org&org_slug=acme", breaks: "DeleteOrganizationLogo", err: identity.ErrNotFound, says: "pa_confirmation_organization_deleted", writes: []string{"DeleteOrganizationAsAdmin acme", "SetUserRoles user-2 [] false", "DeleteOrganizationLogo logo-old"}},

		{name: "something else", form: "intent=something", says: "organization pa_error_unsupported_action"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ADMIN_EMAIL", "platform@example.com")
			t.Setenv("ADMIN_PASSWORD", "change-me")
			requests := affiliation.NewMemoryStore()
			request, err := requests.InsertOrganizationCreationRequest(context.Background(), affiliation.OrganizationCreationRequest{RequesterUserID: "user-asks", RequesterEmail: "asks@example.com", ProposedName: "Asked", ProposedSlug: "asked"})
			if err != nil {
				t.Fatal(err)
			}
			tc.form = strings.ReplaceAll(tc.form, "REQUEST", request.ID.Hex()) + "&q=a&page=2"
			if tc.status == 0 && tc.location == "" {
				tc.says += " at a 2"
			}
			people := acme()
			if tc.with != nil {
				tc.with(people)
			}
			writes := recordWrites(people, tc.breaks, tc.err)
			server := &testArea{authorizer: accesstest.Cerbos{}, identity: people, now: time.Now, site: pagetest.SiteOf(changeTemplates)}
			server.affiliation = consoleAffiliation(server, requests)
			tc.check(t, server, writes)
		})
	}
}

func (tc change) check(t *testing.T, server http.Handler, writes *[]string) {
	t.Helper()
	var logs bytes.Buffer
	writer, flags := log.Writer(), log.Flags()
	log.SetOutput(&logs)
	log.SetFlags(0)
	defer func() { log.SetOutput(writer); log.SetFlags(flags) }()

	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, tc.request(t))

	wantStatus := http.StatusOK
	if tc.location != "" {
		wantStatus = http.StatusSeeOther
	}
	if tc.status != 0 {
		wantStatus = tc.status
	}
	if rec.Code != wantStatus || rec.Header().Get("Location") != tc.location {
		t.Errorf("answers %d to %q, want %d to %q", rec.Code, rec.Header().Get("Location"), wantStatus, tc.location)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != tc.says {
		t.Errorf("says %q, want %q", got, tc.says)
	}
	if !slices.Equal(*writes, tc.writes) {
		t.Errorf("writes %q, want %q", *writes, tc.writes)
	}
	if got := logs.String(); !strings.Contains(got, tc.logs) || (got == "") != (tc.logs == "") || strings.Count(got, "\n") > 1 {
		t.Errorf("logs %q, want %q", got, tc.logs)
	}
}

func (tc change) request(t *testing.T) *http.Request {
	t.Helper()
	body, contentType := io.Reader(strings.NewReader(tc.form)), "application/x-www-form-urlencoded"
	if tc.logo != "" {
		fields, err := url.ParseQuery(tc.form)
		if err != nil {
			t.Fatal(err)
		}
		var sent bytes.Buffer
		form := multipart.NewWriter(&sent)
		for name := range fields {
			_ = form.WriteField(name, fields.Get(name))
		}
		file, _ := form.CreateFormFile("logo", tc.logo)
		_, _ = io.WriteString(file, "an image")
		_ = form.Close()
		body, contentType = &sent, form.FormDataContentType()
	}
	if tc.media != "" {
		contentType = tc.media
	}
	r := httptest.NewRequest(http.MethodPost, "/admin/organizations", body)
	r.Header.Set("Content-Type", contentType)
	r.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	return r
}

// acme has the Platform Admin among its Organization admins, so that she need not join it
// first, and one member. The list has more than two pages.
func acme() *identitytest.Store {
	return &identitytest.Store{
		CreateEmailPasswordSessionFunc: func(context.Context, string, string) (identity.Session, error) {
			return identitytest.Session("platform-session", "user-platform", time.Now().Add(time.Hour)), nil
		},
		DeleteSessionFunc: func(context.Context, string) error { return nil },
		GetCurrentUserFunc: func(context.Context, string) (identity.User, error) {
			return identity.User{ID: "user-platform", Email: "platform@example.com"}, nil
		},
		GetUserByIDFunc: func(_ context.Context, id string) (identity.User, error) { return identity.User{ID: id}, nil },
		GetUserByEmailFunc: func(context.Context, string) (identity.User, error) {
			return identity.User{}, identity.ErrNotFound
		},
		GetOrganizationBySlugFunc: func(_ context.Context, slug string) (*identity.Org, error) {
			switch slug {
			case "acme":
				return &identity.Org{ID: "team-1", Slug: "acme", Name: "Acme", LogoFileID: "logo-old", Roles: []identity.Role{{Slug: "approver"}}}, nil
			case "other":
				return &identity.Org{ID: "team-2", Slug: "other", Name: "Other"}, nil
			}
			return nil, identity.ErrNotFound
		},
		ListOrganizationsPageFunc: func(context.Context, identity.OrgListOptions) (identity.OrgPage, error) {
			return identity.OrgPage{Total: 1000}, nil
		},
		ListOrganizationMembershipsFunc: func(_ context.Context, slug string) ([]identity.Membership, error) {
			if slug != "acme" {
				return nil, nil
			}
			return []identity.Membership{
				{ID: "membership-1", UserID: "user-platform", Email: "platform@example.com", IsOrgAdmin: true, Confirmed: true},
				{ID: "membership-2", UserID: "user-2", Email: "member@example.com", Confirmed: true},
			}, nil
		},
		ListOrganizationMembershipsLiteFunc: func(context.Context, identity.Org) ([]identity.Membership, error) {
			return []identity.Membership{{ID: "membership-2", UserID: "user-2", Email: "member@example.com", Confirmed: true}}, nil
		},
		CreateOrganizationFunc: func(_ context.Context, _, name string) (identity.Org, error) {
			return identity.Org{ID: "team-3", Slug: "fresh", Name: name}, nil
		},
		CreateOrganizationAsAdminFunc: func(_ context.Context, name string) (identity.Org, error) {
			return identity.Org{ID: "team-4", Slug: "asked", Name: name}, nil
		},
		UpdateOrganizationAsAdminFunc: func(_ context.Context, slug, name, logoFileID string, roles []identity.Role) (identity.Org, error) {
			return identity.Org{Slug: slug, Name: name, LogoFileID: logoFileID, Roles: roles}, nil
		},
		DeleteOrganizationAsAdminFunc: func(context.Context, string) error { return nil },
		InviteOrganizationUserFunc: func(context.Context, string, string, string, string, []string, bool) (identity.Membership, error) {
			return identity.Membership{}, nil
		},
		AddOrganizationUserByIDAsAdminFunc: func(context.Context, string, string, []string, bool) (identity.Membership, error) {
			return identity.Membership{ID: "membership-new"}, nil
		},
		UpdateOrganizationMembershipAsAdminFunc: func(context.Context, string, string, []string, bool) (identity.Membership, error) {
			return identity.Membership{}, nil
		},
		SetUserRolesFunc: func(_ context.Context, user identity.User, _ []string, _ bool) (identity.User, error) {
			return user, nil
		},
		UploadOrganizationLogoFunc: func(context.Context, string, identity.File) (identity.File, error) {
			return identity.File{ID: "logo-new"}, nil
		},
		DeleteOrganizationLogoFunc: func(context.Context, string) error { return nil },
	}
}

// recordWrites lists what is asked of the store besides reading. The first call of the
// method called breaks fails, with "boom" when err is nil.
func recordWrites(store *identitytest.Store, breaks string, err error) *[]string {
	if err == nil {
		err = errors.New("boom")
	}
	writes := &[]string{}
	methods := reflect.ValueOf(store).Elem()
	for i := range methods.NumField() {
		name, isMethod := strings.CutSuffix(methods.Type().Field(i).Name, "Func")
		method := methods.Field(i)
		if !isMethod || method.IsNil() {
			continue
		}
		answer := reflect.ValueOf(method.Interface())
		method.Set(reflect.MakeFunc(method.Type(), func(args []reflect.Value) []reflect.Value {
			if !strings.HasPrefix(name, "Get") && !strings.HasPrefix(name, "List") {
				*writes = append(*writes, name+written(args[1:]))
			}
			if name != breaks {
				return answer.Call(args)
			}
			breaks = ""
			failed := make([]reflect.Value, method.Type().NumOut())
			for i := range failed {
				failed[i] = reflect.Zero(method.Type().Out(i))
			}
			failed[len(failed)-1] = reflect.ValueOf(&err).Elem()
			return failed
		}))
	}
	return writes
}

func written(args []reflect.Value) string {
	var text strings.Builder
	for _, arg := range args {
		value := arg.Interface()
		switch given := value.(type) {
		case identity.User:
			value = given.ID
		case identity.File:
			value = given.Filename
		case []identity.Role:
			slugs := []string{}
			for _, role := range given {
				slugs = append(slugs, role.Slug)
			}
			value = slugs
		}
		fmt.Fprintf(&text, " %v", value)
	}
	return text.String()
}
