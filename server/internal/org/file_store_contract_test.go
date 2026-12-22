package org

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

func TestMemoryFileStoreContract(t *testing.T) {
	runFileStoreContract(t, func(*testing.T) FileStore { return NewMemoryFileStore() })
}

func TestMongoFileStoreContract(t *testing.T) {
	db := fileStoreTestDB(t)
	runFileStoreContract(t, func(t *testing.T) FileStore {
		s := NewMongoFileStore(db)
		if err := s.EnsureIndexes(t.Context()); err != nil {
			t.Fatal(err)
		}
		return s
	})
}

func TestMongoFileStoreGivesUpWaitingWithItsRequest(t *testing.T) {
	s := NewMongoFileStore(nil)
	for range cap(s.saving) {
		s.saving <- struct{}{}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.Save(ctx, contractUpload(2030), strings.NewReader("x"), 10, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

func TestMongoFileStoreSavesAFewFilesAtOnce(t *testing.T) {
	s := NewMongoFileStore(fileStoreTestDB(t))
	reading := make(chan struct{}, maxRunningSaves+1)
	finish := make(chan struct{})
	content := func() io.Reader {
		return io.MultiReader(readerFunc(func([]byte) (int, error) {
			reading <- struct{}{}
			<-finish
			return 0, io.EOF
		}), strings.NewReader("x"))
	}
	done := make(chan error)
	for range maxRunningSaves + 1 {
		go func() {
			_, err := s.Save(t.Context(), contractUpload(2031), content(), 10, nil)
			done <- err
		}()
	}
	for range maxRunningSaves {
		<-reading
	}
	select {
	case <-reading:
		t.Error("one save too many is running")
	case <-time.After(200 * time.Millisecond):
	}
	close(finish)
	for range maxRunningSaves + 1 {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	if len(s.saving) != 0 {
		t.Errorf("%d places are still taken", len(s.saving))
	}
}

func fileStoreTestDB(t *testing.T) *mongo.Database {
	t.Helper()
	if os.Getenv("MONGODB_URI") == "" {
		t.Skip("MONGODB_URI not set")
	}
	return contractMongoDB(t)
}

func runFileStoreContract(t *testing.T, newStore func(t *testing.T) FileStore) {
	for _, tc := range []struct {
		name string
		run  func(t *testing.T, s FileStore)
	}{
		{"save, get and open round trip", contractFileRoundTrip},
		{"ids are random", contractFileIDs},
		{"content over the limit leaves nothing", contractFileTooLarge},
		{"content that breaks off leaves nothing", contractFileBrokenContent},
		{"an upload needs a scope and a time", contractFileInvalid},
		{"a missing file is not found", contractFileMissing},
		{"delete removes one file, and twice is fine", contractFileDelete},
		{"list pages by age across time ties", contractFileList},
		{"recent uploads are those of one person", contractFileListRecent},
		{"an upload that is not admitted leaves nothing", contractFileNotAdmitted},
		{"uploads of one person are admitted one after the other", contractFileAdmittedInTurn},
	} {
		t.Run(tc.name, func(t *testing.T) { tc.run(t, newStore(t)) })
	}
}

// Years apart from the other cases, so each case lists only its own uploads.
func contractUpload(year int) Upload {
	return Upload{
		Org: "acme", Stream: "jobs", JobID: "job", JobInstanceID: "J.1", TaskID: "inspect", Field: "panels[].photo", UserID: "ada",
		Name: "Fot\u00f2 1.jpg", Type: "image/jpeg", UploadedAt: time.Date(year, 3, 4, 5, 6, 7, 8_900_000, time.UTC),
	}
}

func contractSave(t *testing.T, s FileStore, u Upload, content string) Upload {
	t.Helper()
	got, err := s.Save(t.Context(), u, strings.NewReader(content), 1<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func contractWantNoUploads(t *testing.T, s FileStore, year int) {
	t.Helper()
	left, err := s.ListUploadedBefore(t.Context(), time.Date(year+1, 1, 1, 0, 0, 0, 0, time.UTC), UploadCursor{UploadedAt: time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)}, 10)
	if err != nil || len(left) != 0 {
		t.Fatalf("left behind %#v, %v", left, err)
	}
}

func contractFileRoundTrip(t *testing.T, s FileStore) {
	// Larger than one GridFS chunk.
	content := bytes.Repeat([]byte("0123456789abcdef"), 40_000)
	want := contractUpload(2001)
	want.Org, want.Stream = " acme ", " jobs "
	got, err := s.Save(t.Context(), want, iotest.HalfReader(bytes.NewReader(content)), int64(len(content)), nil)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(content)
	want = contractUpload(2001)
	want.ID, want.Size, want.SHA256 = got.ID, int64(len(content)), hex.EncodeToString(sum[:])
	want.UploadedAt = want.UploadedAt.Truncate(time.Millisecond)
	if got != want {
		t.Fatalf("Save = %#v, want %#v", got, want)
	}
	if stored, err := s.Get(t.Context(), got.ID); err != nil || stored != want {
		t.Fatalf("Get = %#v, %v", stored, err)
	}
	r, err := s.Open(t.Context(), got.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if back, err := io.ReadAll(r); err != nil || !bytes.Equal(back, content) {
		t.Fatalf("Open returned %d bytes, %v", len(back), err)
	}
}

func contractFileIDs(t *testing.T, s FileStore) {
	a, b := contractSave(t, s, contractUpload(2002), "x"), contractSave(t, s, contractUpload(2002), "x")
	if a.ID == b.ID || !fileIDRE.MatchString(a.ID) || !fileIDRE.MatchString(b.ID) {
		t.Fatalf("ids = %q, %q", a.ID, b.ID)
	}
}

func contractFileTooLarge(t *testing.T, s FileStore) {
	if _, err := s.Save(t.Context(), contractUpload(2003), strings.NewReader("12345"), 4, nil); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("err = %v", err)
	}
	contractWantNoUploads(t, s, 2003)
}

func contractFileBrokenContent(t *testing.T, s FileStore) {
	// The client going away cancels the request, and its clean-up must still run.
	ctx, cancel := context.WithCancel(t.Context())
	gone := errors.New("client went away")
	src := io.MultiReader(strings.NewReader("half"), readerFunc(func([]byte) (int, error) { cancel(); return 0, gone }))
	if _, err := s.Save(ctx, contractUpload(2004), src, 1<<20, nil); !errors.Is(err, gone) {
		t.Fatalf("err = %v", err)
	}
	contractWantNoUploads(t, s, 2004)
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

func contractFileInvalid(t *testing.T, s FileStore) {
	noScope, noTime := contractUpload(2005), contractUpload(2005)
	noScope.Stream = " "
	noTime.UploadedAt = time.Time{}
	for _, u := range []Upload{noScope, noTime} {
		if _, err := s.Save(t.Context(), u, strings.NewReader("x"), 10, nil); err == nil {
			t.Errorf("Save(%#v) succeeded", u)
		}
	}
}

func contractFileMissing(t *testing.T, s FileStore) {
	id := strings.Repeat("0", 32)
	if _, err := s.Get(t.Context(), id); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get = %v", err)
	}
	if _, err := s.Open(t.Context(), id); !errors.Is(err, ErrNotFound) {
		t.Errorf("Open = %v", err)
	}
}

func contractFileDelete(t *testing.T, s FileStore) {
	gone, kept := contractSave(t, s, contractUpload(2006), "gone"), contractSave(t, s, contractUpload(2006), "kept")
	for range 2 {
		if err := s.Delete(t.Context(), gone.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Open(t.Context(), gone.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Open after Delete = %v", err)
	}
	if _, err := s.Get(t.Context(), kept.ID); err != nil {
		t.Fatalf("the other file = %v", err)
	}
}

func contractFileList(t *testing.T, s FileStore) {
	base := contractUpload(2007)
	var want []string
	tied := map[string]bool{}
	for i := range 5 {
		u := base
		if i == 4 {
			u.UploadedAt = u.UploadedAt.Add(time.Hour)
		}
		saved := contractSave(t, s, u, "x")
		if i < 4 {
			tied[saved.ID] = true
		}
		want = append(want, saved.ID)
	}
	tooNew := base
	tooNew.UploadedAt = base.UploadedAt.Add(2 * time.Hour)
	contractSave(t, s, tooNew, "x")

	var got []string
	after := UploadCursor{UploadedAt: time.Date(2007, 1, 1, 0, 0, 0, 0, time.UTC)}
	for range 10 {
		page, err := s.ListUploadedBefore(t.Context(), tooNew.UploadedAt.Truncate(time.Millisecond), after, 2)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) == 0 {
			break
		}
		for _, u := range page {
			got = append(got, u.ID)
		}
		after = page[len(page)-1].cursor()
	}
	if len(got) != 5 || got[4] != want[4] {
		t.Fatalf("listed %v, want %v with the newest last", got, want)
	}
	for _, id := range got[:4] {
		if !tied[id] {
			t.Fatalf("listed %v twice or wrongly: %v", id, got)
		}
		delete(tied, id)
	}
	if page, err := s.ListUploadedBefore(t.Context(), tooNew.UploadedAt, UploadCursor{}, 0); err != nil || len(page) != 0 {
		t.Fatalf("limit 0 = %v, %v", page, err)
	}
}

func contractFileListRecent(t *testing.T, s FileStore) {
	mine := contractUpload(2009)
	mine.UserID = "recent-ada"
	now := mine.UploadedAt.Truncate(time.Millisecond)
	first, tooOld, elsewhere, someoneElses := mine, mine, mine, mine
	first.UploadedAt = now.Add(-uploadRecentFor)
	tooOld.UploadedAt = first.UploadedAt.Add(-time.Millisecond)
	elsewhere.Org, elsewhere.Stream = "globex", "other"
	someoneElses.UserID = "recent-bob"
	want := map[string]Upload{}
	for _, u := range []Upload{first, elsewhere} {
		saved := contractSave(t, s, u, "x")
		want[saved.ID] = saved
	}
	contractSave(t, s, tooOld, "x")
	contractSave(t, s, someoneElses, "x")
	recent, err := s.ListRecentOf(t.Context(), mine.UserID, now)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Upload{}
	for _, u := range recent {
		got[u.ID] = u
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("recent = %v, want %v", got, want)
	}
}

func contractFileNotAdmitted(t *testing.T, s FileStore) {
	u := contractUpload(2010)
	u.UserID = "refused"
	full := errors.New("no place left")
	if _, err := s.Save(t.Context(), u, strings.NewReader("x"), 10, func([]Upload) error { return full }); err != full {
		t.Fatalf("err = %v", err)
	}
	contractWantNoUploads(t, s, 2010)
}

func contractFileAdmittedInTurn(t *testing.T, s FileStore) {
	const together, places = 6, 2
	full := errors.New("no place left")
	admit := func(recent []Upload) error {
		if len(recent) >= places {
			return full
		}
		return nil
	}
	// Someone new each time: the first record of a person is raced for as well.
	for round := range 10 {
		u := contractUpload(2011)
		u.UserID = fmt.Sprintf("racer-%d", round)
		var received sync.WaitGroup
		received.Add(together)
		done := make(chan error)
		for range together {
			go func() {
				content := io.MultiReader(strings.NewReader("x"), readerFunc(func([]byte) (int, error) {
					received.Done()
					received.Wait()
					return 0, io.EOF
				}))
				_, err := s.Save(t.Context(), u, content, 10, admit)
				done <- err
			}()
		}
		stored := 0
		for range together {
			switch err := <-done; err {
			case nil:
				stored++
			case full:
			default:
				t.Errorf("round %d: %v", round, err)
			}
		}
		recent, err := s.ListRecentOf(t.Context(), u.UserID, u.UploadedAt)
		if err != nil || stored != places || len(recent) != places {
			t.Fatalf("round %d: %d saves succeeded and %d are stored (%v), want %d", round, stored, len(recent), err, places)
		}
	}
	all, err := s.ListUploadedBefore(t.Context(), time.Date(2012, 1, 1, 0, 0, 0, 0, time.UTC), UploadCursor{UploadedAt: time.Date(2011, 1, 1, 0, 0, 0, 0, time.UTC)}, 100)
	if err != nil || len(all) != 10*places {
		t.Fatalf("%d uploads left, %v, want %d", len(all), err, 10*places)
	}
}

func TestMongoFileStoreHidesAnUploadCutByACrash(t *testing.T) {
	db := fileStoreTestDB(t)
	s := NewMongoFileStore(db)
	ctx := t.Context()
	// A crash halfway leaves the record without a hash, and chunks without a file document.
	u, err := newUpload(contractUpload(2008))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.uploads().InsertOne(ctx, uploadDoc(u)); err != nil {
		t.Fatal(err)
	}
	chunks := db.Collection(bucketOrgFiles + ".chunks")
	if _, err := chunks.InsertOne(ctx, bson.D{{Key: "files_id", Value: u.ID}, {Key: "n", Value: 0}, {Key: "data", Value: []byte("half")}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, u.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get = %v", err)
	}
	if _, err := s.Open(ctx, u.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Open = %v", err)
	}
	if recent, err := s.ListRecentOf(ctx, u.UserID, u.UploadedAt); err != nil || len(recent) != 0 {
		t.Fatalf("recent = %#v, %v", recent, err)
	}
	listed, err := s.ListUploadedBefore(ctx, u.UploadedAt.Add(time.Hour), UploadCursor{}, 10)
	if err != nil || len(listed) != 1 || listed[0].ID != u.ID {
		t.Fatalf("listed = %#v, %v", listed, err)
	}
	if err := s.Delete(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	for _, coll := range []*mongo.Collection{chunks, s.uploads()} {
		if n, err := coll.CountDocuments(ctx, bson.D{}); err != nil || n != 0 {
			t.Fatalf("%s holds %d documents, %v", coll.Name(), n, err)
		}
	}
}
