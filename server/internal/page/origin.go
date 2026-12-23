package page

import (
	"net/http"
	"os"
	"strings"
)

func SecureCookie(r *http.Request) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("COOKIE_SECURE"))) {
	case "1", "true", "yes", "on":
		return true
	}
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
		return true
	}
	return r.TLS != nil
}

func RequestOrigin(r *http.Request) string {
	scheme := "http"
	if SecureCookie(r) {
		scheme = "https"
	}
	host := strings.TrimSpace(r.Host)
	if host == "" {
		host = "localhost:3000"
	}
	return scheme + "://" + host
}

// Origin is how the outside reaches this server. Whoever asks can choose the Host of a request, so
// that one counts only when no origin is set.
func (s *Site) Origin(r *http.Request) string {
	if s.settings.PublicOrigin != "" {
		return s.settings.PublicOrigin
	}
	return RequestOrigin(r)
}

// InviteURL is where the link of an invitation email leads.
func (s *Site) InviteURL(r *http.Request) string {
	return s.Origin(r) + "/invite/accept"
}
