package main

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"

	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestOrgAPITakesFilesUpToTheAttachmentLimit(t *testing.T) {
	t.Setenv("ATTACHMENT_MAX_BYTES", "1024")
	server := &testServer{store: taxonomy.NewMemoryStore()}
	api := server.orgAPI()
	if api.TaskCommitter.MaxFileBytes != 1024 || api.Files.MaxBytes != 1024 {
		t.Fatalf("orgAPI = %#v", api)
	}
	if _, ok := api.TaskCommitter.Files.(*org.MemoryFileStore); !ok || api.TaskCommitter.Files != server.orgFiles || api.Files.Files != server.orgFiles {
		t.Fatalf("files = %T", api.TaskCommitter.Files)
	}
}

func TestServerCleansUpUploadsThatNobodyTook(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		server := &testServer{store: taxonomy.NewMemoryStore(), now: time.Now}
		server.ensureOrgStores()
		if _, err := server.orgFiles.Save(t.Context(), org.Upload{Org: "acme", Stream: "s", UploadedAt: time.Now().AddDate(0, 0, -5)}, strings.NewReader("x"), 10, nil); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		go removeUnusedFiles(ctx, server.parts().records)
		synctest.Wait()
		if left, err := server.orgFiles.ListUploadedBefore(t.Context(), time.Now(), org.UploadCursor{}, 10); err != nil || len(left) != 0 {
			t.Fatalf("left = %v, %v", left, err)
		}
		cancel()
	})
}
