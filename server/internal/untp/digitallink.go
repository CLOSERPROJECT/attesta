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
	errInvalidPath  = errors.New("invalid digital link path")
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

// ParsePath parses /01/{gtin}/10/{lot}/21/{serial}. The path must still be escaped,
// or a lot or serial that holds "/" or "%" is read as another one.
func ParsePath(path string) (gtin, lot, serial string, err error) {
	gtin, lot, serial, below, err := ParseAddress(path)
	if err == nil && below != "" {
		return "", "", "", errInvalidPath
	}
	return gtin, lot, serial, err
}

// ParseAddress reads a Passport path with whatever follows its identity, such as
// "chain". The path must still be escaped; below is returned as written.
func ParseAddress(path string) (gtin, lot, serial, below string, err error) {
	parts := strings.Split(strings.Trim(strings.TrimSpace(path), "/"), "/")
	if len(parts) < 6 || parts[0] != "01" || parts[2] != "10" || parts[4] != "21" {
		return "", "", "", "", errInvalidPath
	}
	gtinRaw, err := url.PathUnescape(parts[1])
	if err != nil {
		return "", "", "", "", err
	}
	gtin, err = NormalizeGTIN(gtinRaw)
	if err != nil {
		return "", "", "", "", err
	}
	lot, err = url.PathUnescape(parts[3])
	if err != nil {
		return "", "", "", "", err
	}
	serial, err = url.PathUnescape(parts[5])
	if err != nil {
		return "", "", "", "", err
	}
	lot = strings.TrimSpace(lot)
	serial = strings.TrimSpace(serial)
	if lot == "" || serial == "" {
		return "", "", "", "", errors.New("missing lot or serial")
	}
	return gtin, lot, serial, strings.Join(parts[6:], "/"), nil
}

func URL(gtin, lot, serial string) string {
	return "/01/" + segment(gtin) + "/10/" + segment(lot) + "/21/" + segment(serial)
}

// A segment of dots would be resolved away as a relative path.
func segment(value string) string {
	value = strings.TrimSpace(value)
	if value == "." || value == ".." {
		return strings.ReplaceAll(value, ".", "%2E")
	}
	return url.PathEscape(value)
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
// relative paths. Whatever link holds, the result stays at the host of baseURL.
func AbsoluteURL(baseURL, link string) string {
	return strings.TrimRight(baseURL, "/") + "/" + strings.TrimLeft(link, "/")
}
