package signing

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/go-jose/go-jose/v4"
)

// FromEnv reads
//
//	PASSPORT_SIGNING_KEY      private P-256 key, PKCS#8 DER in base64; empty: nothing is signed
//	PASSPORT_SIGNING_KEY_USE  test (also when empty) or live
//	PASSPORT_FORMER_KEYS      JSON list of old entries of verificationMethod in did.json
//
// Without PASSPORT_SIGNING_KEY it takes the key of MakeLocalKey, always as a test key: whoever
// asks for a live one gets an error. The server and the seed both come here, so that they sign
// with the same key.
//
// publicOrigin becomes the DID, so it must be set as soon as there is any key in the settings.
// An error names the setting and never what it holds.
func FromEnv(publicOrigin string) (*Keys, error) {
	key, use, former := env(keySetting), env("PASSPORT_SIGNING_KEY_USE"), env("PASSPORT_FORMER_KEYS")
	if !slices.Contains([]string{"", "test", "live"}, use) {
		return nil, errors.New("PASSPORT_SIGNING_KEY_USE must be test or live")
	}
	if key == "" && use == "live" {
		return nil, errors.New("PASSPORT_SIGNING_KEY must be set when PASSPORT_SIGNING_KEY_USE is live")
	}
	var formerKeys []verificationMethod
	if former != "" {
		var err error
		if formerKeys, err = parseFormer(former); err != nil {
			return nil, fmt.Errorf("PASSPORT_FORMER_KEYS %w", err)
		}
	}
	if key == "" {
		var err error
		if key, err = localKey(publicOrigin); err != nil {
			return nil, err
		}
	}
	if key == "" && len(formerKeys) == 0 {
		return new(Keys), nil
	}
	did, err := didOf(publicOrigin)
	if err != nil {
		return nil, fmt.Errorf("PUBLIC_BASE_URL %w", err)
	}
	keys := &Keys{issuer: did, public: map[string]jose.JSONWebKey{}}
	var all, published []verificationMethod
	if key != "" {
		private, ok := parsePrivateKey(key)
		if !ok {
			return nil, errors.New("PASSPORT_SIGNING_KEY must be a private P-256 key: PKCS#8 DER, in base64")
		}
		name, err := nameOf(&private.PublicKey, did, use != "live")
		if err != nil {
			return nil, err
		}
		if keys.signer, err = newSigner(private, name); err != nil {
			return nil, err
		}
		keys.name = name
		all = append(all, newMethod(name, &private.PublicKey))
	}
	for _, method := range append(all, formerKeys...) {
		if _, twice := keys.public[method.ID]; twice {
			continue
		}
		keys.public[method.ID] = method.PublicKeyJwk
		// The document of a former address is served there.
		if method.Controller == did {
			published = append(published, method)
		}
	}
	if len(published) > 0 {
		if keys.document, err = newDocument(did, published); err != nil {
			return nil, err
		}
	}
	return keys, nil
}

// env takes a blank value for none.
func env(name string) string { return strings.TrimSpace(os.Getenv(name)) }
