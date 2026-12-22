package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestAdminConsoleTemplateSoftNavContract(t *testing.T) {
	tmpl := parseTestTemplates(t)

	mainCrumbs := page.Breadcrumbs{Items: []page.Breadcrumb{
		{Label: page.Literal("MainSlot"), Href: "/main-slot", Current: true},
	}}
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
