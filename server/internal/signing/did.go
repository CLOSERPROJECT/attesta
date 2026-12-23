package signing

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"net/url"
	"regexp"
	"strings"

	"github.com/go-jose/go-jose/v4"
)

const didWeb = "did:web:"

// didDocument is for /.well-known/did.json: there did:web looks for it.
type didDocument struct {
	Context            []string             `json:"@context"`
	ID                 string               `json:"id"`
	VerificationMethod []verificationMethod `json:"verificationMethod"`
	AssertionMethod    []string             `json:"assertionMethod"`
}

type verificationMethod struct {
	ID           string          `json:"id"`
	Type         string          `json:"type"`
	Controller   string          `json:"controller"`
	PublicKeyJwk jose.JSONWebKey `json:"publicKeyJwk"`
}

const jsonWebKey = "JsonWebKey"

func newMethod(name string, key *ecdsa.PublicKey) verificationMethod {
	did, _, _ := strings.Cut(name, "#")
	return verificationMethod{
		ID: name, Type: jsonWebKey, Controller: did,
		PublicKeyJwk: jose.JSONWebKey{Key: key, Algorithm: string(jose.ES256)},
	}
}

func newDocument(did string, methods []verificationMethod) ([]byte, error) {
	doc := didDocument{
		Context: []string{"https://www.w3.org/ns/did/v1", "https://w3id.org/security/jwk/v1"},
		ID:      did, VerificationMethod: methods,
	}
	for _, method := range methods {
		doc.AssertionMethod = append(doc.AssertionMethod, method.ID)
	}
	return json.Marshal(doc)
}

// DIDDocument is false when no key belongs to the current address.
func (k *Keys) DIDDocument() ([]byte, bool) { return k.document, k.document != nil }

var hostName = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)

// didOf never repeats the origin in an error: something secret may stand there by mistake.
func didOf(origin string) (string, error) {
	if origin == "" {
		return "", errors.New("must be set when there are signing keys")
	}
	u, err := url.Parse(origin)
	if err != nil || !strings.EqualFold(origin, u.Scheme+"://"+u.Host) {
		return "", errors.New("must be only https:// and a host when there are signing keys")
	}
	host := strings.ToLower(u.Hostname())
	if _, err := netip.ParseAddr(host); err == nil || !hostName.MatchString(host) {
		return "", errors.New("must have a host name of ASCII letters, and no IP address, when there are signing keys")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && host == "localhost") {
		return "", errors.New("must be https when there are signing keys, unless it is localhost")
	}
	if port := u.Port(); port != "" {
		host += "%3A" + port
	}
	return didWeb + host, nil
}

// parseFormer takes entries of verificationMethod, as this package publishes them.
func parseFormer(setting string) ([]verificationMethod, error) {
	decoder := json.NewDecoder(strings.NewReader(setting))
	decoder.DisallowUnknownFields()
	var entries []verificationMethod
	// The error of the decoder can quote the setting.
	if decoder.Decode(&entries) != nil || decoder.Decode(new(any)) != io.EOF {
		return nil, errors.New("must be a JSON list of entries of verificationMethod in did.json, with nothing added")
	}
	methods := make([]verificationMethod, len(entries))
	for i, entry := range entries {
		key, ok := entry.PublicKeyJwk.Key.(*ecdsa.PublicKey)
		if !ok || key.Curve != elliptic.P256() {
			return nil, fmt.Errorf("must hold public P-256 keys only, and entry %d is something else", i+1)
		}
		live, err := nameOf(key, entry.Controller, false)
		if err != nil {
			return nil, err
		}
		test, err := nameOf(key, entry.Controller, true)
		if err != nil {
			return nil, err
		}
		if entry.Type != jsonWebKey || !strings.HasPrefix(entry.Controller, didWeb) || entry.ID != live && entry.ID != test {
			return nil, fmt.Errorf("must hold entries as did.json shows them, and in entry %d the id, type or controller does not fit the key", i+1)
		}
		methods[i] = newMethod(entry.ID, key)
	}
	return methods, nil
}
