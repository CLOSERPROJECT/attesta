package main

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"

	"github.com/CLOSERPROJECT/attesta/server/internal/stages"
)

// adminStreamsBench drives the pages as a browser does: it posts the hidden inputs of
// the forms that a page shows. Organization a is called "Org a" and its stage "A".
type adminStreamsBench struct {
	*testing.T
	server   *Server
	mux      http.Handler
	store    taxonomy.Store
	cats     map[string]pagetest.Visitor
	locale   string
	versions int
}

func newAdminStreamsBench(t *testing.T, stages ...string) *adminStreamsBench {
	t.Helper()
	t.Setenv("ADMIN_EMAIL", "admin@example.com")
	t.Setenv("ADMIN_PASSWORD", "change-me")
	cats := loadTestCatalogs(t)
	store := taxonomy.NewMemoryStore()
	seedPlatformAdminTaxonomy(t, store)
	now := time.Now().UTC()
	idp := accesstest.People(now, map[string]access.User{
		"member-session": {Email: "member@example.com", RoleSlugs: []string{"org-admin"}, OrgSlug: "a"},
	})
	idp.ListOrganizationsFunc = func(context.Context) ([]identity.Org, error) {
		var orgs []identity.Org
		for _, slug := range strings.Fields("a b c d e") {
			orgs = append(orgs, identity.Org{Slug: slug, Name: "Org " + slug})
		}
		return orgs, nil
	}
	server := &Server{
		authorizer: accesstest.Cerbos{},
		store:      store,
		identity:   idp,
		site:       testSite(t),
		orgConfigs: org.NewMemoryConfigStore(),
		now:        func() time.Time { return now },
	}
	b := &adminStreamsBench{T: t, server: server, mux: testMux(server), store: store, cats: cats, locale: "en"}
	b.put(stages...)
	return b
}

// put declares stages as "a<b,c": a takes from b and c.
func (b *adminStreamsBench) put(stages ...string) {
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

// declaredStage adds what a store asks of any Config to one that only declares
// what these tests read: its identity, inputs and Passports.
func declaredStage(cfg org.OrgConfig) org.OrgConfig {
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

func (b *adminStreamsBench) putConfig(cfg org.OrgConfig) {
	b.Helper()
	cfg = declaredStage(cfg)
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

func (b *adminStreamsBench) remove(name string) {
	b.Helper()
	if err := b.server.orgConfigs.DeleteStream(b.Context(), org.Scope{Org: name, Stream: "s"}); err != nil {
		b.Fatal(err)
	}
}

func (b *adminStreamsBench) do(method, target, session string, form url.Values) *httptest.ResponseRecorder {
	b.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.AddCookie(&http.Cookie{Name: localeCookie, Value: b.locale})
	if session != "" {
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: session})
	}
	rec := httptest.NewRecorder()
	b.mux.ServeHTTP(rec, req)
	return rec
}

// page is the readable form of a response: no entities, and single spaces.
type shownPage struct{ raw, text string }

func readPage(rec *httptest.ResponseRecorder) shownPage {
	raw := strings.Join(strings.Fields(html.UnescapeString(rec.Body.String())), " ")
	return shownPage{raw: raw, text: strings.Join(strings.Fields(regexp.MustCompile(`<[^>]*>`).ReplaceAllString(raw, " ")), " ")}
}

func (b *adminStreamsBench) get(target string) shownPage {
	b.Helper()
	rec := b.do(http.MethodGet, target, accesstest.PlatformAdminSession(), nil)
	if rec.Code != http.StatusOK {
		b.Fatalf("GET %s = %d: %s", target, rec.Code, rec.Body)
	}
	return readPage(rec)
}

func (b *adminStreamsBench) post(ref string, form url.Values) (*httptest.ResponseRecorder, shownPage) {
	b.Helper()
	rec := b.do(http.MethodPost, adminStreamPath(ref), accesstest.PlatformAdminSession(), form)
	return rec, readPage(rec)
}

func (b *adminStreamsBench) says(p shownPage, key string, args ...any) {
	b.Helper()
	if want := b.cats[b.locale].T(key, args...); !strings.Contains(p.text, want) {
		b.Errorf("%s: page does not say %q:\n%s", b.locale, want, p.text)
	}
}

func (b *adminStreamsBench) saysNot(p shownPage, key string, args ...any) {
	b.Helper()
	if no := b.cats[b.locale].T(key, args...); strings.Contains(p.text, no) {
		b.Errorf("%s: page says %q", b.locale, no)
	}
}

var (
	formTag  = regexp.MustCompile(`(?s)<form method="post" action="([^"]*)".*?</form>`)
	inputTag = regexp.MustCompile(`<input type="hidden" name="([^"]*)" value="([^"]*)"`)
)

// form finds the form whose hidden inputs include all of the given pairs.
func (b *adminStreamsBench) form(p shownPage, pairs ...string) (ref string, form url.Values, ok bool) {
	for _, f := range formTag.FindAllStringSubmatch(p.raw, -1) {
		form = url.Values{}
		for _, input := range inputTag.FindAllStringSubmatch(f[0], -1) {
			form.Set(input[1], input[2])
		}
		ref, _ = url.PathUnescape(strings.TrimPrefix(f[1], adminStreamPath("")))
		matches := true
		for i := 0; i < len(pairs); i += 2 {
			matches = matches && form.Get(pairs[i]) == pairs[i+1]
		}
		if matches {
			return ref, form, true
		}
	}
	return "", nil, false
}

// act submits an action with the tick set and expects the redirect.
func (b *adminStreamsBench) act(target, intent string, pairs ...string) shownPage {
	b.Helper()
	ref, form, ok := b.form(b.get(target), append([]string{"intent", intent}, pairs...)...)
	if !ok {
		b.Fatalf("%s offers no %s", target, intent)
	}
	form.Set("agreed", "1")
	return b.redirected(b.post(ref, form))
}

func (b *adminStreamsBench) redirected(rec *httptest.ResponseRecorder, p shownPage) shownPage {
	b.Helper()
	if rec.Code != http.StatusSeeOther {
		b.Fatalf("status = %d, want a redirect: %s", rec.Code, p.text)
	}
	return b.get(rec.Header().Get("Location"))
}

func textForm(revision, name string) url.Values {
	return url.Values{"intent": {"save"}, "locale": {"en"}, "revision": {revision}, "name_en": {name}, "description_en": {""}, "sub_category": {"supply-chain/procurement"}}
}

// named saves a draft and returns its record.
func (b *adminStreamsBench) named(ref, name string) streams.Record {
	b.Helper()
	b.redirected(b.post(ref, textForm("0", name)))
	return b.record(name)
}

func (b *adminStreamsBench) published(ref, name string) streams.Record {
	b.Helper()
	record := b.named(ref, name)
	b.act(adminStreamPath(record.ID), "publish")
	return b.record(name)
}

func (b *adminStreamsBench) record(name string) streams.Record {
	b.Helper()
	overview, err := b.server.streams.Overview(b.Context())
	if err != nil {
		b.Fatal(err)
	}
	for _, r := range overview.Reviews {
		if r.Record.Names["en"] == name {
			return r.Record
		}
	}
	b.Fatalf("no record named %q", name)
	return streams.Record{}
}

func (b *adminStreamsBench) publicStages(name string) string {
	b.Helper()
	published, err := b.server.streams.Published(b.Context())
	if err != nil {
		b.Fatal(err)
	}
	for _, p := range published {
		if p.Names["en"] == name {
			var out []string
			for _, s := range p.Stages {
				out = append(out, s.Scope.Org)
			}
			return strings.Join(out, " ")
		}
	}
	return "not public"
}

// visit is what somebody without an account gets.
func (b *adminStreamsBench) visit(target string) shownPage {
	b.Helper()
	rec := b.do(http.MethodGet, target, "", nil)
	if rec.Code != http.StatusOK {
		b.Fatalf("GET %s = %d: %s", target, rec.Code, rec.Body)
	}
	return readPage(rec)
}

func (b *adminStreamsBench) publish(key string, at streams.SubCategory, names localized.Text) streams.Record {
	b.Helper()
	b.server.ensureOrgStores()
	record, err := b.server.streams.SaveText(b.Context(), key, 0, streams.Text{
		Names: names, Descriptions: localized.Text{"en": "About " + names["en"], "it": "Su " + names["it"]}, SubCategory: at,
	})
	if err != nil {
		b.Fatal(err)
	}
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

func english(name string) localized.Text { return localized.Text{"en": name} }

// issue stores n Passports of a stage, one hour apart; product 1 is the oldest.
func (b *adminStreamsBench) issue(name string, n int) {
	b.Helper()
	b.server.ensureOrgStores()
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

var productName = regexp.MustCompile(`<a class="public-stream-product-name" href="([^"]*)"> ([^<]*) </a>`)

func products(p shownPage) string {
	var names []string
	for _, m := range productName.FindAllStringSubmatch(p.raw, -1) {
		names = append(names, m[2])
	}
	return strings.Join(names, " ")
}

var procurement = streams.SubCategory{Category: "supply-chain", Slug: "procurement"}

func inBothLocales(t *testing.T, run func(t *testing.T, locale string)) {
	for _, locale := range page.Languages {
		t.Run(locale, func(t *testing.T) { run(t, locale) })
	}
}

func TestAdminStreamsOnlyForPlatformAdmins(t *testing.T) {
	b := newAdminStreamsBench(t, "a")
	record := b.named("a--s", "Glass")
	for _, target := range []string{"/admin/streams", adminStreamPath(record.ID), adminStreamPath("missing")} {
		if rec := b.do(http.MethodGet, target, "member-session", nil); rec.Code != http.StatusForbidden {
			t.Errorf("GET %s as a member = %d, want 403", target, rec.Code)
		}
		if rec := b.do(http.MethodGet, target, "", nil); rec.Code != http.StatusSeeOther {
			t.Errorf("GET %s without a session = %d, want the login page", target, rec.Code)
		}
	}
	for _, intent := range []string{"save", "switch-it", "publish", "confirm", "split", "merge", "unpublish"} {
		form := textForm("1", "Stolen")
		form.Set("intent", intent)
		if rec := b.do(http.MethodPost, adminStreamPath(record.ID), "member-session", form); rec.Code != http.StatusForbidden {
			t.Errorf("%s as a member = %d, want 403", intent, rec.Code)
		}
	}
	b.record("Glass")
}

func TestAdminStreamsAddresses(t *testing.T) {
	b := newAdminStreamsBench(t, "a")
	for _, tc := range []struct {
		method, target string
		want           int
	}{
		{"GET", adminStreamPath("missing"), http.StatusNotFound},
		{"GET", "/admin/streams/calculated", http.StatusNotFound},
		{"GET", "/admin/streams/calculated/", http.StatusNotFound},
		{"GET", adminStreamPath("a--s") + "/more", http.StatusNotFound},
		{"POST", adminStreamPath("missing"), http.StatusNotFound},
		{"POST", "/admin/streams", http.StatusMethodNotAllowed},
		{"DELETE", adminStreamPath("a--s"), http.StatusMethodNotAllowed},
		{"POST", adminStreamPath("a--s"), http.StatusBadRequest},
	} {
		if rec := b.do(tc.method, tc.target, accesstest.PlatformAdminSession(), nil); rec.Code != tc.want {
			t.Errorf("%s %s = %d, want %d", tc.method, tc.target, rec.Code, tc.want)
		}
	}
}

func TestAdminStreamsListTellsWhatNeedsDoing(t *testing.T) {
	inBothLocales(t, func(t *testing.T, locale string) {
		b := newAdminStreamsBench(t)
		b.locale = locale
		b.says(b.get("/admin/streams"), "admin_streams_empty_title")

		b.put("a", "b", "c", "d", "e")
		b.published("a--s", "Needs a look")
		b.published("b--s", "Calm")
		b.named("c--s", "Waiting")
		b.named("d--s", "Vanished")
		b.remove("d")
		b.put("x<a,nobody")

		page := b.get("/admin/streams")
		last := -1
		for _, key := range []string{"admin_streams_group_review", "admin_streams_group_new", "admin_streams_group_draft",
			"admin_streams_group_published", "admin_streams_group_gone", "admin_streams_missing_heading"} {
			// The heading of a group, not the status of a row above it.
			at := strings.Index(page.raw, `<h3 class="u-text-base">`+b.cats[locale].T(key)+"<")
			if at <= last {
				t.Errorf("%s is missing or out of order", key)
			}
			last = at
		}
		b.says(page, "admin_stream_change_hidden_one", "organizations", "x")
		b.says(page, "admin_stream_ready")
		b.says(page, "stream_stages_other", "count", 2)
		b.says(page, "stream_stages_one")
		b.says(page, "admin_stream_missing_source", "stage", "X (x)", "source", "s (nobody)")
		b.saysNot(page, "admin_streams_unplaced_heading")
		for _, link := range []string{adminStreamPath("e--s"), adminStreamPath(b.record("Calm").ID)} {
			if !strings.Contains(page.raw, `href="`+link+`"`) {
				t.Errorf("list has no link to %s", link)
			}
		}
	})
}

func TestAdminStreamsListShowsStagesInNoStream(t *testing.T) {
	b := newAdminStreamsBench(t, "a")
	b.putConfig(org.OrgConfig{Org: "b", Stream: &org.StreamConfig{Key: "s", Title: "Loose end", Materials: []string{"tin"}},
		DPP:    &org.DPPConfig{Subject: org.DPPSubjectConfig{Entity: "item"}},
		Domain: org.DomainConfig{Entities: map[string]org.EntityKindSpec{"item": {}}}})
	b.putConfig(org.OrgConfig{Org: "c", Stream: &org.StreamConfig{Key: "s", Title: "Final", Materials: []string{"gallium"}},
		Domain: org.DomainConfig{Entities: map[string]org.EntityKindSpec{"item": {Inputs: map[string]org.PassportInputSpec{
			"in": {From: org.PassportSources{{Org: "b", Stream: "s"}}}}}}}})
	overview, err := b.server.streams.Overview(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(overview.Unplaced) != 1 {
		t.Fatalf("unplaced = %+v, want the tin stage", overview.Unplaced)
	}
	page := b.get("/admin/streams")
	b.says(page, "admin_streams_unplaced_heading")
	if !strings.Contains(page.text, "Loose end Org b") || !strings.Contains(page.raw, `href="`+stages.ReadOnlyPath(org.Scope{Org: "b", Stream: "s"})+`"`) {
		t.Errorf("list does not lead to the loose stage: %s", page.text)
	}
}

func TestAdminStreamFromNoNameToPublic(t *testing.T) {
	inBothLocales(t, func(t *testing.T, locale string) {
		b := newAdminStreamsBench(t, "a<b", "b")
		b.locale = locale

		page := b.get(adminStreamPath("a--s"))
		b.says(page, "admin_stream_state_new")
		b.says(page, "admin_text_hint_english")
		b.saysNot(page, "admin_stream_publish")
		if !strings.Contains(page.raw, `name="name_en"`) {
			t.Error("a stream without a name starts with English in every site language")
		}

		form := textForm("0", "Glass")
		form.Set("sub_category", "")
		page = b.redirected(b.post("a--s", form))
		b.says(page, "admin_stream_saved_draft")
		b.says(page, "admin_stream_state_draft_incomplete")
		b.saysNot(page, "admin_stream_publish_title")
		record := b.record("Glass")

		page = b.redirected(b.post(record.ID, textForm("1", "Glass")))
		b.says(page, "admin_stream_state_draft")
		b.says(page, "admin_stream_publish_title")
		b.says(page, "admin_stream_consent_products")
		b.says(page, "admin_stream_consent_tick")
		b.says(page, "admin_stream_passports_name_sources")
		if dialog := page.raw[strings.Index(page.raw, `<dialog id="publish-stream"`):]; !strings.Contains(dialog, "Org a") || !strings.Contains(dialog, "Org b") {
			t.Error("the publish dialog does not list the organizations by name")
		}

		_, publish, _ := b.form(page, "intent", "publish")
		rec, refused := b.post(record.ID, publish)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("publish without the tick = %d, want 422", rec.Code)
		}
		b.says(refused, "admin_stream_error_consent")
		if got := b.publicStages("Glass"); got != "not public" {
			t.Fatalf("published without the tick: %s", got)
		}

		page = b.act(adminStreamPath(record.ID), "publish")
		b.says(page, "admin_stream_published")
		b.says(page, "admin_stream_state_published")
		if got := b.publicStages("Glass"); got != "b a" {
			t.Errorf("public stages = %q, want b a", got)
		}

		page = b.act(adminStreamPath(record.ID), "unpublish")
		b.says(page, "admin_stream_unpublished")
		if got := b.publicStages("Glass"); got != "not public" {
			t.Errorf("public stages after unpublish = %q", got)
		}
	})
}

func TestAdminStreamSuggestsTheSubCategoryOfTheLastStage(t *testing.T) {
	b := newAdminStreamsBench(t)
	b.putConfig(org.OrgConfig{Org: "a", Stream: &org.StreamConfig{Key: "s", Title: "A", CategorySlug: "supply-chain", SubCategorySlug: "order-fulfillment"}})
	page := b.get(adminStreamPath("a--s"))
	b.says(page, "admin_stream_sub_category_suggested")
	if !regexp.MustCompile(`<option value="supply-chain/order-fulfillment" ?selected`).MatchString(page.raw) {
		t.Error("the sub-category of the last stage is not selected")
	}
	form := textForm("0", "Glass")
	form.Set("sub_category", "")
	if page = b.redirected(b.post("a--s", form)); !strings.Contains(page.text, "Glass") {
		t.Error("the suggestion must not be required")
	}
}

func TestAdminStreamTextInTwoLanguages(t *testing.T) {
	b := newAdminStreamsBench(t, "a")
	record := b.named("a--s", "Glass")

	page := b.get(adminStreamPath(record.ID) + "?lang=it")
	b.says(page, "admin_text_hint_translation")
	form := url.Values{"intent": {"save"}, "locale": {"it"}, "revision": {"1"}, "name_it": {" Vetro "}, "description_it": {"Tutto"}, "sub_category": {"supply-chain/procurement"}}
	page = b.redirected(b.post(record.ID, form))
	if !strings.Contains(page.raw, `value="Vetro"`) {
		t.Error("after saving Italian, the form does not stay on Italian")
	}
	saved := b.record("Glass")
	if saved.Names["it"] != "Vetro" || saved.Descriptions["it"] != "Tutto" || saved.SubCategory.Slug != "procurement" {
		t.Errorf("saved text = %+v", saved.Text)
	}

	t.Run("switching keeps what was typed", func(t *testing.T) {
		form := textForm("2", "Glass typed")
		form.Set("intent", "switch-it")
		rec, page := b.post(record.ID, form)
		if rec.Code != http.StatusOK || !strings.Contains(page.raw, `value="Vetro"`) {
			t.Fatalf("switch = %d, want the Italian text", rec.Code)
		}
		if !strings.Contains(page.raw, `name="name_en" value="Glass typed"`) {
			t.Fatal("the typed English name is lost")
		}
		if b.record("Glass").Revision != 2 {
			t.Error("switching saved the text")
		}
		_, form, _ = b.form(page, "locale", "it")
		form.Set("intent", "save")
		form.Set("name_it", "Vetro nuovo")
		form.Set("description_it", "Tutto")
		form.Set("sub_category", "supply-chain/procurement")
		b.redirected(b.post(record.ID, form))
		if got := b.record("Glass typed").Names["it"]; got != "Vetro nuovo" {
			t.Errorf("Italian name = %q", got)
		}
	})
}

func TestAdminStreamNeedsAnEnglishName(t *testing.T) {
	inBothLocales(t, func(t *testing.T, locale string) {
		b := newAdminStreamsBench(t, "a")
		b.locale = locale
		form := url.Values{"intent": {"save"}, "locale": {"it"}, "revision": {"0"}, "name_it": {"Vetro"}, "description_it": {"Tutto"}}
		rec, page := b.post("a--s", form)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("status = %d, want 422", rec.Code)
		}
		b.says(page, "admin_text_error_name_english")
		for _, want := range []string{`name="name_en"`, `name="name_it" value="Vetro"`, `name="description_it" value="Tutto"`} {
			if !strings.Contains(page.raw, want) {
				t.Errorf("page lost %s", want)
			}
		}
	})
}

func TestAdminStreamRefusesAStaleText(t *testing.T) {
	inBothLocales(t, func(t *testing.T, locale string) {
		b := newAdminStreamsBench(t, "a")
		b.locale = locale
		record := b.named("a--s", "Glass")
		b.redirected(b.post(record.ID, textForm("1", "Glass of somebody else")))

		late := textForm("1", "My glass")
		late.Set("description_en", "My words")
		rec, page := b.post(record.ID, late)
		if rec.Code != http.StatusConflict {
			t.Errorf("status = %d, want 409", rec.Code)
		}
		b.says(page, "admin_stream_error_text_changed", "name", "Glass of somebody else")
		if !strings.Contains(page.raw, `value="My glass"`) || !strings.Contains(page.text, "My words") {
			t.Error("the typed text is lost")
		}
		if got := b.record("Glass of somebody else").Revision; got != 2 {
			t.Errorf("revision = %d, want 2", got)
		}
		if _, form, _ := b.form(page, "locale", "en"); form.Get("revision") != "2" {
			t.Error("saving again must work, with the revision that the message is about")
		}
	})
}

func TestAdminStreamGivesTextBackWhenItsStreamIsGone(t *testing.T) {
	inBothLocales(t, func(t *testing.T, locale string) {
		b := newAdminStreamsBench(t, "a")
		b.locale = locale
		b.remove("a")
		rec, page := b.post("a--s", textForm("0", "Glass"))
		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want 404", rec.Code)
		}
		b.says(page, "admin_stream_vanished_title")
		if !strings.Contains(page.text, "Glass") {
			t.Error("the typed text is lost")
		}
	})
}

func TestAdminStreamSubCategoryMustExist(t *testing.T) {
	b := newAdminStreamsBench(t, "a")
	form := textForm("0", "Glass")
	form.Set("sub_category", "supply-chain/invented")
	rec, page := b.post("a--s", form)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("unknown sub-category = %d, want 422", rec.Code)
	}
	b.says(page, "admin_stream_error_sub_category_unknown")

	record := b.named("a--s", "Glass")
	_, publish, _ := b.form(b.get(adminStreamPath(record.ID)), "intent", "publish")
	publish.Set("agreed", "1")
	if err := b.store.Replace(t.Context(), nil, nil); err != nil {
		t.Fatal(err)
	}
	if rec, page = b.post(record.ID, publish); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("publish with a deleted sub-category = %d, want 422", rec.Code)
	}
	b.says(page, "admin_stream_error_sub_category_required")
	b.says(page, "admin_stream_state_draft_incomplete")
}

func TestAdminStreamKeepsTheSubCategoryOfAPublicStream(t *testing.T) {
	b := newAdminStreamsBench(t, "a")
	record := b.published("a--s", "Glass")
	form := textForm("2", "Glass")
	form.Set("sub_category", "")
	rec, page := b.post(record.ID, form)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want 422", rec.Code)
	}
	b.says(page, "admin_stream_error_sub_category_required")
	page = b.redirected(b.post(record.ID, textForm("2", "Clear glass")))
	b.says(page, "admin_stream_saved")
}

func TestAdminStreamNewOrganizationWaitsForConsent(t *testing.T) {
	inBothLocales(t, func(t *testing.T, locale string) {
		b := newAdminStreamsBench(t, "a<b", "b")
		b.locale = locale
		record := b.published("a--s", "Glass")
		b.put("a<b,c", "c")

		page := b.get(adminStreamPath(record.ID))
		b.says(page, "admin_stream_change_hidden_one", "organizations", "Org c")
		if warned := b.cats[locale].T("admin_stream_passports_name_sources"); strings.Count(page.text, warned) != 2 {
			t.Error("the new organization and the dialog must both come with the word about passports")
		}
		b.says(page, "stream_map_mark_hidden")
		b.saysNot(page, "admin_stream_state_published")
		if got := b.publicStages("Glass"); got != "b a" {
			t.Errorf("public stages = %q before confirming", got)
		}
		_, confirm, ok := b.form(page, "intent", "confirm")
		if !ok {
			t.Fatal("no confirm button")
		}
		dialog := page.raw[strings.Index(page.raw, `<dialog id="confirm-stream"`):]
		dialog = dialog[:strings.Index(dialog, "</dialog>")]
		if !strings.Contains(dialog, "Org c") || strings.Contains(dialog, "Org a") {
			t.Errorf("the dialog must ask only about the new organization: %s", dialog)
		}
		rec, refused := b.post(record.ID, confirm)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("confirm without the tick = %d, want 422", rec.Code)
		}
		b.says(refused, "admin_stream_error_consent")
		b.says(b.act(adminStreamPath(record.ID), "confirm"), "admin_stream_confirmed")
		if got := b.publicStages("Glass"); got != "b c a" {
			t.Errorf("public stages = %q after confirming", got)
		}
	})
}

func TestAdminStreamWithoutPassportsDoesNotSpeakOfThem(t *testing.T) {
	b := newAdminStreamsBench(t)
	b.putConfig(org.OrgConfig{Org: "a", Stream: &org.StreamConfig{Key: "s", Title: "A"}})
	record := b.named("a--s", "Glass")
	page := b.get(adminStreamPath(record.ID))
	b.says(page, "admin_stream_publish_title")
	b.saysNot(page, "admin_stream_passports_name_sources")
	b.saysNot(page, "admin_stream_consent_products")
}

func TestAdminStreamKnownOrganizationsNeedNoConsent(t *testing.T) {
	inBothLocales(t, func(t *testing.T, locale string) {
		b := newAdminStreamsBench(t, "a<b", "b<c", "c")
		b.locale = locale
		record := b.published("a--s", "Glass")
		b.put("a<b", "b")
		b.remove("c")
		b.putConfig(org.OrgConfig{Org: "b", Stream: &org.StreamConfig{Key: "extra", Title: "Extra"},
			DPP:    &org.DPPConfig{Subject: org.DPPSubjectConfig{Entity: "item"}},
			Domain: org.DomainConfig{Entities: map[string]org.EntityKindSpec{"item": {}}}})
		b.putConfig(org.OrgConfig{Org: "a", Stream: &org.StreamConfig{Key: "s", Title: "A"},
			DPP: &org.DPPConfig{Subject: org.DPPSubjectConfig{Entity: "item"}},
			Domain: org.DomainConfig{Entities: map[string]org.EntityKindSpec{"item": {Inputs: map[string]org.PassportInputSpec{
				"b": {From: org.PassportSources{{Org: "b", Stream: "s"}}}, "x": {From: org.PassportSources{{Org: "b", Stream: "extra"}}}}}}}})

		page := b.get(adminStreamPath(record.ID))
		b.says(page, "admin_stream_change_lost_one", "stages", "s (Org c)")
		b.says(page, "admin_stream_change_added_one", "stages", "Extra (Org b)")
		b.says(page, "stream_map_mark_gone")
		b.says(page, "stream_map_mark_added")
		b.says(page, "admin_stream_accept")
		_, confirm, _ := b.form(page, "intent", "confirm")
		b.redirected(b.post(record.ID, confirm))
		b.says(b.get(adminStreamPath(record.ID)), "admin_stream_state_published")
	})
}

func TestAdminStreamReplacedProductWaitsForTheAdmin(t *testing.T) {
	inBothLocales(t, func(t *testing.T, locale string) {
		b := newAdminStreamsBench(t, "a", "b<a")
		b.locale = locale
		sibling := org.OrgConfig{Org: "b", Stream: &org.StreamConfig{Key: "other", Title: "Other"},
			DPP: &org.DPPConfig{Subject: org.DPPSubjectConfig{Entity: "item"}},
			Domain: org.DomainConfig{Entities: map[string]org.EntityKindSpec{"item": {Inputs: map[string]org.PassportInputSpec{
				"a": {From: org.PassportSources{{Org: "a", Stream: "s"}}}}}}}}
		b.putConfig(sibling)
		record := b.published("b--s", "Glass")
		b.issue("a", 1)
		b.remove("b")

		page := b.get(adminStreamPath(record.ID))
		b.says(page, "admin_stream_change_replaced", "stage", "Other")
		b.says(page, "admin_stream_change_replaced_public")
		b.says(page, "admin_stream_change_waiting_one", "stages", "Other (Org b)")
		b.says(page, "admin_stream_change_lost_one", "stages", "s (Org b)")
		b.says(page, "stream_map_mark_unconfirmed")
		b.says(page, "admin_stream_confirm_title")
		b.says(page, "admin_stream_split_keep_body", "name", "Glass", "stage", "Other")
		b.says(page, "admin_stream_consent_products")
		for _, key := range []string{"stream_map_mark_added", "admin_stream_consent_tick", "admin_stream_accept"} {
			b.saysNot(page, key)
		}
		b.says(b.get("/admin/streams"), "admin_stream_change_replaced", "stage", "Other")

		public := b.visit("/streams/glass")
		if got := b.publicStages("Glass"); got != "a" || products(public) != "" || strings.Contains(public.text, "Other") {
			t.Errorf("public stages = %q, products = %q before confirming", got, products(public))
		}
		b.saysNot(public, "public_stream_passports")

		b.act(adminStreamPath(record.ID), "confirm")
		if got := b.publicStages("Glass"); got != "a b" {
			t.Errorf("public stages = %q after confirming", got)
		}
	})
}

func TestAdminStreamSplit(t *testing.T) {
	inBothLocales(t, func(t *testing.T, locale string) {
		// b and d both end up final once a, which joined them, is gone.
		b := newAdminStreamsBench(t, "a<b,d", "b<c", "c", "d<c")
		b.locale = locale
		record := b.published("a--s", "Glass")
		b.remove("a")
		b.put("e<d")

		page := b.get(adminStreamPath(record.ID))
		for _, key := range []string{"admin_stream_split_two", "admin_stream_split_choose_public", "admin_stream_split_others_two", "admin_stream_until_you_choose"} {
			b.says(page, key)
		}
		b.says(page, "admin_stream_map_of", "stage", "B")
		b.says(page, "admin_stream_map_of", "stage", "E")
		b.says(page, "stream_map_mark_unconfirmed")
		b.says(b.get("/admin/streams"), "admin_stream_split_two")

		_, known, _ := b.form(page, "intent", "split", "stream", "b--s")
		_, exposing, _ := b.form(page, "intent", "split", "stream", "e--s")
		if known == nil || exposing == nil {
			t.Fatalf("a choice is missing: %v %v", known, exposing)
		}
		rec, refused := b.post(record.ID, exposing)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("split that shows a new organization without the tick = %d, want 422", rec.Code)
		}
		b.says(refused, "admin_stream_error_consent")

		b.says(b.redirected(b.post(record.ID, known)), "admin_stream_name_kept")
		if got := b.publicStages("Glass"); got != "c b" {
			t.Errorf("public stages = %q, want c b", got)
		}
		b.says(b.get(adminStreamPath("e--s")), "admin_stream_state_new")
	})
}

func TestAdminStreamMerge(t *testing.T) {
	inBothLocales(t, func(t *testing.T, locale string) {
		b := newAdminStreamsBench(t, "a", "b")
		b.locale = locale
		first, second := b.published("a--s", "Glass"), b.published("b--s", "Bottles")
		b.put("c<a,b")

		page := b.get(adminStreamPath(second.ID))
		for _, key := range []string{"admin_stream_merge_two", "admin_stream_merge_choose", "admin_stream_merge_others_two"} {
			b.says(page, key)
		}
		keep, form, ok := b.form(page, "intent", "merge", "revision", "2")
		if !ok || keep != first.ID && keep != second.ID {
			t.Fatalf("no choice to keep a name: %q", keep)
		}
		rec, refused := b.post(keep, form)
		if rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("merge without the tick = %d, want 422", rec.Code)
		}
		b.says(refused, "admin_stream_error_consent")

		var kept url.Values
		for _, f := range formTag.FindAllStringSubmatch(page.raw, -1) {
			if f[1] == adminStreamPath(first.ID) && strings.Contains(f[0], `value="merge"`) {
				kept = url.Values{"agreed": {"1"}}
				for _, input := range inputTag.FindAllStringSubmatch(f[0], -1) {
					kept.Set(input[1], input[2])
				}
			}
		}
		b.says(b.redirected(b.post(first.ID, kept)), "admin_stream_name_kept")
		if got := b.publicStages("Glass"); got != "a b c" {
			t.Errorf("public stages = %q, want a b c", got)
		}
		if got := b.publicStages("Bottles"); got != "not public" {
			t.Errorf("the other name is still public: %s", got)
		}
		b.says(b.get(adminStreamPath(second.ID)), "admin_stream_state_gone")
	})
}

func TestAdminStreamGone(t *testing.T) {
	inBothLocales(t, func(t *testing.T, locale string) {
		b := newAdminStreamsBench(t, "a")
		b.locale = locale
		record := b.published("a--s", "Glass")
		b.remove("a")

		list := b.get("/admin/streams")
		b.says(list, "admin_streams_group_review")
		b.says(list, "admin_stream_change_gone")
		b.saysNot(list, "admin_streams_group_gone")
		b.saysNot(list, "admin_stream_status_published")

		page := b.get(adminStreamPath(record.ID))
		b.says(page, "admin_stream_change_gone")
		b.says(page, "admin_stream_change_gone_returns")
		b.says(page, "admin_stream_unpublish_gone_body")
		b.saysNot(page, "admin_stream_status_published")
		if !strings.Contains(page.raw, `class="admin-stream-state warning"`) {
			t.Error("the page does not stand out as something to do")
		}

		page = b.act(adminStreamPath(record.ID), "unpublish")
		b.says(page, "admin_stream_state_gone")
		b.saysNot(page, "admin_stream_change_gone")
		list = b.get("/admin/streams")
		b.says(list, "admin_streams_group_gone")
		b.saysNot(list, "admin_streams_group_review")
	})
}

func TestAdminStreamGoneComesBackByItself(t *testing.T) {
	b := newAdminStreamsBench(t, "a")
	b.published("a--s", "Glass")
	b.remove("a")
	if got := b.publicStages("Glass"); got != "not public" {
		t.Fatalf("public stages = %q while the stream is gone", got)
	}
	b.put("a")
	if got := b.publicStages("Glass"); got != "a" {
		t.Errorf("public stages = %q, want the page back", got)
	}
}

func TestAdminStreamRefusesADecisionAboutAnOldPage(t *testing.T) {
	inBothLocales(t, func(t *testing.T, locale string) {
		b := newAdminStreamsBench(t, "a<b", "b")
		b.locale = locale
		record := b.named("a--s", "Glass")
		_, publish, _ := b.form(b.get(adminStreamPath(record.ID)), "intent", "publish")
		publish.Set("agreed", "1")

		b.put("a<b,c", "c")
		rec, page := b.post(record.ID, publish)
		if rec.Code != http.StatusConflict {
			t.Errorf("publish with other stages = %d, want 409", rec.Code)
		}
		b.says(page, "admin_stream_error_stream_changed")

		_, publish, _ = b.form(b.get(adminStreamPath(record.ID)), "intent", "publish")
		publish.Set("agreed", "1")
		b.redirected(b.post(record.ID, textForm("1", "Glass")))
		rec, page = b.post(record.ID, publish)
		if rec.Code != http.StatusConflict {
			t.Errorf("publish with another text = %d, want 409", rec.Code)
		}
		b.says(page, "admin_stream_error_record_changed")
		if got := b.publicStages("Glass"); got != "not public" {
			t.Errorf("public stages = %q", got)
		}
	})
}

func TestAdminStreamEscapesNames(t *testing.T) {
	b := newAdminStreamsBench(t, "a")
	record := b.named("a--s", `<script>alert("x")</script>`)
	for _, target := range []string{"/admin/streams", adminStreamPath(record.ID)} {
		if rec := b.do(http.MethodGet, target, accesstest.PlatformAdminSession(), nil); strings.Contains(rec.Body.String(), "<script>alert(") {
			t.Errorf("%s shows a name as markup", target)
		}
	}
}

type brokenConfigStore struct{ org.ConfigStore }

func (brokenConfigStore) ListActive(context.Context) ([]org.ActiveConfig, error) {
	return nil, errors.New("down")
}

func TestAdminStreamsWhenConfigsCannotBeRead(t *testing.T) {
	b := newAdminStreamsBench(t, "a")
	b.server.streams = streams.NewCatalog(brokenConfigStore{b.server.orgConfigs}, streams.NewMemoryRecords())
	b.mux = testMux(b.server)
	for _, target := range []string{"/admin/streams", adminStreamPath("a--s")} {
		if rec := b.do(http.MethodGet, target, accesstest.PlatformAdminSession(), nil); rec.Code != http.StatusInternalServerError {
			t.Errorf("GET %s = %d, want 500", target, rec.Code)
		}
	}
	if rec, _ := b.post("a--s", textForm("0", "Glass")); rec.Code != http.StatusInternalServerError {
		t.Errorf("POST = %d, want 500", rec.Code)
	}
}

func TestAdminStreamFormKeepsLanguagesThatWereNotOnScreen(t *testing.T) {
	form := parseAdminStreamForm(url.Values{"name_it": {"Vetro"}, "locale": {"it"}})
	text := form.over(streams.Text{Names: localized.Text{"en": "Glass", "it": "Old"}, SubCategory: streams.SubCategory{Category: "c", Slug: "s"}})
	if text.Names["en"] != "Glass" || text.Names["it"] != "Vetro" || text.SubCategory.Slug != "s" {
		t.Errorf("text = %+v", text)
	}
}

func TestStreamMapTitlesSitOneLevelBelowTheirSection(t *testing.T) {
	b := newAdminStreamsBench(t, "a")
	b.publish("a--s", procurement, english("Glass"))
	for target, want := range map[string]string{
		"/streams/glass":                      `<h3 class="stream-map-stage-title">`,
		adminStreamPath(b.record("Glass").ID): `<h4 class="stream-map-stage-title">`,
	} {
		if p := b.get(target); !strings.Contains(p.raw, want) {
			t.Errorf("%s has no %s", target, want)
		}
	}
}
