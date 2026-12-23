package page_test

import (
	"bytes"
	"fmt"
	"html"
	"io"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

func TestBreadcrumbsTemplateRendersLinksAndCurrent(t *testing.T) {
	tmpl := english(t)

	var out bytes.Buffer
	view := []page.Breadcrumb{
		{Label: page.Say("chrome_dashboard"), Href: page.HomePath},
		{Label: page.Say("stream_breadcrumb_stream", "name", "Alpha"), Href: "/my/streams/alpha"},
		{Label: page.Literal("Literal Crumb"), Href: "/my/streams/alpha/instance/abc123", Current: true},
	}
	if err := tmpl.ExecuteTemplate(&out, "breadcrumbs", view); err != nil {
		t.Fatalf("render breadcrumbs: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`aria-label="` + html.EscapeString(english(t).T("chrome_breadcrumb_aria")) + `"`,
		`class="breadcrumbs"`,
		`href="/my"`,
		">" + html.EscapeString(english(t).T("chrome_dashboard")) + "<",
		`href="/my/streams/alpha"`,
		">" + html.EscapeString(english(t).T("stream_breadcrumb_stream", "name", "Alpha")) + "<",
		`href="/my/streams/alpha/instance/abc123"`,
		`aria-current="page"`,
		">Literal Crumb<",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in breadcrumbs, got:\n%s", want, body)
		}
	}
	if strings.Contains(body, "breadcrumbs-current") || strings.Contains(body, "<span") {
		t.Fatalf("expected current crumb to be a link, got:\n%s", body)
	}
}

func TestBreadcrumbsTemplateEmptyItemsRendersNothing(t *testing.T) {
	tmpl := english(t)

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "breadcrumbs", []page.Breadcrumb(nil)); err != nil {
		t.Fatalf("render breadcrumbs: %v", err)
	}
	if strings.TrimSpace(out.String()) != "" {
		t.Fatalf("expected empty output, got: %q", out.String())
	}
}

func TestAdminConsoleTemplateSoftNavContract(t *testing.T) {
	tmpl := english(t)

	mainCrumbs := []page.Breadcrumb{
		{Label: page.Literal("MainSlot"), Href: "/main-slot", Current: true},
	}
	view := page.Console{
		ID:            "admin-console",
		NavLabelKey:   "Test sections",
		NavHeadingKey: "Platform settings",
		NavItems: []page.ConsoleLink{
			{Href: "/test/a", TitleKey: "Alpha", Icon: "icon-building-grid", Active: true},
			{Href: "/test/b", TitleKey: "Beta", Icon: "icon-layers-2", Active: false},
		},
		MainTemplate: "breadcrumbs",
		MainData:     mainCrumbs,
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "admin_console", view); err != nil {
		t.Fatalf("render admin_console: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`id="admin-console"`,
		`class="admin-console"`,
		`class="admin-console-nav-heading"`,
		"Platform settings",
		`aria-label="Test sections"`,
		`class="sidebar-nav"`,
		`hx-get="/test/a"`,
		`hx-get="/test/b"`,
		`hx-target="#admin-console"`,
		`hx-select="#admin-console"`,
		`hx-swap="outerHTML"`,
		`hx-push-url="true"`,
		`class="sidebar-nav-link is-active"`,
		`aria-current="page"`,
		`class="icon-svg`,
		"Alpha",
		"Beta",
		"MainSlot",
		`href="/main-slot"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in admin_console, got:\n%s", want, body)
		}
	}
	for _, banned := range []string{
		`class="page-header"`,
		"sidebar-nav-copy",
		"admin-console-compact",
	} {
		if strings.Contains(body, banned) {
			t.Fatalf("did not expect %q in admin_console, got:\n%s", banned, body)
		}
	}
}

func TestRolePillRowTemplate(t *testing.T) {
	tmpl := english(t)

	var out bytes.Buffer
	view := map[string]any{"Size": "sm", "Pills": []map[string]string{
		{"Label": "QA", "Palette": "emerald"},
		{"Label": "Ops", "Palette": "orange"},
	}}
	if err := tmpl.ExecuteTemplate(&out, "role_pill_row", view); err != nil {
		t.Fatalf("render role_pill_row: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`class="role-pill-row"`,
		`class="pill role-pill pill-sm"`,
		`data-role-palette="emerald"`,
		">QA<",
		`data-role-palette="orange"`,
		">Ops<",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in role_pill_row, got:\n%s", want, body)
		}
	}
}

func TestRolePillRowTemplateEmptyPillsRendersNothing(t *testing.T) {
	tmpl := english(t)
	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "role_pill_row", map[string]any{}); err != nil {
		t.Fatalf("render role_pill_row: %v", err)
	}
	if strings.TrimSpace(out.String()) != "" {
		t.Fatalf("expected empty output, got: %q", out.String())
	}
}

func TestOrgPendingRowTemplate(t *testing.T) {
	tmpl := english(t)

	var out bytes.Buffer
	view := page.PendingRow{
		Email:        "member@example.com",
		DateLabelKey: "org_admin_requested_on",
		Date:         "2026-03-20 10:00 UTC",
		Roles:        []page.RoleOption{{Slug: "qa-reviewer", Name: "QA Reviewer", Palette: "emerald"}},
	}
	if err := tmpl.ExecuteTemplate(&out, "org_pending_row", view); err != nil {
		t.Fatalf("render org_pending_row: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`class="list-row-main list-row-main-stack"`,
		"member@example.com",
		`class="role-pill-row"`,
		`data-role-palette="emerald"`,
		"QA Reviewer",
		html.EscapeString(english(t).T("org_admin_requested_on")) + ": 2026-03-20 10:00 UTC",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in org_pending_row, got:\n%s", want, body)
		}
	}
}

func TestOrgPendingRowTemplateOmitsEmptyDate(t *testing.T) {
	tmpl := english(t)
	var out bytes.Buffer
	view := page.PendingRow{
		Email:        "member@example.com",
		DateLabelKey: "org_admin_invited_on",
	}
	if err := tmpl.ExecuteTemplate(&out, "org_pending_row", view); err != nil {
		t.Fatalf("render org_pending_row: %v", err)
	}
	body := out.String()
	if strings.Contains(body, html.EscapeString(english(t).T("org_admin_invited_on"))) {
		t.Fatalf("empty date must omit date label, got:\n%s", body)
	}
}

func TestRolesPickerTemplateRendersRolePills(t *testing.T) {
	tmpl := english(t)

	view := map[string]any{
		"Options": []page.RoleOption{
			{Slug: "viewer", Name: "Viewer", Palette: "blue"},
			{Slug: "editor", Name: "Editor", Palette: "emerald", Selected: true},
		},
		"RequireSelection": true,
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "roles_picker", view); err != nil {
		t.Fatalf("render roles_picker: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`data-role-picker`,
		`data-role-picker-require-selection`,
		`roles-picker-search-field`,
		`data-role-picker-search-clear`,
		`data-value="viewer"`,
		`data-value="editor"`,
		`data-label="Viewer"`,
		`data-palette="blue"`,
		`data-role-palette="emerald"`,
		`data-selected="true"`,
		`name="roles" value="editor"`,
		html.EscapeString(english(t).T("org_roles_picker_no_match")),
		html.EscapeString(english(t).T("onboarding_join_empty_search_hint")),
		"Editor",
		"Viewer",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in roles_picker output, got: %s", want, body)
		}
	}
	if strings.Contains(body, "Viewer (viewer)") || strings.Contains(body, "Editor (editor)") {
		t.Fatalf("roles_picker must show pills, not name+slug text, got: %s", body)
	}
	if strings.Contains(body, ">Selected<") {
		t.Fatalf("roles_picker must use check icon, not Selected text, got: %s", body)
	}
	if !strings.Contains(body, `roles-picker-option-check`) || !strings.Contains(body, `M20 6 9 17l-5-5`) {
		t.Fatalf("expected check icon in roles_picker option, got: %s", body)
	}
	if strings.Contains(body, ">"+html.EscapeString(english(t).T("org_roles_picker_placeholder"))) {
		t.Fatalf("toggle should show selected pill, not placeholder, got: %s", body)
	}
}

func TestRolesPickerTemplateEmptyOptions(t *testing.T) {
	tmpl := english(t)

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "roles_picker", map[string]any{}); err != nil {
		t.Fatalf("render roles_picker: %v", err)
	}
	body := out.String()
	if !strings.Contains(body, html.EscapeString(english(t).T("org_roles_picker_empty"))) {
		t.Fatalf("expected empty-state toggle label, got: %s", body)
	}
	if strings.Contains(body, `data-role-picker-menu`) {
		t.Fatalf("empty picker must not render menu, got: %s", body)
	}
}

func TestTipTemplateRendersIconHost(t *testing.T) {
	tmpl := english(t)

	var out bytes.Buffer
	data := map[string]any{
		"Tooltip": "Completed at",
		"Class":   "stream-step-summary-meta-icon",
		"Icon":    "icon-clock",
	}
	if err := tmpl.ExecuteTemplate(&out, "tip", data); err != nil {
		t.Fatalf("render tip template: %v", err)
	}
	body := out.String()
	compactBody := strings.Join(strings.Fields(body), " ")

	for _, want := range []string{
		`class="tip stream-step-summary-meta-icon"`,
		`data-tooltip="Completed at"`,
		`aria-label="Completed at"`,
		`tabindex="0"`,
		`class="icon-svg icon-svg-md"`,
	} {
		if !strings.Contains(compactBody, want) {
			t.Fatalf("expected %q in tip markup, got: %s", want, body)
		}
	}
}

func TestTipTemplateRendersImageHost(t *testing.T) {
	tmpl := english(t)

	var out bytes.Buffer
	data := map[string]any{
		"Tooltip":  "Organization",
		"ImgSrc":   "https://example.com/logo.png",
		"ImgClass": "stream-step-summary-org-mark",
	}
	if err := tmpl.ExecuteTemplate(&out, "tip", data); err != nil {
		t.Fatalf("render tip template: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`class="tip"`,
		`data-tooltip="Organization"`,
		`src="https://example.com/logo.png"`,
		`class="stream-step-summary-org-mark"`,
		`alt=""`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in tip markup, got: %s", want, body)
		}
	}
}

func TestTipTemplateRendersArbitraryIconDefine(t *testing.T) {
	tmpl := english(t)

	var out bytes.Buffer
	data := map[string]any{
		"Tooltip": "Search",
		"Icon":    "icon-search",
	}
	if err := tmpl.ExecuteTemplate(&out, "tip", data); err != nil {
		t.Fatalf("render tip template: %v", err)
	}
	body := out.String()
	if !strings.Contains(body, `class="icon-svg`) {
		t.Fatalf("expected icon-search svg via render, got: %s", body)
	}
}

func TestTipTemplateUnknownIconErrors(t *testing.T) {
	tmpl := english(t)

	var out bytes.Buffer
	data := map[string]any{
		"Tooltip": "Missing",
		"Icon":    "icon-does-not-exist",
	}
	if err := tmpl.ExecuteTemplate(&out, "tip", data); err == nil {
		t.Fatal("expected error for unknown icon define")
	}
}

func TestPaginationTemplateRendersPrevPagesNext(t *testing.T) {
	tmpl := english(t)

	var out bytes.Buffer
	view := page.Pagination{
		AriaLabelKey: "Demo pagination",
	}.Numbered(2, 2, func(number int) string { return fmt.Sprintf("/p?page=%d", number) })
	if err := tmpl.ExecuteTemplate(&out, "pagination", view); err != nil {
		t.Fatalf("render pagination: %v", err)
	}
	body := out.String()
	compact := strings.Join(strings.Fields(body), " ")

	for _, want := range []string{
		`class="pagination"`,
		`aria-label="Demo pagination"`,
		`class="pagination-pages"`,
		`href="/p?page=1"`,
		`href="/p?page=2"`,
		`class="btn btn-primary"`,
		`class="btn btn-secondary"`,
		`is-disabled`,
		">1<",
		">2<",
	} {
		if !strings.Contains(compact, want) && !strings.Contains(body, want) {
			t.Fatalf("expected %q in pagination, got:\n%s", want, body)
		}
	}
	if !strings.Contains(compact, `btn-icon pagination-btn is-disabled`) {
		t.Fatalf("expected square next control disabled when no next page, got:\n%s", body)
	}
	if strings.Contains(compact, `pagination--inline`) {
		t.Fatalf("did not expect inline modifier when Inline=false, got:\n%s", body)
	}
}

func TestPaginationTemplateCurrentPageUsesPrimaryButton(t *testing.T) {
	tmpl := english(t)

	var out bytes.Buffer
	view := page.Pagination{
		AriaLabelKey: "Pages",
	}.Numbered(2, 2, func(number int) string { return []string{"", "/a", "/b"}[number] })
	if err := tmpl.ExecuteTemplate(&out, "pagination", view); err != nil {
		t.Fatalf("render pagination: %v", err)
	}
	body := out.String()
	currentIdx := strings.Index(body, `href="/b"`)
	if currentIdx == -1 {
		t.Fatalf("missing current page link, got:\n%s", body)
	}
	// Class is on the same <a> as href="/b"
	anchorStart := strings.LastIndex(body[:currentIdx], "<a")
	anchorEnd := strings.Index(body[currentIdx:], ">")
	if anchorStart == -1 || anchorEnd == -1 {
		t.Fatalf("could not locate current page anchor, got:\n%s", body)
	}
	anchor := body[anchorStart : currentIdx+anchorEnd]
	if !strings.Contains(anchor, `btn-primary`) {
		t.Fatalf("expected current page to use btn-primary, got:\n%s", anchor)
	}
	if strings.Contains(anchor, `btn-secondary`) {
		t.Fatalf("current page must not use btn-secondary, got:\n%s", anchor)
	}
}

func TestPaginationTemplateOmitsHTMXWhenUnset(t *testing.T) {
	tmpl := english(t)

	var out bytes.Buffer
	view := page.Pagination{
		AriaLabelKey: "Plain",
	}.Numbered(1, 1, func(int) string { return "/plain" })
	if err := tmpl.ExecuteTemplate(&out, "pagination", view); err != nil {
		t.Fatalf("render pagination: %v", err)
	}
	body := out.String()
	for _, forbidden := range []string{"hx-get", "hx-target", "hx-select", "hx-swap", "hx-push-url"} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("expected no %q when HxTarget unset, got:\n%s", forbidden, body)
		}
	}
}

func TestPaginationTemplateIncludesHTMXWhenSet(t *testing.T) {
	tmpl := english(t)

	var out bytes.Buffer
	view := page.Pagination{
		AriaLabelKey: "HTMX",
		HxTarget:     "#results",
		PushURL:      true,
	}.Numbered(2, 2, func(number int) string { return fmt.Sprintf("/p%d", number) })
	if err := tmpl.ExecuteTemplate(&out, "pagination", view); err != nil {
		t.Fatalf("render pagination: %v", err)
	}
	body := out.String()
	anchors := paginationAnchors(body)
	if len(anchors) != 4 { // prev + 2 pages + next
		t.Fatalf("expected 4 pagination anchors, got %d:\n%s", len(anchors), body)
	}
	for _, anchor := range anchors {
		href := paginationAttr(anchor, "href")
		if href == "" {
			t.Fatalf("anchor missing href: %s", anchor)
		}
		for _, want := range []string{
			`hx-get="` + href + `"`,
			`hx-target="#results"`,
			`hx-select="#results"`,
			`hx-swap="outerHTML"`,
			`hx-push-url="true"`,
		} {
			if !strings.Contains(anchor, want) {
				t.Fatalf("expected %q on every link when HTMX set, missing from:\n%s\nfull:\n%s", want, anchor, body)
			}
		}
	}
}

func paginationAnchors(body string) []string {
	var anchors []string
	rest := body
	for {
		start := strings.Index(rest, "<a")
		if start == -1 {
			return anchors
		}
		rest = rest[start:]
		end := strings.Index(rest, ">")
		if end == -1 {
			return anchors
		}
		anchors = append(anchors, rest[:end+1])
		rest = rest[end+1:]
	}
}

func paginationAttr(anchor, name string) string {
	prefix := name + `="`
	i := strings.Index(anchor, prefix)
	if i == -1 {
		return ""
	}
	rest := anchor[i+len(prefix):]
	j := strings.Index(rest, `"`)
	if j == -1 {
		return ""
	}
	return rest[:j]
}

func TestPaginationTemplateOmitsPushURLWhenFalse(t *testing.T) {
	tmpl := english(t)

	var out bytes.Buffer
	view := page.Pagination{
		AriaLabelKey: "No push",
		HxTarget:     "#frag",
		PushURL:      false,
	}.Numbered(1, 1, func(int) string { return "/x" })
	if err := tmpl.ExecuteTemplate(&out, "pagination", view); err != nil {
		t.Fatalf("render pagination: %v", err)
	}
	body := out.String()
	if !strings.Contains(body, `hx-target="#frag"`) {
		t.Fatalf("expected hx-target when HxTarget set, got:\n%s", body)
	}
	if strings.Contains(body, `hx-push-url`) {
		t.Fatalf("did not expect hx-push-url when PushURL=false, got:\n%s", body)
	}
}

func TestPaginationTemplateInlineModifier(t *testing.T) {
	tmpl := english(t)

	var out bytes.Buffer
	view := page.Pagination{
		AriaLabelKey: "Inline",
		Inline:       true,
	}.Numbered(1, 1, func(int) string { return "/i" })
	if err := tmpl.ExecuteTemplate(&out, "pagination", view); err != nil {
		t.Fatalf("render pagination: %v", err)
	}
	body := out.String()
	if !strings.Contains(body, `class="pagination pagination--inline"`) {
		t.Fatalf("expected inline modifier class, got:\n%s", body)
	}
}

func TestNumberedPages(t *testing.T) {
	href := func(number int) string { return fmt.Sprint("/", number) }
	for _, tc := range []struct {
		current, total, links int
		previous, next        string
		hasPrevious, hasNext  bool
	}{
		{1, 0, 1, "/1", "/1", false, false},
		{1, 3, 3, "/1", "/2", false, true},
		{2, 3, 3, "/1", "/3", true, true},
		{3, 3, 3, "/2", "/3", true, false},
	} {
		p := page.Pagination{}.Numbered(tc.current, tc.total, href)
		if len(p.Links) != tc.links || p.PreviousURL != tc.previous || p.NextURL != tc.next || p.HasPreviousPage != tc.hasPrevious || p.HasNextPage != tc.hasNext {
			t.Errorf("page %d of %d = %+v", tc.current, tc.total, p)
		}
		for i, link := range p.Links {
			if link.Page != i+1 || link.URL != href(i+1) || link.IsCurrent != (i+1 == tc.current) {
				t.Errorf("page %d of %d: link %+v", tc.current, tc.total, link)
			}
		}
	}
}

func TestJoinRequestIsAPendingRow(t *testing.T) {
	site := siteWith(t, "{}", map[string]string{"templates/a.html": `{{ define "row" }}{{ with orgPendingRowFromJoinRequest . }}{{ .Email }}|{{ .DateLabelKey }}|{{ .Date }}|{{ with rolePills .Roles "sm" }}{{ .Size }}{{ range .Pills }} {{ .Label }}:{{ .Palette }}{{ end }}{{ end }}{{ end }}{{ end }}`})
	var out strings.Builder
	err := (pagetest.Visitor{Site: site, Language: "en"}).ExecuteTemplate(&out, "row", page.JoinRequestRow{
		RequesterEmail: " join@example.com ",
		CreatedAt:      " 2026-03-20 10:00 UTC ",
		Roles:          []page.RoleOption{{Slug: "qa", Name: "QA Reviewer", Palette: " emerald "}, {Slug: "ops", Palette: "orange"}, {Slug: " ", Palette: "red"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := "join@example.com|org_admin_requested_on|2026-03-20 10:00 UTC|sm QA Reviewer:emerald ops:orange"; out.String() != want {
		t.Fatalf("row = %q, want %q", out.String(), want)
	}
}

func TestSharedTemplateFunctions(t *testing.T) {
	roles := []page.RoleOption{{Name: "QA", Selected: true}, {Name: "Ops"}}
	for template, want := range map[string]string{
		`{{ range (selectedRolePills . "").Pills }}{{ .Label }};{{ end }}`:                 "QA;",
		`{{ with rolesPicker . true }}{{ len .Options }} {{ .RequireSelection }}{{ end }}`: "2 true",
		`<dialog {{ dataAutoOpen true }}>`:                                                 "<dialog data-auto-open>",
		`<dialog {{ dataAutoOpen false }}>`:                                                "<dialog >",
		`{{ upper (replace "a-b" "-" "_") }} {{ lang }}`:                                   "A_B en",
		`{{ with dict "one" 1 }}{{ .one }}{{ end }}`:                                       "1",
	} {
		site := siteWith(t, "{}", map[string]string{"templates/a.html": `{{ define "one" }}` + template + `{{ end }}`})
		var out strings.Builder
		if err := (pagetest.Visitor{Site: site, Language: "en"}).ExecuteTemplate(&out, "one", roles); err != nil || out.String() != want {
			t.Errorf("%s = %q (%v), want %q", template, out.String(), err, want)
		}
	}
	for _, template := range []string{`{{ dict "odd" }}`, `{{ dict 1 2 }}`} {
		site := siteWith(t, "{}", map[string]string{"templates/a.html": `{{ define "one" }}` + template + `{{ end }}`})
		if err := (pagetest.Visitor{Site: site, Language: "en"}).ExecuteTemplate(io.Discard, "one", nil); err == nil {
			t.Errorf("%s: no error", template)
		}
	}
}

func TestOrganizationInitials(t *testing.T) {
	for name, want := range map[string]string{"Acme Corp": "AC", "b": "B", " élan": "ÉL", "": "", "  ": ""} {
		if got := (page.OrganizationMark{Name: name}).Initials(); got != want {
			t.Errorf("initials of %q = %q, want %q", name, got, want)
		}
	}
}

func TestNumber(t *testing.T) {
	for raw, want := range map[string]int{"3": 3, " 2 ": 2, "": 7, "0": 7, "-1": 7, "two": 7} {
		if got := page.Number(raw, 7); got != want {
			t.Errorf("Number(%q) = %d, want %d", raw, got, want)
		}
	}
}

func TestBackLinkTemplateRendersHrefAndLabel(t *testing.T) {
	tmpl := english(t)

	var out bytes.Buffer
	view := page.BackLink{Href: page.OnboardingPath, LabelKey: "onboarding_title"}
	if err := tmpl.ExecuteTemplate(&out, "back_link", view); err != nil {
		t.Fatalf("render back_link: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`class="back-link"`,
		`href="/my/onboarding"`,
		html.EscapeString(english(t).T("onboarding_title")),
		`class="icon-svg`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in back_link, got:\n%s", want, body)
		}
	}
}

func TestBackLinkTemplateEmptyFieldsRenderNothing(t *testing.T) {
	tmpl := english(t)

	cases := []page.BackLink{
		{},
		{Href: "/my/onboarding"},
		{LabelKey: "onboarding_title"},
	}
	for _, view := range cases {
		var out bytes.Buffer
		if err := tmpl.ExecuteTemplate(&out, "back_link", view); err != nil {
			t.Fatalf("render back_link %+v: %v", view, err)
		}
		if strings.TrimSpace(out.String()) != "" {
			t.Fatalf("expected empty output for %+v, got: %q", view, out.String())
		}
	}
}
