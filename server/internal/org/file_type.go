package org

import (
	"bytes"
	"encoding/binary"
	"mime"
	"net/http"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	mimeBinary = "application/octet-stream"
	mimeHTML   = "text/html"
	mimeSVG    = "image/svg+xml"
	mimeXML    = "application/xml"
	mimePDF    = "application/pdf"
)

// fileSniffBytes is more than http.DetectContentType reads: a comment can push the <svg> or
// <html> of a text file well past its first 512 bytes.
const fileSniffBytes = 4096

// Office documents are zip archives, so only the name tells them apart.
var zipTypeByExtension = map[string]string{
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	".odt":  "application/vnd.oasis.opendocument.text",
	".ods":  "application/vnd.oasis.opendocument.spreadsheet",
	".odp":  "application/vnd.oasis.opendocument.presentation",
}

const oleSignature = "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1"

// The Office formats before 2007 share one container, as the newer ones share zip.
var oleTypeByExtension = map[string]string{
	".doc": "application/msword",
	".xls": "application/vnd.ms-excel",
	".ppt": "application/vnd.ms-powerpoint",
}

var textTypeByExtension = map[string]string{
	".csv":  "text/csv",
	".json": "application/json",
	".xml":  mimeXML,
}

// reportedTypes are all the types detectFileType can return: a Config that names another one
// would refuse every file.
var reportedTypes = func() map[string]bool {
	out := map[string]bool{}
	for _, byExtension := range []map[string]string{zipTypeByExtension, oleTypeByExtension, textTypeByExtension} {
		for _, mimeType := range byExtension {
			out[mimeType] = true
		}
	}
	for _, mimeType := range []string{
		mimeBinary, mimeHTML, mimeSVG, mimeXML, mimePDF, "image/tiff",
		"image/avif", "image/heic", "image/heif", "video/quicktime", "video/3gpp", "video/3gpp2", "audio/mp4",
		// The rest is what http.DetectContentType knows.
		"text/plain", "application/postscript", "application/ogg", "application/wasm",
		"application/zip", "application/x-gzip", "application/x-rar-compressed",
		"image/png", "image/jpeg", "image/gif", "image/webp", "image/bmp", "image/x-icon",
		"audio/aiff", "audio/mpeg", "audio/midi", "audio/wave", "video/avi", "video/mp4", "video/webm",
		"application/vnd.ms-fontobject", "font/ttf", "font/otf", "font/collection", "font/woff", "font/woff2",
	} {
		out[mimeType] = true
	}
	return out
}()

var extensionByType = func() map[string]string {
	out := map[string]string{
		mimeHTML: ".html", mimeSVG: ".svg", mimePDF: ".pdf", "text/plain": ".txt",
		"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp",
		"image/bmp": ".bmp", "image/tiff": ".tiff", "image/avif": ".avif", "image/heic": ".heic", "image/heif": ".heif",
		"video/mp4": ".mp4", "video/webm": ".webm", "video/avi": ".avi", "video/quicktime": ".mov", "video/3gpp": ".3gp", "video/3gpp2": ".3g2",
		"audio/mp4": ".m4a", "audio/mpeg": ".mp3", "audio/wave": ".wav",
		"application/zip": ".zip", "application/x-gzip": ".gz", "application/x-rar-compressed": ".rar",
	}
	for _, typeByExtension := range []map[string]string{zipTypeByExtension, oleTypeByExtension, textTypeByExtension} {
		for extension, mimeType := range typeByExtension {
			out[mimeType] = extension
		}
	}
	return out
}()

// detectFileType decides from head, the first fileSniffBytes. name only refines a type that
// the content leaves open; it never makes an image or a safe type out of something else.
func detectFileType(head []byte, name string) string {
	if t := isoMediaType(head); t != "" {
		return t
	}
	sniffed, _, _ := mime.ParseMediaType(http.DetectContentType(head))
	ext := strings.ToLower(path.Ext(name))
	switch {
	case bytes.HasPrefix(head, []byte(oleSignature)):
		if t, ok := oleTypeByExtension[ext]; ok {
			return t
		}
	case bytes.HasPrefix(head, []byte("II*\x00")), bytes.HasPrefix(head, []byte("MM\x00*")):
		return "image/tiff"
	case sniffed == "application/zip":
		if t, ok := zipTypeByExtension[ext]; ok {
			return t
		}
	case strings.HasPrefix(sniffed, "text/"):
		if t := activeTextType(head); t != "" {
			return t
		}
		if sniffed == "text/xml" {
			return mimeXML
		}
		if t, ok := textTypeByExtension[ext]; ok && sniffed == "text/plain" {
			return t
		}
	}
	return sniffed
}

// activeTextType finds markup that a browser would run. A plain text that merely mentions a
// tag counts too: that costs it a precise type, and the opposite mistake could run a script.
func activeTextType(head []byte) string {
	// UTF-16 puts a zero byte beside every ASCII letter.
	text := bytes.ToLower(bytes.ReplaceAll(head, []byte{0}, nil))
	if bytes.Contains(text, []byte("<svg")) {
		return mimeSVG
	}
	for _, tag := range []string{"<!doctype html", "<html", "<head", "<body", "<script", "<iframe"} {
		if bytes.Contains(text, []byte(tag)) {
			return mimeHTML
		}
	}
	return ""
}

// isoMediaType reads the brands of an ISO media file, the container of most photos and videos
// that phones make. http.DetectContentType knows only some MP4 files.
func isoMediaType(head []byte) string {
	if len(head) < 12 || string(head[4:8]) != "ftyp" {
		return ""
	}
	end := min(int64(binary.BigEndian.Uint32(head[:4])), int64(len(head)))
	brands := []string{string(head[8:12])}
	for i := int64(16); i+4 <= end; i += 4 {
		brands = append(brands, string(head[i:i+4]))
	}
	for _, known := range []struct {
		mimeType string
		brands   []string
	}{
		{"image/avif", []string{"avif", "avis"}},
		{"image/heic", []string{"heic", "heix", "hevc", "hevx", "heim", "heis"}},
		{"image/heif", []string{"mif1", "msf1"}},
	} {
		if slices.ContainsFunc(brands, func(b string) bool { return slices.Contains(known.brands, b) }) {
			return known.mimeType
		}
	}
	// Android lists 3gp4 among the compatible brands of its MP4 videos, and a voice note lists
	// mp42, so only the first brand tells these apart.
	major := brands[0]
	switch {
	case major == "qt  ":
		return "video/quicktime"
	case major == "M4A ", major == "M4B ":
		return "audio/mp4"
	case strings.HasPrefix(major, "3g2"):
		return "video/3gpp2"
	case strings.HasPrefix(major, "3g"):
		return "video/3gpp"
	case strings.HasPrefix(major, "iso"), strings.HasPrefix(major, "mp4"), major == "avc1", major == "M4V ":
		return "video/mp4"
	}
	return ""
}

const maxFileNameRunes = 120

// cleanFileName keeps the last path part without anything that could break a header or
// disguise the extension (control and text-direction characters, quotes).
func cleanFileName(name string) string {
	name = strings.ToValidUTF8(name, "")
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) || r == '"' {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if strings.Trim(name, ". ") == "" {
		return "file"
	}
	if over := utf8.RuneCountInString(name) - maxFileNameRunes; over > 0 {
		ext := []rune(path.Ext(name))
		if len(ext) > 10 {
			ext = nil
		}
		stem := []rune(name)[:maxFileNameRunes-len(ext)]
		name = string(stem) + string(ext)
	}
	return name
}

// fileHeaders are the headers that keep a stored file from acting in our origin (ADR-0027).
func fileHeaders(u Upload) map[string]string {
	disposition, policy := "attachment", "default-src 'none'; sandbox"
	switch u.Type {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		disposition = "inline"
	case mimePDF:
		disposition = "inline"
		// A sandbox stops the PDF viewers of browsers; they need their own style and embed.
		policy = "default-src 'none'; object-src 'self'; style-src 'unsafe-inline'"
	}
	contentType := u.Type
	if slices.Contains([]string{mimeHTML, mimeSVG, mimeXML, ""}, u.Type) {
		contentType = mimeBinary
	}
	return map[string]string{
		"Content-Type":                 contentType,
		"Content-Disposition":          mime.FormatMediaType(disposition, map[string]string{"filename": cleanFileName(u.Name)}),
		"Content-Security-Policy":      policy,
		"X-Content-Type-Options":       "nosniff",
		"Cross-Origin-Resource-Policy": "same-origin",
	}
}
