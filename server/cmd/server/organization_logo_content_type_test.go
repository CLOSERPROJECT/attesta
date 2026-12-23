package main

import (
	"strings"
	"testing"
)

func TestDetectAttachmentContentType(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		want   string
		prefix string
	}{
		{name: "known text extension", input: "notes.txt", prefix: "text/plain"},
		{name: "known uppercase extension", input: "REPORT.PDF", want: "application/pdf"},
		{name: "unknown extension", input: "file.unknownext", want: "application/octet-stream"},
		{name: "no extension", input: "README", want: "application/octet-stream"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := detectAttachmentContentType(tc.input)
			if tc.prefix != "" {
				if !strings.HasPrefix(got, tc.prefix) {
					t.Fatalf("detectAttachmentContentType(%q) = %q, want prefix %q", tc.input, got, tc.prefix)
				}
				return
			}
			if got != tc.want {
				t.Fatalf("detectAttachmentContentType(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}
