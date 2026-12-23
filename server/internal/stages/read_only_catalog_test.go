package stages

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

// newCatalogArea lists Bravo before the Organization without a name, so that the order
// of the taxonomy shows.
func newCatalogArea(t *testing.T) *testArea {
	t.Helper()
	server := &testArea{
		store: taxonomy.NewMemoryStore(),
		site:  stageSite(t),
		identity: &identitytest.Store{ListOrganizationsFunc: func(context.Context) ([]identity.Org, error) {
			return []identity.Org{{Slug: "bravo", Name: "Bravo Ltd"}, {Slug: " "}, {Slug: "acme"}}, nil
		}},
	}
	seedStageCategories(t, server.store)
	for _, stage := range []struct{ org, key, title, category, sub string }{
		{"bravo", "ship", "Shipping", "supply-chain", "order-fulfillment"},
		{"acme", "buy", "Buying", "supply-chain", "procurement"},
		{"acme", "loose", "Loose end", "", ""},
		{"acme", "odd", "Odd one", "gone", "gone"},
	} {
		putStageFixture(t, server, org.Scope{Org: stage.org, Stream: stage.key}, stageFixture{
			Title: stage.title, Category: stage.category, SubCategory: stage.sub,
		})
	}
	server.orgConfigs = listsAnUnpublishedStage{server.orgConfigs}
	return server
}

func readOnlyCatalog(server *testArea, query, hxTarget string) (CatalogView, bool, *httptest.ResponseRecorder) {
	req := httptest.NewRequest(http.MethodGet, "/admin/stages?"+query, nil)
	if hxTarget != "" {
		req.Header.Set("HX-Request", "true")
		req.Header.Set("HX-Target", hxTarget)
	}
	rec := httptest.NewRecorder()
	catalog, ok := server.pages().ReadOnlyCatalog(rec, req)
	return catalog, ok, rec
}

func catalogNames(catalog CatalogView) []string {
	var names []string
	for _, stage := range catalog.Results.Streams {
		names = append(names, stage.Card.Name)
	}
	return names
}

func TestReadOnlyCatalogListsEveryStageInTheOrderOfTheTaxonomy(t *testing.T) {
	// A filter in the address counts only when the filter itself asks.
	catalog, ok, rec := readOnlyCatalog(newCatalogArea(t), "category=uncategorized", "")
	if !ok || rec.Body.Len() != 0 {
		t.Fatalf("ok = %t, body = %q; want the catalog and no answer", ok, rec.Body.String())
	}
	if got, want := catalogNames(catalog), []string{"Buying", "Shipping", "Loose end", "Odd one"}; !slices.Equal(got, want) {
		t.Fatalf("stages = %v, want %v", got, want)
	}
	first, second := catalog.Results.Streams[0], catalog.Results.Streams[1]
	if first.Card.Href != "/admin/streams/org/acme/buy/" || first.Startable || first.StartAction != "" {
		t.Fatalf("card = %+v, want a link to the read-only page and no Start", first)
	}
	if first.Card.Organizations[0].Name != "acme" || second.Card.Organizations[0].Name != "Bravo Ltd" {
		t.Fatalf("organizations = %v, %v; want the slug where there is no name", first.Card.Organizations, second.Card.Organizations)
	}
}

func TestReadOnlyCatalogAnswersTheFilterWithThePartItSwaps(t *testing.T) {
	for name, tt := range map[string]struct {
		query, target string
		want, gone    []string
	}{
		"sub-category": {
			query: "category=supply-chain&subCategory=order-fulfillment", target: "platform-admin-stage-catalog",
			want: []string{`id="platform-admin-stage-filter"`, "Shipping"}, gone: []string{"Buying", "Loose end", "<html"},
		},
		"category": {
			query: "category=supply-chain", target: "platform-admin-stage-results",
			want: []string{`id="platform-admin-stage-results"`, "Buying", "Shipping"},
			gone: []string{`id="platform-admin-stage-filter"`, "Loose end", "<html"},
		},
		"uncategorized": {
			query: "category=uncategorized", target: "platform-admin-stage-results",
			want: []string{"Loose end", "Odd one"}, gone: []string{"Buying", "Shipping"},
		},
		"unknown category": {
			query: "category=nothing", target: "platform-admin-stage-results",
			want: []string{"Buying", "Shipping", "Loose end", "Odd one"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, ok, rec := readOnlyCatalog(newCatalogArea(t), tt.query, tt.target)
			if ok || rec.Code != http.StatusOK {
				t.Fatalf("ok = %t, status = %d; want an answer", ok, rec.Code)
			}
			for _, want := range tt.want {
				if !strings.Contains(rec.Body.String(), want) {
					t.Errorf("missing %q in %s", want, rec.Body.String())
				}
			}
			for _, gone := range tt.gone {
				if strings.Contains(rec.Body.String(), gone) {
					t.Errorf("%q must not be in %s", gone, rec.Body.String())
				}
			}
		})
	}
}

type unlistableCategories struct{ taxonomy.Store }

func (unlistableCategories) ListCategories(context.Context) ([]taxonomy.Category, error) {
	return nil, errors.New("category store down")
}

// uncountableDomains has no count of the closed instances, or, when counted says so, one
// closed instance and no answer about how it ended.
type uncountableDomains struct {
	org.DomainStore
	counted bool
}

func (s uncountableDomains) ListClosedJobInstances(context.Context, org.Scope, string, int, int) ([]org.JobInstance, int, error) {
	if !s.counted {
		return nil, 0, errors.New("closed instances down")
	}
	return nil, 1, nil
}

func (s uncountableDomains) AnyOutcome(context.Context, org.Scope) (bool, error) {
	return false, errors.New("outcomes down")
}

func TestReadOnlyCatalogAnswersServerError(t *testing.T) {
	for name, tt := range map[string]struct {
		breakIt func(*testArea)
		log     string
	}{
		"categories": {func(a *testArea) { a.store = unlistableCategories{a.store} }, "category store down"},
		"organizations": {func(a *testArea) {
			a.identity = &identitytest.Store{ListOrganizationsFunc: func(context.Context) ([]identity.Org, error) {
				return nil, errors.New("identity down")
			}}
		}, "identity down"},
		"stages":  {func(a *testArea) { a.orgConfigs = unlistableStageConfigs{a.orgConfigs} }, "config store down"},
		"a stage": {func(a *testArea) { a.orgConfigs = brokenStageConfigs{a.orgConfigs, "buy"} }, "config store down"},
		"open instances": {func(a *testArea) { a.orgDomains = brokenStageDomains{a.orgDomains, "buy"} },
			"domain store down"},
		"closed instances": {func(a *testArea) { a.orgDomains = uncountableDomains{DomainStore: a.orgDomains} },
			"closed instances down"},
		"how they ended": {func(a *testArea) { a.orgDomains = uncountableDomains{a.orgDomains, true} },
			"outcomes down"},
	} {
		t.Run(name, func(t *testing.T) {
			server := newCatalogArea(t)
			// An open Domain with no work, or the cards stop before the closed instances.
			for _, scope := range []org.Scope{{Org: "bravo", Stream: "ship"}, {Org: "acme", Stream: "buy"}} {
				putStageItems(t, server, scope)
			}
			tt.breakIt(server)
			logs := captureStageLog(t)
			_, ok, rec := readOnlyCatalog(server, "", "")
			if ok || rec.Code != http.StatusInternalServerError {
				t.Fatalf("ok = %t, status = %d; want 500", ok, rec.Code)
			}
			if !strings.Contains(logs.String(), "failed to load platform admin stages") || !strings.Contains(logs.String(), tt.log) {
				t.Fatalf("log = %q, want %q", logs, tt.log)
			}
		})
	}
}

func TestReadOnlyCatalogAnswersServerErrorWhenItsPartFailsToDraw(t *testing.T) {
	for _, target := range []string{"platform-admin-stage-catalog", "platform-admin-stage-results"} {
		server := newCatalogArea(t)
		server.site = pagetest.SiteOf(`{{define "other"}}x{{end}}`)
		if _, ok, rec := readOnlyCatalog(server, "", target); ok || rec.Code != http.StatusInternalServerError {
			t.Fatalf("%s: ok = %t, status = %d; want 500", target, ok, rec.Code)
		}
	}
}
