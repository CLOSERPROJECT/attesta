package org

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fillUploads stores uploads as a seed does, which no limit stops, in another stream than the tests use.
func (h *fileHarness) fillUploads(userID string, n int) {
	h.t.Helper()
	for range n {
		u := Upload{Org: "acme", Stream: "other", JobID: "job", TaskID: "inspect", Field: "photo", UserID: userID, UploadedAt: h.now}
		if _, err := h.files.Save(h.t.Context(), u, strings.NewReader("x"), 10, nil); err != nil {
			h.t.Fatal(err)
		}
	}
}

func (h *fileHarness) wantUploads(userID string, n int) {
	h.t.Helper()
	recent, err := h.files.ListRecentOf(h.t.Context(), userID, h.now)
	if err != nil || len(recent) != n {
		h.t.Fatalf("%s has %d uploads (%v), want %d", userID, len(recent), err, n)
	}
}

func wantTooManyUploads(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	var got Refusal
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("%d %s: %v", rec.Code, rec.Body, err)
	}
	if rec.Code != http.StatusConflict || got.Code != CodeTooManyUploads || got.Max != maxUnusedUploads {
		t.Fatalf("upload = %d %+v", rec.Code, got)
	}
}

func TestUploadLimitCountsWhatNoSubmissionTook(t *testing.T) {
	eachFileHarness(t, func(t *testing.T, h *fileHarness) {
		job := h.open("J1")
		path, png := uploadPath("inspect", job, "photo"), filePart{"p.png", "image/png", pngHead}
		h.fillUploads(fileInspect.UserID, maxUnusedUploads-1)
		photo := h.upload(fileInspect, "inspect", job, "photo", "p.png", pngHead)

		wantTooManyUploads(t, h.post(fileInspect, path, png))
		h.wantUploads(fileInspect.UserID, maxUnusedUploads)

		colleague := fileInspect
		colleague.UserID = "ines"
		if rec := h.post(colleague, path, png); rec.Code != http.StatusCreated {
			t.Fatalf("a colleague's upload = %d %s", rec.Code, rec.Body)
		}

		if _, err := h.commit(fileInspect, "inspect", job, map[string]any{"photo": photo}); err != nil {
			t.Fatal(err)
		}
		h.upload(fileInspect, "approve", job, "photo", "p.png", pngHead)
		wantTooManyUploads(t, h.post(fileInspect, path, png))

		h.now = h.now.Add(uploadKeptFor + time.Second)
		wantTooManyUploads(t, h.post(fileInspect, path, png))
		if n := h.cleanUp(h.now); n != maxUnusedUploads+1 {
			t.Fatalf("the clean-up deleted %d uploads", n)
		}
		h.upload(fileInspect, "approve", job, "photo", "p.png", pngHead)
	})
}

// meetingFileStore lets Saves go on only when all that are expected have arrived.
type meetingFileStore struct {
	FileStore
	arrived *sync.WaitGroup
}

func (s meetingFileStore) Save(ctx context.Context, upload Upload, content io.Reader, maxBytes int64, admit AdmitUpload) (Upload, error) {
	s.arrived.Done()
	s.arrived.Wait()
	return s.FileStore.Save(ctx, upload, content, maxBytes, admit)
}

func TestTwoUploadsForTheLastPlace(t *testing.T) {
	eachFileHarness(t, func(t *testing.T, h *fileHarness) {
		path := uploadPath("inspect", h.open("J1"), "photo")
		h.fillUploads(fileInspect.UserID, maxUnusedUploads-1)
		var arrived sync.WaitGroup
		arrived.Add(2)
		h.access.Files = meetingFileStore{h.files, &arrived}

		answers := make(chan *httptest.ResponseRecorder, 2)
		for range 2 {
			go func() { answers <- h.post(fileInspect, path, filePart{"p.png", "image/png", pngHead}) }()
		}
		pair := []*httptest.ResponseRecorder{<-answers, <-answers}
		slices.SortFunc(pair, func(a, b *httptest.ResponseRecorder) int { return a.Code - b.Code })
		if pair[0].Code != http.StatusCreated {
			t.Fatalf("the first upload = %d %s", pair[0].Code, pair[0].Body)
		}
		wantTooManyUploads(t, pair[1])
		h.wantUploads(fileInspect.UserID, maxUnusedUploads)
		h.wantStored(maxUnusedUploads)
	})
}

func TestUploadOverTheLimitIsRefusedBeforeItIsStored(t *testing.T) {
	h := newFileHarness(t)
	path := uploadPath("inspect", h.open("J1"), "photo")
	h.fillUploads(fileInspect.UserID, maxUnusedUploads)
	h.access.Files = failingFileStore{h.files}
	// Only an answer given before the file is read ignores what is wrong with it.
	wantTooManyUploads(t, h.post(fileInspect, path, filePart{"p.txt", "text/plain", ""}))
}

type countlessFileStore struct{ FileStore }

func (countlessFileStore) ListRecentOf(context.Context, string, time.Time) ([]Upload, error) {
	return nil, errFileStoreDown
}

type submissionsDownStore struct{ DomainStore }

func (submissionsDownStore) FilesInSubmissions(context.Context, Scope, []string) (map[string]bool, error) {
	return nil, errors.New("mongo down")
}

func TestUploadIsNotStoredWhenItsPlaceIsUnknown(t *testing.T) {
	for name, breakIt := range map[string]func(h *fileHarness){
		"uploads":     func(h *fileHarness) { h.access.Files = countlessFileStore{h.files} },
		"submissions": func(h *fileHarness) { h.access.Domains = submissionsDownStore{h.domains} },
	} {
		t.Run(name, func(t *testing.T) {
			h := newFileHarness(t)
			path := uploadPath("inspect", h.open("J1"), "photo")
			h.fillUploads(fileInspect.UserID, maxUnusedUploads)
			breakIt(h)
			rec := h.post(fileInspect, path, filePart{"p.png", "image/png", pngHead})
			if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "down") {
				t.Fatalf("upload = %d %s", rec.Code, rec.Body)
			}
			h.wantUploads(fileInspect.UserID, maxUnusedUploads)
		})
	}
}
