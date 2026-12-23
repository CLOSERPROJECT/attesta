package org

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/signing"
	"github.com/CLOSERPROJECT/attesta/server/internal/signing/signingtest"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp/untptest"
)

const signingOrigin = "https://attesta.example"

func memoryParcelStores(*testing.T) (DomainStore, DPPStore) {
	return NewMemoryDomainStore(), NewMemoryDPPStore()
}

// signs gives the harness a test key.
func (h *parcelHarness) signs() *signing.Keys {
	h.t.Helper()
	keys := signingtest.Keys(h.t, signingOrigin)
	h.committer.Signer, h.committer.PublicOrigin = keys, signingOrigin
	return keys
}

func (h *parcelHarness) passport(parcel string) DPPRecord {
	h.t.Helper()
	rec, err := h.passports.Get(h.t.Context(), parcelScope, parcel)
	if err != nil {
		h.t.Fatal(err)
	}
	return rec
}

func signedPayload(t *testing.T, keys *signing.Keys, rec DPPRecord) string {
	t.Helper()
	checked, err := keys.Check(rec.Signed)
	if err != nil {
		t.Fatalf("%s: %v", rec.SubjectID, err)
	}
	return string(checked.Payload)
}

func TestIssuedPassportIsSigned(t *testing.T) { testIssuedPassportIsSigned(t, memoryParcelStores) }

func testIssuedPassportIsSigned(t *testing.T, stores func(*testing.T) (DomainStore, DPPStore)) {
	h := newParcelHarnessOn(t, stores)
	keys := h.signs()
	parcel := h.sealed(map[string]any{"code": "P1", "serial": "S1"})
	if _, err := h.commit("lock", parcel); err != nil {
		t.Fatal(err)
	}
	rec := h.passport(parcel)
	payload := signedPayload(t, keys, rec)
	want, err := json.Marshal(BuildDPPCredential(signingOrigin, "did:web:attesta.example", rec))
	if err != nil {
		t.Fatal(err)
	}
	if payload != string(want) {
		t.Errorf("signed   %s\nthe record says %s", payload, want)
	}
	if err := untptest.CheckCredential([]byte(payload)); err != nil {
		t.Error(err)
	}
}

type countingSigner struct {
	Signer
	texts []string
}

func (s *countingSigner) Sign(payload []byte) (string, error) {
	signed, err := s.Signer.Sign(payload)
	s.texts = append(s.texts, signed)
	return signed, err
}

func TestCommitThatLostARaceStoresOneSignature(t *testing.T) {
	h := newParcelHarness(t, retryingDomainStore{NewMemoryDomainStore()}, NewMemoryDPPStore())
	keys := h.signs()
	parcel := h.sealed(map[string]any{"code": "P1", "serial": "S1"})
	signer := &countingSigner{Signer: keys}
	h.committer.Signer = signer
	if _, err := h.commit("lock", parcel); err != nil {
		t.Fatal(err)
	}
	if len(signer.texts) != 2 {
		t.Fatalf("signed %d times, want once for each run of the rules", len(signer.texts))
	}
	rec := h.passport(parcel)
	if rec.Signed != signer.texts[1] {
		t.Errorf("stored %q, want what the run that won signed", rec.Signed)
	}
	signedPayload(t, keys, rec)
}

// Signing comes last: files are the last thing that a Passport gets.
func TestSignedPassportNamesItsFiles(t *testing.T) {
	h := memoryPassportFilesHarness(t)
	keys := signingtest.Keys(t, signingOrigin)
	h.committer.Signer, h.committer.PublicOrigin = keys, signingOrigin
	h.fill("B1", map[string]any{"report": h.upload("B1", "report", "Mario Rossi.pdf"), "contract": h.upload("B1", "contract", "contract.pdf")})
	rec := h.lock(makerScope, "batch", "B1")
	wantFiles(t, rec, "+Test report", "Contract")
	payload := signedPayload(t, keys, rec)
	for _, file := range rec.Files {
		if !strings.Contains(payload, file.SHA256) {
			t.Errorf("%s is not in the signed text: %s", file.Label, payload)
		}
		if strings.Contains(payload, file.FileID) {
			t.Errorf("the signed text holds the id of %s", file.Label)
		}
	}
	if strings.Contains(payload, "Mario") {
		t.Errorf("the signed text holds a file name: %s", payload)
	}
}

type brokenSigner struct{ Signer }

func (brokenSigner) Sign([]byte) (string, error) { return "", errors.New("no signature") }

func TestPassportThatCannotBeSignedIsNotIssued(t *testing.T) {
	testPassportThatCannotBeSignedIsNotIssued(t, memoryParcelStores)
}

func testPassportThatCannotBeSignedIsNotIssued(t *testing.T, stores func(*testing.T) (DomainStore, DPPStore)) {
	for name, breakIt := range map[string]func(*TaskCommitter){
		"the signer fails": func(c *TaskCommitter) { c.Signer = brokenSigner{c.Signer} },
		"no public origin": func(c *TaskCommitter) { c.PublicOrigin = "" },
	} {
		t.Run(name, func(t *testing.T) {
			h := newParcelHarnessOn(t, stores)
			h.signs()
			parcel := h.sealed(map[string]any{"code": "P1", "serial": "S1"})
			working, before := *h.committer, h.revision()
			breakIt(h.committer)
			if _, err := h.commit("lock", parcel); err == nil {
				t.Fatal("want an error")
			}
			if after := h.revision(); after != before {
				t.Errorf("revision %d → %d: a refused Commit is stored", before, after)
			}
			h.wantLog("authorize")
			h.wantNoPassport(parcel)

			*h.committer = working
			if _, err := h.commit("lock", parcel); err != nil {
				t.Errorf("the same Commit again: %v", err)
			}
		})
	}
}

func TestPassportWithoutATimeOfIssueIsNotSigned(t *testing.T) {
	rec := credentialRecord()
	rec.IssuedAt = "yesterday"
	if signed, err := signPassport(signingtest.Keys(t, signingOrigin), signingOrigin, rec); err == nil || signed != "" {
		t.Errorf("signed = %q, err = %v", signed, err)
	}
}

func TestPassportWithoutAKeyIsIssuedUnsigned(t *testing.T) {
	h := newParcelHarnessOn(t, memoryParcelStores)
	h.committer.PublicOrigin = signingOrigin
	parcel := h.sealed(map[string]any{"code": "P1", "serial": "S1"})
	if _, err := h.commit("lock", parcel); err != nil {
		t.Fatal(err)
	}
	if rec := h.passport(parcel); rec.Signed != "" {
		t.Errorf("signed = %q", rec.Signed)
	}
}

// The signed text is for its own address: other answers must not carry it, and it is no part of
// the digest that downstream Passports hold.
func TestSignedTextStaysOutOfTheJSONOfTheRecord(t *testing.T) {
	rec := credentialRecord()
	unsigned, err := passportDigest(rec)
	if err != nil {
		t.Fatal(err)
	}
	rec.Signed = "signed.text.here"
	if digest, err := passportDigest(rec); err != nil || digest != unsigned {
		t.Errorf("digest = %s, %v, want %s", digest, err, unsigned)
	}
	store := NewMemoryDPPStore()
	if err := store.Create(t.Context(), rec); err != nil {
		t.Fatal(err)
	}
	node, err := TracePassports(t.Context(), store, rec, TraceUp, TraceLimits{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	candidate, err := (&API{DPPs: store}).candidateOf(t.Context(), rec.Org, rec)
	if err != nil {
		t.Fatal(err)
	}
	inputs := inputsBag([]passportInputView{{Record: rec}})
	for name, answer := range map[string]any{
		"record": rec, "chain": node, "candidate": candidate, "$inputs": inputs,
		"passports of an instance": instancePassportDTO(rec, []DPPRecord{rec}),
	} {
		raw, err := json.Marshal(answer)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), rec.Signed) {
			t.Errorf("%s holds the signed text: %s", name, raw)
		}
	}
}

// What an outsider finds behind the link to a signed input is what its digest is over.
func TestCredentialHoldsTheDigestOfASignedInput(t *testing.T) {
	h := newChainHarness(t)
	h.issueBatch("B1")
	keys := signingtest.Keys(t, signingOrigin)
	h.committer.Signer, h.committer.PublicOrigin = keys, signingOrigin
	h.issueBatch("B2")
	if _, err := h.receive(map[string]any{"sampleId": "S1", "sourceBatch": chainLink("B1"), "references": []any{chainLink("B2")}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.commit(chainDownstream, CommitRequest{TaskPath: "sample/relink", JobInstanceID: "S1", Value: map[string]any{"result": "ok"}}); err != nil {
		t.Fatal(err)
	}
	if err := h.lock(chainDownstream, "sample/lock", "S1"); err != nil {
		t.Fatal(err)
	}
	rec, err := h.passports.Get(t.Context(), chainDownstream, "S1")
	if err != nil {
		t.Fatal(err)
	}
	payload := signedPayload(t, keys, rec)
	if err := untptest.CheckCredential([]byte(payload)); err != nil {
		t.Error(err)
	}
	var credential struct {
		CredentialSubject struct{ RelatedDocument []untp.Link }
	}
	if err := json.Unmarshal([]byte(payload), &credential); err != nil {
		t.Fatal(err)
	}
	links := map[string]untp.Link{}
	for _, link := range credential.CredentialSubject.RelatedDocument {
		links[link.LinkURL] = link
	}
	signed := links[signingOrigin+chainLink("B2")+"?format=jwt"]
	sum := sha256.Sum256([]byte(h.upstream("B2").Signed))
	if want := untp.SHA256Multibase(hex.EncodeToString(sum[:])); signed.DigestMultibase != want || signed.MediaType != "application/vc+jwt" || signed.LinkType != untp.LinkTypeDPP {
		t.Errorf("signed input = %+v, want digest %s", signed, want)
	}
	unsigned, linked := links[signingOrigin+chainLink("B1")]
	if !linked || unsigned.DigestMultibase != "" || unsigned.MediaType != "" {
		t.Errorf("unsigned input = %+v, linked %v, want no digest", unsigned, linked)
	}
	if len(links) != 2 {
		t.Errorf("links = %+v", links)
	}
}
