// Package signing holds the keys that Attesta signs with, and the DID under which others find
// the public ones. It does not know what it signs (ADR-0030).
package signing

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/go-jose/go-jose/v4"
)

// testMark begins the name of a test key. The name is inside each signature, so the mark stays.
const testMark = "test-"

// Keys that are zero have no key: they sign nothing and every check fails.
type Keys struct {
	issuer   string
	name     string // of the key that signs
	signer   jose.Signer
	public   map[string]jose.JSONWebKey // by full name: DID, "#" and the name of the key
	document []byte
}

// Format keeps the private key out of whatever prints the keys, with any verb.
func (*Keys) Format(s fmt.State, _ rune) { _, _ = io.WriteString(s, "signing keys") }

func (k *Keys) CanSign() bool { return k.signer != nil }

// CanCheck is also true with former keys only.
func (k *Keys) CanCheck() bool { return len(k.public) > 0 }

// Issuer is a DID, or empty when there is no key at all.
func (k *Keys) Issuer() string { return k.issuer }

// Name is the full name of the key that signs, as it stands in each signature. It is no secret.
func (k *Keys) Name() string { return k.name }

// IsTest says that what the key signs proves nothing.
func (k *Keys) IsTest() bool { return isTest(k.name) }

func isTest(name string) bool {
	_, fragment, _ := strings.Cut(name, "#")
	return strings.HasPrefix(fragment, testMark)
}

// Sign puts the payload into a compact JWS, byte for byte. Each call gives another signature.
func (k *Keys) Sign(payload []byte) (string, error) {
	if !k.CanSign() {
		return "", errors.New("signing: no key to sign with")
	}
	signed, err := k.signer.Sign(payload)
	if err != nil {
		return "", fmt.Errorf("signing: %w", err)
	}
	return signed.CompactSerialize()
}

type Checked struct {
	Payload []byte
	Test    bool   // signed with a test key
	Issuer  string // the DID it was signed under; not that of Keys if the address has changed since
}

// Check accepts what one of the keys signed, former ones included. It takes no key and no
// algorithm from the text.
func (k *Keys) Check(jws string) (Checked, error) {
	if !exact(jws) {
		return Checked{}, errors.New("signing: not a compact JWS")
	}
	signed, err := jose.ParseSignedCompact(jws, []jose.SignatureAlgorithm{jose.ES256})
	if err != nil {
		return Checked{}, fmt.Errorf("signing: %w", err)
	}
	name := signed.Signatures[0].Protected.KeyID
	key, known := k.public[name]
	if !known {
		return Checked{}, fmt.Errorf("signing: unknown key %q", name)
	}
	payload, err := signed.Verify(key)
	if err != nil {
		return Checked{}, fmt.Errorf("signing: key %q: %w", name, err)
	}
	did, _, _ := strings.Cut(name, "#")
	return Checked{Payload: payload, Test: isTest(name), Issuer: did}, nil
}

// Payload is Check for those who do not mind which key it was.
func (k *Keys) Payload(jws string) ([]byte, error) {
	checked, err := k.Check(jws)
	return checked.Payload, err
}

// exact refuses line breaks and spare bits, which Go skips when it decodes base64. The
// signature covers the text as written, so other programs would refuse what passes here.
func exact(jws string) bool {
	for part := range strings.SplitSeq(jws, ".") {
		raw, err := base64.RawURLEncoding.DecodeString(part)
		if err != nil || base64.RawURLEncoding.EncodeToString(raw) != part {
			return false
		}
	}
	return true
}

func newSigner(key *ecdsa.PrivateKey, name string) (jose.Signer, error) {
	return jose.NewSigner(
		jose.SigningKey{Algorithm: jose.ES256, Key: jose.JSONWebKey{Key: key, KeyID: name}},
		new(jose.SignerOptions).WithType("vc+jwt"),
	)
}

func parsePrivateKey(setting string) (*ecdsa.PrivateKey, bool) {
	der, err := base64.StdEncoding.DecodeString(setting)
	if err != nil {
		return nil, false
	}
	parsed, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		return nil, false
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	return key, ok && key.Curve == elliptic.P256()
}

// nameOf is the full name of a key: whose it is, whether it is for tests, and its RFC 7638
// thumbprint.
func nameOf(key *ecdsa.PublicKey, did string, test bool) (string, error) {
	sum, err := (&jose.JSONWebKey{Key: key}).Thumbprint(crypto.SHA256)
	if err != nil {
		return "", err
	}
	mark := ""
	if test {
		mark = testMark
	}
	return did + "#" + mark + base64.RawURLEncoding.EncodeToString(sum), nil
}
