package main

import (
	"bytes"
	"context"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"

	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestPopulateAttentionNilSafe(t *testing.T) {
	var server *Server
	server.populateAttention(context.Background(), &PageBase{}, &AccountUser{Email: "a@example.com"})
	(&Server{}).populateAttention(context.Background(), nil, &AccountUser{Email: "a@example.com"})
	(&Server{}).populateAttention(context.Background(), &PageBase{}, nil)
}

func TestPopulateAttentionSwallowsQueueErrors(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	wantErr := errors.New("attention store down")

	t.Run("platform admin org creation", func(t *testing.T) {
		server := &Server{
			identity:    &identitytest.Store{},
			store:       taxonomy.NewMemoryStore(),
			affiliation: affiliation.New(&identitytest.Store{}, failingAffiliationStore{Store: affiliation.NewMemoryStore(), listErr: wantErr}, &mail.Recorder{}, nil, nil),
			authorizer:  fakeAuthorizer{},
			enforceAuth: true,
			now:         time.Now,
		}
		pa := platformAdminAccountUser()
		if pa == nil {
			t.Fatal("expected platformAdminAccountUser")
		}
		base := &PageBase{}
		server.populateAttention(context.Background(), base, pa)
		if base.HasAttention || base.HasOrgCreationAttention {
			t.Fatalf("error path must leave Attention unset: %+v", base)
		}
	})

	t.Run("org admin join requests", func(t *testing.T) {
		server := &Server{
			identity:    &identitytest.Store{},
			store:       taxonomy.NewMemoryStore(),
			affiliation: affiliation.New(&identitytest.Store{}, failingAffiliationStore{Store: affiliation.NewMemoryStore(), listErr: wantErr}, &mail.Recorder{}, nil, nil),
			authorizer:  fakeAuthorizer{},
			enforceAuth: true,
			now:         time.Now,
		}
		base := &PageBase{}
		server.populateAttention(context.Background(), base, &AccountUser{
			IdentityUserID: "admin-1",
			Email:          "admin@acme.example",
			OrgSlug:        "acme",
			RoleSlugs:      []string{"org-admin"},
			Status:         "active",
		})
		if base.HasAttention || base.HasJoinRequestAttention {
			t.Fatalf("error path must leave Attention unset: %+v", base)
		}
	})

	t.Run("invitations", func(t *testing.T) {
		server := &Server{identity: &identitytest.Store{
			ListUserMembershipsFunc: func(context.Context, string) ([]identity.Membership, error) { return nil, wantErr },
		}}
		server.affiliation = testAffiliation(server, affiliation.NewMemoryStore())
		var base PageBase
		server.populateAttention(t.Context(), &base, &AccountUser{IdentityUserID: "newcomer", Email: "newcomer@example.com"})
		if base.HasAttention {
			t.Fatal("expected no attention when the invitations cannot be listed")
		}
	})

	t.Run("stage catalog down keeps the join mark", func(t *testing.T) {
		requests := affiliation.NewMemoryStore()
		if _, err := requests.InsertJoinRequest(t.Context(), affiliation.JoinRequest{RequesterUserID: "joiner-1", OrgSlug: "acme"}); err != nil {
			t.Fatal(err)
		}
		server := &Server{identity: &identitytest.Store{}, store: taxonomy.NewMemoryStore()}
		server.affiliation = testAffiliation(server, requests)
		server.ensureOrgStores()
		server.orgConfigs = unlistableStagesStore{server.orgConfigs}

		base := &PageBase{}
		admin := &AccountUser{IdentityUserID: "admin-1", OrgSlug: "acme", RoleSlugs: []string{"org-admin"}}
		server.populateAttention(t.Context(), base, admin)
		if !base.HasAttention || !base.HasJoinRequestAttention {
			t.Fatalf("the join request must still show: %+v", base)
		}
		if _, err := server.ListYourTurn(t.Context(), admin); err == nil {
			t.Fatal("ListYourTurn must report that the stages cannot be listed")
		}
	})
}

func TestPageBaseForUserHasAttentionOpenInvitation(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	identity := &identitytest.Store{
		ListUserMembershipsFunc: func(_ context.Context, userID string) ([]identity.Membership, error) {
			if userID != "invitee-1" {
				return nil, nil
			}
			return []identity.Membership{{
				ID:        "m1",
				OrgSlug:   "acme",
				OrgName:   "Acme",
				UserID:    "invitee-1",
				Confirmed: false,
				InvitedAt: now,
			}}, nil
		},
	}
	server := &Server{
		site:        siteOf(""),
		identity:    identity,
		store:       taxonomy.NewMemoryStore(),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	server.affiliation = testAffiliation(server, affiliation.NewMemoryStore())
	base := server.pageBaseForUser(nil, &AccountUser{
		IdentityUserID: "invitee-1",
		Email:          "invitee@example.com",
		Status:         "active",
	}, "onboarding_body")
	if !base.HasAttention {
		t.Fatal("expected HasAttention for open Invitation")
	}
}

func TestPopulateAttentionIgnoresInvitationsOfAffiliated(t *testing.T) {
	server := &Server{identity: &identitytest.Store{
		ListUserMembershipsFunc: func(context.Context, string) ([]identity.Membership, error) {
			return []identity.Membership{{ID: "m1", OrgSlug: "other"}}, nil
		},
	}}
	server.affiliation = testAffiliation(server, affiliation.NewMemoryStore())
	var base PageBase
	server.populateAttention(t.Context(), &base, &AccountUser{IdentityUserID: "member-1", Email: "member@example.com", OrgSlug: "acme"})
	if base.HasAttention {
		t.Fatal("an Invitation from elsewhere must not light the mark of someone affiliated")
	}
}

func TestPageBaseForUserHasAttentionWaitingDoesNotLight(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	store := taxonomy.NewMemoryStore()
	requests := affiliation.NewMemoryStore()
	if _, err := requests.InsertJoinRequest(context.Background(), affiliation.JoinRequest{
		ID:              primitive.NewObjectID(),
		RequesterUserID: "waiter-1",
		RequesterEmail:  "waiter@example.com",
		OrgSlug:         "acme",
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatalf("InsertJoinRequest: %v", err)
	}
	server := &Server{
		site: siteOf(""),
		identity: &identitytest.Store{
			ListUserMembershipsFunc: func(_ context.Context, _ string) ([]identity.Membership, error) {
				return nil, nil
			},
		},
		store:       store,
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	server.affiliation = testAffiliation(server, requests)
	base := server.pageBaseForUser(nil, &AccountUser{
		IdentityUserID: "waiter-1",
		Email:          "waiter@example.com",
		Status:         "active",
	}, "onboarding_body")
	if base.HasAttention {
		t.Fatal("Waiting must not set HasAttention")
	}
}

func TestLayoutAccountMenuShowsAttentionDot(t *testing.T) {
	tmpl := parseTestTemplates(t)
	dashboardAttention := loadTestCatalogs(t)[defaultLocale].T("chrome_dashboard_aria_attention")
	var withDot bytes.Buffer
	if err := tmpl.ExecuteTemplate(&withDot, "layout.html", PageBase{ShowLogout: true, HasAttention: true}); err != nil {
		t.Fatalf("ExecuteTemplate: %v", err)
	}
	body := withDot.String()
	if !strings.Contains(body, `attention-dot`) {
		t.Fatalf("expected attention-dot when HasAttention, got:\n%s", body)
	}
	if !strings.Contains(body, `has-attention`) {
		t.Fatalf("expected has-attention class on trigger, got:\n%s", body)
	}
	if !strings.Contains(body, `href="/my"`) || !strings.Contains(body, dashboardAttention) {
		t.Fatalf("expected Dashboard menu item Attention chrome, got:\n%s", body)
	}
	if strings.Count(body, `attention-dot`) < 2 {
		t.Fatalf("expected attention-dot on account trigger and Dashboard item, got %d:\n%s", strings.Count(body, `attention-dot`), body)
	}

	var withoutDot bytes.Buffer
	if err := tmpl.ExecuteTemplate(&withoutDot, "layout.html", PageBase{ShowLogout: true}); err != nil {
		t.Fatalf("ExecuteTemplate: %v", err)
	}
	if strings.Contains(withoutDot.String(), `attention-dot`) {
		t.Fatalf("expected no attention-dot when HasAttention false, got:\n%s", withoutDot.String())
	}
}

func TestLayoutAccountMenuSectionDotsOnlyOnDashboard(t *testing.T) {
	tmpl := parseTestTemplates(t)
	dashboardAttention := loadTestCatalogs(t)[defaultLocale].T("chrome_dashboard_aria_attention")
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "layout.html", PageBase{
		ShowLogout:              true,
		ShowAdminLink:           true,
		ShowMyOrgLink:           true,
		HasAttention:            true,
		HasJoinRequestAttention: true,
		HasOrgCreationAttention: true,
	}); err != nil {
		t.Fatalf("ExecuteTemplate: %v", err)
	}
	body := buf.String()
	if !strings.Contains(body, dashboardAttention) {
		t.Fatalf("expected Dashboard section Attention chrome, got:\n%s", body)
	}
	if strings.Contains(body, `Admin (needs attention)`) || strings.Contains(body, `My organization (needs attention)`) {
		t.Fatalf("account-menu Admin/My organization must not carry section Attention dots, got:\n%s", body)
	}
	if strings.Count(body, `attention-dot`) != 2 {
		t.Fatalf("expected trigger + Dashboard dots only, got %d:\n%s", strings.Count(body, `attention-dot`), body)
	}
}

func TestPageBaseForUserHasJoinRequestAttention(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	store := taxonomy.NewMemoryStore()
	requests := affiliation.NewMemoryStore()
	if _, err := requests.InsertJoinRequest(context.Background(), affiliation.JoinRequest{
		ID:              primitive.NewObjectID(),
		RequesterUserID: "joiner-1",
		RequesterEmail:  "joiner@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"viewer"},
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatalf("InsertJoinRequest: %v", err)
	}
	server := &Server{
		site: siteOf(""),
		identity: &identitytest.Store{
			ListUserMembershipsFunc: func(_ context.Context, _ string) ([]identity.Membership, error) {
				return nil, nil
			},
		},
		store:       store,
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	server.affiliation = testAffiliation(server, requests)
	adminBase := server.pageBaseForUser(nil, &AccountUser{
		IdentityUserID: "admin-1",
		Email:          "admin@example.com",
		OrgSlug:        "acme",
		RoleSlugs:      []string{"org-admin"},
		Status:         "active",
	}, "home_picker_body")
	if !adminBase.HasAttention || !adminBase.HasJoinRequestAttention {
		t.Fatalf("Org admin with pending Join must light Attention chrome: %+v", adminBase)
	}

	memberBase := server.pageBaseForUser(nil, &AccountUser{
		IdentityUserID: "member-1",
		Email:          "member@example.com",
		OrgSlug:        "acme",
		RoleSlugs:      []string{"viewer"},
		Status:         "active",
	}, "home_picker_body")
	if memberBase.HasAttention || memberBase.HasJoinRequestAttention {
		t.Fatalf("Member must not see Join-request Attention: %+v", memberBase)
	}
}

func TestPageBaseForUserHasOrgCreationAttention(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	store := taxonomy.NewMemoryStore()
	requests := affiliation.NewMemoryStore()
	if _, err := requests.InsertOrganizationCreationRequest(context.Background(), affiliation.OrganizationCreationRequest{
		ID:              primitive.NewObjectID(),
		RequesterUserID: "founder-1",
		RequesterEmail:  "founder@example.com",
		ProposedName:    "New Co",
		ProposedSlug:    "new-co",
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatalf("InsertOrganizationCreationRequest: %v", err)
	}
	server := &Server{
		site:        siteOf(""),
		identity:    &identitytest.Store{},
		store:       store,
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	server.affiliation = testAffiliation(server, requests)

	// Platform admin has no Appwrite IdentityUserID — Attention must still resolve.
	pa := platformAdminAccountUser()
	if pa == nil {
		t.Fatal("expected platformAdminAccountUser")
	}
	if strings.TrimSpace(pa.IdentityUserID) != "" {
		t.Fatalf("platform admin must have empty IdentityUserID for this regression, got %q", pa.IdentityUserID)
	}
	base := server.pageBaseForUser(nil, pa, "home_picker_body")
	if !base.HasAttention || !base.HasOrgCreationAttention {
		t.Fatalf("platform admin with pending org creation must light Attention chrome: %+v", base)
	}
	if base.HasJoinRequestAttention {
		t.Fatalf("platform admin must not get Join-request Attention: %+v", base)
	}

	emptyStore := &Server{
		site:        siteOf(""),
		identity:    &identitytest.Store{},
		store:       taxonomy.NewMemoryStore(),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	emptyStore.affiliation = testAffiliation(emptyStore, affiliation.NewMemoryStore())
	cleared := emptyStore.pageBaseForUser(nil, pa, "home_picker_body")
	if cleared.HasAttention || cleared.HasOrgCreationAttention {
		t.Fatalf("empty org-creation queue must clear Attention chrome: %+v", cleared)
	}
}

func TestOperatorHomeJoinRequestAttentionBandAndResolve(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-join-attention"
	store := taxonomy.NewMemoryStore()
	requests := affiliation.NewMemoryStore()
	saved, err := requests.InsertJoinRequest(context.Background(), affiliation.JoinRequest{
		RequesterUserID: "joiner-1",
		RequesterEmail:  "joiner@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"viewer"},
		CreatedAt:       now,
		UpdatedAt:       now,
	})
	if err != nil {
		t.Fatalf("InsertJoinRequest: %v", err)
	}

	identity := &identitytest.Store{
		GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
			return identitytest.Session(sessionSecret, "admin-1", now.Add(time.Hour)), nil
		},
		GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
			return identity.User{
				ID: "admin-1", Email: "admin@acme.example", OrgSlug: "acme",
				IsOrgAdmin: true, Status: "active",
			}, nil
		},
		GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
			return &identity.Org{
				ID: "team-1", Slug: "acme", Name: "Acme Org",
				Roles: []identity.Role{{Slug: "viewer", Name: "Viewer"}},
			}, nil
		},
		ListOrganizationUsersFunc: func(ctx context.Context, orgSlug string) ([]identity.User, error) {
			return []identity.User{{
				ID: "admin-1", Email: "admin@acme.example", OrgSlug: "acme", IsOrgAdmin: true, Status: "active",
			}}, nil
		},
		ListOrganizationMembershipsFunc: func(ctx context.Context, orgSlug string) ([]identity.Membership, error) {
			return nil, nil
		},
		GetUserByIDFunc: func(ctx context.Context, userID string) (identity.User, error) {
			if userID != "joiner-1" {
				return identity.User{}, identity.ErrNotFound
			}
			return identity.User{ID: "joiner-1", Email: "joiner@example.com", Status: "active"}, nil
		},
		AddOrganizationUserByIDAsAdminFunc: func(ctx context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
			return identity.Membership{ID: "mem-joiner", UserID: userID, OrgSlug: orgSlug, RoleSlugs: roleSlugs, Confirmed: true}, nil
		},
		SetUserRolesFunc: func(ctx context.Context, target identity.User, roleSlugs []string, isOrgAdmin bool) (identity.User, error) {
			userID := target.ID
			return identity.User{ID: userID, RoleSlugs: roleSlugs, IsOrgAdmin: isOrgAdmin, Status: "active"}, nil
		},
	}

	server := &Server{
		identity:    identity,
		store:       store,
		site:        testSite(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	server.affiliation = testAffiliation(server, requests)

	getHome := httptest.NewRequest(http.MethodGet, "/my", nil)
	getHome.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	homeRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(homeRec, getHome)
	if homeRec.Code != http.StatusOK {
		t.Fatalf("home status=%d body=%q", homeRec.Code, homeRec.Body.String())
	}
	homeBody := homeRec.Body.String()
	homeChrome := loadTestCatalogs(t)[defaultLocale]
	joinHeading := homeChrome.T("my_home_join_requests_heading")
	chooseHeading := homeChrome.T("my_home_choose_stream_heading")
	attentionAria := `aria-label="` + html.EscapeString(homeChrome.T("my_home_aria_attention")) + `"`
	dashboardAttention := homeChrome.T("chrome_dashboard_aria_attention")
	for _, want := range []string{
		attentionAria,
		joinHeading,
		"joiner@example.com",
		`attention-dot`,
		dashboardAttention,
		`name="intent" value="approve_join"`,
		`name="next" value="/my"`,
	} {
		if !strings.Contains(homeBody, want) {
			t.Fatalf("expected %q on Operator home Attention band, got:\n%s", want, homeBody)
		}
	}
	if strings.Contains(homeBody, `My organization (needs attention)`) {
		t.Fatalf("account-menu My organization must not carry section Attention, got:\n%s", homeBody)
	}
	joinIdx := strings.Index(homeBody, joinHeading)
	chooseIdx := strings.Index(homeBody, chooseHeading)
	if joinIdx < 0 || chooseIdx < 0 || joinIdx > chooseIdx {
		t.Fatalf("expected join requests above choose stream, join=%d choose=%d body:\n%s", joinIdx, chooseIdx, homeBody)
	}

	membersReq := httptest.NewRequest(http.MethodGet, "/my/organization/members", nil)
	membersReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	membersRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(membersRec, membersReq)
	if membersRec.Code != http.StatusOK {
		t.Fatalf("members status=%d", membersRec.Code)
	}
	membersChrome := loadTestCatalogs(t)[defaultLocale].T("admin_console_nav_members") + " " + loadTestCatalogs(t)[defaultLocale].T("chrome_needs_attention_suffix")
	if !strings.Contains(membersRec.Body.String(), membersChrome) {
		t.Fatalf("expected Members soft-nav Attention chrome, got:\n%s", membersRec.Body.String())
	}

	approve := httptest.NewRequest(http.MethodPost, "/my/organization/users", strings.NewReader(
		"intent=approve_join&request_id="+saved.ID.Hex()+"&next=/my",
	))
	approve.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	approve.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	approveRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(approveRec, approve)
	if approveRec.Code != http.StatusSeeOther || approveRec.Header().Get("Location") != "/my" {
		t.Fatalf("approve redirect status=%d loc=%q", approveRec.Code, approveRec.Header().Get("Location"))
	}

	afterHome := httptest.NewRequest(http.MethodGet, "/my", nil)
	afterHome.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	afterRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(afterRec, afterHome)
	if afterRec.Code != http.StatusOK {
		t.Fatalf("after home status=%d", afterRec.Code)
	}
	afterBody := afterRec.Body.String()
	if strings.Contains(afterBody, "joiner@example.com") || strings.Contains(afterBody, attentionAria) {
		t.Fatalf("expected Join Attention band cleared after approve, got:\n%s", afterBody)
	}
	if strings.Contains(afterBody, `attention-dot`) {
		t.Fatalf("expected Attention dots cleared after approve, got:\n%s", afterBody)
	}
}

func TestPageBaseForUserHasAttentionYourTurnStream(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	server := &Server{
		identity:   &identitytest.Store{},
		store:      taxonomy.NewMemoryStore(),
		site:       testSite(t),
		authorizer: fakeAuthorizer{},
	}
	server.affiliation = testAffiliation(server, affiliation.NewMemoryStore())
	stage := org.Scope{Org: "acme", Stream: "weighing"}
	putStage(t, server, stage, testStage{Title: "Weighing"})
	putItems(t, server, stage, "I-1")

	for role, want := range map[string]bool{"operator": true, "reviewer": false} {
		base := server.pageBaseForUser(nil, &AccountUser{
			IdentityUserID: role, OrgSlug: "acme", RoleSlugs: []string{role}, Status: "active",
		}, "home_picker_body")
		if base.HasAttention != want {
			t.Fatalf("%s: HasAttention = %v, want %v", role, base.HasAttention, want)
		}
	}
	if server.pageBaseForUser(nil, platformAdminAccountUser(), "home_picker_body").HasAttention {
		t.Fatal("platform admin must not get stream Attention on HasAttention")
	}
}

func TestOperatorHomeYourTurnStreamAttentionBandAndResolve(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-your-turn"

	store := taxonomy.NewMemoryStore()
	requests := affiliation.NewMemoryStore()
	if _, err := requests.InsertJoinRequest(context.Background(), affiliation.JoinRequest{
		RequesterUserID: "joiner-1",
		RequesterEmail:  "joiner@example.com",
		OrgSlug:         "org1",
		RoleSlugs:       []string{"dep1"},
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatalf("InsertJoinRequest: %v", err)
	}

	user := AccountUser{
		IdentityUserID: "admin-1",
		Email:          "admin@org1.example",
		OrgSlug:        "org1",
		RoleSlugs:      []string{"org-admin", "operator"},
		Status:         "active",
	}
	idp := testIdentityForSessions(now, map[string]AccountUser{sessionID: user})
	idp.GetOrganizationBySlugFunc = func(ctx context.Context, slug string) (*identity.Org, error) {
		return &identity.Org{
			ID: "team-1", Slug: "org1", Name: "Org 1",
			Roles: []identity.Role{{Slug: "dep1", Name: "Department 1"}},
		}, nil
	}

	server := &Server{
		identity:    idp,
		store:       store,
		site:        testSite(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	server.affiliation = testAffiliation(server, requests)

	stage := org.Scope{Org: "org1", Stream: "weighing"}
	putStage(t, server, stage, testStage{Title: "Weighing"})
	putItems(t, server, stage, "I-needing-action")
	instanceHref := org.AppOrgInstancePath("weighing", "I-needing-action")

	getHome := httptest.NewRequest(http.MethodGet, "/my", nil)
	getHome.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	homeRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(homeRec, getHome)
	if homeRec.Code != http.StatusOK {
		t.Fatalf("home status=%d body=%q", homeRec.Code, homeRec.Body.String())
	}
	homeBody := homeRec.Body.String()
	homeChrome := loadTestCatalogs(t)[defaultLocale]
	joinHeading := homeChrome.T("my_home_join_requests_heading")
	yourTurnHeading := homeChrome.T("my_home_your_turn_heading")
	chooseHeading := homeChrome.T("my_home_choose_stream_heading")
	attentionAria := `aria-label="` + html.EscapeString(homeChrome.T("my_home_aria_attention")) + `"`
	dashboardAttention := homeChrome.T("chrome_dashboard_aria_attention")
	for _, want := range []string{
		attentionAria,
		joinHeading,
		yourTurnHeading,
		"I-needing-action",
		instanceHref,
		`attention-dot`,
		dashboardAttention,
	} {
		if !strings.Contains(homeBody, want) {
			t.Fatalf("expected %q on Operator home, got:\n%s", want, homeBody)
		}
	}
	joinIdx := strings.Index(homeBody, joinHeading)
	yourTurnIdx := strings.Index(homeBody, yourTurnHeading)
	chooseIdx := strings.Index(homeBody, chooseHeading)
	if joinIdx < 0 || yourTurnIdx < 0 || chooseIdx < 0 || !(joinIdx < yourTurnIdx && yourTurnIdx < chooseIdx) {
		t.Fatalf("expected join above your-turn above choose; join=%d yourTurn=%d choose=%d", joinIdx, yourTurnIdx, chooseIdx)
	}

	putItems(t, server, stage)

	afterHome := httptest.NewRequest(http.MethodGet, "/my", nil)
	afterHome.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	afterRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(afterRec, afterHome)
	if afterRec.Code != http.StatusOK {
		t.Fatalf("after home status=%d", afterRec.Code)
	}
	afterBody := afterRec.Body.String()
	if strings.Contains(afterBody, yourTurnHeading) || strings.Contains(afterBody, "I-needing-action") {
		t.Fatalf("expected your-turn band cleared after resolve, got:\n%s", afterBody)
	}
	if !strings.Contains(afterBody, joinHeading) || !strings.Contains(afterBody, `attention-dot`) {
		t.Fatalf("Join Attention should remain after stream resolve, got:\n%s", afterBody)
	}
}

func TestOperatorHomeOmitsEmptyStreamBands(t *testing.T) {
	server := newMyOrgServer(t)
	body := getMy(t, server, myOrgAdminSession, "/my")
	for _, gone := range []string{`id="my-home-your-turn"`, `id="my-home-upcoming"`, `attention-dot`} {
		if strings.Contains(body, gone) {
			t.Fatalf("a plant with no instances must not render %q, got:\n%s", gone, body)
		}
	}
}

func TestPlatformAdminHomeOmitsStreamBands(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	server := newMyOrgServer(t)
	truck := arriveIntakeTruck(t, server, myOrgAdminSession)
	body := getMy(t, server, platformAdminSessionValue(), "/my")
	for _, gone := range []string{`id="my-home-your-turn"`, `id="my-home-upcoming"`, "Camion " + truck} {
		if strings.Contains(body, gone) {
			t.Fatalf("platform-admin /my must not render %q, got:\n%s", gone, body)
		}
	}
}

func TestOperatorHomeMemberNeverSeesJoinAttention(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	store := taxonomy.NewMemoryStore()
	requests := affiliation.NewMemoryStore()
	if _, err := requests.InsertJoinRequest(context.Background(), affiliation.JoinRequest{
		RequesterUserID: "joiner-1",
		RequesterEmail:  "joiner@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"viewer"},
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatalf("InsertJoinRequest: %v", err)
	}
	server := &Server{
		store: store,
		site:  testSite(t),
		identity: &identitytest.Store{
			GetSessionFunc: func(ctx context.Context, sessionSecret string) (identity.Session, error) {
				return identitytest.Session(sessionSecret, "member-1", now.Add(time.Hour)), nil
			},
			GetCurrentUserFunc: func(ctx context.Context, sessionSecret string) (identity.User, error) {
				return identity.User{
					ID: "member-1", Email: "member@acme.example", OrgSlug: "acme",
					RoleSlugs: []string{"viewer"}, Status: "active",
				}, nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				return &identity.Org{ID: "team-1", Slug: "acme", Name: "Acme", Roles: []identity.Role{{Slug: "viewer", Name: "Viewer"}}}, nil
			},
		},
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	server.affiliation = testAffiliation(server, requests)
	req := httptest.NewRequest(http.MethodGet, "/my", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: "session-member"})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	homeChrome := loadTestCatalogs(t)[defaultLocale]
	if strings.Contains(body, homeChrome.T("my_home_join_requests_heading")) || strings.Contains(body, "joiner@example.com") || strings.Contains(body, `attention-dot`) {
		t.Fatalf("Member must not see Join-request Attention, got:\n%s", body)
	}
}

func TestPlatformAdminHomeOrgCreationAttentionBandAndResolve(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	store := taxonomy.NewMemoryStore()
	requests := affiliation.NewMemoryStore()
	saved, err := requests.InsertOrganizationCreationRequest(context.Background(), affiliation.OrganizationCreationRequest{
		RequesterUserID: "founder-1",
		RequesterEmail:  "founder@example.com",
		ProposedName:    "Fresh Org",
		ProposedSlug:    "fresh-org",
		CreatedAt:       now,
		UpdatedAt:       now,
	})
	if err != nil {
		t.Fatalf("InsertOrganizationCreationRequest: %v", err)
	}

	server := &Server{
		authorizer: fakeAuthorizer{},
		store:      store,
		identity: &identitytest.Store{
			ListOrganizationsPageFunc: func(ctx context.Context, opts identity.OrgListOptions) (identity.OrgPage, error) {
				return identity.OrgPage{}, nil
			},
			GetOrganizationBySlugFunc: func(ctx context.Context, slug string) (*identity.Org, error) {
				return nil, identity.ErrNotFound
			},
			GetUserByIDFunc: func(ctx context.Context, userID string) (identity.User, error) {
				if userID != "founder-1" {
					return identity.User{}, identity.ErrNotFound
				}
				return identity.User{ID: "founder-1", Email: "founder@example.com", Status: "active"}, nil
			},
			CreateOrganizationAsAdminFunc: func(ctx context.Context, name string) (identity.Org, error) {
				return identity.Org{ID: "team-fresh", Slug: "fresh-org", Name: name}, nil
			},
			AddOrganizationUserByIDAsAdminFunc: func(ctx context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
				return identity.Membership{ID: "membership-" + userID, UserID: userID, IsOrgAdmin: isOrgAdmin}, nil
			},
			SetUserRolesFunc: func(ctx context.Context, target identity.User, roleSlugs []string, _ bool) (identity.User, error) {
				userID := target.ID
				return identity.User{ID: userID, RoleSlugs: roleSlugs, IsOrgAdmin: true}, nil
			},
		},
		site:        testSite(t),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	server.affiliation = testAffiliation(server, requests)

	getHome := httptest.NewRequest(http.MethodGet, "/my", nil)
	getHome.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	homeRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(homeRec, getHome)
	if homeRec.Code != http.StatusOK {
		t.Fatalf("home status=%d body=%q", homeRec.Code, homeRec.Body.String())
	}
	homeBody := homeRec.Body.String()
	homeChrome := loadTestCatalogs(t)[defaultLocale]
	orgRequestsHeading := homeChrome.T("my_home_org_requests_heading")
	manageStreams := homeChrome.T("my_home_manage_stages")
	chooseHeading := homeChrome.T("my_home_choose_stream_heading")
	attentionAria := `aria-label="` + html.EscapeString(homeChrome.T("my_home_aria_attention")) + `"`
	dashboardAttention := homeChrome.T("chrome_dashboard_aria_attention")
	for _, want := range []string{
		attentionAria,
		orgRequestsHeading,
		"Fresh Org",
		"founder@example.com",
		`attention-dot`,
		dashboardAttention,
		`name="intent" value="approve_org_creation"`,
		`name="next" value="/my"`,
		`action="/admin/organizations"`,
	} {
		if !strings.Contains(homeBody, want) {
			t.Fatalf("expected %q on platform-admin home Attention band, got:\n%s", want, homeBody)
		}
	}
	if strings.Contains(homeBody, `Admin (needs attention)`) {
		t.Fatalf("account-menu Admin must not carry section Attention, got:\n%s", homeBody)
	}
	orgIdx := strings.Index(homeBody, orgRequestsHeading)
	quickIdx := strings.Index(homeBody, manageStreams)
	if orgIdx < 0 || quickIdx < 0 || orgIdx > quickIdx {
		t.Fatalf("expected org requests above manage streams, org=%d quick=%d body:\n%s", orgIdx, quickIdx, homeBody)
	}
	if strings.Contains(homeBody, chooseHeading) {
		t.Fatalf("platform-admin home must not show stream catalog, got:\n%s", homeBody)
	}

	adminReq := httptest.NewRequest(http.MethodGet, "/admin/organizations", nil)
	adminReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	adminRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(adminRec, adminReq)
	if adminRec.Code != http.StatusOK {
		t.Fatalf("admin orgs status=%d", adminRec.Code)
	}
	orgsChrome := loadTestCatalogs(t)[defaultLocale].T("admin_console_nav_organizations") + " " + loadTestCatalogs(t)[defaultLocale].T("chrome_needs_attention_suffix")
	if !strings.Contains(adminRec.Body.String(), orgsChrome) {
		t.Fatalf("expected Organizations soft-nav Attention chrome, got:\n%s", adminRec.Body.String())
	}

	approve := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader(
		"intent=approve_org_creation&request_id="+saved.ID.Hex()+"&next=/my",
	))
	approve.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	approve.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	approveRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(approveRec, approve)
	if approveRec.Code != http.StatusSeeOther || approveRec.Header().Get("Location") != "/my" {
		t.Fatalf("approve redirect status=%d loc=%q", approveRec.Code, approveRec.Header().Get("Location"))
	}

	afterHome := httptest.NewRequest(http.MethodGet, "/my", nil)
	afterHome.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	afterRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(afterRec, afterHome)
	if afterRec.Code != http.StatusOK {
		t.Fatalf("after home status=%d", afterRec.Code)
	}
	afterBody := afterRec.Body.String()
	if strings.Contains(afterBody, "founder@example.com") || strings.Contains(afterBody, attentionAria) {
		t.Fatalf("expected org-creation Attention band cleared after approve, got:\n%s", afterBody)
	}
	if strings.Contains(afterBody, `attention-dot`) {
		t.Fatalf("expected Attention dots cleared after approve, got:\n%s", afterBody)
	}
}

func TestOnboardingHubAttentionDotFollowsInvitation(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-attention-invite"
	user := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-attention",
		Email:          "attention@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	idp := testIdentityForSessions(now, map[string]AccountUser{sessionID: user})
	idp.GetOrganizationBySlugFunc = func(ctx context.Context, slug string) (*identity.Org, error) {
		if slug != "acme" {
			return nil, identity.ErrNotFound
		}
		return &identity.Org{ID: "team-acme", Slug: "acme", Name: "Acme Org", Roles: []identity.Role{{Slug: "viewer", Name: "Viewer"}}}, nil
	}
	pendingMemberships := []identity.Membership{{
		ID: "membership-attention-1", TeamID: "team-acme", OrgSlug: "acme", OrgName: "Acme Org",
		UserID: "user-attention", Email: "attention@example.com", RoleSlugs: []string{"viewer"},
		Confirmed: false, InvitedAt: now,
	}}
	idp.ListUserMembershipsFunc = func(ctx context.Context, userID string) ([]identity.Membership, error) {
		if userID != "user-attention" {
			return nil, nil
		}
		return append([]identity.Membership(nil), pendingMemberships...), nil
	}
	idp.DeleteOrganizationMembershipAsAdminFunc = func(ctx context.Context, orgSlug, membershipID string) error {
		pendingMemberships = nil
		return nil
	}

	server := &Server{
		identity:    idp,
		store:       taxonomy.NewMemoryStore(),
		site:        testSite(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	getWithInvite := httptest.NewRequest(http.MethodGet, "/my/onboarding", nil)
	getWithInvite.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	getRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(getRec, getWithInvite)
	if getRec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", getRec.Code, getRec.Body.String())
	}
	if !strings.Contains(getRec.Body.String(), `attention-dot`) {
		t.Fatalf("expected attention-dot with open Invitation, got:\n%s", getRec.Body.String())
	}

	rejectReq := httptest.NewRequest(http.MethodPost, "/my/onboarding", strings.NewReader("intent=reject_invite&membership_id=membership-attention-1"))
	rejectReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rejectReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rejectRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rejectRec, rejectReq)
	if rejectRec.Code != http.StatusSeeOther {
		t.Fatalf("reject status=%d loc=%q body=%q", rejectRec.Code, rejectRec.Header().Get("Location"), rejectRec.Body.String())
	}

	getAfter := httptest.NewRequest(http.MethodGet, "/my/onboarding", nil)
	getAfter.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	afterRec := httptest.NewRecorder()
	testMux(server).ServeHTTP(afterRec, getAfter)
	if afterRec.Code != http.StatusOK {
		t.Fatalf("after status=%d body=%q", afterRec.Code, afterRec.Body.String())
	}
	if strings.Contains(afterRec.Body.String(), `attention-dot`) {
		t.Fatalf("expected no attention-dot after declining Invitation, got:\n%s", afterRec.Body.String())
	}
}

func TestOnboardingHubWaitingDoesNotShowAttentionDot(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-attention-waiting"
	user := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-waiting",
		Email:          "waiting@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	store := taxonomy.NewMemoryStore()
	requests := affiliation.NewMemoryStore()
	if _, err := requests.InsertJoinRequest(context.Background(), affiliation.JoinRequest{
		ID:              primitive.NewObjectID(),
		RequesterUserID: "user-waiting",
		RequesterEmail:  "waiting@example.com",
		OrgSlug:         "acme",
		RoleSlugs:       []string{"viewer"},
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatalf("InsertJoinRequest: %v", err)
	}
	idp := testIdentityForSessions(now, map[string]AccountUser{sessionID: user})
	idp.GetOrganizationBySlugFunc = func(ctx context.Context, slug string) (*identity.Org, error) {
		return &identity.Org{ID: "team-acme", Slug: "acme", Name: "Acme Org", Roles: []identity.Role{{Slug: "viewer", Name: "Viewer"}}}, nil
	}
	idp.ListUserMembershipsFunc = func(ctx context.Context, _ string) ([]identity.Membership, error) {
		return nil, nil
	}

	server := &Server{
		identity:    idp,
		store:       store,
		site:        testSite(t),
		authorizer:  fakeAuthorizer{},
		enforceAuth: true,
		now:         func() time.Time { return now },
	}
	server.affiliation = testAffiliation(server, requests)

	req := httptest.NewRequest(http.MethodGet, "/my/onboarding", nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	rec := httptest.NewRecorder()
	testMux(server).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%q", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, testCatalogInHTML(t, "onboarding_pending_join_lead")) {
		t.Fatalf("expected Waiting join content, got:\n%s", body)
	}
	if strings.Contains(body, `attention-dot`) {
		t.Fatalf("Waiting must not show attention-dot, got:\n%s", body)
	}
}
