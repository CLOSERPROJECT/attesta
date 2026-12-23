package main

import (
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

func (s adminPages) Categories(w http.ResponseWriter, r *http.Request, visitor access.PlatformAdmin) {
	s.renderCategoriesEditor(w, r, visitor.User, "", "", nil)
}

// categoriesEditorFormFromPost reads the create and edit form. Its buttons post
// the intent, "switch-it" being a change of language that saves nothing.
func categoriesEditorFormFromPost(r *http.Request, level, parentSlug string) (intent string, form *CategoriesEditorForm) {
	intent, switchTo, _ := strings.Cut(strings.TrimSpace(r.Form.Get("intent")), "-")
	form = &CategoriesEditorForm{
		Open:       true,
		Level:      level,
		Mode:       "create",
		ParentSlug: parentSlug,
		Slug:       strings.TrimSpace(r.Form.Get("slug")),
		Icon:       strings.TrimSpace(r.Form.Get("icon")),
		typed:      postedAdminText(r.Form),
	}
	if form.Slug != "" {
		form.Mode = "edit"
	}
	form.locale, _ = page.KnownLanguage(r.Form.Get("locale"))
	if intent == "switch" {
		form.locale, _ = page.KnownLanguage(switchTo)
	}
	return intent, form
}

// refuseCategoriesForm gives the form back, in English when English is what is missing.
func (s adminPages) refuseCategoriesForm(w http.ResponseWriter, r *http.Request, admin *access.User, errKey string, form *CategoriesEditorForm) {
	if errKey == englishNameMissingKey || errKey == englishDescriptionMissingKey {
		form.locale = localized.Primary
	}
	s.renderCategoriesEditor(w, r, admin, "", errKey, form)
}

func (s adminPages) ChangeCategories(w http.ResponseWriter, r *http.Request, visitor access.PlatformAdmin) {
	admin := visitor.User
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}

	intent, form := categoriesEditorFormFromPost(r, "group", "")
	switch intent {
	case "switch":
		s.renderCategoriesEditor(w, r, admin, "", "", form)
	case "create":
		err := s.categories.AddCategory(r.Context(), form.typed.names, form.Icon)
		if err != nil {
			s.refuseCategoriesForm(w, r, admin, taxonomyGroupMutationErrorKey(err), form)
			return
		}
		s.renderCategoriesEditor(w, r, admin, "admin_taxonomy_confirm_category_created", "", nil)
	case "update":
		err := s.categories.EditCategory(r.Context(), form.Slug, form.typed.names, form.Icon)
		if err != nil {
			s.refuseCategoriesForm(w, r, admin, taxonomyGroupMutationErrorKey(err), form)
			return
		}
		s.renderCategoriesEditor(w, r, admin, "admin_taxonomy_confirm_category_updated", "", nil)
	case "delete":
		slug := strings.TrimSpace(r.Form.Get("slug"))
		if err := s.categories.DeleteCategory(r.Context(), slug); err != nil {
			s.renderCategoriesEditor(w, r, admin, "", taxonomyGroupMutationErrorKey(err), nil)
			return
		}
		s.renderCategoriesEditor(w, r, admin, "admin_taxonomy_confirm_category_deleted", "", nil)
	case "reorder":
		slug := strings.TrimSpace(r.Form.Get("slug"))
		direction := strings.TrimSpace(r.Form.Get("direction"))
		if err := s.categories.MoveCategory(r.Context(), slug, direction); err != nil {
			s.renderCategoriesEditor(w, r, admin, "", taxonomyGroupMutationErrorKey(err), nil)
			return
		}
		s.renderCategoriesEditor(w, r, admin, "admin_taxonomy_confirm_category_reordered", "", nil)
	default:
		http.Error(w, "unknown intent", http.StatusBadRequest)
	}
}

func (s adminPages) ChangeSubcategories(w http.ResponseWriter, r *http.Request, visitor access.PlatformAdmin) {
	admin, parentSlug := visitor.User, strings.TrimSpace(r.PathValue("category"))
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}

	intent, form := categoriesEditorFormFromPost(r, "leaf", parentSlug)
	switch intent {
	case "switch":
		s.renderCategoriesEditor(w, r, admin, "", "", form)
	case "create":
		err := s.categories.AddSubCategory(r.Context(), parentSlug, form.typed.names, form.typed.descriptions, form.Icon)
		if err != nil {
			s.refuseCategoriesForm(w, r, admin, taxonomyLeafMutationErrorKey(err), form)
			return
		}
		s.renderCategoriesEditor(w, r, admin, "admin_taxonomy_confirm_subcategory_created", "", nil)
	case "update":
		err := s.categories.EditSubCategory(r.Context(), parentSlug, form.Slug, form.typed.names, form.typed.descriptions, form.Icon)
		if err != nil {
			s.refuseCategoriesForm(w, r, admin, taxonomyLeafMutationErrorKey(err), form)
			return
		}
		s.renderCategoriesEditor(w, r, admin, "admin_taxonomy_confirm_subcategory_updated", "", nil)
	case "delete":
		slug := strings.TrimSpace(r.Form.Get("slug"))
		if err := s.categories.DeleteSubCategory(r.Context(), parentSlug, slug); err != nil {
			s.renderCategoriesEditor(w, r, admin, "", taxonomyLeafMutationErrorKey(err), nil)
			return
		}
		s.renderCategoriesEditor(w, r, admin, "admin_taxonomy_confirm_subcategory_deleted", "", nil)
	case "reorder":
		slug := strings.TrimSpace(r.Form.Get("slug"))
		direction := strings.TrimSpace(r.Form.Get("direction"))
		if err := s.categories.MoveSubCategory(r.Context(), parentSlug, slug, direction); err != nil {
			s.renderCategoriesEditor(w, r, admin, "", taxonomyLeafMutationErrorKey(err), nil)
			return
		}
		s.renderCategoriesEditor(w, r, admin, "admin_taxonomy_confirm_subcategory_reordered", "", nil)
	default:
		http.Error(w, "unknown intent", http.StatusBadRequest)
	}
}

func (s adminPages) renderCategoriesEditor(w http.ResponseWriter, r *http.Request, admin *access.User, confirmation, formErr string, formState *CategoriesEditorForm) {
	editor, err := s.buildCategoriesEditorView(r.Context(), r.URL.Query(), page.Language(r), formErr, confirmation, formState)
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load categories editor", err, "failed to load platform admin categories")
		return
	}
	view := PlatformAdminView{
		Base:             s.site.BaseFor(r, admin.Person(), "platform_admin_body"),
		ActivePanel:      "categories",
		CategoriesEditor: editor,
		Breadcrumbs:      buildPlatformAdminBreadcrumbs("categories"),
		Confirmation:     confirmation,
	}
	if page.Swaps(r, "platform-admin-categories") {
		if err := s.site.Render(w, r, "platform_admin_categories_panel", view); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}
	s.renderAdminConsole(w, r, http.StatusOK, view)
}
