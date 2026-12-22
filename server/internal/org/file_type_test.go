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
	zipHead  = "PK\x03\x04\x14\x00\x06\x00"
)

func TestDetectFileTypeTrustsTheContent(t *testing.T) {
	ftyp := func(major string, compatible ...string) string {
		size := 16 + 4*len(compatible)
		return "\x00\x00\x00" + string(rune(size)) + "ftyp" + major + "\x00\x00\x00\x00" + strings.Join(compatible, "") + "mdat"
	}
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
		{"brand past the box", "a", ftyp("isom") + "avif", mimeBinary},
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
		if h["X-Content-Type-Options"] != "nosniff" || h["Cache-Control"] != "private, no-store" || h["Cross-Origin-Resource-Policy"] != "same-origin" {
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
