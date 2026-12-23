package org

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Signer signs with the key of Attesta (ADR-0030).
type Signer interface {
	// Issuer is the DID under which others find the public key.
	Issuer() string
	// Sign gives a text that holds the payload byte for byte.
	Sign(payload []byte) (string, error)
}

// signPassport is empty without a signer. What it signs can never be taken back, so it refuses a
// credential that would lack an address or a time of issue.
func signPassport(signer Signer, publicOrigin string, rec DPPRecord) (string, error) {
	if signer == nil {
		return "", nil
	}
	if publicOrigin == "" {
		return "", errors.New("org: a Passport cannot be signed without a public origin")
	}
	credential := BuildDPPCredential(publicOrigin, signer.Issuer(), rec)
	if credential.ValidFrom == "" {
		return "", fmt.Errorf("org: a Passport cannot be signed: its time of issue is %q", rec.IssuedAt)
	}
	payload, err := json.Marshal(credential)
	if err != nil {
		return "", fmt.Errorf("org: sign passport: %w", err)
	}
	signed, err := signer.Sign(payload)
	if err != nil {
		return "", fmt.Errorf("org: sign passport: %w", err)
	}
	return signed, nil
}
