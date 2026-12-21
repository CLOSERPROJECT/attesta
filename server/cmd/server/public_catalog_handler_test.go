package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type publicCatalogIdentity struct {
	fakeIdentityStore
	failListOrganizations bool
}

func (s *publicCatalogIdentity) ListOrganizations(ctx context.Context) ([]IdentityOrg, error) {
	if s.failListOrganizations {
		return nil, errCatalogListOrganizations
	}
	return s.fakeIdentityStore.ListOrganizations(ctx)
}

var errCatalogListOrganizations = errors.New("list organizations failed")

func catalogServer(now time.Time, identity *publicCatalogIdentity) *Server {
	return &Server{
		authorizer:  fakeAuthorizer{},
		store:       NewMemoryStore(),
		identity:    identity,
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
}

func catalogAuthIdentity(now time.Time, admin bool) *publicCatalogIdentity {
	labels := []string{encodeIdentityRoleLabel("inspector")}
	if admin {
		labels = []string{identityOrgAdminLabel}
	}
	return &publicCatalogIdentity{
		fakeIdentityStore: fakeIdentityStore{
			getSessionFunc: func(ctx context.Context, sessionSecret string) (IdentitySession, error) {
				return fakeIdentitySession(sessionSecret, "user-1", now.Add(time.Hour)), nil
			},
			getCurrentUserFunc: func(ctx context.Context, sessionSecret string) (IdentityUser, error) {
				return IdentityUser{ID: "user-1", Email: "org-admin@example.com", OrgSlug: "acme-org", Labels: labels, IsOrgAdmin: admin, Status: "active"}, nil
			},
		},
	}
}

func TestHandlePublicCatalog(t *testing.T) {
	now := time.Now().UTC()
	identity := catalogAuthIdentity(now, true)
	identity.listOrganizationsFunc = func(ctx context.Context) ([]IdentityOrg, error) {
		return []IdentityOrg{
			{
				ID:   "team-acme",
				Slug: "acme-org",
				Name: "Acme Org",
				Roles: []IdentityRole{
					{Slug: "inspector", Name: "Inspector", Palette: "blue"},
					{Slug: "org-admin", Name: "Org Admin", Palette: "red"},
				},
			},
			{
				ID:   "team-beta",
				Slug: "beta-org",
				Name: "Beta Org",
				Roles: []IdentityRole{
					{
						Slug:  "assembler",
						Name:  "Assembler",
						Color: "var(--role-emerald-bg)",
					},
				},
			},
		}, nil
	}

	server := catalogServer(now, identity)
	seedPlatformAdminTaxonomy(t, server.store)

	req := httptest.NewRequest(http.MethodGet, "/api/catalog", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	rec := httptest.NewRecorder()
	server.handlePublicCatalog(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var got PublicCatalogResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(got.Organizations) != 2 || len(got.Roles) != 2 {
		t.Fatalf("response = %#v", got)
	}
	palettesBySlug := map[string]string{}
	for _, role := range got.Roles {
		if role.Slug == "org-admin" {
			t.Fatalf("unexpected org-admin role in response: %#v", role)
		}
		if role.Palette == "" {
			t.Fatalf("role %q missing palette: %#v", role.Slug, role)
		}
		palettesBySlug[role.Slug] = role.Palette
	}
	if palettesBySlug["inspector"] != "blue" {
		t.Fatalf("inspector palette = %q, want blue", palettesBySlug["inspector"])
	}
	if palettesBySlug["assembler"] != "emerald" {
		t.Fatalf("assembler palette = %q, want emerald", palettesBySlug["assembler"])
	}

	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode raw response: %v", err)
	}
	roles, ok := raw["roles"].([]any)
	if !ok || len(roles) != 2 {
		t.Fatalf("raw roles = %#v", raw["roles"])
	}
	for _, item := range roles {
		role, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("role item = %#v", item)
		}
		if _, hasColor := role["color"]; hasColor {
			t.Fatalf("role %#v should not include color", role)
		}
		if _, hasBorder := role["border"]; hasBorder {
			t.Fatalf("role %#v should not include border", role)
		}
		if palette, ok := role["palette"].(string); !ok || palette == "" {
			t.Fatalf("role %#v missing palette", role)
		}
	}

	categories, ok := raw["categories"].([]any)
	if !ok || len(categories) != 1 {
		t.Fatalf("raw categories = %#v", raw["categories"])
	}
	category, ok := categories[0].(map[string]any)
	if !ok {
		t.Fatalf("category item = %#v", categories[0])
	}
	if category["slug"] != "supply-chain" || category["name"] != "Supply Chain" {
		t.Fatalf("category meta = %#v", category)
	}
	if category["iconURL"] != "/static/taxonomy/batch-traceability.svg" {
		t.Fatalf("category iconURL = %#v", category["iconURL"])
	}
	subCategories, ok := category["subCategories"].([]any)
	if !ok || len(subCategories) != 2 {
		t.Fatalf("subCategories = %#v", category["subCategories"])
	}
	procurement, ok := subCategories[0].(map[string]any)
	if !ok {
		t.Fatalf("subcategory item = %#v", subCategories[0])
	}
	if procurement["slug"] != "procurement" {
		t.Fatalf("procurement slug = %#v", procurement["slug"])
	}
	if procurement["iconURL"] != "/static/taxonomy/procurement-workflow.svg" {
		t.Fatalf("procurement iconURL = %#v", procurement["iconURL"])
	}
	if procurement["description"] != "PO management" {
		t.Fatalf("procurement description = %#v", procurement["description"])
	}
}

func TestHandlePublicCatalogMethodNotAllowed(t *testing.T) {
	server := &Server{
		authorizer: fakeAuthorizer{}, store: NewMemoryStore(), identity: &fakeIdentityStore{}}
	req := httptest.NewRequest(http.MethodPost, "/api/catalog", nil)
	rec := httptest.NewRecorder()
	server.handlePublicCatalog(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestHandlePublicCatalogAuthz(t *testing.T) {
	now := time.Now().UTC()

	t.Run("unauthenticated", func(t *testing.T) {
		server := catalogServer(now, &publicCatalogIdentity{})
		req := httptest.NewRequest(http.MethodGet, "/api/catalog", nil)
		rec := httptest.NewRecorder()
		server.handlePublicCatalog(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
		}
	})

	t.Run("forbidden for non admin", func(t *testing.T) {
		server := catalogServer(now, catalogAuthIdentity(now, false))
		req := httptest.NewRequest(http.MethodGet, "/api/catalog", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		server.handlePublicCatalog(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
		}
	})

	t.Run("org admin allowed", func(t *testing.T) {
		identity := catalogAuthIdentity(now, true)
		identity.listOrganizationsFunc = func(ctx context.Context) ([]IdentityOrg, error) { return nil, nil }
		server := catalogServer(now, identity)
		req := httptest.NewRequest(http.MethodGet, "/api/catalog", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		server.handlePublicCatalog(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
	})

	t.Run("forbidden for unverified", func(t *testing.T) {
		identity := catalogAuthIdentity(now, true)
		identity.respectEmailVerified = true
		server := catalogServer(now, identity)
		req := httptest.NewRequest(http.MethodGet, "/api/catalog", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		server.handlePublicCatalog(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
		}
	})
}

func TestHandlePublicCatalogStoreErrors(t *testing.T) {
	now := time.Now().UTC()

	t.Run("list organizations", func(t *testing.T) {
		identity := catalogAuthIdentity(now, true)
		identity.failListOrganizations = true
		server := catalogServer(now, identity)
		req := httptest.NewRequest(http.MethodGet, "/api/catalog", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		server.handlePublicCatalog(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
		}
	})

	t.Run("load taxonomy", func(t *testing.T) {
		identity := catalogAuthIdentity(now, true)
		identity.listOrganizationsFunc = func(ctx context.Context) ([]IdentityOrg, error) { return nil, nil }
		server := &Server{
			authorizer:  fakeAuthorizer{},
			store:       &failingListCategoriesStore{MemoryStore: NewMemoryStore(), err: errCatalogLoadTaxonomy},
			identity:    identity,
			enforceAuth: true,
			now:         func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, "/api/catalog", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		server.handlePublicCatalog(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
		}
	})

	t.Run("list subcategories", func(t *testing.T) {
		identity := catalogAuthIdentity(now, true)
		identity.listOrganizationsFunc = func(ctx context.Context) ([]IdentityOrg, error) { return nil, nil }
		base := NewMemoryStore()
		seedPlatformAdminTaxonomy(t, base)
		server := &Server{
			authorizer: fakeAuthorizer{},
			store: &failingListSubCategoriesStore{
				MemoryStore: base,
				err:         errCatalogListSubCategories,
			},
			identity:    identity,
			enforceAuth: true,
			now:         func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, "/api/catalog", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		server.handlePublicCatalog(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
		}
	})

}

var errCatalogLoadTaxonomy = errors.New("load taxonomy failed")
var errCatalogListSubCategories = errors.New("list subcategories failed")

func TestHandlePublicCatalogAdditionalOrderingAndStreamBranches(t *testing.T) {
	now := time.Now().UTC()
	identity := catalogAuthIdentity(now, true)
	identity.listOrganizationsFunc = func(ctx context.Context) ([]IdentityOrg, error) {
		return []IdentityOrg{
			{
				ID:   "team-empty",
				Slug: " ",
				Name: "Ignored",
			},
			{
				ID:   "team-b",
				Slug: "beta",
				Name: "Same",
				Roles: []IdentityRole{
					{Slug: "zeta", Name: "Same"},
					{Slug: "alpha", Name: "Same"},
				},
			},
			{
				ID:   "team-a",
				Slug: "alpha",
				Name: "Same",
				Roles: []IdentityRole{
					{Slug: "builder", Name: "Builder"},
				},
			},
		}, nil
	}
	server := catalogServer(now, identity)

	req := httptest.NewRequest(http.MethodGet, "/api/catalog", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	rec := httptest.NewRecorder()
	server.handlePublicCatalog(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var got PublicCatalogResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(got.Organizations) != 2 || got.Organizations[0].Slug != "alpha" || got.Organizations[1].Slug != "beta" {
		t.Fatalf("organizations = %#v", got.Organizations)
	}
	if len(got.Roles) != 3 || got.Roles[0].Slug != "builder" || got.Roles[1].Slug != "alpha" || got.Roles[2].Slug != "zeta" {
		t.Fatalf("roles = %#v", got.Roles)
	}
	for _, role := range got.Roles {
		if role.Palette != "fallback" {
			t.Fatalf("role %q palette = %q, want fallback", role.Slug, role.Palette)
		}
	}
}
