package untp

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

var (
	ErrGTINRequired = errors.New("gtin is required")
	ErrGTINNonDigit = errors.New("gtin must contain only digits")
	ErrGTINTooLong  = errors.New("gtin must be at most 14 digits")
)

func NormalizeGTIN(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", ErrGTINRequired
	}
	for _, char := range trimmed {
		if char < '0' || char > '9' {
			return "", fmt.Errorf("%w: %q", ErrGTINNonDigit, raw)
		}
	}
	if len(trimmed) > 14 {
		return "", fmt.Errorf("%w: %q", ErrGTINTooLong, raw)
	}
	if len(trimmed) < 14 {
		trimmed = strings.Repeat("0", 14-len(trimmed)) + trimmed
	}
	return trimmed, nil
}

// ParsePath parses /01/{gtin}/10/{lot}/21/{serial}.
func ParsePath(path string) (gtin, lot, serial string, err error) {
	trimmed := strings.Trim(strings.TrimSpace(path), "/")
	parts := strings.Split(trimmed, "/")
	return parseParts(parts)
}

// ParseChainPath matches /01/{gtin}/10/{lot}/21/{serial}/chain.
// ok is true when the path carries the /chain suffix, even if the rest is wrong.
func ParseChainPath(path string) (gtin, lot, serial string, ok bool, err error) {
	parts := strings.Split(strings.Trim(strings.TrimSpace(path), "/"), "/")
	if len(parts) != 7 || parts[6] != "chain" {
		return "", "", "", false, nil
	}
	gtin, lot, serial, err = parseParts(parts[:6])
	return gtin, lot, serial, true, err
}

func parseParts(parts []string) (string, string, string, error) {
	if len(parts) != 6 || parts[0] != "01" || parts[2] != "10" || parts[4] != "21" {
		return "", "", "", errors.New("invalid digital link path")
	}
	gtinRaw, err := url.PathUnescape(parts[1])
	if err != nil {
		return "", "", "", err
	}
	gtin, err := NormalizeGTIN(gtinRaw)
	if err != nil {
		return "", "", "", err
	}
	lot, err := url.PathUnescape(parts[3])
	if err != nil {
		return "", "", "", err
	}
	serial, err := url.PathUnescape(parts[5])
	if err != nil {
		return "", "", "", err
	}
	lot = strings.TrimSpace(lot)
	serial = strings.TrimSpace(serial)
	if lot == "" || serial == "" {
		return "", "", "", errors.New("missing lot or serial")
	}
	return gtin, lot, serial, nil
}

func URL(gtin, lot, serial string) string {
	return "/01/" + url.PathEscape(strings.TrimSpace(gtin)) +
		"/10/" + url.PathEscape(strings.TrimSpace(lot)) +
		"/21/" + url.PathEscape(strings.TrimSpace(serial))
}

// GS1ElementString formats the AI concatenation (01)(10)(21), or "" if any part is blank.
func GS1ElementString(gtin, lot, serial string) string {
	trimmedGTIN := strings.TrimSpace(gtin)
	trimmedLot := strings.TrimSpace(lot)
	trimmedSerial := strings.TrimSpace(serial)
	if trimmedGTIN == "" || trimmedLot == "" || trimmedSerial == "" {
		return ""
	}
	return fmt.Sprintf("(01)%s(10)%s(21)%s", trimmedGTIN, trimmedLot, trimmedSerial)
}

// AbsoluteURL returns the fully qualified resolver URI for a digital link path.
// Per the UNTP IDR, identifiers used inside credentials are resolver URIs, not
// relative paths.
func AbsoluteURL(baseURL, link string) string {
	if baseURL == "" {
		return link
	}
	return strings.TrimRight(baseURL, "/") + link
}
