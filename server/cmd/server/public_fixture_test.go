package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func publicVisitor(t testing.TB, language string) pagetest.Visitor {
	t.Helper()
	return pagetest.Visitor{Site: pagetest.Site(t), Language: language}
}

func inEachLanguage(t *testing.T, run func(t *testing.T, locale string)) {
	for _, locale := range page.Languages {
		t.Run(locale, func(t *testing.T) { run(t, locale) })
	}
}

func inEnglish(name string) localized.Text { return localized.Text{"en": name} }

var (
	atProcurement = streams.SubCategory{Category: "supply-chain", Slug: "procurement"}
	atFulfillment = streams.SubCategory{Category: "supply-chain", Slug: "order-fulfillment"}
)

func seedPublicCategories(t *testing.T, store taxonomy.Store) {
	t.Helper()
	err := store.Replace(t.Context(), []taxonomy.Category{
		{Slug: "supply-chain", Names: inEnglish("Supply Chain"), Icon: "batch-traceability", SortOrder: 1},
	}, []taxonomy.SubCategory{
		{CategorySlug: "supply-chain", Slug: "procurement", Names: inEnglish("Procurement"), Icon: "procurement-workflow", SortOrder: 1, Descriptions: inEnglish("PO management")},
		{CategorySlug: "supply-chain", Slug: "order-fulfillment", Names: inEnglish("Order Fulfillment"), Icon: "order-fulfillment", SortOrder: 2, Descriptions: inEnglish("Ship orders")},
	})
	if err != nil {
		t.Fatalf("Replace: %v", err)
	}
}

func capturePublicLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	logs := &bytes.Buffer{}
	previous := log.Writer()
	log.SetOutput(logs)
	t.Cleanup(func() { log.SetOutput(previous) })
	return logs
}

// publicBench publishes Streams and visits them. Organization a is called "Org a" and
// its stage "A".
type publicBench struct {
	*testing.T
	server   *publicTestArea
	words    map[string]pagetest.Visitor
	locale   string
	versions int
}

func newPublicBench(t *testing.T, stages ...string) *publicBench {
	t.Helper()
	store := taxonomy.NewMemoryStore()
	seedPublicCategories(t, store)
	now := time.Now().UTC()
	people := accesstest.People(now, map[string]access.User{
		"member-session": {Email: "member@example.com", RoleSlugs: []string{"org-admin"}, OrgSlug: "a"},
	})
	people.ListOrganizationsFunc = func(context.Context) ([]identity.Org, error) {
		var orgs []identity.Org
		for _, slug := range strings.Fields("a b c d e") {
			orgs = append(orgs, identity.Org{Slug: slug, Name: "Org " + slug})
		}
		return orgs, nil
	}
	words := map[string]pagetest.Visitor{}
	for _, language := range page.Languages {
		words[language] = publicVisitor(t, language)
	}
	server := &publicTestArea{
		authorizer: accesstest.Cerbos{},
		store:      store,
		identity:   people,
		site:       pagetest.Site(t),
		now:        func() time.Time { return now },
	}
	server.ensureOrgStores()
	b := &publicBench{T: t, server: server, words: words, locale: "en"}
	b.put(stages...)
	return b
}

// put declares stages as "a<b,c": a takes from b and c.
func (b *publicBench) put(stages ...string) {
	b.Helper()
	for _, declared := range stages {
		name, sources, _ := strings.Cut(declared, "<")
		inputs := map[string]org.PassportInputSpec{}
		for _, source := range strings.FieldsFunc(sources, func(r rune) bool { return r == ',' }) {
			inputs[source] = org.PassportInputSpec{From: org.PassportSources{{Org: source, Stream: "s"}}}
		}
		b.putConfig(org.OrgConfig{
			Org:    name,
			Stream: &org.StreamConfig{Key: "s", Title: strings.ToUpper(name)},
			DPP:    &org.DPPConfig{Subject: org.DPPSubjectConfig{Entity: "item"}},
			Domain: org.DomainConfig{Entities: map[string]org.EntityKindSpec{"item": {Inputs: inputs}}},
		})
	}
}

func (b *publicBench) putConfig(cfg org.OrgConfig) {
	b.Helper()
	cfg = workingStage(cfg)
	at := org.Scope{Org: cfg.Org, Stream: cfg.Stream.Key}
	// A stored version never changes, so each declaration is its own.
	b.versions++
	version := strconv.Itoa(b.versions)
	if err := b.server.orgConfigs.Put(b.Context(), at, version, cfg); err != nil {
		b.Fatal(err)
	}
	if err := b.server.orgConfigs.SetActiveVersion(b.Context(), at, version); err != nil {
		b.Fatal(err)
	}
}

func (b *publicBench) remove(name string) {
	b.Helper()
	if err := b.server.orgConfigs.DeleteStream(b.Context(), org.Scope{Org: name, Stream: "s"}); err != nil {
		b.Fatal(err)
	}
}

// workingStage adds what a store asks of any Config to one that only declares
// what these tests read: its identity, inputs and Passports.
func workingStage(cfg org.OrgConfig) org.OrgConfig {
	cfg.Timezone = "Europe/Rome"
	cfg.Jobs = org.OrderedObject{Keys: []string{"work"}, Values: map[string]any{"work": org.Job{Repeatable: true}}}
	stream := *cfg.Stream
	stream.Instance = org.StreamInstance{Job: "work"}
	stream.Steps = []org.StreamStep{{Job: "work"}}
	cfg.Stream = &stream
	if cfg.DPP != nil {
		dpp := *cfg.DPP
		dpp.Identity = org.DPPIdentityConfig{GTIN: "09506000134352", Lot: "$.id", Serial: "$.id"}
		dpp.Snapshot = org.DPPSnapshotConfig{Expr: "{}"}
		cfg.DPP = &dpp
	}
	return cfg
}

func (b *publicBench) do(method, target, session string, form url.Values) *httptest.ResponseRecorder {
	b.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.AddCookie(&http.Cookie{Name: "PARAGLIDE_LOCALE", Value: b.locale})
	if session != "" {
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: session})
	}
	rec := httptest.NewRecorder()
	b.server.ServeHTTP(rec, req)
	return rec
}

// visitedPage is the readable form of a response: no entities, and single spaces.
type visitedPage struct{ raw, text string }

// visit is what somebody without an account gets.
func (b *publicBench) visit(target string) visitedPage {
	b.Helper()
	rec := b.do(http.MethodGet, target, "", nil)
	if rec.Code != http.StatusOK {
		b.Fatalf("GET %s = %d: %s", target, rec.Code, rec.Body)
	}
	raw := strings.Join(strings.Fields(html.UnescapeString(rec.Body.String())), " ")
	return visitedPage{raw: raw, text: strings.Join(strings.Fields(regexp.MustCompile(`<[^>]*>`).ReplaceAllString(raw, " ")), " ")}
}

func (b *publicBench) says(p visitedPage, key string, args ...any) {
	b.Helper()
	if want := b.words[b.locale].T(key, args...); !strings.Contains(p.text, want) {
		b.Errorf("%s: page does not say %q:\n%s", b.locale, want, p.text)
	}
}

func (b *publicBench) saysNot(p visitedPage, key string, args ...any) {
	b.Helper()
	if no := b.words[b.locale].T(key, args...); strings.Contains(p.text, no) {
		b.Errorf("%s: page says %q", b.locale, no)
	}
}

// name saves a draft for the Stream with key.
func (b *publicBench) name(key string, at streams.SubCategory, names localized.Text) streams.Record {
	b.Helper()
	record, err := b.server.streams.SaveText(b.Context(), key, 0, streams.Text{
		Names: names, Descriptions: localized.Text{"en": "About " + names["en"], "it": "Su " + names["it"]}, SubCategory: at,
	})
	if err != nil {
		b.Fatal(err)
	}
	return record
}

func (b *publicBench) publish(key string, at streams.SubCategory, names localized.Text) streams.Record {
	b.Helper()
	record := b.name(key, at, names)
	overview, err := b.server.streams.Overview(b.Context())
	if err != nil {
		b.Fatal(err)
	}
	review, err := overview.Find(record.ID)
	if err != nil {
		b.Fatal(err)
	}
	if record, err = b.server.streams.Publish(b.Context(), record.ID, review.Seen()); err != nil {
		b.Fatal(err)
	}
	return record
}

// issue stores n Passports of a stage, one hour apart; product 1 is the oldest.
func (b *publicBench) issue(name string, n int) {
	b.Helper()
	for i := 1; i <= n; i++ {
		err := b.server.orgDPPs.Create(b.Context(), org.DPPRecord{
			Org: name, Stream: "s", SubjectID: fmt.Sprintf("subject-%s-%d", name, i),
			GTIN: "09506000134352", Lot: fmt.Sprintf("%s-lot-%d", name, i), Serial: fmt.Sprintf("%s-serial-%d", name, i),
			ProductName: fmt.Sprintf("Product %s%d.", name, i),
			IssuedAt:    time.Date(2026, 7, 1, i, 0, 0, 0, time.UTC).Format(time.RFC3339),
			Snapshot:    map[string]any{"signedBy": "worker@example.com"},
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}

type unlistablePublicConfigs struct{ org.ConfigStore }

func (unlistablePublicConfigs) ListActive(context.Context) ([]org.ActiveConfig, error) {
	return nil, errors.New("mongo://secret down")
}

type unlistableCategories struct{ taxonomy.Store }

func (unlistableCategories) ListCategories(context.Context) ([]taxonomy.Category, error) {
	return nil, errors.New("mongo://secret down")
}
