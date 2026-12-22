package org

import (
	"mime"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"
)

const (
	pngHead  = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"
	jpegHead = "\xff\xd8\xff\xe0\x00\x10JFIF\x00"
	pdfHead  = "%PDF-1.7\n"
	oleHead  = "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1\x00\x00"
	zipHead  = "PK\x03\x04\x14\x00\x06\x00"
)

func ftyp(major string, compatible ...string) string {
	size := 16 + 4*len(compatible)
	return "\x00\x00\x00" + string(rune(size)) + "ftyp" + major + "\x00\x00\x00\x00" + strings.Join(compatible, "") + "mdat"
}

func TestDetectFileTypeTrustsTheContent(t *testing.T) {
	longComment := "<!-- " + strings.Repeat("x", 3000) + " -->"
	for _, tc := range []struct{ name, file, content, want string }{
		{"png", "a.png", pngHead, "image/png"},
		{"jpeg called pdf", "a.pdf", jpegHead, "image/jpeg"},
		{"webp", "a", "RIFF\x00\x00\x00\x00WEBPVP8 ", "image/webp"},
		{"pdf", "a.pdf", pdfHead, mimePDF},
		{"heic", "a.HEIC", ftyp("heic", "mif1"), "image/heic"},
		{"heic by a compatible brand", "a", ftyp("mif1", "miaf", "heic"), "image/heic"},
		{"heif", "a", ftyp("mif1", "miaf"), "image/heif"},
		{"avif", "a", ftyp("avif", "mif1"), "image/avif"},
		{"mp4 called heic", "a.heic", ftyp("isom", "mp42"), "video/mp4"},
		{"brand past the box", "a", ftyp("isom") + "avif", "video/mp4"},
		{"unknown brand", "a.mp4", ftyp("xxxx"), mimeBinary},
		{"mp4 of an Android phone", "a.mp4", ftyp("isom", "isom", "3gp4"), "video/mp4"},
		{"iPhone video", "a.MOV", ftyp("qt  ", "qt  "), "video/quicktime"},
		{"3gp", "a.3gp", ftyp("3gp5", "isom"), "video/3gpp"},
		{"voice note", "a.m4a", ftyp("M4A ", "M4A ", "mp42", "isom"), "audio/mp4"},
		{"tiff", "a.tif", "II*\x00\x08\x00\x00\x00", "image/tiff"},
		{"tiff, big-endian", "a.pdf", "MM\x00*\x00\x00\x00\x08", "image/tiff"},
		{"doc", "a.DOC", oleHead, "application/msword"},
		{"ole called pdf", "a.pdf", oleHead, mimeBinary},
		{"text called doc", "a.doc", "hello", "text/plain"},
		{"docx", "a.docx", zipHead, "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
		{"zip", "a.zip", zipHead, "application/zip"},
		{"zip called png", "a.png", zipHead, "application/zip"},
		{"text called docx", "a.docx", "hello", "text/plain"},
		{"csv", "a.CSV", "a,b\n1,2\n", "text/csv"},
		{"json", "a.json", `{"a": 1}`, "application/json"},
		{"text", "a.txt", "hello", "text/plain"},
		{"text called png", "a.png", "hello", "text/plain"},
		{"binary called png", "a.png", "\x00\x01\x02\x03", mimeBinary},
		{"binary called csv", "a.csv", "\x00\x01\x02\x03", mimeBinary},
		{"xml", "a.xml", `<?xml version="1.0"?><a/>`, mimeXML},
		{"xml called csv", "a.csv", `<?xml version="1.0"?><a/>`, mimeXML},
		{"svg", "a.svg", `<svg xmlns="http://www.w3.org/2000/svg"/>`, mimeSVG},
		{"svg called png", "a.png", `<svg onload="alert(1)"/>`, mimeSVG},
		{"svg behind a prolog and a long comment", "a.csv", `<?xml version="1.0"?>` + longComment + `<SVG/>`, mimeSVG},
		{"svg in utf-16", "a.txt", "\xff\xfe<\x00s\x00v\x00g\x00>\x00", mimeSVG},
		{"html", "a.html", "<!DOCTYPE html><title>x</title>", mimeHTML},
		{"html called jpg", "a.jpg", "<html><script>alert(1)</script>", mimeHTML},
		{"html behind text", "a.txt", "hello <script>alert(1)</script>", mimeHTML},
	} {
		if got := detectFileType([]byte(tc.content), tc.file); got != tc.want {
			t.Errorf("%s = %s, want %s", tc.name, got, tc.want)
		}
	}
}

// A Config may name exactly these types in accept, so one sample proves each.
func TestEveryTypeInReportedTypesIsDetected(t *testing.T) {
	samples := map[string]string{
		mimeHTML: "<html>", mimeSVG: "<svg>", mimeXML: `<?xml version="1.0"?><a/>`, "text/plain": "hello", mimeBinary: "\x00\x01",
		mimePDF: pdfHead, "application/postscript": "%!PS-Adobe-3.0", "application/zip": zipHead,
		"application/x-gzip": "\x1f\x8b\x08", "application/x-rar-compressed": "Rar!\x1a\x07\x00", "application/wasm": "\x00asm", "application/ogg": "OggS\x00",
		"image/png": pngHead, "image/jpeg": jpegHead, "image/gif": "GIF89a", "image/webp": "RIFF\x00\x00\x00\x00WEBPVP8 ", "image/bmp": "BM", "image/x-icon": "\x00\x00\x01\x00",
		"image/tiff": "II*\x00", "image/heic": ftyp("heic"), "image/heif": ftyp("mif1"), "image/avif": ftyp("avif"),
		"audio/aiff": "FORM\x00\x00\x00\x00AIFF", "audio/mpeg": "ID3", "audio/midi": "MThd\x00\x00\x00\x06", "audio/wave": "RIFF\x00\x00\x00\x00WAVE", "audio/mp4": ftyp("M4A "),
		"video/avi": "RIFF\x00\x00\x00\x00AVI ", "video/webm": "\x1a\x45\xdf\xa3", "video/mp4": ftyp("mp42"), "video/quicktime": ftyp("qt  "), "video/3gpp": ftyp("3gp4"), "video/3gpp2": ftyp("3g2a"),
		"application/vnd.ms-fontobject": strings.Repeat("\x00", 34) + "LP", "font/ttf": "\x00\x01\x00\x00", "font/otf": "OTTO", "font/collection": "ttcf", "font/woff": "wOFF", "font/woff2": "wOF2",
	}
	for mimeType, content := range samples {
		if got := detectFileType([]byte(content), "a"); got != mimeType {
			t.Errorf("the sample of %s = %s", mimeType, got)
		}
	}
	for head, byExtension := range map[string]map[string]string{zipHead: zipTypeByExtension, oleHead: oleTypeByExtension, "a": textTypeByExtension} {
		for ext, mimeType := range byExtension {
			if got := detectFileType([]byte(head), "a"+ext); got != mimeType {
				t.Errorf("%s = %s, want %s", ext, got, mimeType)
			}
			samples[mimeType] = head
		}
	}
	for mimeType := range reportedTypes {
		if _, ok := samples[mimeType]; !ok {
			t.Errorf("no sample shows that %s is ever reported", mimeType)
		}
	}
	for mimeType := range samples {
		if !reportedTypes[mimeType] {
			t.Errorf("%s is detected but a Config may not name it", mimeType)
		}
	}
}

func TestCleanFileName(t *testing.T) {
	long := strings.Repeat("è", 300)
	for in, want := range map[string]string{
		"photo.jpg":                 "photo.jpg",
		"Relazione finale (2).pdf":  "Relazione finale (2).pdf",
		"foto è 写真.jpg":             "foto è 写真.jpg",
		"../../etc/passwd":          "passwd",
		`C:\Users\ada\photo.jpg`:    "photo.jpg",
		"a\r\nSet-Cookie: x=1.jpg":  "aSet-Cookie: x=1.jpg",
		"a\"; filename=\"evil.html": "a; filename=evil.html",
		"invoice\u202efdp.exe":      "invoicefdp.exe",
		"a\x00\x7f\u2028b.png":      "ab.png",
		"\xff\xfe.png":              ".png",
		"":                          "file",
		" .. ":                      "file",
		"dir/":                      "file",
		long + ".jpeg":              strings.Repeat("è", maxFileNameRunes-5) + ".jpeg",
		"a." + long:                 "a." + strings.Repeat("è", maxFileNameRunes-2),
	} {
		if got := cleanFileName(in); got != want {
			t.Errorf("cleanFileName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFileHeadersKeepAFileInert(t *testing.T) {
	for _, tc := range []struct{ mimeType, wantType, disposition string }{
		{"image/jpeg", "image/jpeg", "inline"},
		{"image/png", "image/png", "inline"},
		{"image/gif", "image/gif", "inline"},
		{"image/webp", "image/webp", "inline"},
		{mimePDF, mimePDF, "inline"},
		{"image/heic", "image/heic", "attachment"},
		{"image/bmp", "image/bmp", "attachment"},
		{"text/csv", "text/csv", "attachment"},
		{mimeSVG, mimeBinary, "attachment"},
		{mimeHTML, mimeBinary, "attachment"},
		{mimeXML, mimeBinary, "attachment"},
		{"", mimeBinary, "attachment"},
	} {
		h := fileHeaders(Upload{Type: tc.mimeType, Name: "a.bin"})
		disposition, _, err := mime.ParseMediaType(h["Content-Disposition"])
		if h["Content-Type"] != tc.wantType || disposition != tc.disposition || err != nil {
			t.Errorf("%s: %v (%v)", tc.mimeType, h, err)
		}
		if csp := h["Content-Security-Policy"]; !strings.HasPrefix(csp, "default-src 'none'") || strings.Contains(csp, "script") ||
			strings.Contains(csp, "sandbox") == (tc.mimeType == mimePDF) {
			t.Errorf("%s: policy %q", tc.mimeType, csp)
		}
		if h["X-Content-Type-Options"] != "nosniff" || h["Cross-Origin-Resource-Policy"] != "same-origin" {
			t.Errorf("%s: %v", tc.mimeType, h)
		}
	}
}

func TestFileNameCannotInjectAHeader(t *testing.T) {
	for _, name := range []string{
		"a\r\nX-Evil: 1.pdf", `a"; filename="b.html`, "写真\r\n.pdf", "a;b=c,d.pdf", `back\slash.pdf`, "%0d%0aX.pdf", strings.Repeat("写", 5000) + ".pdf",
	} {
		value := fileHeaders(Upload{Type: mimePDF, Name: name})["Content-Disposition"]
		if strings.ContainsAny(value, "\r\n") || !utf8.ValidString(value) || len(value) > 2048 {
			t.Errorf("%q gives the header %q", name, value)
		}
		disposition, params, err := mime.ParseMediaType(value)
		if err != nil || disposition != "inline" || len(params) != 1 || params["filename"] != cleanFileName(name) {
			t.Errorf("%q parses as %s %v, %v", name, disposition, params, err)
		}
	}
	h := http.Header{}
	h.Set("Content-Disposition", fileHeaders(Upload{Type: mimePDF, Name: "è.pdf"})["Content-Disposition"])
	if got := h.Get("Content-Disposition"); got != "inline; filename*=utf-8''%C3%A8.pdf" {
		t.Errorf("non-ASCII name = %q", got)
	}
}
