package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func TestCategorySidebarTemplateHTMXLeaf(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	view := CategorySidebarView{
		TitleKey: "my_home_categories_title",
		Categories: []CategorySidebarCategoryView{{
			Slug: "supply-chain", Name: page.Literal("Supply Chain"), IconURL: "/c.svg", Expanded: true,
			SubCategories: []CategorySidebarLeafView{{
				Slug: "procurement", Name: page.Literal("Procurement"), Active: true,
				IconURL:    "/static/taxonomy/procurement-workflow.svg",
				PartialURL: "/streams/public?category=supply-chain&subCategory=procurement",
				PushURL:    "/?category=supply-chain&subCategory=procurement",
				Href:       "/?category=supply-chain&subCategory=procurement#streams",
			}},
		}},
	}
	if err := tmpl.ExecuteTemplate(&out, "category_sidebar", view); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`class="category-sidebar"`,
		`class="category-sidebar-title">` + testCatalogInHTML(t, "my_home_categories_title") + `<`,
		`hx-get="/streams/public?category=supply-chain&amp;subCategory=procurement"`,
		`hx-push-url="/?category=supply-chain&amp;subCategory=procurement"`,
		`class="category-sidebar-subcategory-icon"`,
		`src="/static/taxonomy/procurement-workflow.svg"`,
		`is-active`,
		`aria-current="true"`,
		`href="/?category=supply-chain&amp;subCategory=procurement#streams"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in %s", want, body)
		}
	}
}

func TestCategorySidebarTemplateAnchorLeaf(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	view := CategorySidebarView{
		TitleKey: "my_home_categories_title",
		Categories: []CategorySidebarCategoryView{{
			Slug: "supply-chain", Name: page.Literal("Supply Chain"), Expanded: true,
			SubCategories: []CategorySidebarLeafView{{
				Slug: "procurement", Name: page.Literal("Procurement"),
				Href: "#cat-supply-chain--procurement",
			}},
		}},
	}
	if err := tmpl.ExecuteTemplate(&out, "category_sidebar", view); err != nil {
		t.Fatalf("render: %v", err)
	}
	body := out.String()
	if !strings.Contains(body, `href="#cat-supply-chain--procurement"`) {
		t.Fatalf("missing anchor href, got %s", body)
	}
	if strings.Contains(body, "hx-get=") {
		t.Fatalf("a link to a section must not load anything, got %s", body)
	}
}
