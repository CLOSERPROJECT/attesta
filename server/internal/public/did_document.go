package public

import "net/http"

// DIDDocument holds the public keys of Attesta. did:web fixes its address (ADR-0030).
func (s Pages) DIDDocument(w http.ResponseWriter, r *http.Request) {
	document, ok := s.keys.DIDDocument()
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	_, _ = w.Write(document)
}
