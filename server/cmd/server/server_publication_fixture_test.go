package main

import (
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func seedPlatformAdminTaxonomy(t *testing.T, store taxonomy.Store) {
	t.Helper()
	err := store.Replace(t.Context(), []taxonomy.Category{
		{Slug: "supply-chain", Names: localized.Text{"en": "Supply Chain"}, Icon: "batch-traceability", SortOrder: 1},
	}, []taxonomy.SubCategory{
		{CategorySlug: "supply-chain", Slug: "procurement", Names: localized.Text{"en": "Procurement"}, Icon: "procurement-workflow", SortOrder: 1, Descriptions: localized.Text{"en": "PO management"}},
		{CategorySlug: "supply-chain", Slug: "order-fulfillment", Names: localized.Text{"en": "Order Fulfillment"}, Icon: "order-fulfillment", SortOrder: 2, Descriptions: localized.Text{"en": "Ship orders"}},
	})
	if err != nil {
		t.Fatalf("Replace: %v", err)
	}
}

func seedBilingualTaxonomy(t *testing.T, store taxonomy.Store) {
	t.Helper()
	err := store.Replace(t.Context(), []taxonomy.Category{
		{Slug: "supply-chain", Names: localized.Text{"en": "Supply Chain", "it": "Filiera"}, Icon: "batch-traceability", SortOrder: 1},
	}, []taxonomy.SubCategory{
		{CategorySlug: "supply-chain", Slug: "procurement", Icon: "procurement-workflow", SortOrder: 1,
			Names:        localized.Text{"en": "Procurement", "it": "Approvvigionamento"},
			Descriptions: localized.Text{"en": "Purchase orders", "it": "Ordini di acquisto"}},
	})
	if err != nil {
		t.Fatalf("Replace: %v", err)
	}
}

// publication is for tests of what the Platform Admin publishes and others then see.
// Organization a is called "Org a", and member-session is its admin.
type publication struct {
	*testing.T
	server *testServer
	mux    http.Handler
}

func newPublication(t *testing.T) publication {
	t.Helper()
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	now := time.Now().UTC()
	server := &testServer{
		authorizer: accesstest.Cerbos{},
		store:      taxonomy.NewMemoryStore(),
		identity: accesstest.People(now, map[string]access.User{
			"member-session": {Email: "member@example.com", RoleSlugs: []string{"org-admin"}, OrgSlug: "a"},
		}),
		site: testSite(t),
		now:  func() time.Time { return now },
	}
	server.ensureOrgStores()
	return publication{T: t, server: server, mux: testMux(server)}
}

// stage declares what a store asks of any Config, and of this one its Organization,
// title, sub-category and the Organizations whose Passports it takes.
func (p publication) stage(name, key, title string, at streams.SubCategory, sources ...string) {
	p.Helper()
	inputs := map[string]org.PassportInputSpec{}
	for _, source := range sources {
		inputs[source] = org.PassportInputSpec{From: org.PassportSources{{Org: source, Stream: "s"}}}
	}
	cfg := org.OrgConfig{
		Org:      name,
		Timezone: "Europe/Rome",
		Jobs:     org.OrderedObject{Keys: []string{"work"}, Values: map[string]any{"work": org.Job{Repeatable: true}}},
		Stream: &org.StreamConfig{Key: key, Title: title, CategorySlug: at.Category, SubCategorySlug: at.Slug,
			Instance: org.StreamInstance{Job: "work"}, Steps: []org.StreamStep{{Job: "work"}}},
		DPP: &org.DPPConfig{Subject: org.DPPSubjectConfig{Entity: "item"},
			Identity: org.DPPIdentityConfig{GTIN: "09506000134352", Lot: "$.id", Serial: "$.id"},
			Snapshot: org.DPPSnapshotConfig{Expr: "{}"}},
		Domain: org.DomainConfig{Entities: map[string]org.EntityKindSpec{"item": {Inputs: inputs}}},
	}
	scope := org.Scope{Org: name, Stream: key}
	if err := p.server.orgConfigs.Put(p.Context(), scope, "1", cfg); err != nil {
		p.Fatal(err)
	}
	if err := p.server.orgConfigs.SetActiveVersion(p.Context(), scope, "1"); err != nil {
		p.Fatal(err)
	}
}

func (p publication) publish(ref string, at streams.SubCategory, names localized.Text) streams.Record {
	p.Helper()
	record, err := p.server.streams.SaveText(p.Context(), ref, 0, streams.Text{
		Names: names, Descriptions: localized.Text{"en": "About " + names["en"], "it": "Su " + names["it"]}, SubCategory: at,
	})
	if err != nil {
		p.Fatal(err)
	}
	overview, err := p.server.streams.Overview(p.Context())
	if err != nil {
		p.Fatal(err)
	}
	review, err := overview.Find(record.ID)
	if err != nil {
		p.Fatal(err)
	}
	if record, err = p.server.streams.Publish(p.Context(), record.ID, review.Seen()); err != nil {
		p.Fatal(err)
	}
	return record
}

// shown is the readable form of a page: no entities, and single spaces.
type shown struct{ raw, text string }

var anyTag = regexp.MustCompile(`<[^>]*>`)

func readShown(body string) shown {
	raw := strings.Join(strings.Fields(html.UnescapeString(body)), " ")
	return shown{raw: raw, text: strings.Join(strings.Fields(anyTag.ReplaceAllString(raw, " ")), " ")}
}

// get reads target as session, or without an account when it is empty.
func (p publication) get(target, locale, session string, header ...string) shown {
	p.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.AddCookie(&http.Cookie{Name: localeCookie, Value: locale})
	if session != "" {
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: session})
	}
	for i := 0; i < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	p.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		p.Fatalf("GET %s = %d: %s", target, rec.Code, rec.Body)
	}
	return readShown(rec.Body.String())
}

func adminStreamAddress(ref string) string {
	return "/admin/streams/calculated/" + url.PathEscape(ref)
}
