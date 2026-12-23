package public

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/signing"
	"github.com/CLOSERPROJECT/attesta/server/internal/signing/signingtest"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp/untptest"
)

const signedOrigin = "https://attesta.example"

// signedText is what a Commit stores for rec.
func signedText(t *testing.T, keys *signing.Keys, rec org.DPPRecord) (text, payload string) {
	t.Helper()
	raw, err := json.Marshal(org.BuildDPPCredential(signedOrigin, keys.Issuer(), rec))
	if err != nil {
		t.Fatal(err)
	}
	if text, err = keys.Sign(raw); err != nil {
		t.Fatal(err)
	}
	return text, string(raw)
}

func passportServer(t *testing.T, keys *signing.Keys, recs ...org.DPPRecord) *testArea {
	t.Helper()
	server := &testArea{store: taxonomy.NewMemoryStore(), site: pagetest.Site(t), orgDPPs: org.NewMemoryDPPStore(), keys: keys}
	for _, rec := range recs {
		if err := server.orgDPPs.Create(t.Context(), rec); err != nil {
			t.Fatal(err)
		}
	}
	return server
}

func getPassport(server *testArea, address, accept string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, address, nil)
	req.Header.Set("Accept", accept)
	rr := httptest.NewRecorder()
	server.ServeHTTP(rr, req)
	return rr
}

func TestSignedPassportIsServedAsItIsStored(t *testing.T) {
	keys := signingtest.Keys(t, signedOrigin)
	rec := orgDPPTestRecord()
	text, payload := signedText(t, keys, rec)
	rec.Signed = text
	// Nothing is built again: the record may say something else by now.
	rec.ProductName, rec.Facts, rec.ConfigVersion = "Changed", nil, "v2"
	server := passportServer(t, keys, rec)

	for name, ask := range map[string]struct{ host, query, accept, want, mediaType string }{
		"signed":                     {signedOrigin, "?format=jwt", "", text, "application/vc+jwt"},
		"signed, another host":       {"http://other.example", "?format=JWT", "", text, "application/vc+jwt"},
		"signed, by Accept":          {signedOrigin, "", "text/html, application/vc+jwt", text, "application/vc+jwt"},
		"signed, whatever is wanted": {signedOrigin, "?format=jwt", "application/linkset+json, application/json", text, "application/vc+jwt"},
		"to read":                    {signedOrigin, "?format=json", "application/vc+jwt", payload, "application/json"},
		"to read, another host":      {"http://other.example", "", "application/json", payload, "application/json"},
	} {
		t.Run(name, func(t *testing.T) {
			rr := getPassport(server, ask.host+rec.DigitalLink+ask.query, ask.accept)
			if rr.Code != http.StatusOK || rr.Body.String() != ask.want {
				t.Errorf("%d %s\nwant %s", rr.Code, rr.Body, ask.want)
			}
			if got := rr.Header().Get("Content-Type"); got != ask.mediaType {
				t.Errorf("content type %q, want %q", got, ask.mediaType)
			}
		})
	}
}

func TestLinksetOfASignedPassportLeadsToTheSignedText(t *testing.T) {
	keys := signingtest.Keys(t, signedOrigin)
	rec := orgDPPTestRecord()
	rec.Signed, _ = signedText(t, keys, rec)
	server := passportServer(t, keys, rec)
	for name, rr := range map[string]*httptest.ResponseRecorder{
		"by query":  getPassport(server, signedOrigin+rec.DigitalLink+"?linkType=dpp", ""),
		"by Accept": getPassport(server, signedOrigin+rec.DigitalLink, "application/linkset+json"),
	} {
		if err := untptest.CheckLinkset(rr.Body.Bytes()); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		var linkset untp.Linkset
		if err := json.Unmarshal(rr.Body.Bytes(), &linkset); err != nil {
			t.Fatal(err)
		}
		if got := linkset.Linkset[0].DPP[0]; !strings.HasSuffix(got.Href, rec.DigitalLink+"?format=jwt") || got.Type != "application/vc+jwt" {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestUnsignedPassportHasNoSignedText(t *testing.T) {
	rec := orgDPPTestRecord()
	server := passportServer(t, signingtest.Keys(t, signedOrigin), rec)
	for name, rr := range map[string]*httptest.ResponseRecorder{
		"by query":                getPassport(server, rec.DigitalLink+"?format=jwt", ""),
		"by query, JSON accepted": getPassport(server, rec.DigitalLink+"?format=jwt", "application/json"),
		"by Accept":               getPassport(server, rec.DigitalLink, "application/vc+jwt"),
		"by Accept with a weight": getPassport(server, rec.DigitalLink, " Application/VC+JWT;q=0.9 ,"),
	} {
		if rr.Code != http.StatusNotFound {
			t.Errorf("%s: %d %s", name, rr.Code, rr.Body)
		}
	}
}

func TestUnsignedPassportAnswersWithTheNextFormatThatIsAccepted(t *testing.T) {
	rec := orgDPPTestRecord()
	server := passportServer(t, signingtest.Keys(t, signedOrigin), rec)
	for accept, begins := range map[string]string{
		"application/vc+jwt, application/json":         `{ "@context"`,
		"application/json;q=0.5, application/vc+jwt":   `{ "@context"`,
		"application/vc+jwt, application/linkset+json": `{ "linkset"`,
		"application/vc+jwt, text/html":                "<!DOCTYPE html>",
		"application/vc+jwt, */*;q=0.1":                "<!DOCTYPE html>",
	} {
		rr := getPassport(server, rec.DigitalLink, accept)
		if body := strings.Join(strings.Fields(rr.Body.String()), " "); rr.Code != http.StatusOK || !strings.HasPrefix(body, begins) {
			t.Errorf("%s: %d %.80s, want %s", accept, rr.Code, body, begins)
		}
	}
}

// The JSON and the chain have no proof in them, so they must not come from a Passport whose
// signature fails, nor from the record as if there had never been a signature.
func TestReadableAnswersOfAPassportWhoseSignatureFails(t *testing.T) {
	keys := signingtest.Keys(t, signedOrigin)
	rec, other := orgDPPTestRecord(), orgDPPTestRecord()
	other.SubjectID, other.Lot = "W-10", "LOT-10"
	other.DigitalLink = untp.URL(other.GTIN, other.Lot, other.Serial)
	good, _ := signedText(t, keys, rec)
	ofAnother, _ := signedText(t, keys, other)
	unknownKey, _ := signedText(t, signingtest.Keys(t, signedOrigin), rec)
	noJSON, err := keys.Sign([]byte("text"))
	if err != nil {
		t.Fatal(err)
	}
	badID, err := keys.Sign([]byte(`{"id":"https://%zz"}`))
	if err != nil {
		t.Fatal(err)
	}
	header, rest, _ := strings.Cut(good, ".")
	for name, text := range map[string]string{
		"one letter changed":         header + "." + "A" + rest[1:],
		"signed by an unknown key":   unknownKey,
		"signature of another":       ofAnother,
		"no signature at all":        "signed",
		"signed text that is not":    noJSON,
		"signed text with a bad id":  badID,
		"signed text with a newline": good + "\n",
	} {
		t.Run(name, func(t *testing.T) {
			logs := capturePublicLog(t)
			changed := rec
			changed.Signed = text
			server := passportServer(t, keys, changed)
			rr := getPassport(server, rec.DigitalLink+"?format=json", "")
			if rr.Code != http.StatusInternalServerError || !strings.Contains(rr.Body.String(), "could not be checked") {
				t.Errorf("%d %s", rr.Code, rr.Body)
			}
			if strings.Contains(rr.Body.String(), rec.ProductName) || strings.Contains(rr.Header().Get("Content-Type"), "json") {
				t.Errorf("passed off as a Passport: %v %s", rr.Header(), rr.Body)
			}
			if !strings.Contains(logs.String(), rec.DigitalLink) {
				t.Errorf("not logged: %s", logs)
			}
			rr = getPassport(server, rec.DigitalLink+"/chain", "")
			if rr.Code != http.StatusInternalServerError || !strings.Contains(rr.Body.String(), "could not be checked") || strings.Contains(rr.Body.String(), rec.ProductName) {
				t.Errorf("/chain: %d %s", rr.Code, rr.Body)
			}
			// Whoever checks it finds out, so it is not held back.
			if rr := getPassport(server, rec.DigitalLink+"?format=jwt", ""); rr.Body.String() != text {
				t.Errorf("signed text = %q, want %q", rr.Body, text)
			}
		})
	}
}

func TestSignedPassportReadsWhateverItsLotAndSerialHold(t *testing.T) {
	keys := signingtest.Keys(t, signedOrigin)
	for _, lot := range []string{"A/B", "50%", "a b", "è,;:@&=+$", "?#", "%2F", "(1)'!*"} {
		rec := orgDPPTestRecord()
		rec.Lot, rec.Serial = lot, lot
		rec.DigitalLink = untp.URL(rec.GTIN, lot, lot)
		text, payload := signedText(t, keys, rec)
		rec.Signed = text
		if rr := getPassport(passportServer(t, keys, rec), rec.DigitalLink+"?format=json", ""); rr.Code != http.StatusOK || rr.Body.String() != payload {
			t.Errorf("lot %q: %d %s", lot, rr.Code, rr.Body)
		}
	}
}

// A checker that runs in a browser reads what is the same for everybody, and nothing else.
func TestOtherSitesReadOnlyWhatIsTheSameForEverybody(t *testing.T) {
	keys := signingtest.Keys(t, signedOrigin)
	signed, unsigned := orgDPPTestRecord(), orgDPPTestRecord()
	signed.Signed, _ = signedText(t, keys, signed)
	unsigned.SubjectID, unsigned.Lot = "W-10", "LOT-10"
	unsigned.DigitalLink = untp.URL(unsigned.GTIN, unsigned.Lot, unsigned.Serial)
	server := passportServer(t, keys, signed, unsigned)
	for address, want := range map[string]string{
		signed.DigitalLink + "?format=jwt":       "*",
		signed.DigitalLink + "?format=json":      "*",
		signed.DigitalLink + "?linkType=linkset": "*",
		unsigned.DigitalLink + "?format=json":    "*",
		signed.DigitalLink:                       "",
		signed.DigitalLink + "/chain":            "",
	} {
		rr := getPassport(server, address, "")
		if got := rr.Header().Get("Access-Control-Allow-Origin"); rr.Code != http.StatusOK || got != want {
			t.Errorf("GET %s = %d, allowed origin %q, want %q", address, rr.Code, got, want)
		}
	}
}

// What a downstream Passport says about a signed input holds at the address it names.
func TestDigestOfASignedInputIsOverWhatItsAddressAnswers(t *testing.T) {
	keys := signingtest.Keys(t, signedOrigin)
	rec := orgDPPTestRecord()
	rec.Signed, _ = signedText(t, keys, rec)
	server := passportServer(t, keys, rec)
	sum := sha256.Sum256([]byte(rec.Signed))
	want := untp.SHA256Multibase(hex.EncodeToString(sum[:]))
	down := orgDPPTestRecord()
	down.Inputs = []org.PassportInput{{DigitalLink: rec.DigitalLink, SignedDigest: want}}
	link := org.BuildDPPCredential(signedOrigin, keys.Issuer(), down).CredentialSubject.(untp.Product).RelatedDocument[0]

	rr := getPassport(server, link.LinkURL, "")
	answered := sha256.Sum256(rr.Body.Bytes())
	if got := untp.SHA256Multibase(hex.EncodeToString(answered[:])); got != link.DigestMultibase || rr.Header().Get("Content-Type") != link.MediaType {
		t.Errorf("%s answers digest %s as %q, the link says %+v", link.LinkURL, got, rr.Header().Get("Content-Type"), link)
	}
}
