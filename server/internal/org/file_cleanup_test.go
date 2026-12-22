package org

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func (h *fileHarness) cleanUp(at time.Time) int {
	h.t.Helper()
	deleted, err := FileCleanup{Files: h.files, Submissions: h.domains, Now: func() time.Time { return at }}.Pass(h.t.Context())
	if err != nil {
		h.t.Fatal(err)
	}
	return deleted
}

func TestCleanupKeepsEveryFileInUse(t *testing.T) {
	eachFileHarness(t, func(t *testing.T, h *fileHarness) {
		closing, open := h.open("J1"), h.open("J2.with_dots")
		h.close(closing)
		taken := h.upload(fileInspect, "inspect", open, "panels[].thermography", "h.jpg", jpegHead)
		photo := h.upload(fileInspect, "inspect", open, "photo", "p.png", pngHead)
		if _, err := h.commit(fileInspect, "inspect", open, map[string]any{
			"photo": photo, "panels": []any{map[string]any{"panelId": "P", "thermography": taken}},
		}); err != nil {
			t.Fatal(err)
		}
		pending := h.upload(fileInspect, "approve", open, "photo", "p.png", pngHead)
		h.wantStored(4)

		if n := h.cleanUp(fileClock.Add(uploadKeptFor)); n != 0 {
			t.Fatalf("deleted %d uploads of exactly 4 days", n)
		}
		if n := h.cleanUp(fileClock.Add(uploadKeptFor + time.Second)); n != 1 {
			t.Fatalf("deleted %d uploads, want only the pending one", n)
		}
		if _, err := h.files.Get(t.Context(), pending["fileId"].(string)); !errors.Is(err, ErrNotFound) {
			t.Fatalf("the pending upload = %v", err)
		}
		h.wantStored(3)
		if rec := h.fetch(fileInspect, "GET", "file-fields", open, taken["fileId"]); rec.Code != 200 {
			t.Fatalf("a file in use = %d", rec.Code)
		}

		if err := h.domains.DeleteStream(t.Context(), fileScope); err != nil {
			t.Fatal(err)
		}
		if n := h.cleanUp(fileClock.AddDate(1, 0, 0)); n != 3 {
			t.Fatalf("deleted %d files of a wiped stream, want 3", n)
		}
		h.wantStored(0)
	})
}

func TestCleanupGoesThroughMoreThanOneBatch(t *testing.T) {
	h := newFileHarness(t)
	job := h.open("J1")
	var used []string
	for i := range 2*fileCleanupBatch + 10 {
		stream := fmt.Sprintf("s%d", i%3)
		u, err := h.files.Save(t.Context(), Upload{Org: "acme", Stream: stream, UploadedAt: fileClock.Add(time.Duration(i/7) * time.Second)}, strings.NewReader("x"), 10, nil)
		if err != nil {
			t.Fatal(err)
		}
		if i%50 == 0 && stream == "s0" {
			used = append(used, u.ID)
		}
	}
	if _, _, err := h.domains.Update(t.Context(), Scope{Org: "acme", Stream: "s0"}, takeFilesInJob(job, used...)); err != nil {
		t.Fatal(err)
	}
	if n := h.cleanUp(fileClock.AddDate(0, 1, 0)); n != 2*fileCleanupBatch+10-len(used) {
		t.Fatalf("deleted %d", n)
	}
	for _, id := range used {
		if _, err := h.files.Get(t.Context(), id); err != nil {
			t.Fatalf("a file in use in a later batch = %v", err)
		}
	}
}

func TestACommitAcceptedAtTheLastMomentIsSafeFromTheCleanup(t *testing.T) {
	if uploadKeptFor-uploadUsableFor < 24*time.Hour {
		t.Fatal("a day between them covers slow Commits and clocks that differ")
	}
}

func TestCleanupStopsWhenItCannotTell(t *testing.T) {
	h := newFileHarness(t)
	job := h.open("J1")
	h.upload(fileInspect, "approve", job, "photo", "p.png", pngHead)
	late := func() time.Time { return fileClock.AddDate(1, 0, 0) }
	down := errors.New("mongo down")
	if n, err := (FileCleanup{Files: h.files, Submissions: &errDomainStore{err: down}, Now: late}).Pass(t.Context()); n != 0 || !errors.Is(err, down) {
		t.Fatalf("Pass = %d, %v", n, err)
	}
	h.wantStored(1)
	if n, err := (FileCleanup{Files: failingFileStore{h.files}, Submissions: h.domains, Now: late}).Pass(t.Context()); n != 0 || !errors.Is(err, errFileStoreDown) {
		t.Fatalf("Pass = %d, %v", n, err)
	}
	if n, err := (FileCleanup{Files: undeletableFileStore{h.files}, Submissions: h.domains, Now: late}).Pass(t.Context()); n != 0 || !errors.Is(err, errFileStoreDown) {
		t.Fatalf("Pass = %d, %v", n, err)
	}
}

type undeletableFileStore struct{ FileStore }

func (undeletableFileStore) Delete(context.Context, string) error { return errFileStoreDown }

func TestCleanupRunsAtStartAndAgainUntilItsContextEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		files := NewMemoryFileStore()
		upload := func() {
			if _, err := files.Save(t.Context(), Upload{Org: "acme", Stream: "s", UploadedAt: time.Now().Add(-5 * 24 * time.Hour)}, strings.NewReader("x"), 10, nil); err != nil {
				t.Fatal(err)
			}
		}
		wantLeft := func(want int) {
			t.Helper()
			synctest.Wait()
			if left, err := files.ListUploadedBefore(t.Context(), time.Now(), UploadCursor{}, 10); err != nil || len(left) != want {
				t.Fatalf("%d uploads left, %v, want %d", len(left), err, want)
			}
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		upload()
		go func() {
			FileCleanup{Files: files, Submissions: NewMemoryDomainStore()}.Run(ctx, time.Hour)
			close(done)
		}()
		wantLeft(0)
		upload()
		wantLeft(1)
		time.Sleep(time.Hour)
		wantLeft(0)
		cancel()
		<-done
	})
}
