package main

import (
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func wantsCategoriesPanelPartial(r *http.Request) bool {
	if !page.IsHTMX(r) {
		return false
	}
	return page.HTMXTarget(r) == "platform-admin-categories"
}

func (s adminPages) Categories(w http.ResponseWriter, r *http.Request, visitor PlatformAdmin) {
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
func (s *Server) refuseCategoriesForm(w http.ResponseWriter, r *http.Request, admin *AccountUser, errKey string, form *CategoriesEditorForm) {
	if errKey == adminTextErrorNameEnglish || errKey == adminTaxonomyErrorDescriptionEnglish {
		form.locale = localized.Primary
	}
	s.renderCategoriesEditor(w, r, admin, "", errKey, form)
}

func (s adminPages) ChangeCategories(w http.ResponseWriter, r *http.Request, visitor PlatformAdmin) {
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
		err := s.categories().AddCategory(r.Context(), form.typed.names, form.Icon)
		if err != nil {
			s.refuseCategoriesForm(w, r, admin, taxonomyGroupMutationErrorKey(err), form)
			return
		}
		s.renderCategoriesEditor(w, r, admin, adminTaxonomyConfirmCategoryCreated, "", nil)
	case "update":
		err := s.categories().EditCategory(r.Context(), form.Slug, form.typed.names, form.Icon)
		if err != nil {
			s.refuseCategoriesForm(w, r, admin, taxonomyGroupMutationErrorKey(err), form)
			return
		}
		s.renderCategoriesEditor(w, r, admin, adminTaxonomyConfirmCategoryUpdated, "", nil)
	case "delete":
		slug := strings.TrimSpace(r.Form.Get("slug"))
		if err := s.categories().DeleteCategory(r.Context(), slug); err != nil {
			s.renderCategoriesEditor(w, r, admin, "", taxonomyGroupMutationErrorKey(err), nil)
			return
		}
		s.renderCategoriesEditor(w, r, admin, adminTaxonomyConfirmCategoryDeleted, "", nil)
	case "reorder":
		slug := strings.TrimSpace(r.Form.Get("slug"))
		direction := strings.TrimSpace(r.Form.Get("direction"))
		if err := s.categories().MoveCategory(r.Context(), slug, direction); err != nil {
			s.renderCategoriesEditor(w, r, admin, "", taxonomyGroupMutationErrorKey(err), nil)
			return
		}
		s.renderCategoriesEditor(w, r, admin, adminTaxonomyConfirmCategoryReordered, "", nil)
	default:
		http.Error(w, "unknown intent", http.StatusBadRequest)
	}
}

func (s adminPages) ChangeSubcategories(w http.ResponseWriter, r *http.Request, visitor PlatformAdmin) {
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
		err := s.categories().AddSubCategory(r.Context(), parentSlug, form.typed.names, form.typed.descriptions, form.Icon)
		if err != nil {
			s.refuseCategoriesForm(w, r, admin, taxonomyLeafMutationErrorKey(err), form)
			return
		}
		s.renderCategoriesEditor(w, r, admin, adminTaxonomyConfirmSubcategoryCreated, "", nil)
	case "update":
		err := s.categories().EditSubCategory(r.Context(), parentSlug, form.Slug, form.typed.names, form.typed.descriptions, form.Icon)
		if err != nil {
			s.refuseCategoriesForm(w, r, admin, taxonomyLeafMutationErrorKey(err), form)
			return
		}
		s.renderCategoriesEditor(w, r, admin, adminTaxonomyConfirmSubcategoryUpdated, "", nil)
	case "delete":
		slug := strings.TrimSpace(r.Form.Get("slug"))
		if err := s.categories().DeleteSubCategory(r.Context(), parentSlug, slug); err != nil {
			s.renderCategoriesEditor(w, r, admin, "", taxonomyLeafMutationErrorKey(err), nil)
			return
		}
		s.renderCategoriesEditor(w, r, admin, adminTaxonomyConfirmSubcategoryDeleted, "", nil)
	case "reorder":
		slug := strings.TrimSpace(r.Form.Get("slug"))
		direction := strings.TrimSpace(r.Form.Get("direction"))
		if err := s.categories().MoveSubCategory(r.Context(), parentSlug, slug, direction); err != nil {
			s.renderCategoriesEditor(w, r, admin, "", taxonomyLeafMutationErrorKey(err), nil)
			return
		}
		s.renderCategoriesEditor(w, r, admin, adminTaxonomyConfirmSubcategoryReordered, "", nil)
	default:
		http.Error(w, "unknown intent", http.StatusBadRequest)
	}
}

func (s *Server) renderCategoriesEditor(w http.ResponseWriter, r *http.Request, admin *AccountUser, confirmation, formErr string, formState *CategoriesEditorForm) {
	editor, err := s.buildCategoriesEditorView(r.Context(), r.URL.Query(), page.Language(r), formErr, confirmation, formState)
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load categories editor", err, "failed to load platform admin categories")
		return
	}
	view := PlatformAdminView{
		Base:             s.site.BaseFor(r, admin.person(), "platform_admin_body"),
		ActivePanel:      "categories",
		CategoriesEditor: editor,
		Breadcrumbs:      buildPlatformAdminBreadcrumbs("categories"),
		Confirmation:     confirmation,
	}
	view.Console = platformAdminConsole(view)

	if wantsCategoriesPanelPartial(r) {
		if err := s.site.Render(w, r, "platform_admin_categories_panel", view); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}
	if page.WantsConsole(r) {
		if err := s.site.Render(w, r, "admin_console", view.Console); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}
	if err := s.site.Render(w, r, "platform_admin.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
