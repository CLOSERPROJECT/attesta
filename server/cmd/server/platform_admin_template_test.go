package main

import (
	"bytes"
	"html"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestPlatformAdminTemplateOrganizationInviteAndPagination(t *testing.T) {
	tmpl := parseTestTemplates(t)

	view := PlatformAdminView{
		CurrentPage: 1,
		TotalPages:  3,
		Pagination: PaginationView{
			AriaLabelKey:    "platform_admin_pagination_aria",
			Links:           []PaginationLink{{Page: 1, URL: "/admin/organizations", IsCurrent: true}, {Page: 2, URL: "/admin/organizations?page=2"}, {Page: 3, URL: "/admin/organizations?page=3"}},
			HasPreviousPage: false,
			HasNextPage:     true,
			PreviousURL:     "/admin/organizations",
			NextURL:         "/admin/organizations?page=2",
			HxTarget:        "#platform-admin-results",
			HxSelect:        "#platform-admin-results",
			PushURL:         true,
		},
		Organizations: []PlatformAdminOrganizationRow{
			{
				Name:                    "Accepted Org",
				Slug:                    "accepted",
				OrgAdminEmails:          []string{"owner@example.com"},
				PendingOrgAdminEmails:   []string{"pending@example.com"},
				OrgAdminStatus:          paStatusOrgAdminAccepted,
				OrgAdminStatusClassName: "accepted",
			},
			{
				Name:                    "Pending Org",
				Slug:                    "pending",
				OrgAdminStatus:          paStatusOrgAdminPending,
				OrgAdminStatusClassName: "pending",
			},
			{
				Name:                    "Missing Org",
				Slug:                    "missing",
				OrgAdminStatus:          paStatusOrgAdminMissing,
				OrgAdminStatusClassName: "missing",
			},
		},
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "platform_admin_body", view); err != nil {
		t.Fatalf("render platform admin template: %v", err)
	}
	body := out.String()
	compactBody := strings.Join(strings.Fields(body), " ")

	hint := testCatalogT(t, "platform_admin_create_org_admin_hint")
	if !strings.Contains(body, `name="invite_email"`) || (!strings.Contains(body, hint) && !strings.Contains(body, html.EscapeString(hint))) {
		t.Fatalf("expected optional create invite field and helper text, got: %s", body)
	}
	if !strings.Contains(body, testCatalogT(t, "pa_status_org_admin_accepted")) || !strings.Contains(body, testCatalogT(t, "pa_status_org_admin_pending")) || !strings.Contains(body, testCatalogT(t, "pa_status_org_admin_missing")) {
		t.Fatalf("expected organization status labels, got: %s", body)
	}
	if !strings.Contains(body, testCatalogT(t, "platform_admin_current_org_admins")) || !strings.Contains(body, "owner@example.com") {
		t.Fatalf("expected org admin list in invite dialog, got: %s", body)
	}
	if !strings.Contains(compactBody, `aria-label="`+html.EscapeString(testCatalogT(t, "platform_admin_pagination_aria"))+`"`) ||
		!strings.Contains(compactBody, `class="pagination"`) ||
		!strings.Contains(compactBody, `class="pagination-pages"`) ||
		!strings.Contains(compactBody, `m15 18-6-6 6-6`) ||
		!strings.Contains(compactBody, `m9 18 6-6-6-6`) ||
		!strings.Contains(compactBody, `?page=2`) ||
		!strings.Contains(compactBody, `?page=3`) ||
		!strings.Contains(compactBody, `hx-target="#platform-admin-results"`) {
		t.Fatalf("expected shared pagination controls and pages, got: %s", body)
	}
	if strings.Contains(compactBody, `platform-admin-pagination`) {
		t.Fatalf("did not expect page-local platform-admin-pagination markup, got: %s", body)
	}
}

func TestPlatformAdminCategoriesPanelMarkup(t *testing.T) {
	tmpl := parseTestTemplates(t)

	view := PlatformAdminView{
		ActivePanel: "categories",
		CategoriesEditor: CategoriesEditorView{
			GroupCount: 1,
			LeafCount:  1,
			Categories: []taxonomy.CategoryNode{
				{
					Name:    "Supply Chain",
					Slug:    "supply-chain",
					Icon:    "batch-traceability",
					IconURL: "/static/taxonomy/batch-traceability.svg",
					SubCategories: []taxonomy.SubCategoryNode{
						{
							Name:        "Procurement",
							Slug:        "procurement",
							Icon:        "procurement-workflow",
							IconURL:     "/static/taxonomy/procurement-workflow.svg",
							Description: "PO management",
						},
					},
				},
			},
		},
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "platform_admin_body", view); err != nil {
		t.Fatalf("render platform_admin_body: %v", err)
	}
	body := out.String()
	cat := loadTestCatalogs(t)[defaultLocale]

	for _, want := range []string{
		`id="platform-admin-categories"`,
		testCatalogT(t, "platform_admin_categories_lead"),
		cat.T("platform_admin_taxonomy_meta", "groups", 1, "leaves", 1),
		`class="sidebar-nav-link is-active"`,
		`href="/admin/categories"`,
		`class="platform-admin-taxonomy-list"`,
		`class="platform-admin-taxonomy-icon"`,
		"Supply Chain",
		"supply-chain",
		"/static/taxonomy/batch-traceability.svg",
		"Procurement",
		"procurement-workflow",
		"PO management",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in categories panel markup, got:\n%s", want, body)
		}
	}

	if strings.Contains(body, `class="panel-head-actions"`) && strings.Contains(body, `name="invite_email"`) {
		t.Fatalf("did not expect org invite fields on categories panel")
	}
}

func TestPlatformAdminCategoriesPanelEmptyState(t *testing.T) {
	tmpl := parseTestTemplates(t)

	view := PlatformAdminView{
		ActivePanel:      "categories",
		CategoriesEditor: CategoriesEditorView{},
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "platform_admin_body", view); err != nil {
		t.Fatalf("render platform_admin_body: %v", err)
	}
	body := out.String()

	if !strings.Contains(body, testCatalogT(t, "platform_admin_no_categories")) {
		t.Fatalf("expected empty state message, got:\n%s", body)
	}
	if !strings.Contains(body, `class="empty-state"`) {
		t.Fatalf("expected empty-state markup, got:\n%s", body)
	}
	cat := loadTestCatalogs(t)[defaultLocale]
	if !strings.Contains(body, cat.T("platform_admin_taxonomy_meta", "groups", 0, "leaves", 0)) {
		t.Fatalf("expected empty meta pill counts, got:\n%s", body)
	}
}

func TestPlatformAdminCategoriesPanelNewGroupForm(t *testing.T) {
	tmpl := parseTestTemplates(t)

	view := PlatformAdminView{
		ActivePanel: "categories",
		CategoriesEditor: CategoriesEditorView{
			GroupCount: 1,
			LeafCount:  1,
			Form: CategoriesEditorForm{
				Open:  true,
				Level: "group",
				Mode:  "create",
			},
		},
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "platform_admin_categories_panel", view); err != nil {
		t.Fatalf("render platform_admin_categories_panel: %v", err)
	}
	body := out.String()

	if !strings.Contains(body, `name="intent"`) || !strings.Contains(body, `value="create"`) {
		t.Fatalf("expected create intent in group form, got:\n%s", body)
	}
	if strings.Contains(body, `name="description_`) || strings.Contains(body, "categories-editor-description") {
		t.Fatalf("group form must not include description field, got:\n%s", body)
	}
}

func TestPlatformAdminCategoriesPanelHTMXActions(t *testing.T) {
	tmpl := parseTestTemplates(t)

	view := PlatformAdminView{
		ActivePanel: "categories",
		CategoriesEditor: CategoriesEditorView{
			GroupCount: 1,
			LeafCount:  1,
			IconKeys:   []string{"weee", "batch-traceability"},
			Categories: []taxonomy.CategoryNode{
				{
					Name:         "Supply Chain",
					Slug:         "supply-chain",
					Icon:         "batch-traceability",
					IconURL:      "/static/taxonomy/batch-traceability.svg",
					CanDelete:    false,
					DeleteReason: adminTaxonomyReasonHasSubcategories,
					CanMoveDown:  false,
					SubCategories: []taxonomy.SubCategoryNode{
						{
							Name:        "Procurement",
							Slug:        "procurement",
							Icon:        "procurement-workflow",
							IconURL:     "/static/taxonomy/procurement-workflow.svg",
							Description: "PO management",
							CanDelete:   true,
							CanMoveUp:   false,
							CanMoveDown: false,
						},
					},
				},
			},
		},
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "platform_admin_categories_panel", view); err != nil {
		t.Fatalf("render platform_admin_categories_panel: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`hx-get="/admin/categories?new=group"`,
		`hx-target="#platform-admin-categories"`,
		`hx-swap="outerHTML"`,
		`hx-swap="outerHTML transition:true"`,
		`view-transition-name: taxonomy-group-supply-chain`,
		`view-transition-name: taxonomy-leaf-supply-chain-procurement`,
		`hx-get="/admin/categories?new=sub&amp;parent=supply-chain"`,
		`hx-get="/admin/categories?edit=group&amp;slug=supply-chain"`,
		`hx-get="/admin/categories?edit=sub&amp;parent=supply-chain&amp;slug=procurement"`,
		`hx-post="/admin/categories"`,
		`hx-post="/admin/categories/supply-chain/subcategories"`,
		`hx-sync="#platform-admin-categories:queue all"`,
		`hx-disabled-elt=".platform-admin-taxonomy-reorder"`,
		`name="direction"`,
		`value="up"`,
		`value="down"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in categories panel HTMX markup, got:\n%s", want, body)
		}
	}
}

func TestPlatformAdminCategoriesPanelDeleteDialog(t *testing.T) {
	tmpl := parseTestTemplates(t)

	view := PlatformAdminView{
		ActivePanel: "categories",
		CategoriesEditor: CategoriesEditorView{
			GroupCount: 1,
			LeafCount:  1,
			Categories: []taxonomy.CategoryNode{
				{
					Name:      "Empty Group",
					Slug:      "empty-group",
					Icon:      "weee",
					IconURL:   "/static/taxonomy/weee.svg",
					CanDelete: true,
					SubCategories: []taxonomy.SubCategoryNode{
						{
							Name:         "Leaf",
							Slug:         "leaf",
							Icon:         "weee",
							IconURL:      "/static/taxonomy/weee.svg",
							CanDelete:    false,
							DeleteReason: adminTaxonomyInUseByStream,
						},
					},
				},
			},
		},
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "platform_admin_categories_panel", view); err != nil {
		t.Fatalf("render platform_admin_categories_panel: %v", err)
	}
	body := out.String()

	if !strings.Contains(body, `<dialog id="delete-group-empty-group" class="dialog">`) {
		t.Fatalf("expected delete dialog for deletable group, got:\n%s", body)
	}
	if strings.Contains(body, `<dialog id="delete-sub-empty-group-leaf" class="dialog">`) {
		t.Fatalf("expected no delete dialog for blocked leaf, got:\n%s", body)
	}
	if !strings.Contains(body, `title="`+testCatalogT(t, adminTaxonomyInUseByStream)+`"`) {
		t.Fatalf("expected disabled delete title for blocked leaf, got:\n%s", body)
	}
}

func TestPlatformAdminCategoriesPanelFormIconGridAndCancel(t *testing.T) {
	tmpl := parseTestTemplates(t)

	view := PlatformAdminView{
		ActivePanel: "categories",
		CategoriesEditor: CategoriesEditorView{
			Form: CategoriesEditorForm{
				Open:       true,
				Level:      "leaf",
				Mode:       "create",
				ParentSlug: "supply-chain",
				Text:       adminTextView("categories-editor", "", "en", adminText{}, adminText{}),
			},
			IconKeys: []string{"weee", "batch-traceability"},
		},
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "platform_admin_categories_form", view.CategoriesEditor); err != nil {
		t.Fatalf("render platform_admin_categories_form: %v", err)
	}
	body := out.String()

	for _, want := range []string{
		`data-taxonomy-icon-picker`,
		`/static/taxonomy/weee.svg`,
		`/static/taxonomy/batch-traceability.svg`,
		`name="description_`,
		`hx-get="/admin/categories"`,
		`hx-target="#platform-admin-categories"`,
		`id="categories-editor-form"`,
		testCatalogT(t, "platform_admin_form_new_subcategory"),
		`<label for="categories-editor-icon-toggle">` + testCatalogT(t, "platform_admin_form_icon_label") + `</label>`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in leaf create form, got:\n%s", want, body)
		}
	}
	nameIdx := strings.Index(body, `id="categories-editor-name"`)
	descIdx := strings.Index(body, `id="categories-editor-description"`)
	iconIdx := strings.Index(body, `id="categories-editor-icon-toggle"`)
	if nameIdx < 0 || descIdx < 0 || iconIdx < 0 || !(nameIdx < descIdx && descIdx < iconIdx) {
		t.Fatalf("expected field order name → description → icon, got indices name=%d desc=%d icon=%d\n%s", nameIdx, descIdx, iconIdx, body)
	}
}

func TestPlatformAdminCategoriesPanelErrorWhenFormClosed(t *testing.T) {
	tmpl := parseTestTemplates(t)

	view := PlatformAdminView{
		ActivePanel: "categories",
		CategoriesEditor: CategoriesEditorView{
			Form: CategoriesEditorForm{
				Open:  false,
				Error: adminTaxonomyErrorReorderBoundary,
			},
		},
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "platform_admin_categories_panel", view); err != nil {
		t.Fatalf("render platform_admin_categories_panel: %v", err)
	}
	body := out.String()

	if !strings.Contains(body, `class="error platform-admin-taxonomy-panel-error"`) ||
		!strings.Contains(body, testCatalogT(t, adminTaxonomyErrorReorderBoundary)) {
		t.Fatalf("expected panel-level error when form is closed, got:\n%s", body)
	}
	if strings.Contains(body, `id="categories-editor-form"`) {
		t.Fatalf("did not expect open form when showing panel error, got:\n%s", body)
	}
}

func TestPlatformAdminOrganizationsConfirmationUsesDataToast(t *testing.T) {
	tmpl := parseTestTemplates(t)

	view := PlatformAdminView{
		ActivePanel:  "organizations",
		Confirmation: paConfirmationOrganizationUpdated,
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "platform_admin_main", view); err != nil {
		t.Fatalf("render platform_admin_main: %v", err)
	}
	body := out.String()

	if !strings.Contains(body, testCatalogT(t, paConfirmationOrganizationUpdated)) {
		t.Fatalf("expected confirmation text, got:\n%s", body)
	}
	if !strings.Contains(body, `<p class="confirmation" data-toast>`) {
		t.Fatalf("expected <p class=\"confirmation\" data-toast>, got:\n%s", body)
	}
}

func TestPlatformAdminCategoriesConfirmationUsesDataToast(t *testing.T) {
	tmpl := parseTestTemplates(t)

	view := PlatformAdminView{
		ActivePanel: "categories",
		CategoriesEditor: CategoriesEditorView{
			Confirmation: adminTaxonomyConfirmSubcategoryReordered,
		},
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "platform_admin_categories_panel", view); err != nil {
		t.Fatalf("render platform_admin_categories_panel: %v", err)
	}
	body := out.String()

	if !strings.Contains(body, testCatalogT(t, "admin_taxonomy_confirm_subcategory_reordered")) {
		t.Fatalf("expected confirmation text, got:\n%s", body)
	}
	if !strings.Contains(body, `class="confirmation" data-toast`) &&
		!strings.Contains(body, `data-toast`) {
		t.Fatalf("expected confirmation to opt into data-toast, got:\n%s", body)
	}
	// Prefer exact attribute adjacency used in template:
	if !strings.Contains(body, `<p class="confirmation" data-toast>`) {
		t.Fatalf("expected <p class=\"confirmation\" data-toast>, got:\n%s", body)
	}
}
