package main

import (
	"context"
	"errors"
	"fmt"
	"html"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/organization"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/stages"
)

// The console's pages hold parts that the Organization and Stage areas draw.
func consoleSite(t testing.TB) *page.Site {
	t.Helper()
	return pagetest.Site(t, adminTemplateFuncs(), organization.TemplateFuncs(), stages.TemplateFuncs())
}

func consoleCatalogs(t testing.TB) map[string]pagetest.Visitor {
	t.Helper()
	visitors, site := map[string]pagetest.Visitor{}, consoleSite(t)
	for _, language := range page.Languages {
		visitors[language] = pagetest.Visitor{Site: site, Language: language}
	}
	return visitors
}

func consoleVisitor(t testing.TB) pagetest.Visitor {
	t.Helper()
	return consoleCatalogs(t)["en"]
}

func consoleText(t testing.TB, key string, args ...any) string {
	t.Helper()
	return consoleVisitor(t).T(key, args...)
}

func consoleTextInHTML(t testing.TB, key string) string {
	t.Helper()
	return html.EscapeString(consoleText(t, key))
}

// consoleTemplates stands in for the page templates where a test reads only what the
// console puts on them.
func consoleTemplates() string {
	return `
{{define "layout.html"}}NAV {{if eq .Body "platform_admin_body"}}{{template "platform_admin_body" .}}{{end}}{{end}}
{{define "platform_admin_body"}}PLATFORM_ADMIN {{.ActivePanel}} {{len .Organizations}} {{.Confirmation}}{{if .Error}} {{.Error}}{{end}}{{end}}
{{define "admin_console"}}ADMIN_CONSOLE {{.Title}} {{.Subtitle}}{{end}}
{{define "platform_admin_results"}}PLATFORM_ADMIN_RESULTS ORGS {{len .Organizations}} {{.Confirmation}}{{if .Error}} {{.Error}}{{end}}{{end}}
{{define "platform_admin.html"}}{{template "layout.html" .}}{{end}}
`
}

// putConsoleStage is a Stage as the console lists it: its title and its categories.
func putConsoleStage(t *testing.T, a *adminTestArea, at org.Scope, title, category, subCategory string) {
	t.Helper()
	cfg, err := org.ParseOrgConfigYAML(fmt.Appendf(nil, `
id: console-stage
org: %q
timezone: Europe/Rome
domain:
    entities:
        item:
            fields: [label]
stream:
    key: %q
    title: %q
    description: A stage.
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
              roles: [operator]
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
`, at.Org, at.Stream, title, category, subCategory))
	if err != nil {
		t.Fatal(err)
	}
	a.ensureOrgStores()
	if err := errors.Join(
		a.orgConfigs.Put(t.Context(), at, "1", cfg),
		a.orgConfigs.SetActiveVersion(t.Context(), at, "1"),
	); err != nil {
		t.Fatal(err)
	}
}

// seedDemo gives Feragame an Active Config and no Domain staged.
func seedDemo(t *testing.T, a *adminTestArea) {
	t.Helper()
	a.ensureOrgStores()
	if err := a.orgDomains.Put(t.Context(), org.FeragameScope(), org.EmptyDomain()); err != nil {
		t.Fatal(err)
	}
	if _, err := org.SeedDemo(t.Context(), a.orgDomains, a.orgConfigs, org.SeedOptions{SkipEmptyDomainStaging: true}); err != nil {
		t.Fatal(err)
	}
}

type unlistableStreamsStore struct{ org.ConfigStore }

func (unlistableStreamsStore) ListStreams(context.Context, string) ([]string, error) {
	return nil, errors.New("config store down")
}

type brokenStreamConfigs struct {
	org.ConfigStore
	stream string
}

func (s brokenStreamConfigs) ActiveVersion(ctx context.Context, scope org.Scope) (string, error) {
	if scope.Stream == s.stream {
		return "", errors.New("config store down")
	}
	return s.ConfigStore.ActiveVersion(ctx, scope)
}

type brokenStreamDomains struct {
	org.DomainStore
	stream string
}

func (s brokenStreamDomains) GetOpen(ctx context.Context, scope org.Scope) (org.Domain, error) {
	if scope.Stream == s.stream {
		return org.Domain{}, errors.New("domain store down")
	}
	return s.DomainStore.GetOpen(ctx, scope)
}
