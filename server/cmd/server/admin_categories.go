package main

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func (s adminPages) Categories(w http.ResponseWriter, r *http.Request, visitor access.PlatformAdmin) {
	s.renderCategories(w, r, visitor.User, "", "", nil)
}

func (s adminPages) ChangeCategories(w http.ResponseWriter, r *http.Request, visitor access.PlatformAdmin) {
	admin := visitor.User
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}

	intent, form := postedCategoryForm(r, "group", "")
	switch intent {
	case "switch":
		s.renderCategories(w, r, admin, "", "", form)
	case "create":
		err := s.categories.AddCategory(r.Context(), form.typed.names, form.Icon)
		if err != nil {
			s.refuseCategoryForm(w, r, admin, categoryErrorKey(err), form)
			return
		}
		s.renderCategories(w, r, admin, "admin_taxonomy_confirm_category_created", "", nil)
	case "update":
		err := s.categories.EditCategory(r.Context(), form.Slug, form.typed.names, form.Icon)
		if err != nil {
			s.refuseCategoryForm(w, r, admin, categoryErrorKey(err), form)
			return
		}
		s.renderCategories(w, r, admin, "admin_taxonomy_confirm_category_updated", "", nil)
	case "delete":
		slug := strings.TrimSpace(r.Form.Get("slug"))
		if err := s.categories.DeleteCategory(r.Context(), slug); err != nil {
			s.renderCategories(w, r, admin, "", categoryErrorKey(err), nil)
			return
		}
		s.renderCategories(w, r, admin, "admin_taxonomy_confirm_category_deleted", "", nil)
	case "reorder":
		slug := strings.TrimSpace(r.Form.Get("slug"))
		direction := strings.TrimSpace(r.Form.Get("direction"))
		if err := s.categories.MoveCategory(r.Context(), slug, direction); err != nil {
			s.renderCategories(w, r, admin, "", categoryErrorKey(err), nil)
			return
		}
		s.renderCategories(w, r, admin, "admin_taxonomy_confirm_category_reordered", "", nil)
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

	intent, form := postedCategoryForm(r, "leaf", parentSlug)
	switch intent {
	case "switch":
		s.renderCategories(w, r, admin, "", "", form)
	case "create":
		err := s.categories.AddSubCategory(r.Context(), parentSlug, form.typed.names, form.typed.descriptions, form.Icon)
		if err != nil {
			s.refuseCategoryForm(w, r, admin, subCategoryErrorKey(err), form)
			return
		}
		s.renderCategories(w, r, admin, "admin_taxonomy_confirm_subcategory_created", "", nil)
	case "update":
		err := s.categories.EditSubCategory(r.Context(), parentSlug, form.Slug, form.typed.names, form.typed.descriptions, form.Icon)
		if err != nil {
			s.refuseCategoryForm(w, r, admin, subCategoryErrorKey(err), form)
			return
		}
		s.renderCategories(w, r, admin, "admin_taxonomy_confirm_subcategory_updated", "", nil)
	case "delete":
		slug := strings.TrimSpace(r.Form.Get("slug"))
		if err := s.categories.DeleteSubCategory(r.Context(), parentSlug, slug); err != nil {
			s.renderCategories(w, r, admin, "", subCategoryErrorKey(err), nil)
			return
		}
		s.renderCategories(w, r, admin, "admin_taxonomy_confirm_subcategory_deleted", "", nil)
	case "reorder":
		slug := strings.TrimSpace(r.Form.Get("slug"))
		direction := strings.TrimSpace(r.Form.Get("direction"))
		if err := s.categories.MoveSubCategory(r.Context(), parentSlug, slug, direction); err != nil {
			s.renderCategories(w, r, admin, "", subCategoryErrorKey(err), nil)
			return
		}
		s.renderCategories(w, r, admin, "admin_taxonomy_confirm_subcategory_reordered", "", nil)
	default:
		http.Error(w, "unknown intent", http.StatusBadRequest)
	}
}

// postedCategoryForm reads the create and edit form. Its buttons post
// the intent, "switch-it" being a change of language that saves nothing.
func postedCategoryForm(r *http.Request, level, parentSlug string) (intent string, form *categoryForm) {
	intent, switchTo, _ := strings.Cut(strings.TrimSpace(r.Form.Get("intent")), "-")
	form = &categoryForm{
		Open:       true,
		Level:      level,
		Mode:       "create",
		ParentSlug: parentSlug,
		Slug:       strings.TrimSpace(r.Form.Get("slug")),
		Icon:       strings.TrimSpace(r.Form.Get("icon")),
		typed:      postedTranslations(r.Form),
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

// refuseCategoryForm gives the form back, in English when English is what is missing.
func (s adminPages) refuseCategoryForm(w http.ResponseWriter, r *http.Request, admin *access.User, errKey string, form *categoryForm) {
	if errKey == englishNameMissingKey || errKey == englishDescriptionMissingKey {
		form.locale = localized.Primary
	}
	s.renderCategories(w, r, admin, "", errKey, form)
}

func (s adminPages) renderCategories(w http.ResponseWriter, r *http.Request, admin *access.User, confirmation, formErr string, formState *categoryForm) {
	editor, err := s.categoriesView(r.Context(), r.URL.Query(), page.Language(r), formErr, confirmation, formState)
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load categories editor", err, "failed to load platform admin categories")
		return
	}
	view := consoleView{
		Base:             s.site.BaseFor(r, admin.Person(), "platform_admin_body"),
		ActivePanel:      "categories",
		CategoriesEditor: editor,
		Breadcrumbs:      consoleBreadcrumbs("categories"),
		Confirmation:     confirmation,
	}
	if page.Swaps(r, "platform-admin-categories") {
		if err := s.site.Render(w, r, "platform_admin_categories_panel", view); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}
	s.renderConsole(w, r, http.StatusOK, view)
}

const subCategoryUseUnknownKey = "admin_taxonomy_use_unknown"

func categoryErrorKey(err error) string {
	if errors.Is(err, taxonomy.ErrCategoryHasSubCategories) {
		return "admin_taxonomy_error_category_has_children"
	}
	return taxonomyErrorKey(err, "admin_taxonomy_error_category_not_found")
}

func subCategoryErrorKey(err error) string {
	var inUse *taxonomy.InUseError
	switch {
	case errors.As(err, &inUse):
		return subCategoryInUseKey(inUse.Use)
	case errors.Is(err, taxonomy.ErrUseUnknown):
		return subCategoryUseUnknownKey
	}
	return taxonomyErrorKey(err, "admin_taxonomy_error_subcategory_not_found")
}

func taxonomyErrorKey(err error, notFoundKey string) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, taxonomy.ErrNameMissing):
		return englishNameMissingKey
	case errors.Is(err, taxonomy.ErrDescriptionMissing):
		return englishDescriptionMissingKey
	case errors.Is(err, taxonomy.ErrSlugExists):
		return "admin_taxonomy_error_slug_exists"
	case errors.Is(err, taxonomy.ErrInvalidIcon):
		return "admin_taxonomy_error_invalid_icon"
	case errors.Is(err, taxonomy.ErrReorderBoundary):
		return "admin_taxonomy_error_reorder_boundary"
	case errors.Is(err, taxonomy.ErrNotFound):
		return notFoundKey
	default:
		log.Printf("taxonomy mutation failed: %v", err)
		return "admin_taxonomy_error_save_failed"
	}
}

// subCategoryInUseKey is the reason against a delete, empty when nothing is.
func subCategoryInUseKey(use streams.Use) string {
	switch {
	case use.Stage && use.Record:
		return "admin_taxonomy_in_use_by_both"
	case use.Stage:
		return "admin_taxonomy_in_use_by_stage"
	case use.Record:
		return "admin_taxonomy_in_use_by_stream"
	}
	return ""
}
