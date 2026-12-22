package main

import "testing"

func TestAttachmentMaxBytes(t *testing.T) {
	t.Run("defaults", func(t *testing.T) {
		t.Setenv("ATTACHMENT_MAX_BYTES", "")
		if got := attachmentMaxBytes(); got != 25*1024*1024 {
			t.Fatalf("attachmentMaxBytes = %d, want default", got)
		}
	})

	t.Run("custom value", func(t *testing.T) {
		t.Setenv("ATTACHMENT_MAX_BYTES", "1024")
		if got := attachmentMaxBytes(); got != 1024 {
			t.Fatalf("attachmentMaxBytes = %d, want 1024", got)
		}
	})

	t.Run("invalid value falls back", func(t *testing.T) {
		t.Setenv("ATTACHMENT_MAX_BYTES", "not-a-number")
		if got := attachmentMaxBytes(); got != 25*1024*1024 {
			t.Fatalf("attachmentMaxBytes = %d, want default", got)
		}
	})
}
