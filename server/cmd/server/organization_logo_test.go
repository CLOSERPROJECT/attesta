package main

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestHandleOrgAdminUsersUpdateOrgWithIdentityLogo(t *testing.T) {
	now := time.Now().UTC()
	currentUser := identity.User{
		ID:         "user-1",
		Email:      "owner@example.com",
		OrgSlug:    "acme",
		OrgName:    "Acme Org",
		IsOrgAdmin: true,
		Status:     "active",
	}
	org := identity.Org{
		ID:         "team-1",
		Slug:       "acme",
		Name:       "Acme Org",
		LogoFileID: "logo-old",
		Roles:      []identity.Role{{Slug: "qa-reviewer", Name: "QA Reviewer"}},
	}
	var uploaded identity.File
	var updateSessionSecret string
	var updateCurrentSlug string
	var updateName string
	var updateLogoFileID string
	var updateRoles []identity.Role
	var deletedLogoFileID string

	server := &Server{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		identity: &identitytest.Store{
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				return identitytest.Session(sessionSecret, "user-1", now.Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return currentUser, nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				if strings.EqualFold(strings.TrimSpace(slug), "updated-name-org") && org.Slug == "updated-name-org" {
					current := org
					return &current, nil
				}
				if strings.EqualFold(strings.TrimSpace(slug), "acme") {
					current := org
					return &current, nil
				}
				return nil, identity.ErrNotFound
			},
			UploadOrganizationLogoFunc: func(ctx context.Context, orgSlug string, file identity.File) (identity.File, error) {
				uploaded = file
				return identity.File{ID: "logo-new", Filename: file.Filename, ContentType: file.ContentType}, nil
			},
			UpdateOrganizationFunc: func(ctx context.Context, sessionSecret, currentSlug, name, logoFileID string, roles []identity.Role) (identity.Org, error) {
				updateSessionSecret = sessionSecret
				updateCurrentSlug = currentSlug
				updateName = name
				updateLogoFileID = logoFileID
				updateRoles = append([]identity.Role(nil), roles...)
				org = identity.Org{
					ID:         "team-1",
					Slug:       "updated-name-org",
					Name:       "Updated Name Org",
					LogoFileID: logoFileID,
					Roles:      append([]identity.Role(nil), roles...),
				}
				currentUser.OrgSlug = org.Slug
				currentUser.OrgName = org.Name
				return org, nil
			},
			DeleteOrganizationLogoFunc: func(ctx context.Context, fileID string) error {
				deletedLogoFileID = fileID
				return nil
			},
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	body := &strings.Builder{}
	writer := multipart.NewWriter(body)
	if err := writer.WriteField("intent", "update_org"); err != nil {
		t.Fatalf("WriteField intent error: %v", err)
	}
	if err := writer.WriteField("name", "Updated Name Org"); err != nil {
		t.Fatalf("WriteField name error: %v", err)
	}
	part, err := writer.CreateFormFile("logo", "logo.png")
	if err != nil {
		t.Fatalf("CreateFormFile error: %v", err)
	}
	if _, err := io.WriteString(part, "PNG"); err != nil {
		t.Fatalf("WriteString logo error: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("writer.Close error: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader(body.String()))
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if updateSessionSecret != "session-1" || updateCurrentSlug != "acme" || updateName != "Updated Name Org" || updateLogoFileID != "logo-new" {
		t.Fatalf("update args = %q %q %q %q", updateSessionSecret, updateCurrentSlug, updateName, updateLogoFileID)
	}
	if uploaded.Filename != "logo.png" {
		t.Fatalf("uploaded file = %#v", uploaded)
	}
	if len(updateRoles) != 1 || updateRoles[0].Slug != "qa-reviewer" {
		t.Fatalf("update roles = %#v", updateRoles)
	}
	if deletedLogoFileID != "logo-old" {
		t.Fatalf("deleted logo = %q, want logo-old", deletedLogoFileID)
	}
	if rec.Header().Get("Location") != "/my/organization/profile" {
		t.Fatalf("location = %q, want /my/organization/profile", rec.Header().Get("Location"))
	}
}

func TestHandleOrgAdminLogoWithIdentity(t *testing.T) {
	now := time.Now().UTC()
	server := &Server{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		identity: &identitytest.Store{
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				return identitytest.Session(sessionSecret, "user-1", now.Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{
					ID:         "user-1",
					Email:      "owner@example.com",
					OrgSlug:    "acme",
					OrgName:    "Acme Org",
					IsOrgAdmin: true,
					Status:     "active",
				}, nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org", LogoFileID: "logo-1"}
				return &org, nil
			},
			GetOrganizationLogoFunc: func(ctx context.Context, fileID string) (identity.File, error) {
				return identity.File{
					ID:          fileID,
					Filename:    "logo.svg",
					ContentType: "image/svg+xml",
					Data:        []byte("<svg/>"),
				}, nil
			},
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodGet, "/my/organization/logo/logo-1", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if rec.Header().Get("Content-Type") != "image/svg+xml" {
		t.Fatalf("content type = %q", rec.Header().Get("Content-Type"))
	}
	if body := rec.Body.String(); body != "<svg/>" {
		t.Fatalf("body = %q", body)
	}
}

func TestHandleOrgAdminLogoIdentityBranches(t *testing.T) {
	now := time.Now().UTC()
	baseServer := func(idp *identitytest.Store) *Server {
		if idp.GetSessionFunc == nil {
			idp.GetSessionFunc = func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				return identitytest.Session(sessionSecret, "user-1", now.Add(time.Hour)), nil
			}
		}
		if idp.GetCurrentUserFunc == nil {
			idp.GetCurrentUserFunc = func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{ID: "user-1", Email: "owner@example.com", OrgSlug: "acme", IsOrgAdmin: true, Status: "active"}, nil
			}
		}
		if idp.ListOrganizationUsersFunc == nil {
			idp.ListOrganizationUsersFunc = func(ctx context.Context, orgSlug string) ([]identity.User, error) { return nil, nil }
		}
		return &Server{
			authorizer: accesstest.Cerbos{},
			store:      taxonomy.NewMemoryStore(),
			identity:   idp,
			site:       pagetest.SiteOf(testTemplates()),
			now:        func() time.Time { return now },
		}
	}

	t.Run("method not allowed", func(t *testing.T) {
		server := baseServer(&identitytest.Store{})
		req := httptest.NewRequest(http.MethodPost, "/my/organization/logo/logo-1", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
	})

	t.Run("logo not found paths", func(t *testing.T) {
		tests := []struct {
			name     string
			path     string
			identity *identitytest.Store
		}{
			{
				name: "org missing",
				path: "/my/organization/logo/logo-1",
				identity: &identitytest.Store{
					GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) { return nil, identity.ErrNotFound },
				},
			},
			{
				name: "id mismatch",
				path: "/my/organization/logo/logo-1",
				identity: &identitytest.Store{
					GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
						org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org", LogoFileID: "other-logo"}
						return &org, nil
					},
				},
			},
			{
				name: "load error",
				path: "/my/organization/logo/logo-1",
				identity: &identitytest.Store{
					GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
						org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org", LogoFileID: "logo-1"}
						return &org, nil
					},
					GetOrganizationLogoFunc: func(ctx context.Context, fileID string) (identity.File, error) {
						return identity.File{}, identity.ErrNotFound
					},
				},
			},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				server := baseServer(tc.identity)
				req := httptest.NewRequest(http.MethodGet, tc.path, nil)
				req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
				rec := httptest.NewRecorder()
				testMux(server).ServeHTTP(rec, req)
				if rec.Code != http.StatusNotFound {
					t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
				}
			})
		}
	})

	t.Run("blank content type falls back", func(t *testing.T) {
		server := baseServer(&identitytest.Store{
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org", LogoFileID: "logo-1"}
				return &org, nil
			},
			GetOrganizationLogoFunc: func(ctx context.Context, fileID string) (identity.File, error) {
				return identity.File{ID: fileID, Filename: "logo.bin", Data: []byte("BIN")}, nil
			},
		})
		req := httptest.NewRequest(http.MethodGet, "/my/organization/logo/logo-1", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if rec.Header().Get("Content-Type") != "application/octet-stream" {
			t.Fatalf("content type = %q", rec.Header().Get("Content-Type"))
		}
	})
}

func TestHandleOrgAdminUsersIdentityMultipartLogoValidation(t *testing.T) {
	now := time.Now().UTC()
	server := &Server{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		identity: &identitytest.Store{
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				return identitytest.Session(sessionSecret, "user-1", now.Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{
					ID:         "user-1",
					Email:      "owner@example.com",
					OrgSlug:    "acme",
					IsOrgAdmin: true,
					Status:     "active",
				}, nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org"}
				return &org, nil
			},
			ListOrganizationUsersFunc:       func(ctx context.Context, orgSlug string) ([]identity.User, error) { return nil, nil },
			ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) { return nil, nil },
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	buildRequest := func(t *testing.T, files [][]byte, names []string) *http.Request {
		t.Helper()
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		if err := writer.WriteField("intent", "update_org"); err != nil {
			t.Fatalf("WriteField intent error: %v", err)
		}
		if err := writer.WriteField("name", "Acme Org"); err != nil {
			t.Fatalf("WriteField name error: %v", err)
		}
		for idx := range files {
			part, err := writer.CreateFormFile("logo", names[idx])
			if err != nil {
				t.Fatalf("CreateFormFile error: %v", err)
			}
			if _, err := part.Write(files[idx]); err != nil {
				t.Fatalf("part.Write error: %v", err)
			}
		}
		if err := writer.Close(); err != nil {
			t.Fatalf("writer.Close error: %v", err)
		}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		return req
	}

	t.Run("logo too large", func(t *testing.T) {
		t.Setenv("ORG_LOGO_MAX_BYTES", "64")
		req := buildRequest(t, [][]byte{[]byte(strings.Repeat("a", 4096))}, []string{"logo.png"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), oaErrorLogoTooLarge) {
			t.Fatalf("response = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("multiple logo files", func(t *testing.T) {
		req := buildRequest(
			t,
			[][]byte{
				{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'},
				{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'},
			},
			[]string{"logo-one.png", "logo-two.png"},
		)
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), adminErrorLogoUploadSingle) {
			t.Fatalf("response = %d %q", rec.Code, rec.Body.String())
		}
	})

	t.Run("invalid multipart form", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader("--broken"))
		req.Header.Set("Content-Type", "multipart/form-data; boundary=missing")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-1"})
		rec := httptest.NewRecorder()
		testMux(server).ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
	})
}

func TestOrganizationLogoAdditionalBranches(t *testing.T) {
	server := &Server{
		authorizer: accesstest.Cerbos{}}

	t.Run("no multipart form", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", nil)
		upload, errMsg := server.readOrganizationLogoUpload(req)
		if upload != nil || errMsg != "" {
			t.Fatalf("upload=%#v errMsg=%q", upload, errMsg)
		}
	})

	t.Run("multiple files rejected", func(t *testing.T) {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		for _, name := range []string{"logo-a.png", "logo-b.png"} {
			part, err := writer.CreateFormFile("logo", name)
			if err != nil {
				t.Fatalf("CreateFormFile error: %v", err)
			}
			if _, err := part.Write([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}); err != nil {
				t.Fatalf("part.Write error: %v", err)
			}
		}
		if err := writer.Close(); err != nil {
			t.Fatalf("writer.Close error: %v", err)
		}
		req := httptest.NewRequest(http.MethodPost, "/my/organization/users", &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		if err := req.ParseMultipartForm(int64(body.Len())); err != nil {
			t.Fatalf("ParseMultipartForm error: %v", err)
		}

		upload, errMsg := server.readOrganizationLogoUpload(req)
		if upload != nil || errMsg != adminErrorLogoUploadSingle {
			t.Fatalf("upload=%#v errMsg=%q", upload, errMsg)
		}
	})
}
