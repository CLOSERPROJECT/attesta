package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
)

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
		user *access.User
		want principal
	}{
		{"Platform Admin", accesstest.PlatformAdmin(), principal{
			ID: "platform-admin:admin@example.com", Roles: []string{"authenticated", "platform_admin"},
			Attr: map[string]any{
				"userId": "platform-admin:admin@example.com", "identityUserId": "", "orgSlug": "", "roleSlugs": nil,
				"isPlatformAdmin": true, "isOrgAdmin": false, "status": "active",
			},
		}},
		{"Org admin", access.FromIdentity(identity.User{ID: "u-1", Email: "a@acme.test", OrgSlug: "acme", RoleSlugs: []string{"operator"}, IsOrgAdmin: true}), principal{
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
			pageFor(&testServer{identity: &identitytest.Store{}, authorizer: access.NewCerbos(cerbos.URL, nil, time.Now)}, tc.user)
			if want := []string{"platform_admin_console", "org_admin_console"}; !reflect.DeepEqual(asked, want) {
				t.Fatalf("asked about %v, want %v", asked, want)
			}
		})
	}
}
