package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"html"
	"log"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func stageSite(t testing.TB) *page.Site {
	t.Helper()
	return pagetest.Site(t, stageTemplateFuncs())
}

func stageVisitor(t testing.TB, language string) pagetest.Visitor {
	t.Helper()
	return pagetest.Visitor{Site: stageSite(t), Language: language}
}

func stageText(t testing.TB, key string, args ...any) string {
	t.Helper()
	return stageVisitor(t, "en").T(key, args...)
}

func stageTextInHTML(t testing.TB, key string) string {
	t.Helper()
	return html.EscapeString(stageText(t, key))
}

var (
	stageSpaceAfterTag  = regexp.MustCompile(`>\s+`)
	stageSpaceBeforeTag = regexp.MustCompile(`\s+<`)
)

// assertStageHTML ignores how djLint wraps lines.
func assertStageHTML(t testing.TB, body, want string) {
	t.Helper()
	compact := func(s string) string {
		s = strings.Join(strings.Fields(s), " ")
		return stageSpaceBeforeTag.ReplaceAllString(stageSpaceAfterTag.ReplaceAllString(s, ">"), "<")
	}
	if !strings.Contains(compact(body), compact(want)) {
		t.Fatalf("expected %q in HTML (whitespace-insensitive), got:\n%s", want, body)
	}
}

func assertNoScopeCookie(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == "attesta_org_scope" {
			t.Fatalf("must not set attesta_org_scope cookie, got %#v", c)
		}
	}
	for _, h := range rec.Header().Values("Set-Cookie") {
		if strings.Contains(h, "attesta_org_scope") {
			t.Fatalf("must not set attesta_org_scope, Set-Cookie=%q", h)
		}
	}
}

func captureStageLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	logs := &bytes.Buffer{}
	previous := log.Writer()
	log.SetOutput(logs)
	t.Cleanup(func() { log.SetOutput(previous) })
	return logs
}

type unlistableStageConfigs struct{ org.ConfigStore }

func (unlistableStageConfigs) ListStreams(context.Context, string) ([]string, error) {
	return nil, errors.New("config store down")
}

func seedStageCategories(t *testing.T, store taxonomy.Store) {
	t.Helper()
	english := func(name string) localized.Text { return localized.Text{"en": name} }
	err := store.Replace(t.Context(), []taxonomy.Category{
		{Slug: "supply-chain", Names: english("Supply Chain"), Icon: "batch-traceability", SortOrder: 1},
	}, []taxonomy.SubCategory{
		{CategorySlug: "supply-chain", Slug: "procurement", Names: english("Procurement"), Icon: "procurement-workflow", SortOrder: 1, Descriptions: english("PO management")},
		{CategorySlug: "supply-chain", Slug: "order-fulfillment", Names: english("Order Fulfillment"), Icon: "order-fulfillment", SortOrder: 2, Descriptions: english("Ship orders")},
	})
	if err != nil {
		t.Fatalf("Replace: %v", err)
	}
}

// seedStages puts the demo Stages in place, with no work in them.
func seedStages(t *testing.T, server *stagesTestArea) {
	t.Helper()
	server.ensureOrgStores()
	if err := server.orgDomains.Put(t.Context(), org.FeragameScope(), org.EmptyDomain()); err != nil {
		t.Fatal(err)
	}
	if _, err := org.SeedDemo(t.Context(), server.orgDomains, server.orgConfigs, org.SeedOptions{
		SkipEmptyDomainStaging: true,
	}); err != nil {
		t.Fatal(err)
	}
}

// arriveTruck does the first Task of the demo Stage, which opens an instance.
func arriveTruck(t *testing.T, server *stagesTestArea, sessionID string) string {
	t.Helper()
	user, err := server.identity.GetCurrentUser(t.Context(), sessionID)
	if err != nil {
		t.Fatal(err)
	}
	committer := &org.TaskCommitter{
		Domains: server.orgDomains, Configs: server.orgConfigs, Authorizer: org.AllowAllAuthorizer{},
		DPPs: server.orgDPPs, Files: server.orgFiles, Now: server.now,
	}
	arrived, err := committer.Commit(t.Context(), org.FeragameScope(),
		org.OperatorIdentity{UserID: user.Email, DisplayName: user.Email, Org: user.OrgSlug, Roles: user.RoleSlugs},
		org.CommitRequest{
			TaskPath: "intake/truckArrive", Mint: &org.CommitMint{Kind: org.MintKindStartingNew},
			Value: map[string]any{"truckWeight": float64(1000)},
		})
	if err != nil || arrived.JobInstanceID == "" {
		t.Fatalf("commit = %+v, %v", arrived, err)
	}
	return arrived.JobInstanceID
}

// stageFixture is a stage of two roles: First starts an item and weighs it, then
// Second reviews it. While an item is not weighed it is "your turn" for First and
// "upcoming" for Second.
type stageFixture struct {
	Title, Description    string
	Category, SubCategory string
	First, Second         string
}

const stageFixtureYAML = `
id: test-stage
org: %q
timezone: Europe/Rome
domain:
    entities:
        item:
            fields: [label, weight, reviewed]
stream:
    key: %q
    title: %q
    description: %q
    categorySlug: %q
    subCategorySlug: %q
    instance:
        job: work
    steps:
        - job: work
steps:
    work:
        repeatable: true
        title: Work
        startLabel: Start
        instanceId: $.id
        label: $.id
        substeps:
            - id: start
              title: Start
              roles: [%q]
              schema:
                  type: object
                  additionalProperties: false
                  properties:
                      id: {type: string, minLength: 1}
                  required: [id]
              onSubmit:
                  transform:
                      - op: mint
                        entity: item
                        as: item
                        id: $.id
                        set:
                            label: $.id
            - id: weigh
              title: Weigh
              roles: [%q]
              schema:
                  type: object
                  additionalProperties: false
                  properties:
                      weight: {type: number}
                  required: [weight]
              onSubmit:
                  transform:
                      - op: patch
                        entity: item
                        as: item
                        id: $instance.id
                        set:
                            weight: $.weight
            - id: review
              title: Review
              roles: [%q]
              readyWhen: $exists($lookup($domain.item, $instance.id).weight)
              schema:
                  type: object
                  additionalProperties: false
                  properties: {}
              onSubmit:
                  transform:
                      - op: patch
                        entity: item
                        as: item
                        id: $instance.id
                        set:
                            reviewed: "true"
`

func putStageFixture(t *testing.T, server *stagesTestArea, at org.Scope, stage stageFixture) {
	t.Helper()
	first, second := cmp.Or(stage.First, "operator"), cmp.Or(stage.Second, "reviewer")
	cfg, err := org.ParseOrgConfigYAML(fmt.Appendf(nil, stageFixtureYAML, at.Org, at.Stream, stage.Title, stage.Description,
		stage.Category, stage.SubCategory, first, first, second))
	if err != nil {
		t.Fatal(err)
	}
	server.ensureOrgStores()
	if err := errors.Join(
		server.orgConfigs.Put(t.Context(), at, "1", cfg),
		server.orgConfigs.SetActiveVersion(t.Context(), at, "1"),
	); err != nil {
		t.Fatal(err)
	}
}

// putStageItems replaces the open instances of a stageFixture: each one is started and
// not weighed.
func putStageItems(t *testing.T, server *stagesTestArea, at org.Scope, ids ...string) {
	t.Helper()
	domain := org.EmptyDomain()
	domain.Entities["item"] = org.EntityMap{}
	for i, id := range ids {
		domain.Entities["item"][id] = map[string]any{"label": id}
		domain.JobInstances = append(domain.JobInstances, org.JobInstance{JobID: "work", ID: id, Label: id})
		domain.Submissions = append(domain.Submissions, org.Submission{
			JobID: "work", TaskID: "start", JobInstanceID: id,
			Timestamp: fmt.Sprintf("2026-03-01T10:%02d:00Z", i), UserID: "ops@example.com",
		})
	}
	if err := server.orgDomains.Put(t.Context(), at, domain); err != nil {
		t.Fatal(err)
	}
}
