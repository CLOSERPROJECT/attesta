package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// newNoFormataServer is a platform with Org stages and no Formata streams.
func newNoFormataServer(t *testing.T) *Server {
	t.Helper()
	server := newAdminOrgStreamServerAligned(t)
	identity := testIdentityForSessions(server.now(), nil)
	identity.listOrganizationsFunc = func(context.Context) ([]IdentityOrg, error) {
		return []IdentityOrg{{Slug: "feragame", Name: "Feragame"}}, nil
	}
	server.identity = identity
	if _, err := server.store.CreateCategory(t.Context(), Category{Name: "Energy", Slug: "energy", Icon: "batch-traceability"}); err != nil {
		t.Fatal(err)
	}
	if _, err := server.store.CreateSubCategory(t.Context(), SubCategory{Name: "Solar", Slug: "solar", Icon: "procurement-workflow", CategorySlug: "energy"}); err != nil {
		t.Fatal(err)
	}
	return server
}

func getAsPlatformAdmin(handler http.HandlerFunc, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	rec := httptest.NewRecorder()
	handler(rec, req)
	return rec
}

func TestAdminStreamsListsOrgStagesWithoutFormataStreams(t *testing.T) {
	server := newNoFormataServer(t)

	rec := getAsPlatformAdmin(server.handleAdminStreams, "/admin/streams")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if want := `href="` + adminOrgStreamPath("feragame", "pv-recovery") + `"`; !strings.Contains(rec.Body.String(), want) {
		t.Fatalf("catalog must list the Org stage %s, got:\n%s", want, rec.Body.String())
	}
}

func TestCategoriesWorkWithoutFormataStreams(t *testing.T) {
	server := newNoFormataServer(t)

	rec := getAsPlatformAdmin(server.handleAdminCategories, "/admin/categories")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Solar") {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if err := server.DeleteSubCategory(t.Context(), "energy", "solar"); err != nil {
		t.Fatalf("DeleteSubCategory: %v", err)
	}
}

type unlistableFormataStore struct{ Store }

func (unlistableFormataStore) ListFormataBuilderStreams(context.Context) ([]FormataBuilderStream, error) {
	return nil, errors.New("formata store down")
}

func TestFormataLoadFailureStillSurfaces(t *testing.T) {
	server := newNoFormataServer(t)
	server.store = unlistableFormataStore{Store: server.store}

	for target, handler := range map[string]http.HandlerFunc{
		"/admin/streams":    server.handleAdminStreams,
		"/admin/categories": server.handleAdminCategories,
	} {
		if rec := getAsPlatformAdmin(handler, target); rec.Code != http.StatusInternalServerError {
			t.Fatalf("%s status = %d, want 500", target, rec.Code)
		}
	}
	if err := server.DeleteSubCategory(t.Context(), "energy", "solar"); err == nil {
		t.Fatal("delete must be refused while streams cannot be listed")
	}
}
