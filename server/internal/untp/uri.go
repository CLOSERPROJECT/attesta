package untp

import (
	"net/url"
	"regexp"
	"strings"
)

// uriRE holds the characters of RFC 3986. A URI writes all others as % and two hexadecimal digits.
var uriRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:(?:[A-Za-z0-9._~:/?@!$&'()*+,;=#\[\]-]|%[0-9A-Fa-f]{2})+$`)

// IsURI is stricter than url.Parse, which repairs what other programs refuse.
func IsURI(text string) bool {
	parsed, err := url.Parse(text)
	if err != nil || !uriRE.MatchString(text) || strings.Count(text, "#") > 1 {
		return false
	}
	// Brackets are for an IPv6 host only.
	if strings.ContainsAny(strings.Replace(text, parsed.Host, "", 1), "[]") {
		return false
	}
	return parsed.Hostname() != "" || parsed.Scheme != "http" && parsed.Scheme != "https"
}
