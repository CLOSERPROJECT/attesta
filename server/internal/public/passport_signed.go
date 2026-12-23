package public

import (
	"io"
	"net/http"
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
	checked, _, err := s.checkSigned(rec)
	if err != nil {
		failSignature(w, r, err, rec)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(checked.Payload)
}

func failSignature(w http.ResponseWriter, r *http.Request, err error, rec org.DPPRecord) {
	page.Fail(w, r, http.StatusInternalServerError, "The signature of this Passport could not be checked. Do not rely on this Passport.",
		err, "failed to check the signature of passport %s", rec.DigitalLink)
}

// proof is what the page can say about the signature of a Passport.
type proof string

const (
	proofLive proof = "live"
	// proofMoved is a live signature under a former address of Attesta. Outsiders can check it only
	// while that address answers, so the page does not promise it.
	proofMoved  proof = "moved"
	proofTest   proof = "test"
	proofNone   proof = "none"
	proofFailed proof = "failed"
)

// said is what the page may show of rec. With a signature that is the signed text and nothing of
// rec, which may have been changed since. When the check fails there is nothing to show.
func (s Pages) said(rec org.DPPRecord) (org.DPPRecord, proof, error) {
	if rec.Signed == "" {
		return rec, proofNone, nil
	}
	checked, said, err := s.checkSigned(rec)
	switch {
	case err != nil:
		return org.DPPRecord{}, proofFailed, err
	case checked.Test:
		return said, proofTest, nil
	case checked.Issuer != s.keys.Issuer():
		return said, proofMoved, nil
	}
	return said, proofLive, nil
}

// checkSigned gives what the signed text says, for the address that was opened.
func (s Pages) checkSigned(rec org.DPPRecord) (signing.Checked, org.DPPRecord, error) {
	checked, err := s.keys.Check(rec.Signed)
	if err != nil {
		return signing.Checked{}, org.DPPRecord{}, err
	}
	said, err := org.ReadSignedPassport(checked.Payload, rec)
	return checked, said, err
}

// prefersSigned leaves an unsigned Passport to the other formats, if the request takes one.
func prefersSigned(r *http.Request, rec org.DPPRecord) bool {
	if format := strings.TrimSpace(r.URL.Query().Get("format")); format != "" {
		return strings.EqualFold(format, "jwt")
	}
	accept := strings.ToLower(r.Header.Get("Accept"))
	return strings.Contains(accept, untp.SignedMediaType) && (rec.Signed != "" || acceptsOnlySigned(accept))
}

func acceptsOnlySigned(accept string) bool {
	for accepted := range strings.SplitSeq(accept, ",") {
		mediaType, _, _ := strings.Cut(accepted, ";")
		if mediaType = strings.TrimSpace(mediaType); mediaType != "" && mediaType != untp.SignedMediaType {
			return false
		}
	}
	return true
}
