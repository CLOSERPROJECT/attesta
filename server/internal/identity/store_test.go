package identity_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
)

func storeAgainst(t *testing.T, handler http.HandlerFunc) identity.Store {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return identity.New(identity.Config{Endpoint: server.URL + "/v1", ProjectID: "project", APIKey: "key"}, server.Client())
}

func answer(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func TestStoreReportsWhatAFailingAppwriteAnswers(t *testing.T) {
	ctx := context.Background()
	org := identity.Org{ID: "team", Slug: "acme"}
	calls := map[string]func(identity.Store) error{
		"CreateAccount":              func(s identity.Store) error { _, err := s.CreateAccount(ctx, "a@b.c", "password", ""); return err },
		"CreateOrganization":         func(s identity.Store) error { _, err := s.CreateOrganization(ctx, "secret", "Acme"); return err },
		"CreateOrganizationAsAdmin":  func(s identity.Store) error { _, err := s.CreateOrganizationAsAdmin(ctx, "Acme"); return err },
		"EnsurePlatformAdminAccount": func(s identity.Store) error { return s.EnsurePlatformAdminAccount(ctx, "a@b.c", "password") },
		"EnsureUserAccount":          func(s identity.Store) error { _, err := s.EnsureUserAccount(ctx, "a@b.c", "password", ""); return err },
		"AcceptInvite": func(s identity.Store) error {
			_, err := s.AcceptInvite(ctx, "team", "membership", "user", "secret")
			return err
		},
		"CreateEmailPasswordSession": func(s identity.Store) error {
			_, err := s.CreateEmailPasswordSession(ctx, "a@b.c", "password")
			return err
		},
		"CreateRecovery":            func(s identity.Store) error { return s.CreateRecovery(ctx, "a@b.c", "http://attesta.local") },
		"CompleteRecovery":          func(s identity.Store) error { return s.CompleteRecovery(ctx, "user", "secret", "password") },
		"CreateEmailVerification":   func(s identity.Store) error { return s.CreateEmailVerification(ctx, "secret", "http://attesta.local") },
		"CompleteEmailVerification": func(s identity.Store) error { return s.CompleteEmailVerification(ctx, "user", "secret") },
		"UpdateEmailVerification":   func(s identity.Store) error { return s.UpdateEmailVerification(ctx, "user", true) },
		"UpdateCurrentPassword":     func(s identity.Store) error { return s.UpdateCurrentPassword(ctx, "secret", "password") },
		"GetSession":                func(s identity.Store) error { _, err := s.GetSession(ctx, "secret"); return err },
		"DeleteSession":             func(s identity.Store) error { return s.DeleteSession(ctx, "secret") },
		"GetCurrentUser":            func(s identity.Store) error { _, err := s.GetCurrentUser(ctx, "secret"); return err },
		"GetUserByID":               func(s identity.Store) error { _, err := s.GetUserByID(ctx, "user"); return err },
		"GetUserByEmail":            func(s identity.Store) error { _, err := s.GetUserByEmail(ctx, "a@b.c"); return err },
		"AddOrganizationUserByIDAsAdmin": func(s identity.Store) error {
			_, err := s.AddOrganizationUserByIDAsAdmin(ctx, "acme", "user", nil, false)
			return err
		},
		"InviteOrganizationUser": func(s identity.Store) error {
			_, err := s.InviteOrganizationUser(ctx, "secret", "acme", "a@b.c", "http://attesta.local", nil, false)
			return err
		},
		"InviteOrganizationUserAsAdmin": func(s identity.Store) error {
			_, err := s.InviteOrganizationUserAsAdmin(ctx, "acme", "a@b.c", "http://attesta.local", nil, false)
			return err
		},
		"ListOrganizations": func(s identity.Store) error { _, err := s.ListOrganizations(ctx); return err },
		"ListOrganizationsPage": func(s identity.Store) error {
			_, err := s.ListOrganizationsPage(ctx, identity.OrgListOptions{Limit: 1})
			return err
		},
		"ListOrganizationMemberships":     func(s identity.Store) error { _, err := s.ListOrganizationMemberships(ctx, "acme"); return err },
		"ListOrganizationMembershipsLite": func(s identity.Store) error { _, err := s.ListOrganizationMembershipsLite(ctx, org); return err },
		"ListUserMemberships":             func(s identity.Store) error { _, err := s.ListUserMemberships(ctx, "user"); return err },
		"ListOrganizationUsers":           func(s identity.Store) error { _, err := s.ListOrganizationUsers(ctx, "acme"); return err },
		"GetOrganizationBySlug":           func(s identity.Store) error { _, err := s.GetOrganizationBySlug(ctx, "acme"); return err },
		"UpdateOrganization": func(s identity.Store) error {
			_, err := s.UpdateOrganization(ctx, "secret", "acme", "Acme", "", nil)
			return err
		},
		"UpdateOrganizationAsAdmin": func(s identity.Store) error {
			_, err := s.UpdateOrganizationAsAdmin(ctx, "acme", "Acme", "", nil)
			return err
		},
		"DeleteOrganizationAsAdmin": func(s identity.Store) error { return s.DeleteOrganizationAsAdmin(ctx, "acme") },
		"UpdateOrganizationMembership": func(s identity.Store) error {
			_, err := s.UpdateOrganizationMembership(ctx, "secret", "acme", "membership", nil, false)
			return err
		},
		"UpdateOrganizationMembershipAsAdmin": func(s identity.Store) error {
			_, err := s.UpdateOrganizationMembershipAsAdmin(ctx, "acme", "membership", nil, false)
			return err
		},
		"SetUserRoles": func(s identity.Store) error {
			_, err := s.SetUserRoles(ctx, identity.User{ID: "user"}, nil, false)
			return err
		},
		"DeleteOrganizationMembership": func(s identity.Store) error {
			return s.DeleteOrganizationMembership(ctx, "secret", "acme", "membership")
		},
		"DeleteOrganizationMembershipAsAdmin": func(s identity.Store) error { return s.DeleteOrganizationMembershipAsAdmin(ctx, "acme", "membership") },
		"UploadOrganizationLogo": func(s identity.Store) error {
			_, err := s.UploadOrganizationLogo(ctx, "acme", identity.File{Filename: "a.png", Data: []byte("x")})
			return err
		},
		"DeleteOrganizationLogo": func(s identity.Store) error { return s.DeleteOrganizationLogo(ctx, "file") },
		"GetOrganizationLogo":    func(s identity.Store) error { _, err := s.GetOrganizationLogo(ctx, "file"); return err },
	}
	if want := reflect.TypeOf((*identity.Store)(nil)).Elem().NumMethod(); len(calls) != want {
		t.Fatalf("%d calls for %d methods", len(calls), want)
	}
	for _, status := range []int{http.StatusNotFound, http.StatusUnauthorized, http.StatusInternalServerError} {
		store := storeAgainst(t, func(w http.ResponseWriter, r *http.Request) {
			answer(w, status, map[string]any{"message": "no", "code": status})
		})
		for name, call := range calls {
			t.Run(http.StatusText(status)+"/"+name, func(t *testing.T) {
				err := call(store)
				if err == nil {
					t.Fatal("expected an error")
				}
				if got, want := errors.Is(err, identity.ErrNotFound), status == http.StatusNotFound; got != want {
					t.Fatalf("is ErrNotFound = %v: %v", got, err)
				}
				if got, want := errors.Is(err, identity.ErrUnauthorized), status == http.StatusUnauthorized; got != want {
					t.Fatalf("is ErrUnauthorized = %v: %v", got, err)
				}
			})
		}
	}
}

// Appwrite keeps roles as labels beside labels of its own; a Store must give
// back the first and leave the second alone.
func TestStoreSetsRolesAndKeepsWhatElseAppwriteHolds(t *testing.T) {
	labels := []string{"custom:keep", "rviewer", "attestaOrgAdmin"}
	confirmed := false
	store := storeAgainst(t, func(w http.ResponseWriter, r *http.Request) {
		user := map[string]any{"$id": "u", "email": "u@example.com", "status": true, "labels": labels}
		switch {
		case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/users/u/labels"):
			var body struct {
				Labels []string `json:"labels"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			labels = body.Labels
			user["labels"] = labels
			answer(w, http.StatusOK, user)
		case strings.HasSuffix(r.URL.Path, "/users/u/memberships"):
			answer(w, http.StatusOK, map[string]any{"total": 1, "memberships": []any{map[string]any{
				"$id": "m", "teamId": "team", "teamName": "Acme", "confirm": confirmed, "roles": []string{"owner"},
			}}})
		case strings.HasSuffix(r.URL.Path, "/users/u"):
			answer(w, http.StatusOK, user)
		default:
			answer(w, http.StatusNotFound, map[string]any{"message": "no", "code": http.StatusNotFound})
		}
	})
	ctx := context.Background()

	user, err := store.GetUserByID(ctx, "u")
	if err != nil {
		t.Fatalf("GetUserByID: %v", err)
	}
	if !reflect.DeepEqual(user.RoleSlugs, []string{"viewer"}) || !user.IsOrgAdmin {
		t.Fatalf("roles = %v admin = %v", user.RoleSlugs, user.IsOrgAdmin)
	}
	if user.OrgSlug != "" || user.MembershipID != "" {
		t.Fatalf("an unconfirmed membership affiliates nobody: %#v", user)
	}

	if _, err := store.SetUserRoles(ctx, user, []string{"editor", "editor", ""}, false); err != nil {
		t.Fatalf("SetUserRoles: %v", err)
	}
	if want := []string{"custom:keep", "reditor"}; !reflect.DeepEqual(labels, want) {
		t.Fatalf("labels = %v, want %v", labels, want)
	}

	if _, err := store.SetUserRoles(ctx, identity.User{ID: "u"}, nil, true); err != nil {
		t.Fatalf("SetUserRoles by ID: %v", err)
	}
	if want := []string{"attestaOrgAdmin"}; !reflect.DeepEqual(labels, want) {
		t.Fatalf("labels = %v, want %v", labels, want)
	}
}

func TestBootstrapWritesWhatLoadKeysReads(t *testing.T) {
	var buckets []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if strings.Contains(r.URL.Path, "/storage/buckets/") {
			buckets = append(buckets, filepath.Base(r.URL.Path))
		}
		answer(w, http.StatusOK, map[string]any{})
	}))
	t.Cleanup(server.Close)
	root := t.TempDir()
	t.Setenv("ATTESTA_ROOT_DIR", root)
	t.Setenv("APPWRITE_ENDPOINT", server.URL+"/v1")
	t.Setenv("APPWRITE_PROJECT_ID", "project")
	t.Setenv("APPWRITE_API_KEY", "usable")
	t.Setenv("APPWRITE_ORG_ASSETS_BUCKET", "logos")

	got, err := identity.Bootstrap(context.Background(), "")
	if err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}
	if want := (identity.Config{Endpoint: server.URL + "/v1", ProjectID: "project", APIKey: "usable"}); got != want {
		t.Fatalf("config = %#v, want %#v", got, want)
	}
	if !reflect.DeepEqual(buckets, []string{"logos"}) {
		t.Fatalf("buckets looked up = %v", buckets)
	}

	t.Setenv("APPWRITE_API_KEY", "stale")
	if err := identity.LoadKeys(); err != nil {
		t.Fatalf("LoadKeys: %v", err)
	}
	if got := os.Getenv("APPWRITE_API_KEY"); got != "usable" {
		t.Fatalf("APPWRITE_API_KEY = %q after LoadKeys", got)
	}

	elsewhere := filepath.Join(root, "elsewhere.env")
	if _, err := identity.Bootstrap(context.Background(), elsewhere); err != nil {
		t.Fatalf("Bootstrap to a named file: %v", err)
	}
	if _, err := os.Stat(elsewhere); err != nil {
		t.Fatalf("named keys file: %v", err)
	}

	t.Setenv("APPWRITE_PROJECT_ID", "")
	if _, err := identity.Bootstrap(context.Background(), ""); err == nil {
		t.Fatal("expected an error without a project")
	}
}

func TestIsPlatformAdmin(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", " Admin@Example.com ")
	t.Setenv("ADMIN_PASSWORD", "")
	if identity.IsPlatformAdmin("admin@example.com") {
		t.Fatal("there is no Platform Admin without a password")
	}
	t.Setenv("ADMIN_PASSWORD", "change-me")
	for email, want := range map[string]bool{" ADMIN@example.com ": true, "other@example.com": false, "": false} {
		if got := identity.IsPlatformAdmin(email); got != want {
			t.Fatalf("IsPlatformAdmin(%q) = %v", email, got)
		}
	}
}
