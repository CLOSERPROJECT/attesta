package org

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func bigBodyAPI(t *testing.T) *API {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	return &API{DomainLoader: loader, TaskCommitter: c, Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
		return adminOp(), true
	}}
}

func TestTooLargeJSONBodyIsNotCalledInvalid(t *testing.T) {
	api := bigBodyAPI(t)
	truck := commitTruckArrive(t, api.TaskCommitter)
	big := `{"value":{"notes":"` + strings.Repeat("a", maxJSONBodyBytes) + `"}}`
	for _, path := range []string{
		"/api/org/commit?stream=pv-recovery&instance=" + truck,
		"/api/org/qr-resolve?stream=pv-recovery",
		"/api/org/task-form/numbering?stream=pv-recovery&jobId=intake&taskId=register&jobInstanceId=" + truck + "&instance=" + truck,
	} {
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(big)))
		if rec.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec.Body.String(), "too large") {
			t.Errorf("%s = %d %q, want 413", path, rec.Code, rec.Body)
		}
	}

	exact := `{"notes":"` + strings.Repeat("a", maxJSONBodyBytes-len(`{"notes":""}`)) + `"}`
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/org/qr-resolve?stream=pv-recovery", strings.NewReader(exact)))
	if rec.Code == http.StatusRequestEntityTooLarge {
		t.Fatal("a body of exactly the limit was refused")
	}
}

// postLikeABrowser sends the whole body before it reads the answer.
func postLikeABrowser(t *testing.T, server *httptest.Server, path, contentType string, body io.Reader, size int64) *http.Response {
	t.Helper()
	conn, err := net.Dial("tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := fmt.Fprintf(conn, "POST %s HTTP/1.1\r\nHost: test\r\nContent-Type: %s\r\nContent-Length: %d\r\n\r\n", path, contentType, size); err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(conn, body); err != nil {
		t.Fatalf("the server closed the connection while the client was sending: %v", err)
	}
	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("no answer reached the client: %v", err)
	}
	return res
}

func TestTooLargeJSONAnswerReachesAClientThatIsStillSending(t *testing.T) {
	server := httptest.NewServer(bigBodyAPI(t))
	defer server.Close()
	const size = 6 << 20
	res := postLikeABrowser(t, server, "/api/org/commit?stream=pv-recovery", "application/json", strings.NewReader(strings.Repeat("a", size)), size)
	if res.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d", res.StatusCode)
	}
}
