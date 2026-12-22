package main

import (
	"net/http"
	"net/url"
	"strings"
)

func requestNotice(r *http.Request) string {
	if r == nil || r.URL == nil {
		return ""
	}
	return strings.TrimSpace(r.URL.Query().Get("notice"))
}

func pathWithNotice(path, notice string) string {
	path = strings.TrimSpace(path)
	notice = strings.TrimSpace(notice)
	if path == "" || notice == "" {
		return path
	}
	return path + "?notice=" + url.QueryEscape(notice)
}

func redirectHomeWithMessage(w http.ResponseWriter, r *http.Request, queryKey, catalogCode string) {
	target := appHomePath
	trimmedKey := strings.TrimSpace(queryKey)
	trimmedCode := strings.TrimSpace(catalogCode)
	if trimmedKey != "" && trimmedCode != "" {
		target += "?" + url.Values{trimmedKey: []string{trimmedCode}}.Encode()
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

const (
	homeErrorQueryKey        = "home_error"
	homeConfirmationQueryKey = "home_confirmation"
	flashDetailQueryKey      = "flash_detail"
)

// Flash codes arrive in the URL, so only catalog keys count: anything else
// would let a crafted link put its own text in a toast.
func (s *Server) flashCodeFromURL(r *http.Request, param string) string {
	if r == nil || r.URL == nil {
		return ""
	}
	code := strings.TrimSpace(r.URL.Query().Get(param))
	if code == "" {
		return ""
	}
	cat, ok := s.catalogFor(r)
	if !ok || !cat.Has(code) {
		return ""
	}
	return code
}

func (s *Server) flashMessage(r *http.Request, code string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return ""
	}
	if detail := s.flashCodeFromURL(r, flashDetailQueryKey); detail != "" {
		return s.message(r, catalogMessage(code, "detail", s.message(r, catalogMessage(detail))))
	}
	return s.message(r, catalogMessage(code))
}
