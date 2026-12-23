// Package signingtest makes signing keys for tests. No key is ever in a file.
package signingtest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/signing"
)

// Key is a new key each time, as PASSPORT_SIGNING_KEY takes it.
func Key(t testing.TB) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(der)
}

// Keys have a new test key and no former ones.
func Keys(t testing.TB, publicOrigin string) *signing.Keys {
	t.Helper()
	t.Setenv("PASSPORT_SIGNING_KEY", Key(t))
	t.Setenv("PASSPORT_SIGNING_KEY_USE", "")
	t.Setenv("PASSPORT_FORMER_KEYS", "")
	keys, err := signing.FromEnv(publicOrigin)
	if err != nil {
		t.Fatal(err)
	}
	return keys
}
