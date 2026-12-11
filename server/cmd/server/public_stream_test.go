package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func TestBuildPublicStreamOrganizationsOrdersByFirstStepAppearance(t *testing.T) {
	cfg := RuntimeConfig{
		Workflow: WorkflowDef{
			Steps: []WorkflowStep{
				{StepID: "2", Order: 2, OrganizationSlug: "org-b"},
				{StepID: "1", Order: 1, OrganizationSlug: "org-a"},
				{StepID: "3", Order: 3, OrganizationSlug: "org-a"},
				{StepID: "4", Order: 4, OrganizationSlug: "org-c"},
			},
		},
		Organizations: []WorkflowOrganization{
			{Slug: "org-c", Name: "Charlie Org"},
			{Slug: "org-a", Name: "Alpha Org"},
			{Slug: "org-b", Name: "Bravo Org"},
		},
	}
	got := buildPublicStreamOrganizations(cfg, map[string]string{
		"org-b": "/organization/logo/org-b",
	})
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3 unique orgs", len(got))
	}
	want := []PublicStreamCardOrgView{
		{Name: "Alpha Org", Initials: "AL"},
		{Name: "Bravo Org", LogoURL: "/organization/logo/org-b", Initials: "BR"},
		{Name: "Charlie Org", Initials: "CH"},
	}
	for i := range want {
		if got[i].Name != want[i].Name || got[i].LogoURL != want[i].LogoURL || got[i].Initials != want[i].Initials {
			t.Fatalf("org[%d] = %#v, want %#v", i, got[i], want[i])
		}
	}
}

func TestPublicStreamBodyTemplateRendersOrganizationsAboveRuns(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	view := PublicStreamPageView{
		Header: PublicStreamCardView{Name: "Pilot", PassportEnabled: true},
		Organizations: []PublicStreamCardOrgView{
			{Name: "Alpha Org", LogoURL: "/organization/logo/alpha", Initials: "AO"},
			{Name: "Bravo Org", Initials: "BO"},
		},
		RecentRuns: []PublicStreamRunView{{
			CompletedAt: "2026-07-01 12:00 UTC",
			DigitalLink: "/01/x/10/y/21/z",
		}},
		Blueprint: StreamInstanceDetailView{HideStatus: true},
	}
	if err := tmpl.ExecuteTemplate(&out, "public_stream_body", view); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	orgIdx := strings.Index(body, `id="public-stream-orgs-heading"`)
	runsIdx := strings.Index(body, `id="public-stream-runs-heading"`)
	if orgIdx < 0 || runsIdx < 0 {
		t.Fatalf("expected orgs and runs headings, got: %s", body)
	}
	if orgIdx > runsIdx {
		t.Fatalf("organizations section must appear above runs")
	}
	for _, want := range []string{
		`class="public-stream-aside"`,
		`class="public-stream-section public-stream-orgs"`,
		`class="public-stream-orgs-list"`,
		`class="public-stream-org"`,
		`src="/organization/logo/alpha"`,
		"Alpha Org",
		"Bravo Org",
		`class="public-stream-org-mark"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in body, got: %s", want, body)
		}
	}
}

func TestPublicStreamBodyTemplateHidesOrganizationsWhenEmpty(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	view := PublicStreamPageView{
		Header:    PublicStreamCardView{Name: "No Orgs", PassportEnabled: true},
		Blueprint: StreamInstanceDetailView{HideStatus: true},
	}
	if err := tmpl.ExecuteTemplate(&out, "public_stream_body", view); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	if strings.Contains(body, "public-stream-orgs") || strings.Contains(body, testCatalogT(t, "public_marketing_orgs_heading")) {
		t.Fatalf("orgs section must be hidden when empty, got: %s", body)
	}
}

func TestBuildPublicStreamRunsOnlyCompletedWithDPP(t *testing.T) {
	doneAt := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	def := WorkflowDef{Steps: []WorkflowStep{{Substep: []WorkflowSub{{SubstepID: "1.1"}}}}}

	processes := []Process{
		{ID: primitive.NewObjectID(), Status: processStatusActive, Progress: map[string]ProcessStep{"1_1": {State: "pending"}}},
		{ID: primitive.NewObjectID(), Status: processStatusTerminated, Termination: &ProcessTermination{EndedAt: doneAt}},
		{
			ID:     primitive.NewObjectID(),
			Status: processStatusDone,
			Progress: map[string]ProcessStep{
				"1_1": {State: "done", DoneAt: &doneAt},
			},
			DPP: &ProcessDPP{GTIN: "09506000134352", Lot: "LOT-1", Serial: "SER-1", GeneratedAt: doneAt},
		},
		{
			ID:     primitive.NewObjectID(),
			Status: processStatusDone,
			Progress: map[string]ProcessStep{
				"1_1": {State: "done", DoneAt: ptrTime(doneAt.Add(-time.Hour))},
			},
		},
	}
	// Newest-first input: builder must preserve ListRecent order among DPP completed only.
	ordered := []Process{processes[2], processes[3], processes[0], processes[1]}
	runs := buildPublicStreamRuns(def, ordered)
	if len(runs) != 1 {
		t.Fatalf("len = %d, want 1 DPP completed", len(runs))
	}
	if runs[0].DigitalLink != digitalLinkURL("09506000134352", "LOT-1", "SER-1") {
		t.Fatalf("DigitalLink = %q", runs[0].DigitalLink)
	}
	if runs[0].CompletedAt == "" {
		t.Fatal("expected CompletedAt")
	}
	if want := doneAt.UTC().Format(time.RFC3339); runs[0].CompletedAtISO != want {
		t.Fatalf("CompletedAtISO = %q, want %q", runs[0].CompletedAtISO, want)
	}
}

func TestBuildPublicStreamRunsRespectsCap(t *testing.T) {
	def := WorkflowDef{}
	doneAt := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	var processes []Process
	for i := 0; i < publicStreamRecentRunLimit+3; i++ {
		at := doneAt.Add(-time.Duration(i) * time.Hour)
		processes = append(processes, Process{
			ID:       primitive.NewObjectID(),
			Status:   processStatusDone,
			Progress: map[string]ProcessStep{"1_1": {State: "done", DoneAt: &at}},
			DPP: &ProcessDPP{
				GTIN: "09506000134352", Lot: "LOT-1",
				Serial: fmt.Sprintf("SER-%d", i), GeneratedAt: at,
			},
		})
	}
	runs := buildPublicStreamRuns(def, processes)
	if len(runs) != publicStreamRecentRunLimit {
		t.Fatalf("len = %d, want %d", len(runs), publicStreamRecentRunLimit)
	}
}

func TestBuildPublicStreamBlueprintIsReadOnly(t *testing.T) {
	server := &Server{tmpl: parseTestTemplates(t), store: NewMemoryStore()}
	cfg, err := parseRuntimeConfigData("wf.yaml", []byte(minimalCategorizedWorkflowYAML("")))
	if err != nil {
		t.Fatal(err)
	}
	view := server.buildPublicStreamBlueprint(t.Context(), cfg, "wf")
	if !view.HideStatus {
		t.Fatal("expected HideStatus")
	}
	if view.CanTerminate || view.TerminateAction != "" {
		t.Fatalf("must not expose terminate, got %#v", view)
	}
	if len(view.Timeline) == 0 {
		t.Fatal("expected timeline steps")
	}
	for _, step := range view.Timeline {
		if !step.Expanded {
			t.Fatalf("public blueprint steps should be expanded, got step %#v", step.Summary)
		}
		for _, sub := range step.Substeps {
			if sub.Body == nil || !sub.Body.ReadOnly {
				t.Fatalf("substep body must be read-only, got %#v", sub.Body)
			}
		}
	}
}

func TestPublicStreamBodyTemplateRendersSections(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	view := PublicStreamPageView{
		PageBase: PageBase{Body: "public_stream_body"},
		HomeHref: "/?category=supply-chain&subCategory=procurement",
		Header: PublicStreamCardView{
			Name:            "Pilot Workflow",
			Description:     "Gallium batches",
			PassportEnabled: true,
			StepCount:       3,
			RoleCount:       5,
		},
		RecentRuns: []PublicStreamRunView{{
			CompletedAt: "2026-07-01 12:00 UTC",
			DigitalLink: "/01/09506000134352/10/LOT-1/21/SER-1",
		}},
		Blueprint: StreamInstanceDetailView{
			HideStatus: true,
			Timeline: []TimelineStep{{
				Summary: StepSummaryView{StepID: "1", Title: "Step 1"},
				Substeps: []TimelineSubstep{{
					SubstepID: "1.1", Title: "Input",
					Body: &SubstepBodyView{Mode: "preview", Title: "Input", ReadOnly: true, ReasonKey: "public_stream_preview_readonly_reason"},
				}},
			}},
		},
	}
	if err := tmpl.ExecuteTemplate(&out, "public_stream_body", view); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`class="public-stream"`,
		`class="back-link"`,
		`href="/?category=supply-chain&amp;subCategory=procurement"`,
		"Pilot Workflow",
		"Gallium batches",
		testCatalogT(t, "public_marketing_recent_runs_heading"),
		testCatalogT(t, "public_marketing_workflow_heading"),
		`class="public-stream-runs-list"`,
		`href="/01/09506000134352/10/LOT-1/21/SER-1"`,
		"2026-07-01 12:00 UTC",
		`class="stream-timeline-list"`,
		`class="public-stream-metrics"`,
		testCatalogT(t, "public_marketing_metric_steps_other", "count", 3),
		testCatalogT(t, "public_marketing_metric_roles_other", "count", 5),
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in body, got: %s", want, body)
		}
	}
	for _, mustNot := range []string{
		`action=`,
		"/instance/start",
		"/terminate",
		"Sign in to run",
		"Open in workspace",
		`public-stream-run-card`,
	} {
		if strings.Contains(body, mustNot) {
			t.Fatalf("must not contain %q, got: %s", mustNot, body)
		}
	}
}

func TestPublicStreamBodyTemplateHidesRunsWithoutDPP(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	view := PublicStreamPageView{
		Header: PublicStreamCardView{Name: "No DPP", PassportEnabled: false},
		RecentRuns: []PublicStreamRunView{{
			CompletedAt: "2026-07-01 12:00 UTC",
			DigitalLink: "/01/x/10/y/21/z",
		}},
		Blueprint: StreamInstanceDetailView{HideStatus: true},
	}
	if err := tmpl.ExecuteTemplate(&out, "public_stream_body", view); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	if strings.Contains(body, testCatalogT(t, "public_marketing_recent_runs_heading")) || strings.Contains(body, "public-stream-runs") {
		t.Fatalf("runs section must be hidden without DPP, got: %s", body)
	}
}

func TestPublicStreamBodyTemplateEmptyRuns(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	view := PublicStreamPageView{
		Header:    PublicStreamCardView{Name: "Empty Runs", PassportEnabled: true},
		Blueprint: StreamInstanceDetailView{HideStatus: true},
	}
	if err := tmpl.ExecuteTemplate(&out, "public_stream_body", view); err != nil {
		t.Fatalf("render: %v", err)
	}
	if !strings.Contains(out.String(), testCatalogT(t, "public_marketing_empty_runs_title")) {
		t.Fatalf("expected empty copy, got: %s", out.String())
	}
	if !strings.Contains(out.String(), `class="empty-state"`) {
		t.Fatalf("expected empty state, got: %s", out.String())
	}
}

func TestHandlePublicStreamOK(t *testing.T) {
	tempDir := t.TempDir()
	yaml := strings.Replace(
		minimalCategorizedWorkflowYAML("  categorySlug: supply-chain\n  subCategorySlug: procurement\n"),
		`name: "Workflow"`,
		`name: "Pilot Workflow"`,
		1,
	)
	yaml += "dpp:\n  enabled: true\n  gtin: \"09506000134352\"\n"
	if err := os.WriteFile(filepath.Join(tempDir, "pilot.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	store := NewMemoryStore()
	key := mustPackCatalogKey(t, store, tempDir, "Pilot Workflow")
	seedPlatformAdminTaxonomy(t, store)
	doneAt := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	store.SeedProcess(Process{
		ID:          primitive.NewObjectID(),
		WorkflowKey: key,
		Status:      processStatusDone,
		CreatedAt:   doneAt,
		Progress:    map[string]ProcessStep{"1_1": {State: "done", DoneAt: &doneAt}},
		DPP:         &ProcessDPP{GTIN: "09506000134352", Lot: "LOT-1", Serial: "SER-1", GeneratedAt: doneAt},
	})
	store.SeedProcess(Process{
		ID:          primitive.NewObjectID(),
		WorkflowKey: key,
		Status:      processStatusActive,
		CreatedAt:   doneAt,
		Progress:    map[string]ProcessStep{"1_1": {State: "pending"}},
	})
	server := &Server{store: store, configDir: tempDir, tmpl: parseTestTemplates(t)}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/streams/"+key, nil)
	server.handlePublicStream(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Pilot Workflow",
		testCatalogT(t, "public_marketing_recent_runs_heading"),
		`href="/01/09506000134352/10/LOT-1/21/SER-1"`,
		testCatalogT(t, "public_marketing_workflow_heading"),
		`href="/?category=supply-chain&amp;subCategory=procurement"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q, got: %s", want, body)
		}
	}
	if strings.Contains(body, "/instance/start") || strings.Contains(body, "Sign in to run") {
		t.Fatalf("unexpected CTA/actions in body")
	}
}

func TestHandlePublicStreamHomeHrefUncategorized(t *testing.T) {
	tempDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(tempDir, "pilot.yaml"), []byte(minimalCategorizedWorkflowYAML("")), 0o644)
	store := NewMemoryStore()
	key := mustPackCatalogKey(t, store, tempDir, "Workflow")
	server := &Server{store: store, configDir: tempDir, tmpl: parseTestTemplates(t)}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/streams/"+key, nil)
	server.handlePublicStream(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `class="back-link" href="/"`) {
		t.Fatalf("expected Home href=/, got: %s", body)
	}
	if strings.Contains(body, "category=") {
		t.Fatalf("uncategorized stream must not filter Home href, got: %s", body)
	}
}

func TestHandlePublicStreamUnknownKey404(t *testing.T) {
	server := &Server{store: NewMemoryStore(), configDir: t.TempDir(), tmpl: parseTestTemplates(t)}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/streams/missing", nil)
	server.handlePublicStream(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestHandlePublicStreamRejectsNestedPath(t *testing.T) {
	tempDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(tempDir, "pilot.yaml"), []byte(minimalCategorizedWorkflowYAML("")), 0o644)
	store := NewMemoryStore()
	key := mustPackCatalogKey(t, store, tempDir, "Workflow")
	server := &Server{store: store, configDir: tempDir, tmpl: parseTestTemplates(t)}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/streams/"+key+"/instance/abc", nil)
	server.handlePublicStream(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
}

func TestHandlePublicStreamTrailingSlashOK(t *testing.T) {
	tempDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(tempDir, "pilot.yaml"), []byte(minimalCategorizedWorkflowYAML("")), 0o644)
	store := NewMemoryStore()
	key := mustPackCatalogKey(t, store, tempDir, "Workflow")
	server := &Server{store: store, configDir: tempDir, tmpl: parseTestTemplates(t)}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/streams/"+key+"/", nil)
	server.handlePublicStream(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func TestNewMuxPublicStreamAndPublicPartialCoexist(t *testing.T) {
	tempDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(tempDir, "pilot.yaml"), []byte(minimalCategorizedWorkflowYAML(
		"  categorySlug: supply-chain\n  subCategorySlug: procurement\n",
	)), 0o644)
	store := NewMemoryStore()
	key := mustPackCatalogKey(t, store, tempDir, "Workflow")
	seedPlatformAdminTaxonomy(t, store)
	server := &Server{store: store, configDir: tempDir, tmpl: parseTestTemplates(t)}
	mux := server.newMux()

	recPage := httptest.NewRecorder()
	mux.ServeHTTP(recPage, httptest.NewRequest(http.MethodGet, "/streams/"+key, nil))
	if recPage.Code != http.StatusOK {
		t.Fatalf("page status = %d", recPage.Code)
	}

	recPartial := httptest.NewRecorder()
	mux.ServeHTTP(recPartial, httptest.NewRequest(http.MethodGet, "/streams/public?category=supply-chain&subCategory=procurement", nil))
	if recPartial.Code != http.StatusOK {
		t.Fatalf("partial status = %d", recPartial.Code)
	}
	if !strings.Contains(recPartial.Body.String(), `id="public-home-stream-results"`) {
		t.Fatalf("partial body missing results root: %s", recPartial.Body.String())
	}
}

func TestHandlePublicStreamMethodAndPathGuards(t *testing.T) {
	server := &Server{store: NewMemoryStore(), configDir: t.TempDir(), tmpl: parseTestTemplates(t)}

	rec := httptest.NewRecorder()
	server.handlePublicStream(rec, httptest.NewRequest(http.MethodPost, "/streams/any", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d", rec.Code)
	}

	for _, path := range []string{"/streams", "/streams/", "/streams/public", "/streams/a/b"} {
		rec = httptest.NewRecorder()
		server.handlePublicStream(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s status = %d, want 404", path, rec.Code)
		}
	}
}

func TestPublicStreamCardOrganizationsSkipsEmpty(t *testing.T) {
	orgs, overflow := publicStreamCardOrganizations([]WorkflowOrganization{
		{Slug: "", Name: ""},
		{Slug: "alpha", Name: ""},
		{Slug: "bravo", Name: "Bravo"},
	}, map[string]string{"bravo": "/logo/bravo"})
	if overflow != 0 {
		t.Fatalf("overflow = %d", overflow)
	}
	if len(orgs) != 2 {
		t.Fatalf("orgs = %#v", orgs)
	}
	if orgs[0].Name != "alpha" || orgs[1].LogoURL != "/logo/bravo" {
		t.Fatalf("orgs = %#v", orgs)
	}
}

func TestProcessCompletedAtFallbacks(t *testing.T) {
	if !processCompletedAt(nil).IsZero() {
		t.Fatal("nil process should be zero")
	}
	if !processCompletedAt(&Process{}).IsZero() {
		t.Fatal("empty process should be zero")
	}
	gen := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	got := processCompletedAt(&Process{DPP: &ProcessDPP{GeneratedAt: gen}, Progress: map[string]ProcessStep{"1_1": {}}})
	if !got.Equal(gen) {
		t.Fatalf("got %v want DPP GeneratedAt", got)
	}
}

type failingListRecentProcessesStore struct {
	*MemoryStore
	failOnCall int
	calls      int
	err        error
}

func (s *failingListRecentProcessesStore) ListRecentProcessesByWorkflow(ctx context.Context, workflowKey string, limit int64) ([]Process, error) {
	s.calls++
	if s.failOnCall > 0 && s.calls == s.failOnCall {
		return nil, s.err
	}
	return s.MemoryStore.ListRecentProcessesByWorkflow(ctx, workflowKey, limit)
}

func TestHandlePublicStreamProcessListError(t *testing.T) {
	tempDir := t.TempDir()
	yaml := minimalCategorizedWorkflowYAML("") + "dpp:\n  enabled: true\n  gtin: \"09506000134352\"\n"
	if err := os.WriteFile(filepath.Join(tempDir, "pilot.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	store := &failingListRecentProcessesStore{
		MemoryStore: NewMemoryStore(),
		failOnCall:  2,
		err:         errors.New("list failed"),
	}
	seedPlatformAdminTaxonomy(t, store.MemoryStore)
	key := mustPackCatalogKey(t, store, tempDir, "Workflow")
	server := &Server{store: store, configDir: tempDir, tmpl: parseTestTemplates(t)}
	rec := httptest.NewRecorder()
	server.handlePublicStream(rec, httptest.NewRequest(http.MethodGet, "/streams/"+key, nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHandlePublicStreamSignedInUsesPageBaseForUser(t *testing.T) {
	tempDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(tempDir, "pilot.yaml"), []byte(minimalCategorizedWorkflowYAML("")), 0o644); err != nil {
		t.Fatal(err)
	}
	store := NewMemoryStore()
	key := mustPackCatalogKey(t, store, tempDir, "Workflow")
	seedPlatformAdminTaxonomy(t, store)
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	server := &Server{store: store, configDir: tempDir, tmpl: parseTestTemplates(t), identity: &fakeIdentityStore{}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/streams/"+key, nil)
	req.AddCookie(&http.Cookie{Name: "attesta_session", Value: platformAdminSessionValue()})
	server.handlePublicStream(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestBuildPublicStreamOrganizationsSkipsBlankSlug(t *testing.T) {
	got := buildPublicStreamOrganizations(RuntimeConfig{
		Workflow: WorkflowDef{Steps: []WorkflowStep{
			{StepID: "1", Order: 1, OrganizationSlug: "  "},
			{StepID: "2", Order: 2, OrganizationSlug: "org-a"},
		}},
		Organizations: []WorkflowOrganization{{Slug: "org-a", Name: "Alpha"}},
	}, nil)
	if len(got) != 1 || got[0].Name != "Alpha" {
		t.Fatalf("got %#v", got)
	}
}

func TestHandlePublicStreamCardViewListError(t *testing.T) {
	tempDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(tempDir, "pilot.yaml"), []byte(minimalCategorizedWorkflowYAML("")), 0o644); err != nil {
		t.Fatal(err)
	}
	store := &failingListRecentProcessesStore{
		MemoryStore: NewMemoryStore(),
		failOnCall:  1,
		err:         errors.New("card list failed"),
	}
	seedPlatformAdminTaxonomy(t, store.MemoryStore)
	key := mustPackCatalogKey(t, store, tempDir, "Workflow")
	server := &Server{store: store, configDir: tempDir, tmpl: parseTestTemplates(t)}
	rec := httptest.NewRecorder()
	server.handlePublicStream(rec, httptest.NewRequest(http.MethodGet, "/streams/"+key, nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestBuildPublicStreamRunsSkipsIncompleteDPP(t *testing.T) {
	doneAt := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	def := WorkflowDef{Steps: []WorkflowStep{{Substep: []WorkflowSub{{SubstepID: "1.1"}}}}}
	runs := buildPublicStreamRuns(def, []Process{{
		ID:       primitive.NewObjectID(),
		Status:   processStatusDone,
		Progress: map[string]ProcessStep{"1_1": {State: "done", DoneAt: &doneAt}},
		DPP:      &ProcessDPP{GTIN: "09506000134352", Lot: "", Serial: "SER", GeneratedAt: doneAt},
	}})
	if len(runs) != 0 {
		t.Fatalf("runs = %#v, want empty for incomplete DPP", runs)
	}
}
