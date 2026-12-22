package main

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/localized"
	"github.com/CLOSERPROJECT/attesta/server/internal/streams"
)

func (s *Server) handleAdminStreams(w http.ResponseWriter, r *http.Request) {
	admin, ok := s.requirePlatformAdmin(w, r)
	if !ok {
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	pages, err := s.adminStreamPages(r)
	if err != nil {
		logAndHTTPError(w, r, http.StatusInternalServerError, "failed to load streams", err, "failed to load platform admin streams")
		return
	}
	s.renderAdminConsole(w, r, http.StatusOK, PlatformAdminView{
		PageBase:    s.pageBaseForUser(r, admin, "platform_admin_body", "", ""),
		ActivePanel: "streams",
		Streams:     pages.list(),
		Breadcrumbs: buildPlatformAdminBreadcrumbs("streams"),
	})
}

func (s *Server) handleAdminCalculatedStream(w http.ResponseWriter, r *http.Request, admin *AccountUser, parts []string) {
	if len(parts) != 1 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		locale, _ := supportedLocale(r.URL.Query().Get("lang"))
		s.renderAdminStream(w, r, admin, parts[0], http.StatusOK, adminStreamForm{locale: locale}, Message{})
	case http.MethodPost:
		s.postAdminStream(w, r, admin, parts[0])
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) adminStreamPages(r *http.Request) (adminStreamPages, error) {
	s.ensureOrgStores()
	overview, err := s.streams.Overview(r.Context())
	if err != nil {
		return adminStreamPages{}, err
	}
	taxonomy, err := loadTaxonomyTree(r.Context(), s.store)
	if err != nil {
		return adminStreamPages{}, err
	}
	return adminStreamPages{
		overview:      overview,
		organizations: s.organizationDirectory(r.Context()),
		taxonomy:      taxonomy,
		locale:        localeFromRequest(r),
	}, nil
}

// renderAdminStream shows the Stream as it is now, with what the admin typed.
func (s *Server) renderAdminStream(w http.ResponseWriter, r *http.Request, admin *AccountUser, ref string, status int, form adminStreamForm, problem Message) {
	pages, err := s.adminStreamPages(r)
	if err != nil {
		logAndHTTPError(w, r, http.StatusInternalServerError, "failed to load stream", err, "failed to load stream %q", ref)
		return
	}
	review, err := pages.overview.Find(ref)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	view := pages.detail(review, form)
	view.Error = problem
	s.renderAdminConsole(w, r, status, PlatformAdminView{
		PageBase:     s.pageBaseForUser(r, admin, "platform_admin_body", "", ""),
		ActivePanel:  "streams",
		Stream:       &view,
		Breadcrumbs:  view.Breadcrumbs,
		Confirmation: s.flashCodeFromURL(r, "notice"),
	})
}

func (s *Server) renderAdminConsole(w http.ResponseWriter, r *http.Request, status int, view PlatformAdminView) {
	view.Console = platformAdminConsole(view)
	name, data := "platform_admin.html", any(view)
	if wantsAdminConsolePartial(r) {
		name, data = "admin_console", view.Console
	}
	if err := s.renderStatus(w, r, status, name, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// adminStreamForm is what the admin typed and did not save yet. A language that was
// not on screen is missing, so that saving does not undo what somebody else wrote in it.
type adminStreamForm struct {
	locale       string
	revision     int64
	names        localized.Text
	descriptions localized.Text
	subCategory  *streams.SubCategory
}

func parseAdminStreamForm(values url.Values) adminStreamForm {
	form := adminStreamForm{names: localized.Text{}, descriptions: localized.Text{}}
	form.locale, _ = supportedLocale(values.Get("locale"))
	form.revision, _ = strconv.ParseInt(values.Get("revision"), 10, 64)
	for _, locale := range supportedLocales {
		if values.Has("name_" + locale) {
			form.names[locale] = strings.TrimSpace(values.Get("name_" + locale))
		}
		if values.Has("description_" + locale) {
			form.descriptions[locale] = strings.TrimSpace(values.Get("description_" + locale))
		}
	}
	if values.Has("sub_category") {
		category, sub, _ := strings.Cut(values.Get("sub_category"), "/")
		form.subCategory = &streams.SubCategory{Category: category, Slug: sub}
	}
	return form
}

func (f adminStreamForm) over(saved streams.Text) streams.Text {
	text := streams.Text{Names: localized.Text{}, Descriptions: localized.Text{}, SubCategory: saved.SubCategory}
	for _, names := range []localized.Text{saved.Names, f.names} {
		maps.Copy(text.Names, names)
	}
	for _, descriptions := range []localized.Text{saved.Descriptions, f.descriptions} {
		maps.Copy(text.Descriptions, descriptions)
	}
	if f.subCategory != nil {
		text.SubCategory = *f.subCategory
	}
	return text
}

func (s *Server) postAdminStream(w http.ResponseWriter, r *http.Request, admin *AccountUser, ref string) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}
	pages, err := s.adminStreamPages(r)
	if err != nil {
		logAndHTTPError(w, r, http.StatusInternalServerError, "failed to load stream", err, "failed to load stream %q", ref)
		return
	}
	intent, switchTo, _ := strings.Cut(r.PostForm.Get("intent"), "-")
	form := parseAdminStreamForm(r.PostForm)
	review, err := pages.overview.Find(ref)
	if err != nil {
		if intent == "save" || intent == "switch" {
			s.renderAdminStreamVanished(w, r, admin, form)
			return
		}
		http.NotFound(w, r)
		return
	}

	switch intent {
	case "switch":
		form.locale, _ = supportedLocale(switchTo)
		s.renderAdminStream(w, r, admin, ref, http.StatusOK, form, Message{})
	case "save":
		s.saveAdminStreamText(w, r, admin, pages, review, form)
	case "publish", "confirm", "split", "merge", "unpublish":
		record, done, err := s.settleAdminStream(r.Context(), pages, review, r.PostForm)
		if err != nil {
			problem, status := adminStreamProblem(err)
			if status == http.StatusInternalServerError {
				logAndHTTPError(w, r, status, "failed to change stream", err, "failed to %s stream %q", intent, ref)
				return
			}
			s.renderAdminStream(w, r, admin, ref, status, adminStreamForm{}, catalogMessage(problem))
			return
		}
		http.Redirect(w, r, pathWithNotice(adminStreamPath(record.ID), done), http.StatusSeeOther)
	default:
		http.Error(w, "unknown intent", http.StatusBadRequest)
	}
}

func (s *Server) saveAdminStreamText(w http.ResponseWriter, r *http.Request, admin *AccountUser, pages adminStreamPages, review streams.Review, form adminStreamForm) {
	text := form.over(review.Record.Text)
	published := review.Record.Status == streams.Published
	refuse := func(status int, problem Message) {
		s.renderAdminStream(w, r, admin, review.Ref(), status, form, problem)
	}
	switch {
	case text.SubCategory == (streams.SubCategory{}) && published:
		refuse(http.StatusUnprocessableEntity, catalogMessage("admin_stream_error_sub_category_required"))
		return
	case text.SubCategory != (streams.SubCategory{}) && !pages.hasSubCategory(text.SubCategory):
		refuse(http.StatusUnprocessableEntity, catalogMessage("admin_stream_error_sub_category_unknown"))
		return
	}
	record, err := s.streams.SaveText(r.Context(), review.Ref(), form.revision, text)
	switch {
	case errors.Is(err, streams.ErrNameMissing):
		form.locale = localized.Primary
		refuse(http.StatusUnprocessableEntity, catalogMessage("admin_stream_error_name"))
	case errors.Is(err, streams.ErrRecordChanged):
		// Read again: the other admin may have saved after this request loaded the Stream.
		name := review.Record.Names.In(pages.locale)
		if now, loadErr := s.adminStreamPages(r); loadErr == nil {
			if saved, findErr := now.overview.Find(review.Ref()); findErr == nil {
				name = saved.Record.Names.In(pages.locale)
			}
		}
		refuse(http.StatusConflict, catalogMessage("admin_stream_error_text_changed", "name", name))
	case errors.Is(err, streams.ErrNotFound):
		s.renderAdminStreamVanished(w, r, admin, form)
	case err != nil:
		logAndHTTPError(w, r, http.StatusInternalServerError, "failed to save stream", err, "failed to save stream %q", review.Ref())
	default:
		done := "admin_stream_saved_draft"
		if published {
			done = "admin_stream_saved"
		}
		target := adminStreamPath(record.ID) + "?" + url.Values{"notice": {done}, "lang": {form.locale}}.Encode()
		http.Redirect(w, r, target, http.StatusSeeOther)
	}
}

// renderAdminStreamVanished gives the typed text back when its Stream is no longer
// calculated: a new Stream has no record that could keep it.
func (s *Server) renderAdminStreamVanished(w http.ResponseWriter, r *http.Request, admin *AccountUser, form adminStreamForm) {
	view := AdminStreamVanishedView{}
	for _, locale := range supportedLocales {
		text := AdminStreamVanishedText{LocaleKey: chromeLocaleLabelKey(locale), Name: form.names[locale], Description: form.descriptions[locale]}
		if text.Name != "" || text.Description != "" {
			view.Texts = append(view.Texts, text)
		}
	}
	s.renderAdminConsole(w, r, http.StatusNotFound, PlatformAdminView{
		PageBase:       s.pageBaseForUser(r, admin, "platform_admin_body", "", ""),
		ActivePanel:    "streams",
		StreamVanished: &view,
		Breadcrumbs:    buildPlatformAdminBreadcrumbs("streams"),
	})
}

var errConsentMissing = errors.New("the admin did not say that the organizations agreed")

// settleAdminStream returns the changed record and the message that says so.
func (s *Server) settleAdminStream(ctx context.Context, pages adminStreamPages, review streams.Review, values url.Values) (record streams.Record, done string, err error) {
	seen := streams.Seen{Fingerprint: values.Get("seen")}
	seen.Revision, _ = strconv.ParseInt(values.Get("revision"), 10, 64)
	intent, id, streamKey := values.Get("intent"), review.Record.ID, values.Get("stream")
	if intent == "unpublish" {
		record, err = s.streams.Unpublish(ctx, review.Ref(), seen.Revision)
		return record, "admin_stream_unpublished", err
	}

	// The Catalog checks again under its lock. Here it makes sure that the question
	// about the organizations was about the Stream that is loaded.
	switch now := review.Seen(); {
	case seen.Revision != now.Revision:
		return record, "", streams.ErrRecordChanged
	case seen != now:
		return record, "", streams.ErrStreamChanged
	}
	for _, stream := range review.Streams {
		chosen := intent != "split" || stream.Key() == streamKey
		if chosen && len(organizationsToAsk(review, stream, intent)) > 0 && values.Get("agreed") == "" {
			return record, "", errConsentMissing
		}
	}
	switch intent {
	case "publish":
		if !pages.hasSubCategory(review.Record.SubCategory) {
			return record, "", streams.ErrSubCategoryMissing
		}
		record, err = s.streams.Publish(ctx, id, seen)
		return record, "admin_stream_published", err
	case "confirm":
		record, err = s.streams.Confirm(ctx, id, seen)
		return record, "admin_stream_confirmed", err
	case "split":
		record, err = s.streams.SettleSplit(ctx, id, streamKey, seen)
		return record, "admin_stream_name_kept", err
	default:
		record, err = s.streams.SettleMerge(ctx, id, seen)
		return record, "admin_stream_name_kept", err
	}
}

func adminStreamProblem(err error) (key string, status int) {
	switch {
	case errors.Is(err, errConsentMissing):
		return "admin_stream_error_consent", http.StatusUnprocessableEntity
	case errors.Is(err, streams.ErrSubCategoryMissing):
		return "admin_stream_error_sub_category_required", http.StatusUnprocessableEntity
	case errors.Is(err, streams.ErrRecordChanged):
		return "admin_stream_error_record_changed", http.StatusConflict
	case errors.Is(err, streams.ErrStreamChanged), errors.Is(err, streams.ErrWrongState), errors.Is(err, streams.ErrNotFound):
		return "admin_stream_error_stream_changed", http.StatusConflict
	}
	return "", http.StatusInternalServerError
}
