package public

import (
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/access/accesstest"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/signing"
	"github.com/CLOSERPROJECT/attesta/server/internal/signing/signingtest"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

func liveKeys(t *testing.T, origin, former string) *signing.Keys {
	t.Helper()
	t.Setenv("PASSPORT_SIGNING_KEY", signingtest.Key(t))
	t.Setenv("PASSPORT_SIGNING_KEY_USE", "live")
	t.Setenv("PASSPORT_FORMER_KEYS", former)
	keys, err := signing.FromEnv(origin)
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

// published is what an operator copies into PASSPORT_FORMER_KEYS.
func published(t *testing.T, keys *signing.Keys) string {
	t.Helper()
	raw, _ := keys.DIDDocument()
	var document struct{ VerificationMethod json.RawMessage }
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	return string(document.VerificationMethod)
}

func passportPage(t *testing.T, server *testArea, link, locale, session string) (status int, body string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, link, nil)
	req.Header.Set("Accept-Language", locale)
	if session != "" {
		req.AddCookie(&http.Cookie{Name: "attesta_session", Value: session})
	}
	rr := httptest.NewRecorder()
	server.ServeHTTP(rr, req)
	return rr.Code, html.UnescapeString(rr.Body.String())
}

var (
	headingRE   = regexp.MustCompile(`<h[1-6]`)
	proofNameRE = regexp.MustCompile(`(?s)aria-labelledby="dpp-proof-title">\s*<p class="dpp-proof-title" id="dpp-proof-title">([^<]+)</p>`)
)

func TestPassportPageSaysWhetherTheSignatureHolds(t *testing.T) {
	const (
		live, test, none, failed = "live", "test", "none", "failed"
		howTo                    = "/docs/check-a-passport.md"
	)
	words := map[string]map[string]string{
		"en": {
			live:    "Signed by Attesta. Anyone can check it.",
			"moved": "Attesta had another web address when it signed.",
			test:    "Signed with a test key. It proves nothing yet.",
			none:    "Not signed. Attesta offers no proof that it was not changed.",
			failed:  "The signature could not be checked. Do not rely on this Passport.",
		},
		"it": {
			live:    "Firmato da Attesta. Chiunque può verificarlo.",
			"moved": "Quando ha firmato, Attesta aveva un altro indirizzo web.",
			test:    "Firmato con una chiave di prova. Non prova ancora nulla.",
			none:    "Non firmato. Attesta non può provare che non sia stato modificato.",
			failed:  "Non è stato possibile verificare la firma. Non fare affidamento su questo Passaporto.",
		},
	}
	testKeys := signingtest.Keys(t, signedOrigin)
	current := liveKeys(t, signedOrigin, "")
	before := liveKeys(t, "https://old.example", "")
	afterTheMove := liveKeys(t, signedOrigin, published(t, before))
	afterAChangeOfKey := liveKeys(t, signedOrigin, published(t, current))

	for name, tc := range map[string]struct {
		signedBy, server *signing.Keys
		want             string
	}{
		"live key":                    {current, current, live},
		"former key, same address":    {current, afterAChangeOfKey, live},
		"former key, another address": {before, afterTheMove, "moved"},
		"test key":                    {testKeys, testKeys, test},
		"no signature":                {nil, current, none},
		"no signature and no key":     {nil, new(signing.Keys), none},
		"unknown key":                 {before, current, failed},
		"signature but no key":        {current, new(signing.Keys), failed},
	} {
		t.Run(name, func(t *testing.T) {
			capturePublicLog(t)
			rec := orgDPPTestRecord()
			if tc.signedBy != nil {
				rec.Signed, _ = signedText(t, tc.signedBy, rec)
			}
			server := passportServer(t, tc.server, rec)
			inEachLanguage(t, func(t *testing.T, locale string) {
				_, body := passportPage(t, server, rec.DigitalLink, locale, "")
				for state, text := range words[locale] {
					if got := strings.Contains(body, text); got != (state == tc.want) {
						t.Errorf("says %q: %t", text, got)
					}
				}
				if heading := headingRE.FindString(body); heading != "<h1" {
					t.Errorf("the first heading is %q", heading)
				}
				if named := proofNameRE.FindStringSubmatch(body); named == nil || strings.TrimSpace(named[1]) == "" {
					t.Error("the box of the signature has no name")
				}
				if got := strings.Contains(body, howTo); got != (tc.want != none) {
					t.Errorf("links the guide: %t", got)
				}
				if got := strings.Contains(body, "?format=jwt"); got != (tc.signedBy != nil && tc.want != failed) {
					t.Errorf("links the signed text: %t", got)
				}
			})
		})
	}
}

// Whoever can write to the database can change every field but the signed text.
func TestSignedPassportPageShowsNothingOfAChangedRecord(t *testing.T) {
	keys := signingtest.Keys(t, signedOrigin)
	input := chainTestRecord("lab-a", "register", "entry", "E")
	rec := chainTestRecord("lab-b", "output", "batch", "M", input)
	rec.ProductName, rec.Description = "Signed name", "Signed description"
	rec.Facts = []org.PassportFact{{Label: "Purity", Value: "signed 99"}}
	kept, opened := strings.Repeat("ab", 32), strings.Repeat("cd", 32)
	rec.Files = []org.PassportFile{
		{Label: "Signed kept file", Type: "application/pdf", Size: 1, SHA256: kept},
		{Label: "Signed public file", Type: "application/pdf", Size: 1, SHA256: opened, Public: true},
	}
	rec.UNTP = &org.DPPUNTPConfig{
		Category: &org.DPPCategoryConfig{Code: "123", Name: "Widgets", Scheme: org.DPPNamedURIConfig{ID: "https://example.org/classes", Name: "Example classes"}},
		Facility: &org.DPPNamedURIConfig{ID: "https://example.org/plants/1", Name: "Signed plant"},
		Country:  "IT",
	}
	rec.Signed, _ = signedText(t, keys, rec)

	changed := rec
	changed.Org, changed.ProductName, changed.Description = "forged-org", "Forged name", "Forged description"
	changed.IssuedAt, changed.DigitalLink = "2001-01-01T00:00:00Z", "/01/00000000000000/10/forged/21/forged"
	changed.Facts = []org.PassportFact{{Label: "Purity", Value: "forged 100"}}
	changed.Files = []org.PassportFile{
		{Label: "Forged file", Type: "application/pdf", Size: 1, SHA256: strings.Repeat("ef", 32), Public: true},
		{Label: "Signed kept file", Type: "application/pdf", Size: 1, SHA256: kept, Public: true},
	}
	changed.UNTP = &org.DPPUNTPConfig{Facility: &org.DPPNamedURIConfig{ID: "https://example.org/x", Name: "Forged plant"}, Country: "FR"}
	changed.Inputs = nil

	server := passportServer(t, keys, input, changed)
	link := untp.URL(rec.GTIN, rec.Lot, rec.Serial)
	for locale, own := range map[string][]string{
		"en": {"Italy (IT)", "Place of production"},
		"it": {"Italia (IT)", "Luogo di produzione"},
	} {
		status, body := passportPage(t, server, link, locale, "")
		if status != http.StatusOK {
			t.Fatalf("status %d: %s", status, body)
		}
		for _, want := range append(own,
			"Signed name", "Signed description", "lab-b", "2026-12-19", "signed 99", "Signed kept file", "Signed plant",
			"Widgets (Example classes, 123)", `href="`+link+"/file/"+opened+`"`, `href="`+input.DigitalLink+`"`, "entry E") {
			if !strings.Contains(body, want) {
				t.Errorf("%s: the page lacks %q", locale, want)
			}
		}
		for _, forged := range []string{"orged", "2001", "FR)", "/file/" + kept} {
			if strings.Contains(body, forged) {
				t.Errorf("%s: the page shows %q under a signature:\n%s", locale, forged, body)
			}
		}
	}
}

func TestPassportPageShowsNothingWhenTheSignatureFails(t *testing.T) {
	keys := signingtest.Keys(t, signedOrigin)
	server, recs := chainTestServer(t)
	server.keys = keys
	rec := recs["R1"]
	rec.Facts = []org.PassportFact{{Label: "Purity", Value: "99"}}
	rec.Lot, rec.Serial, rec.SubjectID = "R9", "R9", "R9"
	rec.DigitalLink = untp.URL(rec.GTIN, "R9", "R9")
	good, _ := signedText(t, keys, rec)
	ofAnother, _ := signedText(t, keys, recs["E"])
	noProduct, err := keys.Sign([]byte(`{"id":"` + signedOrigin + rec.DigitalLink + `","credentialSubject":"none"}`))
	if err != nil {
		t.Fatal(err)
	}
	header, rest, _ := strings.Cut(good, ".")
	for name, text := range map[string]string{
		"one letter changed":     header + ".A" + rest[1:],
		"signature of another":   ofAnother,
		"signed, but no product": noProduct,
	} {
		t.Run(name, func(t *testing.T) {
			logs := capturePublicLog(t)
			rec.Signed = text
			server.orgDPPs = org.NewMemoryDPPStore()
			for _, stored := range []org.DPPRecord{recs["E"], rec} {
				if err := server.orgDPPs.Create(t.Context(), stored); err != nil {
					t.Fatal(err)
				}
			}
			// The Platform Admin sees most.
			for _, session := range []string{"", accesstest.PlatformAdminSession()} {
				status, body := passportPage(t, server, rec.DigitalLink, "en", session)
				if status != http.StatusInternalServerError {
					t.Errorf("status %d", status)
				}
				_, content, _ := strings.Cut(body, `<div class="stack dpp-page`)
				content, _, _ = strings.Cut(content, "<footer")
				if warning, heading := strings.Index(content, "could not be checked"), strings.Index(content, "<h1"); warning < 0 || heading < warning {
					t.Errorf("the warning is not first:\n%s", content)
				}
				for _, bad := range []string{"Signed", rec.ProductName, "Purity", rec.Org, "2026-12-19", recs["E"].DigitalLink, `id="dpp-used-in"`, "js-share-link", "format=json"} {
					if strings.Contains(content, bad) {
						t.Errorf("the page still shows %q:\n%s", bad, content)
					}
				}
			}
			if !strings.Contains(logs.String(), rec.DigitalLink) {
				t.Errorf("not logged: %s", logs)
			}
		})
	}
}

var pageSection = regexp.MustCompile(`(?s)<(section|div)[^>]* id="(dpp-[a-z-]+)"[^>]*>(.*?)</(?:section|ul)>`)

func TestSignedPageTellsWhatTheSignatureDoesNotCover(t *testing.T) {
	keys := signingtest.Keys(t, signedOrigin)
	notCovered := map[string]string{
		"en": "The signature does not cover it.",
		"it": "La firma non li copre.",
	}
	for _, signed := range []bool{true, false} {
		server, recs := chainTestServer(t)
		server.keys = keys
		rec := recs["R1"]
		rec.SubjectID, rec.Lot = "R9", "R9"
		rec.DigitalLink = untp.URL(rec.GTIN, rec.Lot, rec.Serial)
		if signed {
			rec.Signed, _ = signedText(t, keys, rec)
		}
		if err := server.orgDPPs.Create(t.Context(), rec); err != nil {
			t.Fatal(err)
		}
		for _, locale := range page.Languages {
			_, body := passportPage(t, server, rec.DigitalLink, locale, accesstest.PlatformAdminSession())
			sections := map[string]string{}
			for _, match := range pageSection.FindAllStringSubmatch(body, -1) {
				sections[match[2]] = match[3]
			}
			for section, want := range map[string]bool{"dpp-inputs": false, "dpp-chain": signed, "dpp-used-in": signed} {
				if got := strings.Contains(sections[section], notCovered[locale]); got != want {
					t.Errorf("signed %t, %s, %s says that it is not covered: %t\n%s", signed, locale, section, got, sections[section])
				}
			}
			// Who made the input is not in the signed text.
			if got := strings.Contains(sections["dpp-inputs"], "lab-a"); got == signed || !strings.Contains(sections["dpp-inputs"], recs["E"].DigitalLink) {
				t.Errorf("signed %t, %s: inputs are\n%s", signed, locale, sections["dpp-inputs"])
			}
		}
	}
}
