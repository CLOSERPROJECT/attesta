package main

import (
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

func TestOrgAPITakesFilesUpToTheAttachmentLimit(t *testing.T) {
	t.Setenv("ATTACHMENT_MAX_BYTES", "1024")
	server := &Server{store: NewMemoryStore()}
	api, ok := server.orgAPI().(*org.API)
	if !ok || api.TaskCommitter.MaxFileBytes != 1024 {
		t.Fatalf("orgAPI = %#v", api)
	}
	if _, ok := api.TaskCommitter.Files.(*org.MemoryFileStore); !ok || api.TaskCommitter.Files != server.orgFiles {
		t.Fatalf("files = %T", api.TaskCommitter.Files)
	}
}
