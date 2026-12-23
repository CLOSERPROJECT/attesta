package access_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

func TestCerbosWithoutClientAndClock(t *testing.T) {
	var asked struct{ RequestID string }
	pdp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&asked); err != nil {
			t.Error(err)
		}
		_, _ = w.Write([]byte(`{"resourceInstances":{"id":{"actions":{"access":"EFFECT_ALLOW"}}}}`))
	}))
	defer pdp.Close()
	allowed, err := access.NewCerbos(pdp.URL, nil, nil).CanAccess(context.Background(), &access.User{}, "kind", "id", nil, "access")
	if err != nil || !allowed || asked.RequestID == "" {
		t.Fatalf("allowed=%v err=%v request %q", allowed, err, asked.RequestID)
	}
}

func TestCerbosCanAccessMapsDenyAndUnknownToFalse(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{
			name: "deny effect",
			body: `{"resourceInstances":{"console-1":{"actions":{"access":"EFFECT_DENY"}}}}`,
		},
		{
			name: "missing action",
			body: `{"resourceInstances":{"console-1":{"actions":{}}}}`,
		},
		{
			name: "missing resource instance",
			body: `{"resourceInstances":{"console-2":{"actions":{"access":"EFFECT_ALLOW"}}}}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pdp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(tc.body))
			}))
			defer pdp.Close()

			authorizer := access.NewCerbos(pdp.URL, pdp.Client(), func() time.Time {
				return time.Unix(1700000000, 0)
			})
			allowed, err := authorizer.CanAccess(context.Background(), &access.User{IdentityUserID: "u1", OrgSlug: "org1", RoleSlugs: []string{"dep1"}}, "org_admin_console", "console-1", nil, "access")
			if err != nil {
				t.Fatalf("CanAccess returned error: %v", err)
			}
			if allowed {
				t.Fatal("expected deny/unknown to map to false")
			}
		})
	}
}

func TestCerbosCanAccessReturnsErrorForBadStatusAndBadJSON(t *testing.T) {
	badStatus := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer badStatus.Close()

	authorizer := access.NewCerbos(badStatus.URL, badStatus.Client(), time.Now)
	_, err := authorizer.CanAccess(context.Background(), &access.User{IdentityUserID: "u1", OrgSlug: "org1", RoleSlugs: []string{"dep1"}}, "org_admin_console", "console-1", nil, "access")
	if err == nil {
		t.Fatal("expected error for non-200 cerbos status")
	}

	badJSON := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("{"))
	}))
	defer badJSON.Close()

	authorizer = access.NewCerbos(badJSON.URL, badJSON.Client(), time.Now)
	_, err = authorizer.CanAccess(context.Background(), &access.User{IdentityUserID: "u1", OrgSlug: "org1", RoleSlugs: []string{"dep1"}}, "org_admin_console", "console-1", nil, "access")
	if err == nil {
		t.Fatal("expected JSON decode error")
	}
}

func TestCerbosCanAccessTrimsItsArguments(t *testing.T) {
	var requests []map[string]interface{}
	pdp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var captured map[string]interface{}
		if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		requests = append(requests, captured)
		_, _ = w.Write([]byte(`{"resourceInstances":{"resource-1":{"actions":{"view":"EFFECT_ALLOW"}}}}`))
	}))
	defer pdp.Close()
	authorizer := access.NewCerbos(pdp.URL, pdp.Client(), func() time.Time { return time.Unix(1700000000, 0) })
	user := &access.User{
		Email:     "owner@example.com",
		OrgSlug:   "org-a",
		RoleSlugs: []string{"role-a"},
	}
	allowed, err := authorizer.CanAccess(context.Background(), user, " widget ", " resource-1 ", map[string]interface{}{"owner": "org-a"}, " view ")
	if err != nil || !allowed {
		t.Fatalf("CanAccess allowed=%v err=%v", allowed, err)
	}
	if len(requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(requests))
	}
	resource := requests[0]["resource"].(map[string]interface{})
	if resource["kind"] != "widget" {
		t.Fatalf("resource kind = %#v", resource["kind"])
	}
}

func TestCerbosRefusesNobody(t *testing.T) {
	authorizer := access.NewCerbos("http://127.0.0.1:1", nil, time.Now)
	if allowed, err := authorizer.CanAccess(context.Background(), nil, "kind", "id", nil, "view"); err != nil || allowed {
		t.Fatalf("CanAccess nil user allowed=%v err=%v", allowed, err)
	}
}

func TestCerbosPlatformAdminRequestCarriesRole(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "secret")
	var captured map[string]interface{}
	pdp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		_, _ = w.Write([]byte(`{"resourceInstances":{"platform-admin-console":{"actions":{"access":"EFFECT_ALLOW"}}}}`))
	}))
	defer pdp.Close()

	authorizer := access.NewCerbos(pdp.URL, pdp.Client(), time.Now)
	allowed, err := authorizer.CanAccess(context.Background(), &access.User{
		Email:           "admin@example.com",
		IsPlatformAdmin: true,
		Status:          "active",
	}, "platform_admin_console", "platform-admin-console", nil, "access")
	if err != nil || !allowed {
		t.Fatalf("CanAccess allowed=%v err=%v", allowed, err)
	}
	principal := captured["principal"].(map[string]interface{})
	roles := principal["roles"].([]interface{})
	if len(roles) != 2 || roles[0] != "authenticated" || roles[1] != "platform_admin" {
		t.Fatalf("principal.roles = %#v", roles)
	}
	if principal["id"] != "platform-admin:admin@example.com" {
		t.Fatalf("principal.id = %#v", principal["id"])
	}
}

func TestCerbosCanAccessBuildsRequestAndMapsAllow(t *testing.T) {
	var captured map[string]interface{}
	var method, path, contentType string

	pdp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path, contentType = r.Method, r.URL.Path, r.Header.Get("Content-Type")
		if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		_, _ = w.Write([]byte(`{"resourceInstances":{"org-admin-console":{"actions":{"access":"EFFECT_ALLOW"}}}}`))
	}))
	defer pdp.Close()

	authorizer := access.NewCerbos(pdp.URL+"/", pdp.Client(), func() time.Time { return time.Unix(1700000000, 123) })
	allowed, err := authorizer.CanAccess(context.Background(), &access.User{
		IdentityUserID: "user-1",
		OrgSlug:        "acme-org",
		RoleSlugs:      []string{"org-admin", "approver"},
		Status:         "active",
	}, "org_admin_console", "org-admin-console", map[string]interface{}{"orgSlug": "acme-org"}, "access")
	if err != nil {
		t.Fatalf("CanAccess returned error: %v", err)
	}
	if !allowed {
		t.Fatal("expected allow result")
	}

	if method != http.MethodPost || path != "/api/check" || contentType != "application/json" {
		t.Fatalf("request = %s %s (%s)", method, path, contentType)
	}
	if got := captured["requestId"]; got != "req-1700000000000000123" {
		t.Fatalf("requestId = %#v", got)
	}

	principal := captured["principal"].(map[string]interface{})
	if principal["id"] != "user-1" {
		t.Fatalf("principal.id = %#v", principal["id"])
	}
	roles := principal["roles"].([]interface{})
	if len(roles) != 2 || roles[0] != "authenticated" || roles[1] != "org_admin" {
		t.Fatalf("principal.roles = %#v", roles)
	}
	principalAttr := principal["attr"].(map[string]interface{})
	if principalAttr["orgSlug"] != "acme-org" {
		t.Fatalf("principal.attr.orgSlug = %#v", principalAttr["orgSlug"])
	}

	resource := captured["resource"].(map[string]interface{})
	if resource["kind"] != "org_admin_console" {
		t.Fatalf("resource.kind = %#v", resource["kind"])
	}
	instances := resource["instances"].(map[string]interface{})
	instance := instances["org-admin-console"].(map[string]interface{})
	attr := instance["attr"].(map[string]interface{})
	if attr["orgSlug"] != "acme-org" {
		t.Fatalf("resource attr = %#v", attr)
	}
}

func TestCerbosReturnsErrorWhenItCannotBeAsked(t *testing.T) {
	for name, tc := range map[string]struct {
		url   string
		about map[string]interface{}
	}{
		"nobody listens":    {"http://127.0.0.1:1", nil},
		"no address":        {"http://bad host", nil},
		"cannot be written": {"http://127.0.0.1:1", map[string]interface{}{"about": func() {}}},
	} {
		if allowed, err := access.NewCerbos(tc.url, nil, nil).CanAccess(context.Background(), &access.User{}, "kind", "id", tc.about, "access"); err == nil || allowed {
			t.Errorf("%s: allowed=%v err=%v", name, allowed, err)
		}
	}
}
