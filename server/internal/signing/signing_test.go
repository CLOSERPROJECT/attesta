package signing_test

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/signing"
)

const origin = "https://attesta.example"

var b64 = base64.RawURLEncoding

// settings are the values of PASSPORT_SIGNING_KEY, _USE and PASSPORT_FORMER_KEYS.
type settings struct{ key, use, former string }

func from(t *testing.T, origin string, set settings) (*signing.Keys, error) {
	t.Helper()
	t.Setenv("ATTESTA_ROOT_DIR", "")
	t.Setenv("PASSPORT_SIGNING_KEY", set.key)
	t.Setenv("PASSPORT_SIGNING_KEY_USE", set.use)
	t.Setenv("PASSPORT_FORMER_KEYS", set.former)
	return signing.FromEnv(origin)
}

func mustFrom(t *testing.T, origin string, set settings) *signing.Keys {
	t.Helper()
	keys, err := from(t, origin, set)
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func asSetting(t *testing.T, key any) string {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(der)
}

func sign(t *testing.T, keys *signing.Keys, payload string) string {
	t.Helper()
	jws, err := keys.Sign([]byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	return jws
}

func thumbprint(key *ecdsa.PrivateKey) string {
	x, y := coordinates(key)
	sum := sha256.Sum256(fmt.Appendf(nil, `{"crv":"P-256","kty":"EC","x":"%s","y":"%s"}`, x, y))
	return b64.EncodeToString(sum[:])
}

func coordinates(key *ecdsa.PrivateKey) (x, y string) {
	return b64.EncodeToString(key.X.FillBytes(make([]byte, 32))), b64.EncodeToString(key.Y.FillBytes(make([]byte, 32)))
}

type document struct {
	Context            []string         `json:"@context"`
	ID                 string           `json:"id"`
	VerificationMethod []map[string]any `json:"verificationMethod"`
	AssertionMethod    []string         `json:"assertionMethod"`
}

func published(t *testing.T, keys *signing.Keys) document {
	t.Helper()
	raw, ok := keys.DIDDocument()
	if !ok {
		t.Fatal("no DID document")
	}
	var doc document
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

// asFormer is what a person copies out of did.json.
func asFormer(t *testing.T, keys ...*signing.Keys) string {
	t.Helper()
	var entries []map[string]any
	for _, k := range keys {
		entries = append(entries, published(t, k).VerificationMethod[0])
	}
	return asJSON(t, entries)
}

func asJSON(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// The signature is checked without the library that made it.
func TestAnotherProgramCanCheckWhatIsSigned(t *testing.T) {
	key := newKey(t)
	keys := mustFrom(t, origin, settings{key: asSetting(t, key)})
	const payload = `{"id": "one",  "b":1, "a":2}`
	jws := sign(t, keys, payload)

	parts := strings.Split(jws, ".")
	if len(parts) != 3 {
		t.Fatalf("%d parts", len(parts))
	}
	header, _ := b64.DecodeString(parts[0])
	if want := `{"alg":"ES256","kid":"did:web:attesta.example#test-` + thumbprint(key) + `","typ":"vc+jwt"}`; string(header) != want {
		t.Errorf("header %s, want %s", header, want)
	}
	if got, _ := b64.DecodeString(parts[1]); string(got) != payload {
		t.Errorf("payload %s", got)
	}
	signature, _ := b64.DecodeString(parts[2])
	if len(signature) != 64 {
		t.Fatalf("the signature has %d bytes", len(signature))
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	r, s := new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])
	if !ecdsa.Verify(&key.PublicKey, digest[:], r, s) {
		t.Error("the signature does not match")
	}

	checked, err := keys.Check(jws)
	if err != nil {
		t.Fatal(err)
	}
	if string(checked.Payload) != payload || !checked.Test || checked.Issuer != keys.Issuer() {
		t.Errorf("checked: %+v", checked)
	}
}

func TestOnlyALiveKeyIsNotATestKey(t *testing.T) {
	key := newKey(t)
	for use, test := range map[string]bool{"": true, "test": true, " live ": false} {
		keys := mustFrom(t, origin, settings{key: asSetting(t, key), use: use})
		checked, err := keys.Check(sign(t, keys, "{}"))
		if err != nil || checked.Test != test {
			t.Errorf("use %q: %+v, %v", use, checked, err)
		}
		id := published(t, keys).VerificationMethod[0]["id"]
		if want := "did:web:attesta.example#" + map[bool]string{true: "test-"}[test] + thumbprint(key); id != want {
			t.Errorf("use %q: the key is called %v, want %s", use, id, want)
		}
	}
}

func TestAnyChangeIsNoticed(t *testing.T) {
	keys := mustFrom(t, origin, settings{key: asSetting(t, newKey(t))})
	// Three lengths, because the last letter of a part can hold bits that say nothing.
	for _, payload := range []string{`{"a":1}`, `{"a":12}`, `{"a":123}`} {
		jws := sign(t, keys, payload)
		for i := range jws {
			for _, letter := range []byte("AB_.\n") {
				changed := []byte(jws)
				changed[i] = letter
				if string(changed) == jws {
					continue
				}
				if _, err := keys.Check(string(changed)); err == nil {
					t.Errorf("%q in place of %q at %d passes", letter, jws[i], i)
				}
			}
			if _, err := keys.Check(jws[:i] + "\n" + jws[i:]); err == nil {
				t.Errorf("a line break at %d passes", i)
			}
		}
		last := jws[len(jws)-1]
		for _, letter := range []byte("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_") {
			if _, err := keys.Check(jws[:len(jws)-1] + string(letter)); err == nil && letter != last {
				t.Errorf("%q in place of the last letter %q passes", letter, last)
			}
		}
	}
}

func TestCheckRefuses(t *testing.T) {
	key, foreign := newKey(t), newKey(t)
	keys := mustFrom(t, origin, settings{key: asSetting(t, key)})
	kid := published(t, keys).VerificationMethod[0]["id"].(string)
	x, y := coordinates(foreign)
	signed := func(by *ecdsa.PrivateKey, header map[string]any) string {
		text := b64.EncodeToString([]byte(asJSON(t, header))) + "." + b64.EncodeToString([]byte("{}"))
		digest := sha256.Sum256([]byte(text))
		r, s, err := ecdsa.Sign(rand.Reader, by, digest[:])
		if err != nil {
			t.Fatal(err)
		}
		return text + "." + b64.EncodeToString(append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...))
	}
	if _, err := keys.Check(signed(key, map[string]any{"alg": "ES256", "kid": kid})); err != nil {
		t.Fatalf("a good one made here: %v", err)
	}

	for name, jws := range map[string]string{
		"nothing":                  "",
		"no signature":             signed(key, map[string]any{"alg": "none", "kid": kid}),
		"no signature, none given": b64.EncodeToString([]byte(`{"alg":"none","kid":"`+kid+`"}`)) + ".e30.",
		"another algorithm":        signed(key, map[string]any{"alg": "ES384", "kid": kid}),
		"a shared secret":          signed(key, map[string]any{"alg": "HS256", "kid": kid}),
		"no name of a key":         signed(key, map[string]any{"alg": "ES256"}),
		"an unknown key":           signed(foreign, map[string]any{"alg": "ES256", "kid": "did:web:attesta.example#test-" + thumbprint(foreign)}),
		"a foreign key":            signed(foreign, map[string]any{"alg": "ES256", "kid": kid}),
		"the key under a DID of another": signed(key, map[string]any{
			"alg": "ES256", "kid": "did:web:other.example#test-" + thumbprint(key)}),
		"the key without its test mark": signed(key, map[string]any{
			"alg": "ES256", "kid": "did:web:attesta.example#" + thumbprint(key)}),
		"a foreign key that it brings along": signed(foreign, map[string]any{
			"alg": "ES256", "kid": kid, "jwk": map[string]string{"kty": "EC", "crv": "P-256", "x": x, "y": y}}),
		"a rule that must be known": signed(key, map[string]any{"alg": "ES256", "kid": kid, "crit": []string{"exp"}, "exp": 1}),
	} {
		if checked, err := keys.Check(jws); err == nil {
			t.Errorf("%s: passes as %+v", name, checked)
		} else if checked.Payload != nil {
			t.Errorf("%s: refused, but gives the payload", name)
		}
	}
}

func TestFormerKeys(t *testing.T) {
	old := mustFrom(t, origin, settings{key: asSetting(t, newKey(t))})
	oldLive := mustFrom(t, origin, settings{key: asSetting(t, newKey(t)), use: "live"})
	atOldAddress := mustFrom(t, "https://old.example", settings{key: asSetting(t, newKey(t)), use: "live"})
	current := asSetting(t, newKey(t))
	former := asFormer(t, old, oldLive, atOldAddress, old)

	for name, set := range map[string]settings{
		"with a current key":    {key: current, use: "live", former: former},
		"without a current key": {former: former},
	} {
		keys := mustFrom(t, origin, set)
		for _, signer := range []*signing.Keys{old, oldLive, atOldAddress} {
			checked, err := keys.Check(sign(t, signer, `{"n":1}`))
			if err != nil || string(checked.Payload) != `{"n":1}` || checked.Test != (signer == old) || checked.Issuer != signer.Issuer() {
				t.Errorf("%s: signed at %s: %+v, %v", name, signer.Issuer(), checked, err)
			}
		}
		if keys.CanSign() != (set.key != "") {
			t.Errorf("%s: CanSign is %v", name, keys.CanSign())
		}

		want := []string{firstKeyID(t, old), firstKeyID(t, oldLive)}
		if set.key != "" {
			want = append([]string{firstKeyID(t, mustFrom(t, origin, settings{key: current, use: "live"}))}, want...)
		}
		doc := published(t, keys)
		var ids []string
		for _, entry := range doc.VerificationMethod {
			ids = append(ids, entry["id"].(string))
		}
		if !slices.Equal(ids, want) || !slices.Equal(doc.AssertionMethod, want) {
			t.Errorf("%s: publishes %q for %q, want %q", name, ids, doc.AssertionMethod, want)
		}
	}

	forgotten := mustFrom(t, origin, settings{key: current})
	if _, err := forgotten.Check(sign(t, old, "{}")); err == nil {
		t.Error("a former key that nobody lists passes")
	}

	again := mustFrom(t, origin, settings{key: current, former: asFormer(t, forgotten)})
	if n := len(published(t, again).VerificationMethod); n != 1 {
		t.Errorf("the current key, also listed as a former one, is published %d times", n)
	}

	elsewhere := mustFrom(t, origin, settings{former: asFormer(t, atOldAddress)})
	if doc, ok := elsewhere.DIDDocument(); ok {
		t.Errorf("publishes the key of another address: %s", doc)
	}
}

func firstKeyID(t *testing.T, keys *signing.Keys) string {
	t.Helper()
	return published(t, keys).VerificationMethod[0]["id"].(string)
}

func TestDIDDocument(t *testing.T) {
	key := newKey(t)
	x, y := coordinates(key)
	doc := published(t, mustFrom(t, origin, settings{key: asSetting(t, key), use: "live"}))
	kid := "did:web:attesta.example#" + thumbprint(key)
	want := document{
		Context: []string{"https://www.w3.org/ns/did/v1", "https://w3id.org/security/jwk/v1"},
		ID:      "did:web:attesta.example",
		VerificationMethod: []map[string]any{{
			"id": kid, "type": "JsonWebKey", "controller": "did:web:attesta.example",
			"publicKeyJwk": map[string]string{"alg": "ES256", "crv": "P-256", "kty": "EC", "x": x, "y": y},
		}},
		AssertionMethod: []string{kid},
	}
	if got, want := asJSON(t, doc), asJSON(t, want); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestIssuer(t *testing.T) {
	key := asSetting(t, newKey(t))
	for origin, want := range map[string]string{
		"https://attesta.example":      "did:web:attesta.example",
		"https://Attesta.Example":      "did:web:attesta.example",
		"https://attesta.example:8443": "did:web:attesta.example%3A8443",
		"http://localhost:3030":        "did:web:localhost%3A3030",
		"http://localhost":             "did:web:localhost",
	} {
		keys := mustFrom(t, origin, settings{key: key})
		if got := keys.Issuer(); got != want {
			t.Errorf("%s: %s, want %s", origin, got, want)
		}
		if id := published(t, keys).ID; id != want {
			t.Errorf("%s: the document is about %s", origin, id)
		}
	}
}

func TestWithoutAKey(t *testing.T) {
	for name, keys := range map[string]*signing.Keys{
		"nothing set": mustFrom(t, "", settings{key: " ", use: " ", former: " "}),
		"empty list":  mustFrom(t, "http://plant.example/attesta", settings{former: "[]"}),
		"zero value":  new(signing.Keys),
	} {
		if keys.CanSign() || keys.Issuer() != "" {
			t.Errorf("%s: can sign %v, as %q", name, keys.CanSign(), keys.Issuer())
		}
		if _, err := keys.Sign([]byte("{}")); err == nil {
			t.Errorf("%s: signs", name)
		}
		if doc, ok := keys.DIDDocument(); ok {
			t.Errorf("%s: publishes %s", name, doc)
		}
		other := mustFrom(t, origin, settings{key: asSetting(t, newKey(t))})
		if _, err := keys.Check(sign(t, other, "{}")); err == nil {
			t.Errorf("%s: a signature passes", name)
		}
	}
}

func TestSettingsThatStopTheServer(t *testing.T) {
	key := newKey(t)
	good := asSetting(t, key)
	goodKeys := mustFrom(t, origin, settings{key: good})
	listed := asFormer(t, goodKeys)
	d := b64.EncodeToString(key.D.FillBytes(make([]byte, 32)))

	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, ed, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	sec1, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	changed := func(change func(entry, jwk map[string]any)) string {
		entry := published(t, goodKeys).VerificationMethod[0]
		change(entry, entry["publicKeyJwk"].(map[string]any))
		return asJSON(t, []any{entry})
	}

	const keySetting, useSetting, formerSetting, originSetting = "PASSPORT_SIGNING_KEY ", "PASSPORT_SIGNING_KEY_USE ", "PASSPORT_FORMER_KEYS ", "PUBLIC_BASE_URL "
	for _, c := range []struct {
		name, origin string
		set          settings
		names        string
	}{
		{"not base64", origin, settings{key: "?" + good}, keySetting},
		{"half a key", origin, settings{key: good[:len(good)/2]}, keySetting},
		{"PEM", origin, settings{key: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: sec1}))}, keySetting},
		{"a key in another wrapping", origin, settings{key: base64.StdEncoding.EncodeToString(sec1)}, keySetting},
		{"P-384", origin, settings{key: asSetting(t, p384)}, keySetting},
		{"Ed25519", origin, settings{key: asSetting(t, ed)}, keySetting},
		{"RSA", origin, settings{key: asSetting(t, rsaKey)}, keySetting},

		{"another use", origin, settings{key: good, use: "production"}, useSetting},
		{"another use without a key", origin, settings{use: "Live"}, useSetting},
		{"live without a key", origin, settings{use: "live"}, keySetting},
		{"live with former keys only", origin, settings{use: "live", former: listed}, keySetting},
		{"the key as its use", origin, settings{key: good, use: good}, useSetting},

		{"former keys are not JSON", origin, settings{former: good}, formerSetting},
		{"former keys are not a list", origin, settings{former: strings.Trim(listed, "[]")}, formerSetting},
		{"something after the list", origin, settings{former: listed + listed}, formerSetting},
		{"an empty entry", origin, settings{former: "[{}]"}, formerSetting},
		{"a private part", origin, settings{former: changed(func(_, jwk map[string]any) { jwk["d"] = d })}, formerSetting},
		{"a private part beside the key", origin, settings{former: changed(func(entry, _ map[string]any) { entry["privateKeyJwk"] = d })}, formerSetting},
		{"a shared secret", origin, settings{former: changed(func(entry, _ map[string]any) {
			entry["publicKeyJwk"] = map[string]any{"kty": "oct", "k": d}
		})}, formerSetting},
		{"a point that is not on the curve", origin, settings{former: changed(func(_, jwk map[string]any) { jwk["y"] = jwk["x"] })}, formerSetting},
		{"another type", origin, settings{former: changed(func(entry, _ map[string]any) { entry["type"] = "Multikey" })}, formerSetting},
		{"a name without a DID", origin, settings{former: changed(func(entry, _ map[string]any) {
			entry["id"], entry["controller"] = "#test-"+thumbprint(key), ""
		})}, formerSetting},
		{"the controller of another", origin, settings{former: changed(func(entry, _ map[string]any) { entry["controller"] = "did:web:other.example" })}, formerSetting},
		{"the name of another key", origin, settings{former: changed(func(entry, _ map[string]any) {
			entry["id"] = "did:web:attesta.example#test-" + thumbprint(newKey(t))
		})}, formerSetting},

		{"no origin", "", settings{key: good}, originSetting},
		{"no origin, only former keys", "", settings{former: listed}, originSetting},
		{"no scheme", "attesta.example", settings{key: good}, originSetting},
		{"another scheme", "ftp://attesta.example", settings{key: good}, originSetting},
		{"no host", "https://", settings{key: good}, originSetting},
		{"a path", "https://attesta.example/plant", settings{key: good}, originSetting},
		{"a query", "https://attesta.example?a=b", settings{key: good}, originSetting},
		{"a user", "https://user@attesta.example", settings{key: good}, originSetting},
		{"http", "http://attesta.example", settings{key: good}, originSetting},
		{"http on an address like localhost", "http://localhost.example", settings{key: good}, originSetting},
		{"an IP address", "https://192.0.2.1", settings{key: good}, originSetting},
		{"an IPv6 address", "https://[2001:db8::1]:8443", settings{key: good}, originSetting},
		{"letters that a DID cannot hold", "https://caffè.example", settings{key: good}, originSetting},
	} {
		keys, err := from(t, c.origin, c.set)
		if err == nil || keys != nil {
			t.Errorf("%s: the server starts", c.name)
			continue
		}
		if !strings.Contains(err.Error()+" ", c.names) {
			t.Errorf("%s: %q does not name %s", c.name, err, c.names)
		}
		for _, secret := range []string{good, good[:len(good)/2], d, listed} {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("%s: the message holds what was set", c.name)
			}
		}
	}
}

func TestPrintingShowsNoKey(t *testing.T) {
	key := newKey(t)
	keys := mustFrom(t, origin, settings{key: asSetting(t, key)})
	secrets := []string{key.D.String(), key.D.Text(16), fmt.Sprintf("%X", key.D), b64.EncodeToString(key.D.Bytes()), asSetting(t, key), fmt.Sprint(key.D.Bits())}
	inSettings := struct{ signing *signing.Keys }{keys}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%d", "%x", "%X", "%q"} {
		if got := fmt.Sprintf(verb, keys); got != "signing keys" {
			t.Errorf("%s prints something else", verb)
		}
		printed := fmt.Sprintf(verb, inSettings) + fmt.Sprintf(verb, *keys) + fmt.Sprintf(verb, []any{keys})
		for i, secret := range secrets {
			if strings.Contains(printed, secret) {
				t.Errorf("%s of what holds the keys prints the private key (form %d)", verb, i)
			}
		}
	}
	if got := asJSON(t, keys); got != "{}" {
		t.Error("the JSON of the keys is not empty")
	}
}
