package public

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/signing/signingtest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

func TestDIDDocument(t *testing.T) {
	server := &testArea{store: taxonomy.NewMemoryStore(), site: pagetest.Site(t)}
	ask := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		server.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "http://other.example/.well-known/did.json", nil))
		return w
	}
	if got := ask(); got.Code != http.StatusNotFound {
		t.Errorf("without a key: %d %s", got.Code, got.Body)
	}

	server.keys = signingtest.Keys(t, "https://attesta.example")
	want, _ := server.keys.DIDDocument()
	got := ask()
	if got.Code != http.StatusOK || got.Body.String() != string(want) {
		t.Errorf("%d %s, want %s", got.Code, got.Body, want)
	}
	if kind, open := got.Header().Get("Content-Type"), got.Header().Get("Access-Control-Allow-Origin"); kind != "application/json" || open != "*" {
		t.Errorf("Content-Type %q, Access-Control-Allow-Origin %q", kind, open)
	}
}
