package org

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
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

func (s slowFileStore) Save(ctx context.Context, upload Upload, content io.Reader, maxBytes int64) (Upload, error) {
	upload, err := s.FileStore.Save(ctx, upload, content, maxBytes)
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

func TestUploadThatStallsEndsAndFreesItsPlace(t *testing.T) {
	c, store, path := newUploadClient(t, 0)
	body, contentType := multipartBody(t, filePart{"a.png", "", pngHead + strings.Repeat("x", 20_000)})
	c.head(path, contentType, len(body))
	c.send(string(body[:10_000]))
	select {
	case err := <-store.ended:
		if err == nil {
			t.Fatal("half a file was stored")
		}
	case <-time.After(20 * testStall):
		t.Fatal("the stalled upload still holds its place")
	}
	c.wantAnswer(http.StatusBadRequest)
	if _, err := c.answer.ReadByte(); err != io.EOF {
		t.Fatalf("the connection of a stalled upload stays open: %v", err)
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
