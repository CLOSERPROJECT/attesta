package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

func TestRemovedRoutesAnswerNotFound(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore()
	saved, err := store.SaveFormataBuilderStream(t.Context(), FormataBuilderStream{Stream: workflowStreamYAML("Demo"), UpdatedAt: now})
	if err != nil {
		t.Fatalf("save stream: %v", err)
	}
	user := func(email, orgSlug string, platformAdmin bool, roles ...string) AccountUser {
		return AccountUser{
			ID: primitive.NewObjectID(), Email: email, OrgSlug: orgSlug, RoleSlugs: roles,
			IsPlatformAdmin: platformAdmin, Status: "active", CreatedAt: now,
		}
	}
	sessions := map[string]AccountUser{
		"platform-admin": user("pa@attesta.test", "", true),
		"org-admin":      user("admin@org1.test", "org1", false, "org-admin"),
		"member":         user("member@org1.test", "org1", false, "dep1"),
		"unaffiliated":   user("new@attesta.test", "", false),
	}
	server := &Server{
		authorizer:    fakeAuthorizer{},
		orgAuthorizer: org.AllowAllAuthorizer{},
		store:         store,
		identity:      testIdentityForSessions(now, sessions),
		tmpl:          parseTestTemplates(t),
		enforceAuth:   true,
		now:           func() time.Time { return now },
	}
	mux := server.newMux()
	serve := func(session, method, path string) int {
		req := httptest.NewRequest(method, path, nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: session})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code
	}

	stream := "/my/streams/" + saved.ID.Hex()
	// The stream the removed addresses name must resolve, or their 404 proves nothing.
	if code := serve("member", http.MethodGet, stream+"/"); code != http.StatusOK {
		t.Fatalf("GET %s/ = %d, want 200", stream, code)
	}
	instance := stream + "/instance/" + primitive.NewObjectID().Hex()

	removed := []string{
		instance + "/substep/1.1/override",
		stream + "/delete",
		"/my/organization/formata-builder",
		"/my/organization/formata-builder/",
		"/my/organization/formata-builder?new=true",
		"/my/organization/formata-builder/stream/" + saved.ID.Hex(),
		"/formata-arch",
		"/formata-arch/",
		"/formata-arch/assets/index.js",
		"/api/catalog",
	}
	for session := range sessions {
		for _, path := range removed {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				if code := serve(session, method, path); code != http.StatusNotFound {
					t.Errorf("%s: %s %s = %d, want 404", session, method, path, code)
				}
			}
		}
	}
}
