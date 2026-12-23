package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestHandleAdminOrgsCreateOrganizationWithPlatformAdmin(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	var createName string
	var createSessionSecret string
	var loginEmail string
	var deletedSecret string

	server := &Server{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		identity: &identitytest.Store{
			CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
				loginEmail = email
				return identitytest.Session("platform-session", "user-1", now.Add(time.Hour)), nil
			},
			CreateOrganizationFunc: func(ctx context.Context, sessionSecret, name string) (identity.Org, error) {
				createSessionSecret = sessionSecret
				createName = name
				return identity.Org{ID: "team-1", Slug: "fresh-org", Name: "Fresh Org"}, nil
			},
			DeleteSessionFunc: func(ctx context.Context, sessionSecret string) error {
				deletedSecret = sessionSecret
				return nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				return nil, identity.ErrNotFound
			},
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader("name=Fresh+Org"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if location := rec.Header().Get("Location"); !strings.Contains(location, "/admin/organizations") || !strings.Contains(location, "confirmation=pa_confirmation_organization_created") {
		t.Fatalf("location = %q", location)
	}
	if createName != "Fresh Org" {
		t.Fatalf("createName = %q, want Fresh Org", createName)
	}
	if createSessionSecret != "platform-session" || loginEmail != "admin@example.com" || deletedSecret != "platform-session" {
		t.Fatalf("session wiring create=%q login=%q deleted=%q", createSessionSecret, loginEmail, deletedSecret)
	}
}

func TestHandleAdminOrgsCreateOrganizationRefusesAnOversizedLogo(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	t.Setenv("ORG_LOGO_MAX_BYTES", "64")
	server := &Server{
		authorizer: accesstest.Cerbos{},
		identity: &identitytest.Store{
			CreateOrganizationFunc: func(context.Context, string, string) (identity.Org, error) {
				t.Error("an Organization was created")
				return identity.Org{}, nil
			},
		},
		site: testSite(t),
		now:  time.Now,
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("intent", "create_org"); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("name", "Fresh Org"); err != nil {
		t.Fatal(err)
	}
	part, err := writer.CreateFormFile("logo", "logo.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(strings.Repeat("a", 4096))); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/admin/organizations", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if want := testCatalogInHTML(t, paErrorLogoTooLarge); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), want) {
		t.Fatalf("response = %d, want %q in:\n%s", rec.Code, want, rec.Body.String())
	}
}

func TestHandleAdminOrgsCreateOrganizationWithOptionalOrgAdminInvite(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	var createdOrg identity.Org
	var inviteEmail string
	var inviteSessionSecret string

	server := &Server{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		identity: &identitytest.Store{
			CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
				return identitytest.Session("platform-session", "user-1", now.Add(time.Hour)), nil
			},
			CreateOrganizationFunc: func(ctx context.Context, sessionSecret, name string) (identity.Org, error) {
				createdOrg = identity.Org{ID: "team-1", Slug: "fresh-org", Name: name}
				return createdOrg, nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				return nil, identity.ErrNotFound
			},
			ListOrganizationsFunc: func(ctx context.Context) ([]identity.Org, error) {
				if createdOrg.Slug == "" {
					return nil, nil
				}
				return []identity.Org{createdOrg}, nil
			},
			ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
				return []identity.Membership{{ID: "membership-admin", UserID: "user-1", Email: "admin@example.com", Confirmed: true, IsOrgAdmin: true}}, nil
			},
			GetUserByEmailFunc: func(ctx context.Context, email string) (identity.User, error) {
				return identity.User{}, identity.ErrNotFound
			},
			InviteOrganizationUserFunc: func(ctx context.Context, sessionSecret, orgSlug, email, redirectURL string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
				inviteEmail = email
				inviteSessionSecret = sessionSecret
				return identity.Membership{ID: "membership-2", Email: email, IsOrgAdmin: true}, nil
			},
			DeleteSessionFunc: func(ctx context.Context, sessionSecret string) error { return nil },
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	req := httptest.NewRequest(http.MethodPost, "http://attesta.local/admin/organizations", strings.NewReader("name=Fresh+Org&invite_email=owner%40example.com"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if inviteEmail != "owner@example.com" || inviteSessionSecret != "platform-session" {
		t.Fatalf("inviteEmail=%q inviteSessionSecret=%q", inviteEmail, inviteSessionSecret)
	}
	if location := rec.Header().Get("Location"); !strings.Contains(location, "/admin/organizations") || !strings.Contains(location, "confirmation=pa_confirmation_organization_created_named") {
		t.Fatalf("location = %q", location)
	}
}

func TestHandleAdminOrgsPlatformAdminHTMXGetAndLogo(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	server := &Server{
		authorizer: accesstest.Cerbos{},
		identity: &identitytest.Store{
			ListOrganizationsFunc: func(ctx context.Context) ([]identity.Org, error) {
				return []identity.Org{{ID: "team-1", Slug: "acme", Name: "Acme Org"}}, nil
			},
			GetOrganizationLogoFunc: func(ctx context.Context, fileID string) (identity.File, error) {
				if fileID != "logo-1" {
					return identity.File{}, identity.ErrNotFound
				}
				return identity.File{ID: "logo-1", Filename: "logo.png", ContentType: "image/png", Data: []byte("PNG")}, nil
			},
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	t.Run("htmx get renders partial", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin/organizations?q=acme", nil)
		req.Header.Set("HX-Request", "true")
		req.Header.Set("HX-Target", "platform-admin-results")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "PLATFORM_ADMIN_RESULTS ORGS 1") {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "NAV ") {
			t.Fatalf("expected partial response, got %q", rec.Body.String())
		}
	})

	t.Run("logo handler streams file", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin/organizations/logo/logo-1", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if rec.Header().Get("Content-Type") != "image/png" {
			t.Fatalf("content-type = %q", rec.Header().Get("Content-Type"))
		}
		if rec.Body.String() != "PNG" {
			t.Fatalf("body = %q", rec.Body.String())
		}
	})
}

func TestHandleAdminOrgsUpdateAndDeleteOrganizationWithPlatformAdmin(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	t.Run("update organization", func(t *testing.T) {
		var updatedCurrentSlug string
		var updatedName string
		server := &Server{
			authorizer: accesstest.Cerbos{},
			store:      taxonomy.NewMemoryStore(),
			identity: &identitytest.Store{
				ListOrganizationsFunc: func(ctx context.Context) ([]identity.Org, error) {
					return []identity.Org{{ID: "team-1", Slug: "acme", Name: "Acme Org"}}, nil
				},
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					switch strings.TrimSpace(slug) {
					case "acme":
						org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org", Roles: []identity.Role{{Slug: "reviewer", Name: "Reviewer"}}}
						return &org, nil
					case "acme-updated":
						return nil, identity.ErrNotFound
					default:
						return nil, identity.ErrNotFound
					}
				},
				UpdateOrganizationAsAdminFunc: func(ctx context.Context, currentSlug, name, logoFileID string, roles []identity.Role) (identity.Org, error) {
					updatedCurrentSlug = currentSlug
					updatedName = name
					return identity.Org{ID: "team-1", Slug: "acme-updated", Name: name, Roles: roles}, nil
				},
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}

		form := url.Values{}
		form.Set("intent", "set_org")
		form.Set("org_slug", "acme")
		form.Set("name", "Acme Updated")
		req := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if updatedCurrentSlug != "acme" || updatedName != "Acme Updated" {
			t.Fatalf("updated = %q %q", updatedCurrentSlug, updatedName)
		}
		if !strings.Contains(rec.Body.String(), paConfirmationOrganizationUpdated) {
			t.Fatalf("body = %q", rec.Body.String())
		}
	})

	t.Run("delete organization", func(t *testing.T) {
		var deletedOrgSlug string
		var deletedLogoID string
		server := &Server{
			authorizer: accesstest.Cerbos{},
			store:      taxonomy.NewMemoryStore(),
			identity: &identitytest.Store{
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					org := identity.Org{ID: "team-1", Slug: "acme", Name: "Acme Org", LogoFileID: "logo-1"}
					return &org, nil
				},
				ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
					return nil, nil
				},
				DeleteOrganizationAsAdminFunc: func(ctx context.Context, orgSlug string) error {
					deletedOrgSlug = orgSlug
					return nil
				},
				DeleteOrganizationLogoFunc: func(ctx context.Context, fileID string) error {
					deletedLogoID = fileID
					return nil
				},
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}

		form := url.Values{}
		form.Set("intent", "delete_org")
		form.Set("org_slug", "acme")
		req := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if deletedOrgSlug != "acme" || deletedLogoID != "logo-1" {
			t.Fatalf("deleted org/logo = %q %q", deletedOrgSlug, deletedLogoID)
		}
		if !strings.Contains(rec.Body.String(), paConfirmationOrganizationDeleted) {
			t.Fatalf("body = %q", rec.Body.String())
		}
	})
}

func TestHandleAdminOrgsGetAndValidationErrors(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()

	t.Run("get renders organizations", func(t *testing.T) {
		server := &Server{
			authorizer: accesstest.Cerbos{},
			identity: &identitytest.Store{
				ListOrganizationsFunc: func(ctx context.Context) ([]identity.Org, error) {
					return []identity.Org{{ID: "team-1", Slug: "acme", Name: "Acme Org"}}, nil
				},
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodGet, "/admin/organizations", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if !strings.Contains(rec.Body.String(), "PLATFORM_ADMIN organizations 1") {
			t.Fatalf("body = %q", rec.Body.String())
		}
	})

	t.Run("identity unavailable", func(t *testing.T) {
		server := &Server{
			authorizer: accesstest.Cerbos{}, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodGet, "/admin/organizations", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
		}
	})

	t.Run("invalid subpath", func(t *testing.T) {
		server := &Server{
			authorizer: accesstest.Cerbos{}, identity: &identitytest.Store{}, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodGet, "/admin/organizations/unknown", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})

	t.Run("missing organization name", func(t *testing.T) {
		server := &Server{
			authorizer: accesstest.Cerbos{}, identity: &identitytest.Store{}, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader(""))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), paErrorOrgNameRequired) {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("duplicate organization slug", func(t *testing.T) {
		server := &Server{
			authorizer: accesstest.Cerbos{},
			identity: &identitytest.Store{
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					org := identity.Org{ID: "team-1", Slug: "fresh-org", Name: "Fresh Org"}
					return &org, nil
				},
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader("name=Fresh+Org"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), paErrorOrgSlugExists) {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("method not allowed", func(t *testing.T) {
		server := &Server{
			authorizer: accesstest.Cerbos{}, identity: &identitytest.Store{}, site: pagetest.SiteOf(testTemplates()), now: func() time.Time { return now }}
		req := httptest.NewRequest(http.MethodPut, "/admin/organizations", nil)
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
	})

	t.Run("platform admin appwrite login fails on create org", func(t *testing.T) {
		server := &Server{
			authorizer: accesstest.Cerbos{},
			identity: &identitytest.Store{
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					return nil, identity.ErrNotFound
				},
				CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
					return identity.Session{}, identity.ErrUnauthorized
				},
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader("name=Fresh+Org"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), paErrorOrgCreateFailed) {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})
}

func TestHandleAdminOrgsCreateOrganizationWithLogo(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()
	var updateSlug string
	var updateLogoID string
	var uploadedFilename string

	server := &Server{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		identity: &identitytest.Store{
			CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
				return identitytest.Session("platform-session", "platform-user", now.Add(time.Hour)), nil
			},
			CreateOrganizationFunc: func(ctx context.Context, sessionSecret, name string) (identity.Org, error) {
				return identity.Org{ID: "team-1", Slug: "fresh-org", Name: "Fresh Org"}, nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				return nil, identity.ErrNotFound
			},
			UploadOrganizationLogoFunc: func(ctx context.Context, orgSlug string, upload identity.File) (identity.File, error) {
				uploadedFilename = upload.Filename
				return identity.File{ID: "logo-1", Filename: upload.Filename, ContentType: upload.ContentType}, nil
			},
			UpdateOrganizationAsAdminFunc: func(ctx context.Context, currentSlug, name, logoFileID string, roles []identity.Role) (identity.Org, error) {
				updateSlug = currentSlug
				updateLogoID = logoFileID
				return identity.Org{ID: "team-1", Slug: currentSlug, Name: name, LogoFileID: logoFileID}, nil
			},
			DeleteSessionFunc: func(ctx context.Context, sessionSecret string) error { return nil },
		},
		site: pagetest.SiteOf(testTemplates()),
		now:  func() time.Time { return now },
	}

	body := &strings.Builder{}
	writer := multipart.NewWriter(body)
	if err := writer.WriteField("name", "Fresh Org"); err != nil {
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

	req := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader(body.String()))
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
	rec := httptest.NewRecorder()

	testMux(server).ServeHTTP(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if uploadedFilename != "logo.png" || updateSlug != "fresh-org" || updateLogoID != "logo-1" {
		t.Fatalf("uploaded=%q updateSlug=%q updateLogoID=%q", uploadedFilename, updateSlug, updateLogoID)
	}
}

func TestHandleAdminOrgsCreateOrganizationErrors(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Now().UTC()

	t.Run("invalid logo type", func(t *testing.T) {
		server := &Server{
			authorizer: accesstest.Cerbos{},
			identity: &identitytest.Store{
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					return nil, identity.ErrNotFound
				},
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}
		body := &strings.Builder{}
		writer := multipart.NewWriter(body)
		if err := writer.WriteField("name", "Fresh Org"); err != nil {
			t.Fatalf("WriteField name error: %v", err)
		}
		part, err := writer.CreateFormFile("logo", "logo.txt")
		if err != nil {
			t.Fatalf("CreateFormFile error: %v", err)
		}
		if _, err := io.WriteString(part, "TEXT"); err != nil {
			t.Fatalf("WriteString logo error: %v", err)
		}
		if err := writer.Close(); err != nil {
			t.Fatalf("writer.Close error: %v", err)
		}
		req := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader(body.String()))
		req.Header.Set("Content-Type", writer.FormDataContentType())
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "admin_error_logo_type") {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("create organization failure", func(t *testing.T) {
		server := &Server{
			authorizer: accesstest.Cerbos{},
			identity: &identitytest.Store{
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					return nil, identity.ErrNotFound
				},
				CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
					return identitytest.Session("platform-session", "platform-user", now.Add(time.Hour)), nil
				},
				CreateOrganizationFunc: func(ctx context.Context, sessionSecret, name string) (identity.Org, error) {
					return identity.Org{}, errors.New("boom")
				},
				DeleteSessionFunc: func(ctx context.Context, sessionSecret string) error { return nil },
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}
		req := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader("name=Fresh+Org"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), paErrorOrgCreateFailed) {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("logo upload failure", func(t *testing.T) {
		server := &Server{
			authorizer: accesstest.Cerbos{},
			store:      taxonomy.NewMemoryStore(),
			identity: &identitytest.Store{
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					return nil, identity.ErrNotFound
				},
				CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
					return identitytest.Session("platform-session", "platform-user", now.Add(time.Hour)), nil
				},
				CreateOrganizationFunc: func(ctx context.Context, sessionSecret, name string) (identity.Org, error) {
					return identity.Org{ID: "team-1", Slug: "fresh-org", Name: "Fresh Org"}, nil
				},
				UploadOrganizationLogoFunc: func(ctx context.Context, orgSlug string, upload identity.File) (identity.File, error) {
					return identity.File{}, errors.New("boom")
				},
				DeleteSessionFunc: func(ctx context.Context, sessionSecret string) error { return nil },
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}
		body := &strings.Builder{}
		writer := multipart.NewWriter(body)
		if err := writer.WriteField("name", "Fresh Org"); err != nil {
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
		req := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader(body.String()))
		req.Header.Set("Content-Type", writer.FormDataContentType())
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), paErrorLogoUploadFailed) {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})

	t.Run("organization update failure after logo", func(t *testing.T) {
		server := &Server{
			authorizer: accesstest.Cerbos{},
			store:      taxonomy.NewMemoryStore(),
			identity: &identitytest.Store{
				GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
					return nil, identity.ErrNotFound
				},
				CreateEmailPasswordSessionFunc: func(ctx context.Context, email, password string) (identity.Session, error) {
					return identitytest.Session("platform-session", "platform-user", now.Add(time.Hour)), nil
				},
				CreateOrganizationFunc: func(ctx context.Context, sessionSecret, name string) (identity.Org, error) {
					return identity.Org{ID: "team-1", Slug: "fresh-org", Name: "Fresh Org"}, nil
				},
				UploadOrganizationLogoFunc: func(ctx context.Context, orgSlug string, upload identity.File) (identity.File, error) {
					return identity.File{ID: "logo-1", Filename: upload.Filename, ContentType: upload.ContentType}, nil
				},
				UpdateOrganizationAsAdminFunc: func(ctx context.Context, currentSlug, name, logoFileID string, roles []identity.Role) (identity.Org, error) {
					return identity.Org{}, errors.New("boom")
				},
				DeleteSessionFunc: func(ctx context.Context, sessionSecret string) error { return nil },
			},
			site: pagetest.SiteOf(testTemplates()),
			now:  func() time.Time { return now },
		}
		body := &strings.Builder{}
		writer := multipart.NewWriter(body)
		if err := writer.WriteField("name", "Fresh Org"); err != nil {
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
		req := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader(body.String()))
		req.Header.Set("Content-Type", writer.FormDataContentType())
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: accesstest.PlatformAdminSession()})
		rec := httptest.NewRecorder()

		testMux(server).ServeHTTP(rec, req)

		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), paErrorOrgUpdateFailed) {
			t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
		}
	})
}
