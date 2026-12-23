package org

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

// Signer signs with the key of Attesta (ADR-0030).
type Signer interface {
	// Issuer is the DID under which others find the public key.
	Issuer() string
	// Sign gives a text that holds the payload byte for byte.
	Sign(payload []byte) (string, error)
}

// SignatureChecker knows every key of Attesta, former ones included.
type SignatureChecker interface {
	// Payload is what was signed, once the signature has been checked.
	Payload(signed string) ([]byte, error)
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

// ReadSignedPassport reads the payload of rec.Signed, whose signature has been checked. It refuses
// the text of another Passport. It compares no origin, which may have changed since.
func ReadSignedPassport(payload []byte, rec DPPRecord) (DPPRecord, error) {
	said, err := ReadDPPCredential(payload)
	if err != nil {
		return DPPRecord{}, err
	}
	// Not rec.DigitalLink: records are found by these three.
	if said.DigitalLink != untp.URL(rec.GTIN, rec.Lot, rec.Serial) {
		return DPPRecord{}, errors.New("org: the signed text is that of another Passport")
	}
	return said, nil
}

// checkSignedRecord holds a record to everything that its signed text says. The snapshot, which
// `$inputs` gives to Configs, is not signed, so nothing here can speak for it.
func checkSignedRecord(signatures SignatureChecker, rec DPPRecord) error {
	payload, err := signatures.Payload(rec.Signed)
	if err != nil {
		return err
	}
	said, err := ReadSignedPassport(payload, rec)
	if err != nil {
		return err
	}
	// The credential has its own words for some values, so the record goes the same way.
	raw, err := json.Marshal(BuildDPPCredential("", "", rec))
	if err != nil {
		return fmt.Errorf("org: check passport: %w", err)
	}
	stored, err := ReadDPPCredential(raw)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(stored, said) {
		return errors.New("org: the record does not say what was signed")
	}
	// Reading a credential keeps only the path of an address, and the stored text is used as it is.
	if rec.DigitalLink != said.DigitalLink {
		return fmt.Errorf("org: the record is stored at %q, not at the signed %q", rec.DigitalLink, said.DigitalLink)
	}
	for i, in := range rec.Inputs {
		if in.DigitalLink != said.Inputs[i].DigitalLink {
			return fmt.Errorf("org: the record names the input %q, not the signed %q", in.DigitalLink, said.Inputs[i].DigitalLink)
		}
	}
	return nil
}
