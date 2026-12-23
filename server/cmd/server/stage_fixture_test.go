package main

import (
	"cmp"
	"errors"
	"fmt"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

// testStage is a stage of two roles: First starts an item and weighs it, then
// Second reviews it. While an item is not weighed it is "your turn" for First and
// "upcoming" for Second.
type testStage struct {
	Title, Description    string
	Category, SubCategory string
	First, Second         string
}

const testStageYAML = `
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

func putStage(t *testing.T, server *testServer, at org.Scope, stage testStage) {
	t.Helper()
	first, second := cmp.Or(stage.First, "operator"), cmp.Or(stage.Second, "reviewer")
	cfg, err := org.ParseOrgConfigYAML(fmt.Appendf(nil, testStageYAML, at.Org, at.Stream, stage.Title, stage.Description,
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

// putItems replaces the open instances of a testStage: each one is started and
// not weighed.
func putItems(t *testing.T, server *testServer, at org.Scope, ids ...string) {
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
