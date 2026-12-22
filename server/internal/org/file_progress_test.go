package org

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testStall = 300 * time.Millisecond

// slowFileStore tells when a Save ended, and can take its time after the last byte.
type slowFileStore struct {
	FileStore
	ended chan error
	after time.Duration
}

func (s slowFileStore) Save(ctx context.Context, upload Upload, content io.Reader, maxBytes int64, admit AdmitUpload) (Upload, error) {
	upload, err := s.FileStore.Save(ctx, upload, content, maxBytes, admit)
	select {
	case <-ctx.Done():
		err = ctx.Err()
	case <-time.After(s.after):
	}
	s.ended <- err
	return upload, err
}

type uploadClient struct {
	t      *testing.T
	conn   net.Conn
	answer *bufio.Reader
}

func newUploadClient(t *testing.T, after time.Duration) (*uploadClient, slowFileStore, string) {
	t.Helper()
	h := newFileHarness(t)
	h.access.stallAfter = testStall
	path := uploadPath("approve", h.open("J1"), "photo")
	store := slowFileStore{FileStore: h.files, ended: make(chan error, 4), after: after}
	h.access.Files = store
	server := httptest.NewServer(h.api(fileInspect))
	t.Cleanup(server.Close)
	conn, err := net.Dial("tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return &uploadClient{t: t, conn: conn, answer: bufio.NewReader(conn)}, store, path
}

func (c *uploadClient) send(text string) {
	c.t.Helper()
	if _, err := io.WriteString(c.conn, text); err != nil {
		c.t.Fatal(err)
	}
}

func (c *uploadClient) head(path, contentType string, size int) {
	c.t.Helper()
	c.send(fmt.Sprintf("POST %s HTTP/1.1\r\nHost: test\r\nContent-Type: %s\r\nContent-Length: %d\r\n\r\n", path, contentType, size))
}

func (c *uploadClient) wantAnswer(status int) {
	c.t.Helper()
	_ = c.conn.SetReadDeadline(time.Now().Add(20 * testStall))
	res, err := http.ReadResponse(c.answer, nil)
	if err != nil {
		c.t.Fatalf("no answer: %v", err)
	}
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != status {
		c.t.Fatalf("answer = %d %s, want %d", res.StatusCode, body, status)
	}
}

func TestUploadThatStallsEnds(t *testing.T) {
	c, store, path := newUploadClient(t, 0)
	body, contentType := multipartBody(t, filePart{"a.png", "", pngHead + strings.Repeat("x", 20_000)})
	c.head(path, contentType, len(body))
	c.send(string(body[:10_000]))
	c.wantAnswer(http.StatusBadRequest)
	if _, err := c.answer.ReadByte(); err != io.EOF {
		t.Fatalf("the connection of a stalled upload stays open: %v", err)
	}
	if len(store.ended) != 0 {
		t.Fatal("half a file reached the store")
	}
}

func TestSlowUploadsDoNotHoldUpTheOthers(t *testing.T) {
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	h := newFileHarnessOn(t, NewMemoryDomainStore(), NewMongoFileStore(fileStoreTestDB(t)))
	api, path := h.api(fileInspect), uploadPath("approve", h.open("J1"), "photo")
	body, contentType := multipartBody(t, filePart{"a.png", "", pngHead + strings.Repeat("x", 20_000)})
	post := func(ctx context.Context, body io.Reader) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(ctx, http.MethodPost, path, body)
		req.Header.Set("Content-Type", contentType)
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		return rec
	}

	const slow = maxRunningSaves + 1
	halfway, goOn, answers := make(chan struct{}, slow), make(chan struct{}), make(chan int, slow)
	for range slow {
		pause := readerFunc(func([]byte) (int, error) {
			halfway <- struct{}{}
			<-goOn
			return 0, io.EOF
		})
		go func() {
			answers <- post(t.Context(), io.MultiReader(bytes.NewReader(body[:10_000]), pause, bytes.NewReader(body[10_000:]))).Code
		}()
	}
	for i := range slow {
		select {
		case <-halfway:
		case <-time.After(5 * time.Second):
			t.Errorf("only %d of %d slow uploads are being received", i, slow)
		}
	}
	if left, err := os.ReadDir(temp); err != nil || len(left) != 0 {
		t.Errorf("a crash now would leave %v, %v", left, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if rec := post(ctx, bytes.NewReader(body)); rec.Code != http.StatusCreated {
		t.Errorf("a normal upload = %d %s", rec.Code, rec.Body)
	}
	close(goOn)
	for range slow {
		if code := <-answers; code != http.StatusCreated {
			t.Errorf("a slow upload = %d", code)
		}
	}
}

func TestUploadFailsWithoutATemporaryFile(t *testing.T) {
	h := newFileHarness(t)
	path := uploadPath("approve", h.open("J1"), "photo")
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	wantRefusal(t, h.post(fileInspect, path, filePart{"a.png", "", pngHead}), http.StatusInternalServerError, "failed")
	if !strings.Contains(logged.String(), "no such file or directory") {
		t.Fatalf("log = %q", logged.String())
	}
}

func TestUploadThatKeepsMovingMayTakeLong(t *testing.T) {
	c, _, path := newUploadClient(t, 0)
	body, contentType := multipartBody(t, filePart{"a.png", "", pngHead + strings.Repeat("x", 10_000)})
	c.head(path, contentType, len(body))
	const pieces = 9
	for i := range pieces {
		c.send(string(body[len(body)*i/pieces : len(body)*(i+1)/pieces]))
		time.Sleep(testStall / 3)
	}
	c.wantAnswer(http.StatusCreated)
}

func TestUploadDeadlineEndsWithTheBody(t *testing.T) {
	// After the last byte the server watches the connection for a client that goes away: a
	// deadline still running then would look like one, and cancel the Save.
	c, _, path := newUploadClient(t, 2*testStall)
	body, contentType := multipartBody(t, filePart{"a.png", "", pngHead})
	for range 2 {
		c.head(path, contentType, len(body))
		c.send(string(body))
		c.wantAnswer(http.StatusCreated)
		time.Sleep(2 * testStall)
	}
}
