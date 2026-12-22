package page

import (
	"net/http"
	"net/url"
	"strings"
)

// WithNotice makes a page greet with the message that notice names, see FlashCode.
func WithNotice(path, notice string) string {
	path = strings.TrimSpace(path)
	notice = strings.TrimSpace(notice)
	if path == "" || notice == "" {
		return path
	}
	return path + "?notice=" + url.QueryEscape(notice)
}

// FlashCode is the message key that param carries. It arrives in the URL, so only
// catalog keys count: anything else would let a crafted link put its own text in a toast.
func (s *Site) FlashCode(r *http.Request, param string) string {
	if r == nil || r.URL == nil {
		return ""
	}
	code := strings.TrimSpace(r.URL.Query().Get(param))
	if code == "" {
		return ""
	}
	if !s.catalogs[Language(r)].Has(code) {
		return ""
	}
	return code
}
