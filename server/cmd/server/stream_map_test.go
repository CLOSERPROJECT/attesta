package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity/identitytest"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
)

func mapScope(name string) org.Scope { return org.Scope{Org: name, Stream: "s"} }

// testStreamMap reads links as "from>to". Stage a is titled A and belongs to Org a.
func testStreamMap(names string, links ...string) StreamMapView {
	var stages []streams.Stage
	directory := organizationDirectory{}
	for _, name := range strings.Fields(names) {
		stages = append(stages, streams.Stage{Scope: mapScope(name), Title: strings.ToUpper(name)})
		directory[name] = page.OrganizationMark{Name: "Org " + name}
	}
	var passports []org.PassportLink
	for _, l := range links {
		from, to, _ := strings.Cut(l, ">")
		passports = append(passports, org.PassportLink{From: mapScope(from), To: mapScope(to)})
	}
	return buildStreamMap(stages, passports, directory)
}

// drawStreamMap writes rows as "A | B C[A (Org a)]", with sources only where the map tells them.
func drawStreamMap(view StreamMapView) string {
	var rows []string
	for _, row := range view.Rows {
		var cells []string
		for _, s := range row.Stages {
			cell := s.Title
			if !s.TakesFrom.IsZero() {
				cell += "[" + s.TakesFrom.Args[1].(string) + "]"
			}
			cells = append(cells, cell)
		}
		rows = append(rows, strings.Join(cells, " "))
	}
	return strings.Join(rows, " | ")
}

func TestStreamMapRowsFollowTheFlow(t *testing.T) {
	for _, tc := range []struct {
		name, stages string
		links        []string
		want         string
	}{
		{"one stage", "a", nil, "A"},
		{"a chain needs no words", "a b c", []string{"a>b", "b>c"}, "A | B | C"},
		{"two stages fed by the only one above need no words", "a b c", []string{"a>b", "a>c"}, "A | B C"},
		{"a fan-in names its sources", "a b c", []string{"a>c", "b>c"}, "A B | C[A (Org a), B (Org b)]"},
		{"a link that skips a row", "a b c", []string{"a>b", "a>c", "b>c"}, "A | B | C[A (Org a), B (Org b)]"},
		{"a stage sits below its lowest source", "a x b c", []string{"a>b", "b>c", "x>c"}, "A X | B[A (Org a)] | C[B (Org b), X (Org x)]"},
		{"a loop shares a row", "a b c d", []string{"a>b", "b>c", "c>b", "c>d"}, "A | B[A (Org a), C (Org c)] C[B (Org b)] | D[C (Org c)]"},
		{"a link to a stage that is not shown", "b", []string{"a>b"}, "B"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := drawStreamMap(testStreamMap(tc.stages, tc.links...)); got != tc.want {
				t.Errorf("map = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestStreamMapRendersAnOrderedListOfStages(t *testing.T) {
	view := testStreamMap("a b c", "a>c", "b>c")
	view.Rows[0].Stages[0].Href = "/stage/a"
	view.Rows[0].Stages[0].Description = "Cuts <b>glass</b>"
	view.Rows[1].Stages[0].Mark = StreamMapHidden
	view.Rows[1].Stages[0].Organization.LogoURL = "/organization/logo/c"

	byLocale := loadTestCatalogs(t)
	for locale, want := range map[string][]string{
		"en": {`<ol class="stream-map">`, `<a href="/stage/a">A</a>`, "Cuts &lt;b&gt;glass&lt;/b&gt;", "Org a",
			"Takes from A (Org a), B (Org b)", `data-mark="hidden"`, "New organization, hidden", `src="/organization/logo/c"`},
		"it": {"Riceve da A (Org a), B (Org b)", "Nuova organizzazione, nascosta"},
	} {
		var out bytes.Buffer
		if err := byLocale[locale].ExecuteTemplate(&out, "stream_map", view); err != nil {
			t.Fatal(err)
		}
		if got := strings.Count(out.String(), "<li "); got != 2 {
			t.Errorf("%s: %d rows, want 2", locale, got)
		}
		for _, w := range want {
			if !strings.Contains(out.String(), w) {
				t.Errorf("%s: missing %q in %s", locale, w, out.String())
			}
		}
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

func TestStreamMapMarksHaveWords(t *testing.T) {
	for locale, messages := range pagetest.Messages(t) {
		for _, mark := range []StreamMapMark{StreamMapHidden, StreamMapAdded, StreamMapUnconfirmed, StreamMapGone} {
			if messages[mark.LabelKey()] == "" {
				t.Errorf("%s has no message for mark %q", locale, mark)
			}
		}
	}
}

func TestOrganizationDirectoryFallsBackToTheSlug(t *testing.T) {
	calls := 0
	idp := &identitytest.Store{ListOrganizationsFunc: func(context.Context) ([]identity.Org, error) {
		calls++
		return []identity.Org{{Slug: "acme", Name: "Acme Glass", LogoFileID: "f1"}, {Slug: "bare"}}, nil
	}}
	server := &Server{identity: idp}
	directory := server.organizationDirectory(t.Context())
	for slug, want := range map[string]page.OrganizationMark{
		"acme":    {Name: "Acme Glass", LogoURL: "/organization/logo/acme"},
		"bare":    {Name: "bare"},
		"unknown": {Name: "unknown"},
	} {
		if got := directory.mark(slug); got != want {
			t.Errorf("mark(%q) = %+v, want %+v", slug, got, want)
		}
	}
	if calls != 1 {
		t.Errorf("asked the identity store %d times, want once", calls)
	}

	idp.ListOrganizationsFunc = func(context.Context) ([]identity.Org, error) { return nil, errors.New("down") }
	if got := server.organizationDirectory(t.Context()).mark("acme").Name; got != "acme" {
		t.Errorf("name = %q while the store is down, want the slug", got)
	}
	if got := (&Server{}).organizationDirectory(t.Context()).mark("acme").Name; got != "acme" {
		t.Errorf("name = %q without a store, want the slug", got)
	}
}
