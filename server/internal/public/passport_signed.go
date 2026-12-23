package public

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/signing"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

// serveSigned does not check the signature: that is for the reader to do.
func serveSigned(w http.ResponseWriter, r *http.Request, rec org.DPPRecord) {
	if rec.Signed == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", untp.SignedMediaType)
	w.Header().Set("Access-Control-Allow-Origin", "*")
	_, _ = io.WriteString(w, rec.Signed)
}

// serveCredential has no proof to show, so a signature that fails must show here: the content
// would look as good as any other.
func (s Pages) serveCredential(w http.ResponseWriter, r *http.Request, rec org.DPPRecord) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if rec.Signed == "" {
		origin := s.site.Origin(r)
		// Unsigned, so the issuer is the address of the site: nobody could resolve a DID.
		writeJSON(w, org.BuildDPPCredential(origin, origin, rec))
		return
	}
	checked, err := s.checkSigned(rec)
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "The signature of this Passport could not be checked. Do not rely on this Passport.",
			err, "failed to check the signature of passport %s", rec.DigitalLink)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(checked.Payload)
}

// checkSigned also refuses a good signature that was taken from another Passport. It compares no
// origin, which may have changed since.
func (s Pages) checkSigned(rec org.DPPRecord) (signing.Checked, error) {
	checked, err := s.keys.Check(rec.Signed)
	if err != nil {
		return signing.Checked{}, err
	}
	var credential struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(checked.Payload, &credential); err != nil {
		return signing.Checked{}, fmt.Errorf("signed text: %w", err)
	}
	address, err := url.Parse(credential.ID)
	if err != nil {
		return signing.Checked{}, fmt.Errorf("signed text: %w", err)
	}
	// Not rec.DigitalLink: the record was found by these three.
	if address.EscapedPath() != untp.URL(rec.GTIN, rec.Lot, rec.Serial) {
		return signing.Checked{}, errors.New("the signed text is that of another Passport")
	}
	return checked, nil
}

func prefersSigned(r *http.Request) bool {
	if format := strings.TrimSpace(r.URL.Query().Get("format")); format != "" {
		return strings.EqualFold(format, "jwt")
	}
	return strings.Contains(strings.ToLower(r.Header.Get("Accept")), untp.SignedMediaType)
}
