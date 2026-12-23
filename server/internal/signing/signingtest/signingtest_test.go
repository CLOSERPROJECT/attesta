package signingtest_test

import (
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/signing/signingtest"
)

const origin = "https://attesta.example"

func TestKeysSignAndCheckAsATestKey(t *testing.T) {
	// The settings of whoever runs the tests must not reach them.
	t.Setenv("PASSPORT_SIGNING_KEY_USE", "live")
	t.Setenv("PASSPORT_FORMER_KEYS", "not a list of keys")
	keys := signingtest.Keys(t, origin)
	if !keys.IsTest() || keys.Issuer() != "did:web:attesta.example" {
		t.Errorf("issuer %q, test key %v", keys.Issuer(), keys.IsTest())
	}
	signed, err := keys.Sign([]byte("text"))
	if err != nil {
		t.Fatal(err)
	}
	if checked, err := keys.Check(signed); err != nil || string(checked.Payload) != "text" || !checked.Test {
		t.Errorf("payload %q, test %v, err %v", checked.Payload, checked.Test, err)
	}
}

// Tests of an unknown key rely on this.
func TestEachCallMakesAnotherKey(t *testing.T) {
	signed, err := signingtest.Keys(t, origin).Sign([]byte("text"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := signingtest.Keys(t, origin).Check(signed); err == nil {
		t.Error("the second key accepts what the first one signed")
	}
}
