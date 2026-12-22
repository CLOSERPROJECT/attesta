package main

import (
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
)

func wantsCategoriesPanelPartial(r *http.Request) bool {
	if !isHTMXRequest(r) {
		return false
	}
	return htmxTargetID(r) == "platform-admin-categories"
}

func (s *Server) handleAdminCategories(w http.ResponseWriter, r *http.Request) {
	admin, ok := s.requirePlatformAdmin(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		s.renderCategoriesEditor(w, r, admin, "", "", nil)
	case http.MethodPost:
		if r.URL.Path != "/admin/categories" {
			http.NotFound(w, r)
			return
		}
		s.handleAdminCategoriesPost(w, r, admin)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// categoriesEditorFormFromPost reads the create and edit form. Its buttons post
// the intent, "switch-it" being a change of language that saves nothing.
func categoriesEditorFormFromPost(r *http.Request, level, parentSlug string) (intent string, form *CategoriesEditorForm) {
	intent, switchTo, _ := strings.Cut(strings.TrimSpace(r.Form.Get("intent")), "-")
	form = &CategoriesEditorForm{
		Open:              true,
		Level:             level,
		Mode:              "create",
		ParentSlug:        parentSlug,
		Slug:              strings.TrimSpace(r.Form.Get("slug")),
		Icon:              strings.TrimSpace(r.Form.Get("icon")),
		typedNames:        postedText(r.Form, "name"),
		typedDescriptions: postedText(r.Form, "description"),
	}
	if form.Slug != "" {
		form.Mode = "edit"
	}
	form.Locale, _ = supportedLocale(r.Form.Get("locale"))
	if intent == "switch" {
		form.Locale, _ = supportedLocale(switchTo)
	}
	return intent, form
}

// refuseCategoriesForm gives the form back, in English when English is what is missing.
func (s *Server) refuseCategoriesForm(w http.ResponseWriter, r *http.Request, admin *AccountUser, errKey string, form *CategoriesEditorForm) {
	if errKey == adminTaxonomyErrorNameEnglish || errKey == adminTaxonomyErrorDescriptionEnglish {
		form.Locale = localized.Primary
	}
	s.renderCategoriesEditor(w, r, admin, "", errKey, form)
}

func (s *Server) handleAdminCategoriesPost(w http.ResponseWriter, r *http.Request, admin *AccountUser) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}

	intent, form := categoriesEditorFormFromPost(r, "group", "")
	switch intent {
	case "switch":
		s.renderCategoriesEditor(w, r, admin, "", "", form)
	case "create":
		_, err := s.store.CreateCategory(r.Context(), Category{
			Slug:  canonifySlug(form.typedNames[localized.Primary]),
			Names: form.typedNames,
			Icon:  form.Icon,
		})
		if err != nil {
			s.refuseCategoriesForm(w, r, admin, taxonomyGroupMutationErrorKey(err), form)
			return
		}
		s.renderCategoriesEditor(w, r, admin, adminTaxonomyConfirmCategoryCreated, "", nil)
	case "update":
		names, _, _, err := s.savedTaxonomyText(r.Context(), *form)
		if err == nil {
			_, err = s.store.UpdateCategory(r.Context(), form.Slug, typedOver(names, form.typedNames), form.Icon)
		}
		if err != nil {
			s.refuseCategoriesForm(w, r, admin, taxonomyGroupMutationErrorKey(err), form)
			return
		}
		s.renderCategoriesEditor(w, r, admin, adminTaxonomyConfirmCategoryUpdated, "", nil)
	case "delete":
		slug := strings.TrimSpace(r.Form.Get("slug"))
		if err := s.store.DeleteCategory(r.Context(), slug); err != nil {
			s.renderCategoriesEditor(w, r, admin, "", taxonomyGroupMutationErrorKey(err), nil)
			return
		}
		s.renderCategoriesEditor(w, r, admin, adminTaxonomyConfirmCategoryDeleted, "", nil)
	case "reorder":
		slug := strings.TrimSpace(r.Form.Get("slug"))
		direction := strings.TrimSpace(r.Form.Get("direction"))
		if err := s.store.ReorderCategory(r.Context(), slug, direction); err != nil {
			s.renderCategoriesEditor(w, r, admin, "", taxonomyGroupMutationErrorKey(err), nil)
			return
		}
		s.renderCategoriesEditor(w, r, admin, adminTaxonomyConfirmCategoryReordered, "", nil)
	default:
		http.Error(w, "unknown intent", http.StatusBadRequest)
	}
}

func (s *Server) handleAdminCategoriesPath(w http.ResponseWriter, r *http.Request) {
	admin, ok := s.requirePlatformAdmin(w, r)
	if !ok {
		return
	}

	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/admin/categories/"), "/")
	parts := strings.Split(rest, "/")
	if len(parts) != 2 || parts[1] != "subcategories" || strings.TrimSpace(parts[0]) == "" {
		http.NotFound(w, r)
		return
	}
	parentSlug := strings.TrimSpace(parts[0])

	switch r.Method {
	case http.MethodPost:
		s.handleAdminSubcategoriesPost(w, r, admin, parentSlug)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleAdminSubcategoriesPost(w http.ResponseWriter, r *http.Request, admin *AccountUser, parentSlug string) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}

	intent, form := categoriesEditorFormFromPost(r, "leaf", parentSlug)
	switch intent {
	case "switch":
		s.renderCategoriesEditor(w, r, admin, "", "", form)
	case "create":
		_, err := s.store.CreateSubCategory(r.Context(), SubCategory{
			CategorySlug: parentSlug,
			Slug:         canonifySlug(form.typedNames[localized.Primary]),
			Names:        form.typedNames,
			Icon:         form.Icon,
			Descriptions: form.typedDescriptions,
		})
		if err != nil {
			s.refuseCategoriesForm(w, r, admin, taxonomyLeafMutationErrorKey(err), form)
			return
		}
		s.renderCategoriesEditor(w, r, admin, adminTaxonomyConfirmSubcategoryCreated, "", nil)
	case "update":
		names, descriptions, _, err := s.savedTaxonomyText(r.Context(), *form)
		if err == nil {
			_, err = s.store.UpdateSubCategory(r.Context(), parentSlug, form.Slug,
				typedOver(names, form.typedNames), form.Icon, typedOver(descriptions, form.typedDescriptions))
		}
		if err != nil {
			s.refuseCategoriesForm(w, r, admin, taxonomyLeafMutationErrorKey(err), form)
			return
		}
		s.renderCategoriesEditor(w, r, admin, adminTaxonomyConfirmSubcategoryUpdated, "", nil)
	case "delete":
		slug := strings.TrimSpace(r.Form.Get("slug"))
		if err := s.DeleteSubCategory(r.Context(), parentSlug, slug); err != nil {
			s.renderCategoriesEditor(w, r, admin, "", taxonomyLeafMutationErrorKey(err), nil)
			return
		}
		s.renderCategoriesEditor(w, r, admin, adminTaxonomyConfirmSubcategoryDeleted, "", nil)
	case "reorder":
		slug := strings.TrimSpace(r.Form.Get("slug"))
		direction := strings.TrimSpace(r.Form.Get("direction"))
		if err := s.store.ReorderSubCategory(r.Context(), parentSlug, slug, direction); err != nil {
			s.renderCategoriesEditor(w, r, admin, "", taxonomyLeafMutationErrorKey(err), nil)
			return
		}
		s.renderCategoriesEditor(w, r, admin, adminTaxonomyConfirmSubcategoryReordered, "", nil)
	default:
		http.Error(w, "unknown intent", http.StatusBadRequest)
	}
}

func (s *Server) renderCategoriesEditor(w http.ResponseWriter, r *http.Request, admin *AccountUser, confirmation, formErr string, formState *CategoriesEditorForm) {
	editor, err := s.buildCategoriesEditorView(r.Context(), r.URL.Query(), localeFromRequest(r), formErr, confirmation, formState)
	if err != nil {
		logAndHTTPError(w, r, http.StatusInternalServerError, "failed to load categories editor", err, "failed to load platform admin categories")
		return
	}
	view := PlatformAdminView{
		PageBase:         s.pageBaseForUser(r, admin, "platform_admin_body", "", ""),
		ActivePanel:      "categories",
		CategoriesEditor: editor,
		Breadcrumbs:      buildPlatformAdminBreadcrumbs("categories"),
		Confirmation:     confirmation,
	}
	view.Console = platformAdminConsole(view)

	if wantsCategoriesPanelPartial(r) {
		if err := s.render(w, r, "platform_admin_categories_panel", view); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}
	if wantsAdminConsolePartial(r) {
		if err := s.render(w, r, "admin_console", view.Console); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}
	if err := s.render(w, r, "platform_admin.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
