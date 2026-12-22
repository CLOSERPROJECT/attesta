package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
)

// Repro: approve org creation → platform admin deletes the org → founder requests again.
// Platform admin must see the new pending request.
func TestResubmitOrganizationCreationAfterApproveAndDeleteVisibleToAdmin(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-founder-resubmit"
	founder := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-founder",
		Email:          "founder@example.com",
		Status:         "active",
		CreatedAt:      now,
	}

	store := NewMemoryStore()
	idp := newLifecycleIdentityStore(founder)

	server := &Server{
		authorizer:  fakeAuthorizer{},
		store:       store,
		identity:    idp,
		tmpl:        parseTestTemplates(t),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	// 1) Founder requests org.
	postReq := httptest.NewRequest(http.MethodPost, "/my/onboarding/request-organization", strings.NewReader("name=New+Org"))
	postReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	postReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	postRec := httptest.NewRecorder()
	server.newMux().ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusSeeOther {
		t.Fatalf("submit status=%d body=%q", postRec.Code, postRec.Body.String())
	}

	pending, err := store.ListPendingOrganizationCreationRequests(context.Background())
	if err != nil || len(pending) != 1 {
		t.Fatalf("pending after submit=%v err=%v", pending, err)
	}
	firstReqID := pending[0].ID

	// 2) Platform admin approves.
	approveHTTP := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader("intent=approve_org_creation&request_id="+firstReqID.Hex()))
	approveHTTP.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	approveHTTP.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	approveRec := httptest.NewRecorder()
	server.newMux().ServeHTTP(approveRec, approveHTTP)
	if approveRec.Code != http.StatusSeeOther {
		t.Fatalf("approve status=%d body=%q", approveRec.Code, approveRec.Body.String())
	}
	if !idp.hasOrg("new-org") {
		t.Fatal("expected org created on approve")
	}
	if !idp.userAffiliated("user-founder") {
		t.Fatal("expected founder affiliated after approve")
	}

	// 3) Platform admin deletes the org (today: DeleteOrganizationAsAdmin only).
	deleteHTTP := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader("intent=delete_org&org_slug=new-org"))
	deleteHTTP.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	deleteHTTP.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	deleteRec := httptest.NewRecorder()
	server.newMux().ServeHTTP(deleteRec, deleteHTTP)
	if deleteRec.Code != http.StatusOK && deleteRec.Code != http.StatusSeeOther {
		t.Fatalf("delete status=%d body=%q", deleteRec.Code, deleteRec.Body.String())
	}
	if idp.hasOrg("new-org") {
		t.Fatal("expected org deleted")
	}

	// After team delete, founder must be able to use onboarding again.
	if idp.userAffiliated("user-founder") {
		t.Fatalf("founder still affiliated after org delete (OrgSlug=%q Labels=%v) — delete_org left membership/labels unclean",
			idp.snapshot("user-founder").OrgSlug, idp.snapshot("user-founder").Labels)
	}

	// 4) Founder requests again — same name (slug reuse after delete) is the common case.
	post2 := httptest.NewRequest(http.MethodPost, "/my/onboarding/request-organization", strings.NewReader("name=New+Org"))
	post2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	post2.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	post2Rec := httptest.NewRecorder()
	server.newMux().ServeHTTP(post2Rec, post2)
	if post2Rec.Code != http.StatusSeeOther {
		t.Fatalf("resubmit status=%d body=%q (form error / blocked?)", post2Rec.Code, post2Rec.Body.String())
	}

	pendingAfter, err := store.ListPendingOrganizationCreationRequests(context.Background())
	if err != nil {
		t.Fatalf("list pending: %v", err)
	}
	if len(pendingAfter) != 1 || pendingAfter[0].ProposedSlug != "new-org" {
		t.Fatalf("pending after resubmit=%+v, want one new-org request", pendingAfter)
	}
	if pendingAfter[0].ID == firstReqID {
		t.Fatal("expected a new request document, not the previously approved one")
	}

	// 5) Platform admin must see the new pending request.
	adminGET := httptest.NewRequest(http.MethodGet, "/admin/organizations", nil)
	adminGET.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	adminRec := httptest.NewRecorder()
	server.newMux().ServeHTTP(adminRec, adminGET)
	if adminRec.Code != http.StatusOK {
		t.Fatalf("admin get status=%d body=%q", adminRec.Code, adminRec.Body.String())
	}
	body := adminRec.Body.String()
	if !strings.Contains(body, "New Org") {
		t.Fatalf("platform admin does not see new pending request; body:\n%s", body)
	}
	if !strings.Contains(body, `name="intent" value="approve_org_creation"`) {
		t.Fatalf("expected approve action for pending request, body:\n%s", body)
	}

	// Residual managed labels must be stripped by DeleteOrganization.
	snap := idp.snapshot("user-founder")
	if identity.HasIdentityLabel(snap.Labels, identity.IdentityOrgAdminLabel) {
		t.Fatalf("expected org-admin label stripped after delete_org, labels=%v", snap.Labels)
	}
}

// Ghost membership after delete: team gone but ListMemberships still returns the old membership.
// DeleteOrganization + unresolved-team clearing must still let the founder resubmit.
func TestDeleteOrganizationGhostMembershipStillAllowsResubmit(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")

	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	sessionID := "session-founder-resubmit"
	founder := AccountUser{
		ID:             primitive.NewObjectID(),
		IdentityUserID: "user-founder",
		Email:          "founder@example.com",
		Status:         "active",
		CreatedAt:      now,
	}
	store := NewMemoryStore()
	idp := newLifecycleIdentityStore(founder)
	idp.DeleteOrganizationAsAdminFunc = func(_ context.Context, orgSlug string) error {
		idp.mu.Lock()
		defer idp.mu.Unlock()
		slug := strings.TrimSpace(orgSlug)
		if _, ok := idp.orgs[slug]; !ok {
			return identity.ErrNotFound
		}
		delete(idp.orgs, slug)
		// Intentionally do NOT clear memberships — models a ghost membership row.
		return nil
	}

	server := &Server{
		authorizer:  fakeAuthorizer{},
		store:       store,
		identity:    idp,
		tmpl:        parseTestTemplates(t),
		enforceAuth: true,
		now:         func() time.Time { return now },
	}

	postReq := httptest.NewRequest(http.MethodPost, "/my/onboarding/request-organization", strings.NewReader("name=New+Org"))
	postReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	postReq.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	postRec := httptest.NewRecorder()
	server.newMux().ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusSeeOther {
		t.Fatalf("submit status=%d", postRec.Code)
	}
	pending, _ := store.ListPendingOrganizationCreationRequests(context.Background())
	approveHTTP := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader("intent=approve_org_creation&request_id="+pending[0].ID.Hex()))
	approveHTTP.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	approveHTTP.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	server.newMux().ServeHTTP(httptest.NewRecorder(), approveHTTP)

	deleteHTTP := httptest.NewRequest(http.MethodPost, "/admin/organizations", strings.NewReader("intent=delete_org&org_slug=new-org"))
	deleteHTTP.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	deleteHTTP.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	deleteRec := httptest.NewRecorder()
	server.newMux().ServeHTTP(deleteRec, deleteHTTP)
	if deleteRec.Code != http.StatusOK {
		t.Fatalf("delete status=%d body=%q", deleteRec.Code, deleteRec.Body.String())
	}

	if idp.userAffiliated("user-founder") {
		t.Fatal("founder still affiliated after delete with ghost membership")
	}
	if identity.HasIdentityLabel(idp.snapshot("user-founder").Labels, identity.IdentityOrgAdminLabel) {
		t.Fatal("expected labels stripped even when memberships were not cascaded")
	}

	post2 := httptest.NewRequest(http.MethodPost, "/my/onboarding/request-organization", strings.NewReader("name=New+Org"))
	post2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	post2.AddCookie(&http.Cookie{Name: "attesta_session", Value: sessionID})
	post2Rec := httptest.NewRecorder()
	server.newMux().ServeHTTP(post2Rec, post2)
	if post2Rec.Code != http.StatusSeeOther || post2Rec.Header().Get("Location") != "/my/onboarding" {
		t.Fatalf("resubmit status=%d loc=%q body=%q", post2Rec.Code, post2Rec.Header().Get("Location"), post2Rec.Body.String())
	}

	pendingAfter, err := store.ListPendingOrganizationCreationRequests(context.Background())
	if err != nil || len(pendingAfter) != 1 || pendingAfter[0].ProposedSlug != "new-org" {
		t.Fatalf("pending after resubmit=%+v err=%v", pendingAfter, err)
	}

	adminGET := httptest.NewRequest(http.MethodGet, "/admin/organizations", nil)
	adminGET.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	adminRec := httptest.NewRecorder()
	server.newMux().ServeHTTP(adminRec, adminGET)
	if !strings.Contains(adminRec.Body.String(), "New Org") {
		t.Fatalf("platform admin does not see new pending request; body:\n%s", adminRec.Body.String())
	}
}

// lifecycleIdentityStore models Appwrite org + membership + labels for the approve/delete/resubmit path.
type lifecycleIdentityStore struct {
	identitytest.Store
	mu           sync.Mutex
	sessionUsers map[string]AccountUser
	orgs         map[string]identity.Org
	memberships  map[string][]identity.Membership // userID → memberships
	users        map[string]identity.User
}

func newLifecycleIdentityStore(founder AccountUser) *lifecycleIdentityStore {
	s := &lifecycleIdentityStore{
		sessionUsers: map[string]AccountUser{"session-founder-resubmit": founder},
		orgs:         map[string]identity.Org{},
		memberships:  map[string][]identity.Membership{},
		users: map[string]identity.User{
			"user-founder": {
				ID:     "user-founder",
				Email:  "founder@example.com",
				Status: "active",
			},
		},
	}
	s.GetSessionFunc = func(_ context.Context, secret string) (identity.Session, error) {
		if secret == platformAdminSessionValue() {
			return identity.Session{Secret: secret, UserID: "platform-admin", ExpiresAt: time.Now().Add(time.Hour)}, nil
		}
		if _, ok := s.sessionUsers[secret]; ok {
			return identity.Session{Secret: secret, UserID: "user-founder", ExpiresAt: time.Now().Add(time.Hour)}, nil
		}
		return identity.Session{}, identity.ErrUnauthorized
	}
	s.GetCurrentUserFunc = func(ctx context.Context, secret string) (identity.User, error) {
		if secret == platformAdminSessionValue() {
			return identity.User{ID: "platform-admin", Email: "admin@example.com", Status: "active"}, nil
		}
		return s.GetUserByID(ctx, "user-founder")
	}
	s.GetUserByIDFunc = func(_ context.Context, userID string) (identity.User, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		u, ok := s.users[userID]
		if !ok {
			return identity.User{}, identity.ErrNotFound
		}
		out := u
		if mems := s.memberships[userID]; len(mems) > 0 {
			m := mems[0]
			if _, orgOK := s.orgs[m.OrgSlug]; orgOK {
				out.OrgSlug = m.OrgSlug
				out.MembershipID = m.ID
				out.IsOrgAdmin = m.IsOrgAdmin || identity.HasIdentityLabel(out.Labels, identity.IdentityOrgAdminLabel)
			} else {
				// Mirrors appwriteIdentity: unresolved team → not affiliated.
				out.OrgSlug = ""
				out.MembershipID = ""
				out.IsOrgAdmin = identity.HasIdentityLabel(out.Labels, identity.IdentityOrgAdminLabel)
			}
		} else {
			out.OrgSlug = ""
			out.MembershipID = ""
			out.IsOrgAdmin = identity.HasIdentityLabel(out.Labels, identity.IdentityOrgAdminLabel)
		}
		return out, nil
	}
	s.UpdateEmailVerificationFunc = func(_ context.Context, userID string, verified bool) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		u, ok := s.users[userID]
		if !ok {
			return nil
		}
		u.EmailVerified = verified
		s.users[userID] = u
		return nil
	}
	s.ListOrganizationMembershipsFunc = func(_ context.Context, orgSlug string) ([]identity.Membership, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		out := make([]identity.Membership, 0)
		for _, mems := range s.memberships {
			for _, m := range mems {
				if m.OrgSlug == orgSlug {
					out = append(out, m)
				}
			}
		}
		return out, nil
	}
	s.GetOrganizationBySlugFunc = func(_ context.Context, slug string) (*identity.Org, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		org, ok := s.orgs[strings.TrimSpace(slug)]
		if !ok {
			return nil, identity.ErrNotFound
		}
		cp := org
		return &cp, nil
	}
	s.ListOrganizationsPageFunc = func(_ context.Context, _ identity.OrgListOptions) (identity.OrgPage, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		orgs := make([]identity.Org, 0, len(s.orgs))
		for _, org := range s.orgs {
			orgs = append(orgs, org)
		}
		return identity.OrgPage{Organizations: orgs, Total: len(orgs)}, nil
	}
	s.ListOrganizationsFunc = func(_ context.Context) ([]identity.Org, error) {
		page, err := s.ListOrganizationsPageFunc(context.Background(), identity.OrgListOptions{})
		return page.Organizations, err
	}
	s.CreateOrganizationAsAdminFunc = func(_ context.Context, name string) (identity.Org, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		slug := canonifySlug(name)
		org := identity.Org{ID: slug, Slug: slug, Name: strings.TrimSpace(name)}
		s.orgs[slug] = org
		return org, nil
	}
	s.DeleteOrganizationAsAdminFunc = func(_ context.Context, orgSlug string) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		slug := strings.TrimSpace(orgSlug)
		if _, ok := s.orgs[slug]; !ok {
			return identity.ErrNotFound
		}
		delete(s.orgs, slug)
		// Appwrite cascades team memberships on team delete.
		for userID, mems := range s.memberships {
			kept := mems[:0]
			for _, m := range mems {
				if m.OrgSlug != slug {
					kept = append(kept, m)
				}
			}
			s.memberships[userID] = kept
		}
		// Labels are NOT cleared by Appwrite team delete — matches production.
		return nil
	}
	s.AddOrganizationUserByIDAsAdminFunc = func(_ context.Context, orgSlug, userID string, roleSlugs []string, isOrgAdmin bool) (identity.Membership, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		m := identity.Membership{
			ID:         "mem-" + userID,
			UserID:     userID,
			OrgSlug:    orgSlug,
			RoleSlugs:  append([]string(nil), roleSlugs...),
			IsOrgAdmin: isOrgAdmin,
			Confirmed:  true,
		}
		s.memberships[userID] = []identity.Membership{m}
		return m, nil
	}
	s.UpdateUserLabelsFunc = func(_ context.Context, userID string, labels []string) (identity.User, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		u, ok := s.users[userID]
		if !ok {
			return identity.User{}, identity.ErrNotFound
		}
		u.Labels = append([]string(nil), labels...)
		u.IsOrgAdmin = identity.HasIdentityLabel(labels, identity.IdentityOrgAdminLabel)
		s.users[userID] = u
		return u, nil
	}
	s.ListOrganizationUsersFunc = func(_ context.Context, orgSlug string) ([]identity.User, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		out := make([]identity.User, 0)
		for userID, mems := range s.memberships {
			for _, m := range mems {
				if m.OrgSlug != orgSlug {
					continue
				}
				u := s.users[userID]
				u.OrgSlug = orgSlug
				u.IsOrgAdmin = m.IsOrgAdmin || identity.HasIdentityLabel(u.Labels, identity.IdentityOrgAdminLabel)
				out = append(out, u)
			}
		}
		return out, nil
	}
	return s
}

func (s *lifecycleIdentityStore) hasOrg(slug string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.orgs[slug]
	return ok
}

func (s *lifecycleIdentityStore) userAffiliated(userID string) bool {
	u, err := s.GetUserByID(context.Background(), userID)
	if err != nil {
		return false
	}
	return strings.TrimSpace(u.OrgSlug) != ""
}

func (s *lifecycleIdentityStore) snapshot(userID string) identity.User {
	u, _ := s.GetUserByID(context.Background(), userID)
	return u
}
