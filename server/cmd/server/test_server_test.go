package main

import (
	"net/http"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/router"
	"github.com/CLOSERPROJECT/attesta/server/internal/signing"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

// testServer is the parts of a server whose records are in memory, and the two stores
// that those parts keep to themselves.
type testServer struct {
	parts
	taxonomy taxonomy.Store
	requests affiliation.Store
}

// newTestServer has nobody but people and, with accesstest.PlatformAdminSession, the
// Platform Admin. Of the environment it takes nothing, so no shell can change a test.
func newTestServer(t *testing.T, at time.Time, people identity.Store) *testServer {
	t.Helper()
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	clock := func() time.Time { return at }
	categories, requests, records := taxonomy.NewMemoryStore(), affiliation.NewMemoryStore(), memoryRecords()
	catalog := streams.NewCatalog(records.configs, streams.NewMemoryRecords())
	return &testServer{
		taxonomy: categories,
		requests: requests,
		parts: parts{
			settings:       settings{maxFileBytes: 25 << 20, signing: new(signing.Keys)},
			site:           pagetest.Site(t, areaTemplateFuncs()...),
			people:         people,
			members:        affiliation.New(people, requests, &mail.Recorder{}, clock, nil),
			categories:     taxonomy.New(categories, page.Languages, catalog.UsedSubCategories),
			records:        records,
			catalog:        catalog,
			mayOpenConsole: accesstest.Cerbos{},
			mayDoTask:      org.AllowAllAuthorizer{},
			effects:        taskEffects(nil),
			now:            clock,
		},
	}
}

func (s *testServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	router.New(assemble(s.parts)...).ServeHTTP(w, r)
}

// says is a message in English.
func (s *testServer) says(key string, args ...any) string {
	return pagetest.Visitor{Site: s.site, Language: "en"}.T(key, args...)
}

func memoryRecords() orgRecords {
	return orgRecords{
		configs:   org.NewMemoryConfigStore(),
		domains:   org.NewMemoryDomainStore(),
		links:     org.NewMemoryLinkStore(),
		passports: org.NewMemoryDPPStore(),
		files:     org.NewMemoryFileStore(),
		changes:   org.NewDomainChangeHub(),
	}
}

func seedCategories(t *testing.T, store taxonomy.Store) {
	t.Helper()
	err := store.Replace(t.Context(), []taxonomy.Category{
		{Slug: "supply-chain", Names: localized.Text{"en": "Supply Chain"}, Icon: "batch-traceability", SortOrder: 1},
	}, []taxonomy.SubCategory{
		{CategorySlug: "supply-chain", Slug: "procurement", Names: localized.Text{"en": "Procurement"}, Icon: "procurement-workflow", SortOrder: 1, Descriptions: localized.Text{"en": "PO management"}},
		{CategorySlug: "supply-chain", Slug: "order-fulfillment", Names: localized.Text{"en": "Order Fulfillment"}, Icon: "order-fulfillment", SortOrder: 2, Descriptions: localized.Text{"en": "Ship orders"}},
	})
	if err != nil {
		t.Fatal(err)
	}
}

// publish shows everybody the Stream that ends in stage, in supply-chain/procurement.
func publish(t *testing.T, server *testServer, stage string, text streams.Text) {
	t.Helper()
	text.SubCategory = streams.SubCategory{Category: "supply-chain", Slug: "procurement"}
	record, err := server.catalog.SaveText(t.Context(), stage, 0, text)
	if err != nil {
		t.Fatal(err)
	}
	overview, err := server.catalog.Overview(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	review, err := overview.Find(record.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := server.catalog.Publish(t.Context(), record.ID, review.Seen()); err != nil {
		t.Fatal(err)
	}
}
