package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"go.mongodb.org/mongo-driver/mongo"
)

type failingListCategoriesStore struct {
	*MemoryStore
	err error
}

func (s *failingListCategoriesStore) ListCategories(_ context.Context) ([]Category, error) {
	return nil, s.err
}

type failingListSubCategoriesStore struct {
	*MemoryStore
	err error
}

func (s *failingListSubCategoriesStore) ListSubCategories(_ context.Context, _ string) ([]SubCategory, error) {
	return nil, s.err
}

func seedPlatformAdminTaxonomy(t *testing.T, store Store) {
	t.Helper()
	err := store.ReplaceTaxonomy(t.Context(), []Category{
		{Slug: "supply-chain", Names: english("Supply Chain"), Icon: "batch-traceability", SortOrder: 1},
	}, []SubCategory{
		{CategorySlug: "supply-chain", Slug: "procurement", Names: english("Procurement"), Icon: "procurement-workflow", SortOrder: 1, Descriptions: english("PO management")},
		{CategorySlug: "supply-chain", Slug: "order-fulfillment", Names: english("Order Fulfillment"), Icon: "order-fulfillment", SortOrder: 2, Descriptions: english("Ship orders")},
	})
	if err != nil {
		t.Fatalf("ReplaceTaxonomy: %v", err)
	}
}

func newCategoriesAdminServer(t *testing.T, store Store) *Server {
	t.Helper()
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	tempDir := t.TempDir()
	path := filepath.Join(tempDir, "workflow.yaml")
	if err := os.WriteFile(path, []byte(minimalCategorizedWorkflowYAML("")), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	installPackIntoFormata(t, store, tempDir)

	now := time.Now().UTC()
	return &Server{
		authorizer:  fakeAuthorizer{},
		store:       store,
		identity:    &fakeIdentityStore{},
		tmpl:        parseTestTemplates(t),
		configDir:   tempDir,
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
}

func postAdminCategories(t *testing.T, server *Server, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/admin/categories", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()
	server.handleAdminCategories(rec, req)
	return rec
}

func postAdminSubcategories(t *testing.T, server *Server, parentSlug string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	path := "/admin/categories/" + parentSlug + "/subcategories"
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()
	server.handleAdminCategoriesPath(rec, req)
	return rec
}

func newCategoriesAdminServerWithCatalog(t *testing.T, store Store, categoryLines string) *Server {
	t.Helper()
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	tempDir := t.TempDir()
	path := filepath.Join(tempDir, "workflow.yaml")
	if err := os.WriteFile(path, []byte(minimalCategorizedWorkflowYAML(categoryLines)), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	installPackIntoFormata(t, store, tempDir)

	now := time.Now().UTC()
	return &Server{
		authorizer:  fakeAuthorizer{},
		store:       store,
		identity:    &fakeIdentityStore{},
		tmpl:        parseTestTemplates(t),
		configDir:   tempDir,
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
}

func TestHandleAdminSubcategoriesCreate(t *testing.T) {
	store := NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := newCategoriesAdminServer(t, store)

	form := url.Values{}
	form.Set("intent", "create")
	form.Set("name_en", "New Leaf")
	form.Set("icon", "weee")
	form.Set("description_en", "Leaf description")
	rec := postAdminSubcategories(t, server, "supply-chain", form)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "New Leaf") || !strings.Contains(body, testCatalogT(t, "admin_taxonomy_confirm_subcategory_created")) {
		t.Fatalf("expected create confirmation and name in body, got: %s", body)
	}
	got, err := store.GetSubCategoryBySlug(t.Context(), "supply-chain", "new-leaf")
	if err != nil {
		t.Fatalf("GetSubCategoryBySlug: %v", err)
	}
	if got.Names["en"] != "New Leaf" || got.Icon != "weee" || got.Descriptions["en"] != "Leaf description" {
		t.Fatalf("stored subcategory = %#v", got)
	}
}

func TestHandleAdminSubcategoriesUpdate(t *testing.T) {
	store := NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := newCategoriesAdminServer(t, store)

	form := url.Values{}
	form.Set("intent", "update")
	form.Set("slug", "procurement")
	form.Set("name_en", "Updated Procurement")
	form.Set("icon", "weee")
	form.Set("description_en", "Updated description")
	rec := postAdminSubcategories(t, server, "supply-chain", form)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Updated Procurement") || !strings.Contains(body, testCatalogT(t, "admin_taxonomy_confirm_subcategory_updated")) {
		t.Fatalf("expected update confirmation and name in body, got: %s", body)
	}
	got, err := store.GetSubCategoryBySlug(t.Context(), "supply-chain", "procurement")
	if err != nil {
		t.Fatalf("GetSubCategoryBySlug: %v", err)
	}
	if got.Names["en"] != "Updated Procurement" || got.Icon != "weee" || got.Descriptions["en"] != "Updated description" {
		t.Fatalf("stored subcategory = %#v", got)
	}
}

func TestHandleAdminSubcategoriesDelete(t *testing.T) {
	store := NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := newCategoriesAdminServer(t, store)

	form := url.Values{}
	form.Set("intent", "delete")
	form.Set("slug", "order-fulfillment")
	rec := postAdminSubcategories(t, server, "supply-chain", form)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), testCatalogT(t, "admin_taxonomy_confirm_subcategory_deleted")) {
		t.Fatalf("expected delete confirmation, got: %s", rec.Body.String())
	}
	if _, err := store.GetSubCategoryBySlug(t.Context(), "supply-chain", "order-fulfillment"); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatalf("expected deleted subcategory, err = %v", err)
	}
}

func TestHandleAdminSubcategoriesReorder(t *testing.T) {
	store := NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := newCategoriesAdminServer(t, store)

	form := url.Values{}
	form.Set("intent", "reorder")
	form.Set("slug", "order-fulfillment")
	form.Set("direction", "up")
	rec := postAdminSubcategories(t, server, "supply-chain", form)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), testCatalogT(t, "admin_taxonomy_confirm_subcategory_reordered")) {
		t.Fatalf("expected reorder confirmation, got: %s", rec.Body.String())
	}
	list, err := store.ListSubCategories(t.Context(), "supply-chain")
	if err != nil {
		t.Fatalf("ListSubCategories: %v", err)
	}
	if len(list) != 2 || list[0].Slug != "order-fulfillment" || list[1].Slug != "procurement" {
		t.Fatalf("order = %v, %v; want order-fulfillment then procurement", list[0].Slug, list[1].Slug)
	}
}

func TestHandleAdminSubcategoriesCreateDuplicateSlug(t *testing.T) {
	store := NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := newCategoriesAdminServer(t, store)

	form := url.Values{}
	form.Set("intent", "create")
	form.Set("name_en", "Procurement")
	form.Set("icon", "weee")
	rec := postAdminSubcategories(t, server, "supply-chain", form)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, testCatalogT(t, adminTaxonomyErrorSlugExists)) {
		t.Fatalf("expected duplicate slug error, got: %s", body)
	}
	if !strings.Contains(body, `id="categories-editor-form"`) {
		t.Fatalf("expected create form to remain open, got: %s", body)
	}
}

func TestHandleAdminSubcategoriesPostNonAdminForbidden(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	user := AccountUser{
		Email:     "member@example.com",
		RoleSlugs: []string{"org-admin"},
		OrgSlug:   "acme",
	}
	server := &Server{
		authorizer: fakeAuthorizer{},
		store:      NewMemoryStore(),
		identity: testIdentityForSessions(now, map[string]AccountUser{
			"member-session": user,
		}),
		tmpl:        testTemplates(),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	form := url.Values{}
	form.Set("intent", "create")
	form.Set("name_en", "New Leaf")
	form.Set("icon", "weee")
	req := httptest.NewRequest(http.MethodPost, "/admin/categories/supply-chain/subcategories", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "member-session"})
	rec := httptest.NewRecorder()

	server.handleAdminCategoriesPath(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func TestHandleAdminSubcategoriesDeleteBlockedWhenCatalogReferences(t *testing.T) {
	store := NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := newCategoriesAdminServerWithCatalog(t, store,
		"  categorySlug: supply-chain\n  subCategorySlug: procurement\n",
	)

	req := httptest.NewRequest(http.MethodGet, "/admin/categories", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()
	server.handleAdminCategories(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Procurement") {
		t.Fatalf("expected procurement in GET body, got: %s", rec.Body.String())
	}

	view, err := server.buildCategoriesEditorView(t.Context(), url.Values{}, "en", "", "", nil)
	if err != nil {
		t.Fatalf("buildCategoriesEditorView: %v", err)
	}
	if len(view.Categories) != 1 || len(view.Categories[0].SubCategories) < 1 {
		t.Fatalf("expected seeded taxonomy in view, got %#v", view.Categories)
	}
	procurement := view.Categories[0].SubCategories[0]
	if procurement.CanDelete {
		t.Fatal("procurement leaf should not be deletable when referenced by catalog stream")
	}
	if procurement.DeleteReason != adminTaxonomyInUseByStage {
		t.Fatalf("DeleteReason = %q, want %q", procurement.DeleteReason, testCatalogT(t, adminTaxonomyInUseByStage))
	}

	form := url.Values{}
	form.Set("intent", "delete")
	form.Set("slug", "procurement")
	delRec := postAdminSubcategories(t, server, "supply-chain", form)
	if delRec.Code != http.StatusOK {
		t.Fatalf("POST delete status = %d, want %d; body = %s", delRec.Code, http.StatusOK, delRec.Body.String())
	}
	delBody := delRec.Body.String()
	if strings.Contains(delBody, testCatalogT(t, "admin_taxonomy_confirm_subcategory_deleted")) {
		t.Fatalf("expected delete to be blocked, got success confirmation in body")
	}
	if _, err := store.GetSubCategoryBySlug(t.Context(), "supply-chain", "procurement"); err != nil {
		t.Fatalf("expected subcategory retained, get err = %v", err)
	}
}

func TestHandleAdminCategoriesCreateGroup(t *testing.T) {
	store := NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := newCategoriesAdminServer(t, store)

	form := url.Values{}
	form.Set("intent", "create")
	form.Set("name_en", "New Group")
	form.Set("icon", "weee")
	rec := postAdminCategories(t, server, form)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "New Group") || !strings.Contains(body, testCatalogT(t, "admin_taxonomy_confirm_category_created")) {
		t.Fatalf("expected create confirmation and name in body, got: %s", body)
	}
	got, err := store.GetCategoryBySlug(t.Context(), "new-group")
	if err != nil {
		t.Fatalf("GetCategoryBySlug: %v", err)
	}
	if got.Names["en"] != "New Group" || got.Icon != "weee" {
		t.Fatalf("stored category = %#v", got)
	}
}

func TestHandleAdminCategoriesUpdateGroup(t *testing.T) {
	store := NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := newCategoriesAdminServer(t, store)

	form := url.Values{}
	form.Set("intent", "update")
	form.Set("slug", "supply-chain")
	form.Set("name_en", "Updated Chain")
	form.Set("icon", "weee")
	rec := postAdminCategories(t, server, form)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Updated Chain") || !strings.Contains(body, testCatalogT(t, "admin_taxonomy_confirm_category_updated")) {
		t.Fatalf("expected update confirmation and name in body, got: %s", body)
	}
	got, err := store.GetCategoryBySlug(t.Context(), "supply-chain")
	if err != nil {
		t.Fatalf("GetCategoryBySlug: %v", err)
	}
	if got.Names["en"] != "Updated Chain" || got.Icon != "weee" {
		t.Fatalf("stored category = %#v", got)
	}
}

func TestHandleAdminCategoriesDeleteGroup(t *testing.T) {
	store := NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	if _, err := store.CreateCategory(t.Context(), Category{
		Slug: "empty-group", Names: english("Empty Group"), Icon: "weee",
	}); err != nil {
		t.Fatalf("CreateCategory: %v", err)
	}
	server := newCategoriesAdminServer(t, store)

	form := url.Values{}
	form.Set("intent", "delete")
	form.Set("slug", "empty-group")
	rec := postAdminCategories(t, server, form)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), testCatalogT(t, "admin_taxonomy_confirm_category_deleted")) {
		t.Fatalf("expected delete confirmation, got: %s", rec.Body.String())
	}
	if _, err := store.GetCategoryBySlug(t.Context(), "empty-group"); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatalf("expected deleted category, err = %v", err)
	}
}

func TestHandleAdminCategoriesReorderGroup(t *testing.T) {
	store := NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	if _, err := store.CreateCategory(t.Context(), Category{
		Slug: "second-group", Names: english("Second Group"), Icon: "weee",
	}); err != nil {
		t.Fatalf("CreateCategory: %v", err)
	}
	server := newCategoriesAdminServer(t, store)

	form := url.Values{}
	form.Set("intent", "reorder")
	form.Set("slug", "second-group")
	form.Set("direction", "up")
	rec := postAdminCategories(t, server, form)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), testCatalogT(t, "admin_taxonomy_confirm_category_reordered")) {
		t.Fatalf("expected reorder confirmation, got: %s", rec.Body.String())
	}
	list, err := store.ListCategories(t.Context())
	if err != nil {
		t.Fatalf("ListCategories: %v", err)
	}
	if len(list) != 2 || list[0].Slug != "second-group" || list[1].Slug != "supply-chain" {
		t.Fatalf("order = %v, %v; want second-group then supply-chain", list[0].Slug, list[1].Slug)
	}
}

func TestHandleAdminCategoriesCreateGroupDuplicateSlug(t *testing.T) {
	store := NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := newCategoriesAdminServer(t, store)

	form := url.Values{}
	form.Set("intent", "create")
	form.Set("name_en", "Supply Chain")
	form.Set("icon", "weee")
	rec := postAdminCategories(t, server, form)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, testCatalogT(t, adminTaxonomyErrorSlugExists)) {
		t.Fatalf("expected duplicate slug error, got: %s", body)
	}
	if !strings.Contains(body, `id="categories-editor-form"`) {
		t.Fatalf("expected create form to remain open, got: %s", body)
	}
}

func TestHandleAdminCategoriesPostNonAdminForbidden(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	user := AccountUser{
		Email:     "member@example.com",
		RoleSlugs: []string{"org-admin"},
		OrgSlug:   "acme",
	}
	server := &Server{
		authorizer: fakeAuthorizer{},
		store:      NewMemoryStore(),
		identity: testIdentityForSessions(now, map[string]AccountUser{
			"member-session": user,
		}),
		tmpl:        testTemplates(),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	form := url.Values{}
	form.Set("intent", "create")
	form.Set("name_en", "New Group")
	form.Set("icon", "weee")
	req := httptest.NewRequest(http.MethodPost, "/admin/categories", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "member-session"})
	rec := httptest.NewRecorder()

	server.handleAdminCategories(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func TestHandleAdminCategoriesCreateGroupHTMXPanelPartial(t *testing.T) {
	store := NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := newCategoriesAdminServer(t, store)

	form := url.Values{}
	form.Set("intent", "create")
	form.Set("name_en", "Panel Group")
	form.Set("icon", "weee")
	req := httptest.NewRequest(http.MethodPost, "/admin/categories", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-Target", "platform-admin-categories")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()

	server.handleAdminCategories(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `id="platform-admin-categories"`) || !strings.Contains(body, "Panel Group") {
		t.Fatalf("expected HTMX panel partial with new group, got: %s", body)
	}
	if strings.Contains(body, "<html") || strings.Contains(body, `class="topbar"`) {
		t.Fatalf("HTMX panel must not include full layout, got: %s", body)
	}
}

func TestWantsCategoriesPanelPartial(t *testing.T) {
	t.Parallel()

	full := httptest.NewRequest(http.MethodGet, "/admin/categories", nil)
	if wantsCategoriesPanelPartial(full) {
		t.Fatal("non-HTMX must be false")
	}

	console := httptest.NewRequest(http.MethodGet, "/admin/categories", nil)
	console.Header.Set("HX-Request", "true")
	console.Header.Set("HX-Target", "admin-console")
	if wantsCategoriesPanelPartial(console) {
		t.Fatal("admin-console HTMX must not request categories panel partial")
	}

	panel := httptest.NewRequest(http.MethodGet, "/admin/categories", nil)
	panel.Header.Set("HX-Request", "true")
	panel.Header.Set("HX-Target", "platform-admin-categories")
	if !wantsCategoriesPanelPartial(panel) {
		t.Fatal("categories panel HTMX must request panel partial")
	}
}

func TestHandleAdminCategoriesNonAdminForbidden(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	user := AccountUser{
		Email:     "member@example.com",
		RoleSlugs: []string{"org-admin"},
		OrgSlug:   "acme",
	}
	server := &Server{
		authorizer: fakeAuthorizer{},
		store:      NewMemoryStore(),
		identity: testIdentityForSessions(now, map[string]AccountUser{
			"member-session": user,
		}),
		tmpl:        testTemplates(),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/categories", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "member-session"})
	rec := httptest.NewRecorder()

	server.handleAdminCategories(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func TestHandleAdminCategoriesStoreError(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	server := &Server{
		authorizer: fakeAuthorizer{},
		store: &failingListCategoriesStore{
			MemoryStore: NewMemoryStore(),
			err:         errors.New("list categories failed"),
		},
		identity:    &fakeIdentityStore{},
		tmpl:        testTemplates(),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, "/admin/categories", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()

	server.handleAdminCategories(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestHandleAdminCategoriesRendersEditorPanel(t *testing.T) {
	store := NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := newCategoriesAdminServer(t, store)

	req := httptest.NewRequest(http.MethodGet, "/admin/categories", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()

	server.handleAdminCategories(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	cat := loadTestCatalogs(t)[defaultLocale]
	for _, want := range []string{
		`id="platform-admin-categories"`,
		testCatalogT(t, "platform_admin_categories_lead"),
		cat.T("platform_admin_taxonomy_meta", "groups", 1, "leaves", 2),
		"Supply Chain",
		"/static/taxonomy/batch-traceability.svg",
		"Procurement",
		"/static/taxonomy/procurement-workflow.svg",
		"Order Fulfillment",
		"/static/taxonomy/order-fulfillment.svg",
		"PO management",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected body to contain %q, got: %s", want, body)
		}
	}
}

func TestHandleAdminCategoriesNewGroupForm(t *testing.T) {
	store := NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := newCategoriesAdminServer(t, store)

	req := httptest.NewRequest(http.MethodGet, "/admin/categories?new=group", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()

	server.handleAdminCategories(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`name="intent"`,
		`value="create"`,
		`id="categories-editor-form"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected body to contain %q, got: %s", want, body)
		}
	}
	if strings.Contains(body, `name="description_`) || strings.Contains(body, "categories-editor-description") {
		t.Fatalf("group create form must not include description field, got: %s", body)
	}
}

func TestHandleAdminCategoriesHTMXPanelPartial(t *testing.T) {
	store := NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := newCategoriesAdminServer(t, store)

	req := httptest.NewRequest(http.MethodGet, "/admin/categories", nil)
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-Target", "platform-admin-categories")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()

	server.handleAdminCategories(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `id="platform-admin-categories"`) {
		t.Fatalf("expected categories panel partial, got: %s", body)
	}
	if strings.Contains(body, `id="admin-console"`) || strings.Contains(body, "<html") || strings.Contains(body, `class="topbar"`) {
		t.Fatalf("panel HTMX must not include layout or console chrome, got: %s", body)
	}
}

func TestTaxonomyMutationErrorHelpers(t *testing.T) {
	t.Parallel()
	groupCases := []struct {
		err  error
		want string
	}{
		{nil, ""},
		{ErrTaxonomySlugExists, adminTaxonomyErrorSlugExists},
		{ErrInvalidTaxonomyIcon, adminTaxonomyErrorInvalidIcon},
		{ErrCategoryHasSubCategories, adminTaxonomyErrorCategoryHasChildren},
		{ErrTaxonomyReorderBoundary, adminTaxonomyErrorReorderBoundary},
		{mongo.ErrNoDocuments, adminTaxonomyErrorCategoryNotFound},
		{errors.New("boom"), adminTaxonomyErrorSaveFailed},
	}
	for _, tc := range groupCases {
		if got := taxonomyGroupMutationErrorKey(tc.err); got != tc.want {
			t.Fatalf("group(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
	leafCases := []struct {
		err  error
		want string
	}{
		{nil, ""},
		{ErrTaxonomySlugExists, adminTaxonomyErrorSlugExists},
		{ErrInvalidTaxonomyIcon, adminTaxonomyErrorInvalidIcon},
		{subCategoryInUseError{use: streams.Use{Stage: true}}, adminTaxonomyInUseByStage},
		{subCategoryInUseError{use: streams.Use{Record: true}}, adminTaxonomyInUseByStream},
		{subCategoryInUseError{use: streams.Use{Stage: true, Record: true}}, adminTaxonomyInUseByBoth},
		{fmt.Errorf("%w: down", errSubCategoryUseUnknown), adminTaxonomyUseUnknown},
		{ErrTaxonomyReorderBoundary, adminTaxonomyErrorReorderBoundary},
		{mongo.ErrNoDocuments, adminTaxonomyErrorSubcategoryNotFound},
		{errors.New("leaf boom"), adminTaxonomyErrorSaveFailed},
	}
	for _, tc := range leafCases {
		if got := taxonomyLeafMutationErrorKey(tc.err); got != tc.want {
			t.Fatalf("leaf(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
}

func TestHandleAdminCategoriesGuardsAndUnknownIntent(t *testing.T) {
	store := NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	server := newCategoriesAdminServer(t, store)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/admin/categories", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	server.handleAdminCategories(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("DELETE status = %d", rec.Code)
	}

	rec = postAdminCategories(t, server, url.Values{"intent": {"nope"}})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "unknown intent") {
		t.Fatalf("unknown intent: %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/admin/categories/extra", strings.NewReader("intent=create"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	server.handleAdminCategories(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("POST /admin/categories/extra status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/admin/categories/supply-chain/nope", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	server.handleAdminCategoriesPath(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("bad path status = %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/admin/categories/supply-chain/subcategories", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	server.handleAdminCategoriesPath(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET subcategories status = %d", rec.Code)
	}

	rec = postAdminSubcategories(t, server, "supply-chain", url.Values{"intent": {"nope"}})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "unknown intent") {
		t.Fatalf("unknown leaf intent: %d %s", rec.Code, rec.Body.String())
	}
}

type failingTaxonomyMutationsStore struct {
	*MemoryStore
	updateCategoryErr     error
	deleteCategoryErr     error
	reorderCategoryErr    error
	updateSubCategoryErr  error
	reorderSubCategoryErr error
}

func (s *failingTaxonomyMutationsStore) UpdateCategory(ctx context.Context, slug string, names localized.Text, icon string) (Category, error) {
	if s.updateCategoryErr != nil {
		return Category{}, s.updateCategoryErr
	}
	return s.MemoryStore.UpdateCategory(ctx, slug, names, icon)
}

func (s *failingTaxonomyMutationsStore) DeleteCategory(ctx context.Context, slug string) error {
	if s.deleteCategoryErr != nil {
		return s.deleteCategoryErr
	}
	return s.MemoryStore.DeleteCategory(ctx, slug)
}

func (s *failingTaxonomyMutationsStore) ReorderCategory(ctx context.Context, slug, direction string) error {
	if s.reorderCategoryErr != nil {
		return s.reorderCategoryErr
	}
	return s.MemoryStore.ReorderCategory(ctx, slug, direction)
}

func (s *failingTaxonomyMutationsStore) UpdateSubCategory(ctx context.Context, categorySlug, slug string, names localized.Text, icon string, descriptions localized.Text) (SubCategory, error) {
	if s.updateSubCategoryErr != nil {
		return SubCategory{}, s.updateSubCategoryErr
	}
	return s.MemoryStore.UpdateSubCategory(ctx, categorySlug, slug, names, icon, descriptions)
}

func (s *failingTaxonomyMutationsStore) ReorderSubCategory(ctx context.Context, categorySlug, slug, direction string) error {
	if s.reorderSubCategoryErr != nil {
		return s.reorderSubCategoryErr
	}
	return s.MemoryStore.ReorderSubCategory(ctx, categorySlug, slug, direction)
}

func TestHandleAdminCategoriesMutationErrorRenders(t *testing.T) {
	base := NewMemoryStore()
	seedPlatformAdminTaxonomy(t, base)
	store := &failingTaxonomyMutationsStore{
		MemoryStore:           base,
		updateCategoryErr:     ErrInvalidTaxonomyIcon,
		deleteCategoryErr:     ErrCategoryHasSubCategories,
		reorderCategoryErr:    ErrTaxonomyReorderBoundary,
		updateSubCategoryErr:  subCategoryInUseError{use: streams.Use{Stage: true}},
		reorderSubCategoryErr: mongo.ErrNoDocuments,
	}
	server := newCategoriesAdminServer(t, store)

	rec := postAdminCategories(t, server, url.Values{
		"intent": {"update"}, "slug": {"supply-chain"}, "name_en": {"X"}, "icon": {"batch-traceability"},
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), testCatalogT(t, adminTaxonomyErrorInvalidIcon)) {
		t.Fatalf("update err render: %d %s", rec.Code, rec.Body.String())
	}

	rec = postAdminCategories(t, server, url.Values{"intent": {"delete"}, "slug": {"supply-chain"}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), testCatalogT(t, adminTaxonomyErrorCategoryHasChildren)) {
		t.Fatalf("delete err render: %d %s", rec.Code, rec.Body.String())
	}

	rec = postAdminCategories(t, server, url.Values{"intent": {"reorder"}, "slug": {"supply-chain"}, "direction": {"up"}})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), testCatalogT(t, adminTaxonomyErrorReorderBoundary)) {
		t.Fatalf("reorder err render: %d %s", rec.Code, rec.Body.String())
	}

	rec = postAdminSubcategories(t, server, "supply-chain", url.Values{
		"intent": {"update"}, "slug": {"procurement"}, "name_en": {"X"}, "icon": {"procurement-workflow"},
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), testCatalogT(t, adminTaxonomyInUseByStage)) {
		t.Fatalf("leaf update err render: %d %s", rec.Code, rec.Body.String())
	}

	rec = postAdminSubcategories(t, server, "supply-chain", url.Values{
		"intent": {"reorder"}, "slug": {"procurement"}, "direction": {"up"},
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), testCatalogT(t, adminTaxonomyErrorSubcategoryNotFound)) {
		t.Fatalf("leaf reorder err render: %d %s", rec.Code, rec.Body.String())
	}
}
