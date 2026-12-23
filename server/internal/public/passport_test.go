package public

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp/untptest"
)

func orgDPPTestRecord() org.DPPRecord {
	return org.DPPRecord{
		Org:         "synth",
		Stream:      "synth",
		SubjectID:   "W-9",
		GTIN:        "09506000134352",
		Lot:         "LOT-9",
		Serial:      "W-9",
		ProductName: "Synth Widget",
		Description: "Locked synthetic widget",
		Snapshot: map[string]any{
			"rawonly":   map[string]any{"color": "blue"},
			"subjectId": "W-9",
			"photo":     map[string]any{"fileId": "secret-id", "name": "front.png", "type": "image/png", "size": 2048.0, "sha256": "abc123"},
		},
		Facts: []org.PassportFact{
			{Label: "Colour", Value: "blue"},
			{Group: "Quality check", Label: "Passed", Value: true},
			{Group: "Quality check", Label: "Reworked", Value: false},
			{Label: "Net weight", Value: float64(12500000)},
		},
		ConfigVersion: "v1",
		IssuedAt:      time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC).Format(time.RFC3339),
		DigitalLink:   untp.URL("09506000134352", "LOT-9", "W-9"),
	}
}

func orgDPPTestServer(t *testing.T) (*testArea, org.DPPStore, org.DPPRecord) {
	t.Helper()
	store := org.NewMemoryDPPStore()
	rec := orgDPPTestRecord()
	if err := store.Create(t.Context(), rec); err != nil {
		t.Fatal(err)
	}
	server := &testArea{
		store:   taxonomy.NewMemoryStore(),
		site:    pagetest.Site(t),
		orgDPPs: store,
	}
	return server, store, rec
}

func TestHandleLivingPassportNotLocked404(t *testing.T) {
	server := &testArea{
		store:   taxonomy.NewMemoryStore(),
		site:    pagetest.Site(t),
		orgDPPs: org.NewMemoryDPPStore(),
	}
	link := untp.URL("09506000134352", "LOT-missing", "SER-missing")
	req := httptest.NewRequest(http.MethodGet, link+"?format=json", nil)
	rr := httptest.NewRecorder()
	server.ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rr.Code, http.StatusNotFound)
	}
}

func TestPassportHasNothingBelowItsAddress(t *testing.T) {
	server, _, rec := orgDPPTestServer(t)
	for _, suffix := range []string{"/events", "/attachments/a1", "/attachment/a1/file", "/anything"} {
		req := httptest.NewRequest(http.MethodGet, rec.DigitalLink+suffix, nil)
		rr := httptest.NewRecorder()
		server.ServeHTTP(rr, req)
		if rr.Code != http.StatusNotFound {
			t.Fatalf("GET %s status = %d, want %d", suffix, rr.Code, http.StatusNotFound)
		}
	}
}

func TestHandleLivingPassportJSONHappyPath(t *testing.T) {
	server, _, rec := orgDPPTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "http://dl.example.com"+rec.DigitalLink+"?format=json", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	rr := httptest.NewRecorder()
	server.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	var cred untp.Credential
	if err := json.Unmarshal(rr.Body.Bytes(), &cred); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got := strings.Join(cred.Type, ","); !strings.Contains(got, "DigitalProductPassport") {
		t.Fatalf("type = %q", got)
	}
	subject, ok := cred.CredentialSubject.(map[string]any)
	if !ok {
		t.Fatalf("subject type = %T", cred.CredentialSubject)
	}
	if subject["name"] != "Synth Widget" {
		t.Fatalf("name = %#v", subject["name"])
	}
	chars, _ := subject["characteristics"].(map[string]any)
	if chars["organization"] != "synth" || chars["subjectId"] != "W-9" {
		t.Fatalf("characteristics = %#v", chars)
	}
	facts, _ := chars["facts"].([]any)
	if len(facts) != len(rec.Facts) {
		t.Fatalf("facts = %#v", chars["facts"])
	}
	want := map[string]any{"group": "Quality check", "label": "Passed", "value": true}
	if second, _ := facts[1].(map[string]any); !maps.Equal(second, want) {
		t.Errorf("fact = %#v, want %#v", second, want)
	}
	assertNothingRawIsPublished(t, rr.Body.String())
	if cred.ID != "https://dl.example.com"+rec.DigitalLink {
		t.Fatalf("id = %q", cred.ID)
	}
	// Not a DID: nobody could resolve it.
	if cred.Issuer.ID != "https://dl.example.com" {
		t.Errorf("issuer = %+v, want the address of the site", cred.Issuer)
	}
	if err := untptest.CheckCredential(rr.Body.Bytes()); err != nil {
		t.Error(err)
	}
}

func TestPassportNamesTheConfiguredOriginWhateverTheHost(t *testing.T) {
	t.Setenv("PUBLIC_BASE_URL", "https://attesta.example")
	server, _, rec := orgDPPTestServer(t)
	for _, suffix := range []string{"?format=json", "?linkType=linkset", "/chain"} {
		req := httptest.NewRequest(http.MethodGet, "http://other.example"+rec.DigitalLink+suffix, nil)
		rr := httptest.NewRecorder()
		server.ServeHTTP(rr, req)
		body := rr.Body.String()
		if rr.Code != http.StatusOK || !strings.Contains(body, "https://attesta.example"+rec.DigitalLink) || strings.Contains(body, "other.example") {
			t.Errorf("GET %s = %d %s", suffix, rr.Code, body)
		}
	}
}

func TestHandleLivingPassportHTMLHappyPath(t *testing.T) {
	server, _, rec := orgDPPTestServer(t)
	req := httptest.NewRequest(http.MethodGet, rec.DigitalLink, nil)
	rr := httptest.NewRecorder()
	server.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rr.Code, rr.Body.String())
	}
	body := rr.Body.String()
	if !strings.Contains(body, `class="stack dpp-page`) || !strings.Contains(body, rec.GTIN) || !strings.Contains(body, "Synth Widget") {
		t.Fatalf("body = %q", body)
	}
}

func TestPassportPageDatesItsIssueForTheReader(t *testing.T) {
	server, _, rec := orgDPPTestServer(t)
	rr := httptest.NewRecorder()
	server.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, rec.DigitalLink, nil))
	want := `<time class="js-local-datetime" datetime="2026-11-04T10:00:00Z">2026-11-04 10:00 UTC</time>`
	if !strings.Contains(rr.Body.String(), want) {
		t.Fatalf("missing %q in:\n%s", want, rr.Body.String())
	}
}

func TestPassportLinkset(t *testing.T) {
	server, _, rec := orgDPPTestServer(t)
	get := func(query, accept string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "http://dl.example.com"+rec.DigitalLink+query, nil)
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("Accept", accept)
		rr := httptest.NewRecorder()
		server.ServeHTTP(rr, req)
		return rr
	}
	anchor := "https://dl.example.com" + rec.DigitalLink
	for name, tc := range map[string]struct {
		query, accept string
		wantDPP       bool
		wantPIP       bool
	}{
		"asked by link type":     {query: "?linkType=linkset", wantDPP: true, wantPIP: true},
		"asked by Accept header": {accept: "application/linkset+json", wantDPP: true, wantPIP: true},
		"only the passport":      {query: "?linkType=dpp", wantDPP: true},
		"only the page":          {query: "?linkType=pip", wantPIP: true},
	} {
		t.Run(name, func(t *testing.T) {
			rr := get(tc.query, tc.accept)
			if rr.Code != http.StatusOK {
				t.Fatalf("status = %d", rr.Code)
			}
			if got := rr.Header().Get("Content-Type"); got != "application/linkset+json" {
				t.Fatalf("content-type = %q", got)
			}
			if strings.Contains(rr.Body.String(), `"dte"`) {
				t.Fatalf("the linkset points to an events address that does not exist: %s", rr.Body.String())
			}
			if err := untptest.CheckLinkset(rr.Body.Bytes()); err != nil {
				t.Error(err)
			}
			var linkset untp.Linkset
			if err := json.Unmarshal(rr.Body.Bytes(), &linkset); err != nil {
				t.Fatalf("decode: %v", err)
			}
			got := linkset.Linkset[0]
			if got.Anchor != anchor || (got.DPP != nil) != tc.wantDPP || (got.PIP != nil) != tc.wantPIP {
				t.Fatalf("linkset = %#v", got)
			}
			if tc.wantDPP && got.DPP[0].Href != anchor+"?format=json" {
				t.Fatalf("passport href = %q", got.DPP[0].Href)
			}
		})
	}

	for _, linkType := range []string{"dte", "bogus"} {
		if rr := get("?linkType="+linkType, ""); rr.Code != http.StatusNotFound {
			t.Fatalf("linkType=%s status = %d, want %d", linkType, rr.Code, http.StatusNotFound)
		}
	}
}

func assertNothingRawIsPublished(t *testing.T, body string) {
	t.Helper()
	for _, raw := range []string{"snapshot", "rawonly", "fileId", "secret-id", "front.png", "abc123", "/api/org/files"} {
		if strings.Contains(body, raw) {
			t.Errorf("the public answer holds %q: %s", raw, body)
		}
	}
}

func TestPassportPageShowsItsFactsAndNothingRaw(t *testing.T) {
	server, _, rec := orgDPPTestServer(t)
	for _, tc := range []struct{ lang, heading, yes, no string }{
		{lang: "en", heading: "What this Passport says", yes: "Yes", no: "No"},
		{lang: "it", heading: "Cosa dice questo passaporto", yes: "Sì", no: "No"},
	} {
		t.Run(tc.lang, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, rec.DigitalLink, nil)
			req.Header.Set("Accept-Language", tc.lang)
			rr := httptest.NewRecorder()
			server.ServeHTTP(rr, req)
			body := html.UnescapeString(rr.Body.String())
			if rr.Code != http.StatusOK {
				t.Fatalf("status = %d body=%s", rr.Code, body)
			}
			// Each run of facts is its own list, so a group visibly ends where the next list starts.
			var got []string
			for _, match := range factMarkup.FindAllStringSubmatch(body, -1) {
				got = append(got, strings.Join(strings.Fields(strings.Join(match[1:], " ")), " "))
			}
			want := []string{
				"<dl", "Colour blue", "Quality check", "<dl", "Passed " + tc.yes, "Reworked " + tc.no,
				"<dl", "Net weight 12500000",
			}
			if !slices.Equal(got, want) {
				t.Errorf("facts = %q, want %q", got, want)
			}
			if !strings.Contains(body, tc.heading) {
				t.Errorf("no heading %q in %s", tc.heading, body)
			}
			assertNothingRawIsPublished(t, body)
		})
	}
}

func TestPassportWithoutFactsHasNoEmptySection(t *testing.T) {
	server, store, rec := orgDPPTestServer(t)
	rec.Serial, rec.SubjectID = "W-10", "W-10"
	rec.DigitalLink = untp.URL(rec.GTIN, rec.Lot, rec.Serial)
	rec.Facts = nil
	if err := store.Create(t.Context(), rec); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{"", "?format=json"} {
		rr := httptest.NewRecorder()
		server.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, rec.DigitalLink+query, nil))
		body := rr.Body.String()
		if rr.Code != http.StatusOK || strings.Contains(body, "What this Passport says") || strings.Contains(body, `"facts"`) {
			t.Errorf("GET %q status = %d body = %s", query, rr.Code, body)
		}
	}
}

var factMarkup = regexp.MustCompile(`(<dl)\b|<dt>([^<]*)</dt>\s*<dd>\s*<span class="dpp-fact-value">([^<]*)</span>\s*</dd>|<h3[^>]*>([^<]*)</h3>`)

// The requests go over the wire: only there is an address escaped, cleaned and matched
// as it is for a visitor.
func TestPassportOpensWhateverItsLotAndSerialHold(t *testing.T) {
	area, store, base := orgDPPTestServer(t)
	area.ensureOrgStores()
	upload, err := area.orgFiles.Save(t.Context(), org.Upload{Org: base.Org, Stream: base.Stream, UploadedAt: time.Now()}, strings.NewReader("content"), 100, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(area)
	defer server.Close()
	client := server.Client()
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	get := func(address string) (int, string) {
		resp, err := client.Get(server.URL + address)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(body)
	}

	for _, lot := range []string{"A/B", "50%", "A%2FB", ".", "..", "a b"} {
		t.Run(lot, func(t *testing.T) {
			rec := base
			rec.Lot, rec.Serial, rec.SubjectID = lot, lot, "subject "+lot
			rec.DigitalLink = untp.URL(rec.GTIN, lot, lot)
			rec.Files = []org.PassportFile{{SHA256: upload.SHA256, Public: true, FileID: upload.ID}}
			if err := store.Create(t.Context(), rec); err != nil {
				t.Fatal(err)
			}
			for _, suffix := range []string{"", "?format=json", "?linkType=linkset", "/chain"} {
				status, body := get(rec.DigitalLink + suffix)
				if status != http.StatusOK {
					t.Fatalf("GET %s%s = %d %q", rec.DigitalLink, suffix, status, body)
				}
				if suffix != "" && !strings.Contains(body, rec.DigitalLink) {
					t.Errorf("GET %s%s answers about another address: %s", rec.DigitalLink, suffix, body)
				}
			}
			if status, body := get(rec.Files[0].Address(rec.DigitalLink)); status != http.StatusOK || body != "content" {
				t.Errorf("its file = %d %q", status, body)
			}
		})
	}

	conn, err := net.Dial("tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprintf(conn, "GET /01/%s/10/%%zz/21/s HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n", base.GTIN)
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest && resp.StatusCode != http.StatusNotFound {
		t.Fatalf("broken escape: status = %d", resp.StatusCode)
	}
}

type failingDPPStore struct{ org.DPPStore }

func (failingDPPStore) GetByIdentity(context.Context, string, string, string) (org.DPPRecord, error) {
	return org.DPPRecord{}, errors.New("passport store down")
}

func TestPassportWhileTheStoreIsDown(t *testing.T) {
	server, store, rec := orgDPPTestServer(t)
	server.orgDPPs = failingDPPStore{store}
	logs := capturePublicLog(t)

	for _, address := range []string{rec.DigitalLink, rec.DigitalLink + "/chain"} {
		rr := httptest.NewRecorder()
		server.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, address, nil))
		if rr.Code != http.StatusInternalServerError || rr.Body.String() != "failed to load passport\n" {
			t.Errorf("%s: %d %q", address, rr.Code, rr.Body.String())
		}
	}
	if !strings.Contains(logs.String(), "passport store down") {
		t.Fatalf("the store error is not logged:\n%s", logs)
	}
}

func TestPrefersJSONResponse(t *testing.T) {
	tests := []struct {
		name   string
		path   string
		accept string
		want   bool
	}{
		{name: "format json query", path: "/dpp?format=json", want: true},
		{name: "format json case insensitive", path: "/dpp?format=JSON", want: true},
		{name: "accept json header", path: "/dpp", accept: "text/html, application/json", want: true},
		{name: "accept text only", path: "/dpp", accept: "text/html", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if tc.accept != "" {
				req.Header.Set("Accept", tc.accept)
			}
			if got := prefersJSON(req); got != tc.want {
				t.Fatalf("prefersJSON() = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestPassportOfAProductWithoutANameIsTitledAsAPassport(t *testing.T) {
	server, store, rec := orgDPPTestServer(t)
	rec.SubjectID, rec.Serial, rec.ProductName = "W-10", "W-10", ""
	rec.DigitalLink = untp.URL(rec.GTIN, rec.Lot, rec.Serial)
	if err := store.Create(t.Context(), rec); err != nil {
		t.Fatal(err)
	}
	rr := httptest.NewRecorder()
	server.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, rec.DigitalLink, nil))
	heading, _, found := strings.Cut(rr.Body.String(), "<br />")
	_, title, hasHeading := strings.Cut(heading, "<h1>")
	if !found || !hasHeading || strings.TrimSpace(title) != "Digital Product Passport" {
		t.Fatalf("status = %d, heading = %q", rr.Code, title)
	}
}
