package organization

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

const changeTemplates = `{{define "org_admin.html"}}{{with .OrganizationError}}organization {{.}}{{end}}{{with .InviteError}}invite {{.}}{{end}}{{with .UsersError}}users {{.}}{{end}}{{end}}`

// change is one form posted to the console, and all that it does.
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

func TestChangeOrganization(t *testing.T) {
	const (
		members = "/my/organization/members"
		profile = "/my/organization/profile"
	)
	noOrganization := func(s *identitytest.Store) {
		s.GetOrganizationBySlugFunc = func(context.Context, string) (*identity.Org, error) { return nil, nil }
	}
	duplicate := errors.New("slug already exists")
	invited := `InviteOrganizationUser session-1 acme new@example.com http://example.com/invite/accept [approver] false`

	for _, tc := range []change{
		{name: "a form that cannot be read", form: "intent=%zz", status: http.StatusBadRequest, says: "invalid form", logs: "failed to parse org-admin users form: "},
		{name: "a form with files that cannot be read", form: "intent=x", media: "multipart/form-data", status: http.StatusBadRequest, says: "invalid form", logs: "failed to parse org-admin multipart form: "},

		{name: "invite without an address", form: "intent=invite&email=+&roles=approver", says: "invite " + oaErrorEmailRequired},
		{name: "invite is what a form without intent asks", form: "email=new%40example.com&roles=approver", location: members, writes: []string{invited}},
		{name: "invite when the Organization cannot be read", form: "intent=invite&email=new%40example.com", breaks: "GetOrganizationBySlug", status: http.StatusNotFound, says: "404 page not found", logs: "failed to load organization acme for invite: boom"},
		{name: "invite when there is no Organization", form: "intent=invite&email=new%40example.com", with: noOrganization, status: http.StatusNotFound, says: "404 page not found"},
		{name: "invite with Organization admin as a role", form: "intent=invite&email=new%40example.com&roles=org-admin&roles=missing", says: "invite " + oaErrorInviteOrgAdminNotRole},
		{name: "invite with an unknown role", form: "intent=invite&email=new%40example.com&roles=approver&roles=missing&roles=org-admin", says: "invite " + oaErrorRoleNotFound},
		{name: "invite when the members cannot be read", form: "intent=invite&email=new%40example.com", breaks: "ListOrganizationMemberships", says: "invite " + oaErrorInviteLoadUsersFailed, logs: "failed to list memberships for organization acme during invite: boom"},
		{name: "invite a member", form: "intent=invite&email=Member%40example.com&roles=viewer&is_org_admin=1", location: members, writes: []string{"SetUserRoles user-2 [viewer] true"}},
		{name: "invite a member whose roles cannot be changed", form: "intent=invite&email=member%40example.com&roles=viewer", breaks: "SetUserRoles", says: "invite " + oaErrorInviteUpdateRolesFailed, logs: "failed to update labels for invited member user-2 in organization acme: boom", writes: []string{"SetUserRoles user-2 [viewer] false"}},
		{name: "invite again with the same roles", form: "intent=invite&email=pending%40example.com&roles=approver", location: members},
		{name: "invite again as Organization admin", form: "intent=invite&email=pending%40example.com&roles=approver&is_org_admin=on", location: members, writes: []string{"UpdateOrganizationMembership session-1 acme membership-pending [approver] true"}},
		{name: "invite again when the invite cannot be changed", form: "intent=invite&email=pending%40example.com&roles=viewer", breaks: "UpdateOrganizationMembership", says: "invite " + oaErrorInviteFailed, logs: "failed to update membership membership-pending in organization acme: boom", writes: []string{"UpdateOrganizationMembership session-1 acme membership-pending [viewer] false"}},
		{name: "invite somebody of the Organization without a membership", form: "intent=invite&email=loose%40example.com&roles=viewer", location: members, writes: []string{"SetUserRoles user-loose [viewer] false"}},
		{name: "invite somebody of the Organization without a membership, roles fail", form: "intent=invite&email=loose%40example.com&roles=viewer", breaks: "SetUserRoles", says: "invite " + oaErrorInviteUpdateRolesFailed, logs: "failed to update labels for existing user user-loose in organization acme: boom", writes: []string{"SetUserRoles user-loose [viewer] false"}},
		{name: "invite somebody of another Organization", form: "intent=invite&email=other%40example.com", says: "invite " + oaErrorEmailCrossOrg},
		{name: "invite somebody who cannot be looked up", form: "intent=invite&email=new%40example.com", breaks: "GetUserByEmail", says: "invite " + oaErrorInviteLoadUserFailed, logs: "failed to look up existing user new@example.com during invite: boom"},
		{name: "invite somebody with an account and no Organization", form: "intent=invite&email=free%40example.com", location: members, writes: []string{"InviteOrganizationUser session-1 acme free@example.com http://example.com/invite/accept [] false"}},
		{name: "invite somebody who enters another Organization meanwhile", form: "intent=invite&email=new%40example.com", with: func(s *identitytest.Store) {
			asked := false
			s.GetUserByEmailFunc = func(_ context.Context, email string) (identity.User, error) {
				if !asked {
					asked = true
					return identity.User{}, identity.ErrNotFound
				}
				return identity.User{ID: "user-new", Email: email, OrgSlug: "other"}, nil
			}
		}, says: "invite " + oaErrorEmailCrossOrg},
		{name: "invite that cannot be sent", form: "intent=invite&email=new%40example.com&roles=approver", breaks: "InviteOrganizationUser", says: "invite " + oaErrorInviteFailed, logs: "failed to create invite for new@example.com in organization acme: boom", writes: []string{invited}},

		{name: "rename without a name", form: "intent=update_org&name=+", logo: "logo.txt", says: "organization " + oaErrorOrgNameRequired},
		{name: "rename when the Organization cannot be read", form: "intent=update_org&name=Fresh", breaks: "GetOrganizationBySlug", status: http.StatusNotFound, says: "404 page not found", logs: "failed to load organization acme for update: boom"},
		{name: "rename when there is no Organization", form: "intent=update_org&name=Fresh", with: noOrganization, status: http.StatusNotFound, says: "404 page not found"},
		{name: "rename to a taken name", form: "intent=update_org&name=Other", logo: "logo.txt", says: "organization " + oaErrorOrgSlugExists},
		{name: "rename to a name that turns out taken", form: "intent=update_org&name=Fresh", breaks: "UpdateOrganization", err: duplicate, says: "organization " + oaErrorOrgSlugExists, writes: []string{"UpdateOrganization session-1 acme Fresh logo-old [approver viewer]"}},
		{name: "rename that fails", form: "intent=update_org&name=Fresh", breaks: "UpdateOrganization", says: "organization " + oaErrorOrgUpdateFailed, logs: "failed to update organization acme: boom", writes: []string{"UpdateOrganization session-1 acme Fresh logo-old [approver viewer]"}},
		{name: "rename", form: "intent=update_org&name=Fresh", location: profile, writes: []string{"UpdateOrganization session-1 acme Fresh logo-old [approver viewer]"}},
		{name: "a logo of the wrong type", form: "intent=update_org&name=Fresh", logo: "logo.txt", says: "organization " + logoErrorType},
		{name: "a logo that cannot be stored", form: "intent=update_org&name=Fresh", logo: "logo.png", breaks: "UploadOrganizationLogo", says: "organization " + oaErrorLogoUploadFailed, logs: "failed to upload updated logo for organization fresh: boom", writes: []string{"UploadOrganizationLogo fresh logo.png"}},
		{name: "a logo", form: "intent=update_org&name=Acme", logo: "logo.png", location: profile, writes: []string{"UploadOrganizationLogo acme logo.png", "UpdateOrganization session-1 acme Acme logo-new [approver viewer]", "DeleteOrganizationLogo logo-old"}},
		{name: "a logo whose predecessor stays", form: "intent=update_org&name=Acme", logo: "logo.png", breaks: "DeleteOrganizationLogo", location: profile, logs: `failed to delete previous organization logo "logo-old": boom`, writes: []string{"UploadOrganizationLogo acme logo.png", "UpdateOrganization session-1 acme Acme logo-new [approver viewer]", "DeleteOrganizationLogo logo-old"}},
		{name: "a logo whose predecessor is gone", form: "intent=update_org&name=Acme", logo: "logo.png", breaks: "DeleteOrganizationLogo", err: identity.ErrNotFound, location: profile, writes: []string{"UploadOrganizationLogo acme logo.png", "UpdateOrganization session-1 acme Acme logo-new [approver viewer]", "DeleteOrganizationLogo logo-old"}},

		{name: "roles of nobody", form: "intent=set_roles&roles=viewer", says: "users " + oaErrorUserRequired},
		{name: "roles when the Organization cannot be read", form: "intent=set_roles&userId=user-2", breaks: "GetOrganizationBySlug", status: http.StatusNotFound, says: "404 page not found", logs: "failed to load organization acme for role update: boom"},
		{name: "roles when there is no Organization", form: "intent=set_roles&userId=user-2", with: noOrganization, status: http.StatusNotFound, says: "404 page not found"},
		{name: "roles when the people cannot be read", form: "intent=set_roles&userId=user-2", breaks: "ListOrganizationUsers", says: "users " + oaErrorUserNotFound, logs: "failed to list organization users for acme: boom"},
		{name: "roles of a stranger", form: "intent=set_roles&userId=user-9&roles=missing", says: "users " + oaErrorUserNotFound},
		{name: "roles of the Platform Admin", form: "intent=set_roles&userId=user-platform&roles=missing", says: "users " + oaErrorUserNotFound},
		{name: "roles with Organization admin as a role", form: "intent=set_roles&userId=user-2&roles=org_admin&roles=missing", says: "users " + oaErrorInviteOrgAdminNotRole},
		{name: "roles with an unknown one", form: "intent=set_roles&userId=user-1&roles=viewer&roles=missing&roles=org-admin", says: "users " + oaErrorRoleNotFound},
		{name: "roles without the standing of the only Organization admin", form: "intent=set_roles&userId=user-1&roles=viewer", says: "users " + policySoleOrgAdminDemote},
		{name: "roles that cannot be changed", form: "intent=set_roles&userId=user-2&roles=viewer", breaks: "SetUserRoles", says: "users " + oaErrorUsersUpdateRolesFailed, logs: "failed to update labels for user user-2 in organization acme: boom", writes: []string{"SetUserRoles user-2 [viewer] false"}},
		{name: "roles", form: "intent=set_roles&userId=user-2&roles=viewer&is_org_admin=1", location: members, writes: []string{"SetUserRoles user-2 [viewer] true"}},

		{name: "remove nobody", form: "intent=delete_user", says: "users " + oaErrorUserRequired},
		{name: "remove when the members cannot be read", form: "intent=delete_user&userId=user-2", breaks: "ListOrganizationMemberships", says: "users " + oaErrorUserNotFound, logs: "failed to list memberships for organization acme during delete: boom"},
		{name: "remove a stranger", form: "intent=delete_user&userId=user-9", says: "users " + oaErrorUserNotFound},
		{name: "remove the Platform Admin", form: "intent=delete_user&userId=user-platform", says: "users " + oaErrorUserNotFound},
		{name: "remove oneself", form: "intent=delete_user&userId=user-1", says: "users " + policySelfDelete},
		{name: "remove that fails", form: "intent=delete_user&userId=user-2", breaks: "DeleteOrganizationMembership", says: "users " + oaErrorUsersDeleteFailed, logs: "failed to delete membership membership-2 in organization acme: boom", writes: []string{"DeleteOrganizationMembership session-1 acme membership-2"}},
		{name: "remove that leaves the roles", form: "intent=delete_user&userId=user-2", breaks: "SetUserRoles", says: "users " + oaErrorUsersDeleteFailed, logs: "failed to delete membership membership-2 in organization acme: boom", writes: []string{"DeleteOrganizationMembership session-1 acme membership-2", "SetUserRoles user-2 [] false"}},
		{name: "remove", form: "intent=delete_user&userId=user-2", location: members, writes: []string{"DeleteOrganizationMembership session-1 acme membership-2", "SetUserRoles user-2 [] false"}},

		{name: "take back no invite", form: "intent=delete_invite", says: "users " + oaErrorInviteRequired},
		{name: "take back an unknown invite", form: "intent=delete_invite&membership_id=membership-9", says: "users " + oaErrorInviteNotFound},
		{name: "take back an accepted invite", form: "intent=delete_invite&membership_id=membership-2", says: "users " + oaErrorInviteNotFound},
		{name: "take back that fails", form: "intent=delete_invite&membership_id=membership-pending", breaks: "DeleteOrganizationMembership", says: "users " + oaErrorUsersDeleteInviteFailed, logs: "failed to delete invite membership membership-pending in organization acme: boom", writes: []string{"DeleteOrganizationMembership session-1 acme membership-pending"}},
		{name: "take back", form: "intent=delete_invite&membership_id=membership-pending", location: members, writes: []string{"DeleteOrganizationMembership session-1 acme membership-pending", "SetUserRoles user-pending [] false"}},

		{name: "approve no request", form: "intent=approve_join&request_id=nothing", says: "users " + oaErrorJoinRequestNotFound},
		{name: "approve an unknown request", form: "intent=approve_join&request_id=65a000000000000000000001", says: "users " + oaErrorJoinNotFound},
		{name: "approve that fails", form: "intent=approve_join&request_id=REQUEST", breaks: "AddOrganizationUserByIDAsAdmin", says: "users " + oaErrorJoinDefault, writes: []string{"AddOrganizationUserByIDAsAdmin acme user-asks [viewer] false"}},
		{name: "approve", form: "intent=approve_join&request_id=REQUEST", location: members, writes: []string{"AddOrganizationUserByIDAsAdmin acme user-asks [viewer] false", "SetUserRoles user-asks [viewer] false"}},
		{name: "approve from the dashboard", form: "intent=approve_join&request_id=REQUEST&next=%2Fmy", location: "/my", writes: []string{"AddOrganizationUserByIDAsAdmin acme user-asks [viewer] false", "SetUserRoles user-asks [viewer] false"}},
		{name: "reject no request", form: "intent=reject_join&request_id=nothing", says: "users " + oaErrorJoinRequestNotFound},
		{name: "reject an unknown request", form: "intent=reject_join&request_id=65a000000000000000000001", says: "users " + oaErrorJoinNotFound},
		{name: "reject", form: "intent=reject_join&request_id=REQUEST&reason=no", location: members},
		{name: "reject from the dashboard", form: "intent=reject_join&request_id=REQUEST&next=%2Fmy", location: "/my"},

		{name: "something else", form: "intent=something", says: "users " + oaErrorUsersUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ADMIN_EMAIL", "platform@example.com")
			t.Setenv("ADMIN_PASSWORD", "change-me")
			requests := affiliation.NewMemoryStore()
			request, err := requests.InsertJoinRequest(context.Background(), affiliation.JoinRequest{RequesterUserID: "user-asks", RequesterEmail: "asks@example.com", OrgSlug: "acme", RoleSlugs: []string{"viewer"}})
			if err != nil {
				t.Fatal(err)
			}
			tc.form = strings.ReplaceAll(tc.form, "REQUEST", request.ID.Hex())
			people := acme()
			if tc.with != nil {
				tc.with(people)
			}
			writes := recordWrites(people, tc.breaks, tc.err)
			tc.check(t, &testArea{authorizer: accesstest.Cerbos{}, identity: people, requests: requests, site: pagetest.SiteOf(changeTemplates)}, writes)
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
	r := httptest.NewRequest(http.MethodPost, "/my/organization/users", body)
	r.Header.Set("Content-Type", contentType)
	r.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	return r
}

// acme has one Organization admin, a member and an invite that waits.
func acme() *identitytest.Store {
	users := []identity.User{
		{ID: "user-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"},
		{ID: "user-2", Email: "member@example.com", OrgSlug: "acme", RoleSlugs: []string{"approver"}, Status: "active"},
		{ID: "user-platform", Email: "platform@example.com", OrgSlug: "acme", Status: "active"},
	}
	elsewhere := map[string]identity.User{
		"loose@example.com": {ID: "user-loose", OrgSlug: "acme"},
		"other@example.com": {ID: "user-other", OrgSlug: "other"},
		"free@example.com":  {ID: "user-free"},
	}
	return &identitytest.Store{
		GetSessionFunc: func(_ context.Context, secret string) (identity.Session, error) {
			return identitytest.Session(secret, "user-1", time.Now().Add(time.Hour)), nil
		},
		GetCurrentUserFunc: func(context.Context, string) (identity.User, error) { return users[0], nil },
		GetUserByIDFunc: func(_ context.Context, id string) (identity.User, error) {
			return identity.User{ID: id, Status: "active"}, nil
		},
		GetUserByEmailFunc: func(_ context.Context, email string) (identity.User, error) {
			if user, ok := elsewhere[email]; ok {
				return user, nil
			}
			return identity.User{}, identity.ErrNotFound
		},
		GetOrganizationBySlugFunc: func(_ context.Context, slug string) (*identity.Org, error) {
			switch slug {
			case "acme":
				return &identity.Org{ID: "team-1", Slug: "acme", Name: "Acme", LogoFileID: "logo-old", Roles: []identity.Role{{Slug: "approver"}, {Slug: "viewer"}}}, nil
			case "other":
				return &identity.Org{ID: "team-2", Slug: "other", Name: "Other"}, nil
			}
			return nil, identity.ErrNotFound
		},
		ListOrganizationUsersFunc: func(context.Context, string) ([]identity.User, error) { return slices.Clone(users), nil },
		ListOrganizationMembershipsFunc: func(context.Context, string) ([]identity.Membership, error) {
			return []identity.Membership{
				{ID: "membership-1", UserID: "user-1", Email: "owner@example.com", IsOrgAdmin: true, Confirmed: true},
				{ID: "membership-2", UserID: "user-2", Email: "member@example.com", RoleSlugs: []string{"approver"}, Confirmed: true},
				{ID: "membership-platform", UserID: "user-platform", Email: "platform@example.com", Confirmed: true},
				{ID: "membership-pending", UserID: "user-pending", Email: "pending@example.com", RoleSlugs: []string{"approver"}},
			}, nil
		},
		InviteOrganizationUserFunc: func(context.Context, string, string, string, string, []string, bool) (identity.Membership, error) {
			return identity.Membership{}, nil
		},
		AddOrganizationUserByIDAsAdminFunc: func(context.Context, string, string, []string, bool) (identity.Membership, error) {
			return identity.Membership{ID: "membership-new"}, nil
		},
		UpdateOrganizationMembershipFunc: func(context.Context, string, string, string, []string, bool) (identity.Membership, error) {
			return identity.Membership{}, nil
		},
		DeleteOrganizationMembershipFunc: func(context.Context, string, string, string) error { return nil },
		SetUserRolesFunc: func(_ context.Context, user identity.User, _ []string, _ bool) (identity.User, error) {
			return user, nil
		},
		UpdateOrganizationFunc: func(_ context.Context, _, _, name, logoFileID string, roles []identity.Role) (identity.Org, error) {
			return identity.Org{ID: "team-1", Name: name, LogoFileID: logoFileID, Roles: roles}, nil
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
