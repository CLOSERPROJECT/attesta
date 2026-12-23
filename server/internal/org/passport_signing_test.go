package org

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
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
	h.committer.Signatures = keys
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
	if err := checkSignedRecord(keys, rec); err != nil {
		t.Errorf("as the input of another Passport: %v", err)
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
	h.committer.Signatures = keys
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

// changedDPPStore answers with records that are not as they were stored.
type changedDPPStore struct {
	DPPStore
	change func(*DPPRecord)
}

func (s changedDPPStore) GetByIdentity(ctx context.Context, gtin, lot, serial string) (DPPRecord, error) {
	rec, err := s.DPPStore.GetByIdentity(ctx, gtin, lot, serial)
	if err == nil {
		rec.Facts = slices.Clone(rec.Facts)
		s.change(&rec)
	}
	return rec, err
}

// sampleOfSignedBatches has the signed B1 in sourceBatch and waits for its Passport.
func sampleOfSignedBatches(t *testing.T) (*chainHarness, *signing.Keys) {
	t.Helper()
	h := newChainHarness(t)
	keys := signingtest.Keys(t, signingOrigin)
	h.committer.Signer, h.committer.Signatures, h.committer.PublicOrigin = keys, keys, signingOrigin
	h.issueBatch("B1")
	h.issueBatch("B2")
	if _, err := h.receive(map[string]any{"sampleId": "S1", "sourceBatch": chainLink("B1"), "references": []any{}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.commit(chainDownstream, CommitRequest{TaskPath: "sample/relink", JobInstanceID: "S1", Value: map[string]any{"result": "ok"}}); err != nil {
		t.Fatal(err)
	}
	return h, keys
}

func TestSignedInputMustSayWhatWasSigned(t *testing.T) {
	h, _ := sampleOfSignedBatches(t)
	stored := h.committer.DPPs
	ofB2 := h.upstream("B2").Signed
	unknown, err := signPassport(signingtest.Keys(t, signingOrigin), signingOrigin, h.upstream("B1"))
	if err != nil {
		t.Fatal(err)
	}
	if len(h.upstream("B1").Facts) == 0 {
		t.Fatal("B1 has no facts to change")
	}
	for name, change := range map[string]func(*DPPRecord){
		"text that is not signed": func(r *DPPRecord) { r.Signed = "signed" },
		"unknown key":             func(r *DPPRecord) { r.Signed = unknown },
		"text of another":         func(r *DPPRecord) { r.Signed = ofB2 },
		"name":                    func(r *DPPRecord) { r.ProductName = "Other" },
		"lot":                     func(r *DPPRecord) { r.Lot = "B2" },
		"serial":                  func(r *DPPRecord) { r.Serial = "B2" },
		"address":                 func(r *DPPRecord) { r.DigitalLink = chainLink("B2") },
		"value of a fact":         func(r *DPPRecord) { r.Facts[0].Value = "other" },
		"label of a fact":         func(r *DPPRecord) { r.Facts[0].Label = "other" },
		"a fact less":             func(r *DPPRecord) { r.Facts = r.Facts[1:] },
	} {
		t.Run(name, func(t *testing.T) {
			h.committer.DPPs = changedDPPStore{stored, change}
			err := h.lock(chainDownstream, "sample/lock", "S1")
			var refusal *Refusal
			if !errors.As(err, &refusal) || refusal.Code != CodeInputSignature {
				t.Fatalf("err = %v, want %s", err, CodeInputSignature)
			}
			if refusal.Link != chainLink("B1") || !slices.Equal(refusal.Field, []string{"sample", "sourceBatch"}) || !strings.Contains(refusal.Message, "administrator") {
				t.Errorf("refusal = %+v", refusal)
			}
			if _, err := stored.Get(t.Context(), chainDownstream, "S1"); !errors.Is(err, ErrNotFound) {
				t.Errorf("a Passport is stored: %v", err)
			}
		})
	}
	h.committer.DPPs = stored
	if err := h.lock(chainDownstream, "sample/lock", "S1"); err != nil {
		t.Errorf("with the input as it was signed: %v", err)
	}
}

func TestSignedInputIsNotCheckedWithoutAnyKey(t *testing.T) {
	h, _ := sampleOfSignedBatches(t)
	h.committer.Signer, h.committer.Signatures = nil, nil
	if err := h.lock(chainDownstream, "sample/lock", "S1"); err != nil {
		t.Fatal(err)
	}
	if rec, err := h.passports.Get(t.Context(), chainDownstream, "S1"); err != nil || rec.Signed != "" {
		t.Errorf("signed = %q, %v", rec.Signed, err)
	}
}

func TestUnsignedInputIsSignedAtItsOwnAddress(t *testing.T) {
	for name, stored := range map[string]string{
		"another host":     "https://elsewhere.example" + chainLink("B1"),
		"empty":            "",
		"another Passport": chainLink("B2"),
	} {
		t.Run(name, func(t *testing.T) {
			h, keys := sampleOfSignedBatches(t)
			h.committer.DPPs = changedDPPStore{h.committer.DPPs, func(r *DPPRecord) { r.Signed, r.DigitalLink = "", stored }}
			if err := h.lock(chainDownstream, "sample/lock", "S1"); err != nil {
				t.Fatal(err)
			}
			rec, err := h.passports.Get(t.Context(), chainDownstream, "S1")
			if err != nil {
				t.Fatal(err)
			}
			if len(rec.Inputs) != 1 || rec.Inputs[0].DigitalLink != chainLink("B1") {
				t.Errorf("inputs = %+v, want %s", rec.Inputs, chainLink("B1"))
			}
			var credential struct {
				CredentialSubject struct{ RelatedDocument []untp.Link }
			}
			if err := json.Unmarshal([]byte(signedPayload(t, keys, rec)), &credential); err != nil {
				t.Fatal(err)
			}
			links := credential.CredentialSubject.RelatedDocument
			if len(links) != 1 || links[0].LinkURL != signingOrigin+chainLink("B1") {
				t.Errorf("signed links = %+v, want %s", links, signingOrigin+chainLink("B1"))
			}
			if err := checkSignedRecord(keys, rec); err != nil {
				t.Errorf("read back: %v", err)
			}
		})
	}
}

// What Attesta signs may word a value in its own way, such as a name that is missing.
func TestRecordAgreesWithItsOwnSignedText(t *testing.T) {
	keys := signingtest.Keys(t, signingOrigin)
	for _, name := range []string{"", "Not stated", " Gallium & <sons> ", "è\u2028"} {
		rec := credentialRecord()
		rec.ProductName = name
		rec.Facts = append(rec.Facts, PassportFact{Label: "a <b>", Value: 0.1}, PassportFact{Label: "n", Value: 1.25e+21}, PassportFact{Label: "ok", Value: true})
		var err error
		if rec.Signed, err = signPassport(keys, signingOrigin, rec); err != nil {
			t.Fatal(err)
		}
		if err := checkSignedRecord(keys, rec); err != nil {
			t.Errorf("name %q: %v", name, err)
		}
	}
}

func TestRecordMustSayAllThatWasSigned(t *testing.T) {
	keys := signingtest.Keys(t, signingOrigin)
	record := func() DPPRecord {
		rec := credentialRecord()
		rec.UNTP, rec.Inputs[0].SignedDigest = statedUNTP(), helloMultibase
		return rec
	}
	signed, err := signPassport(keys, signingOrigin, record())
	if err != nil {
		t.Fatal(err)
	}
	otherSHA256 := strings.Repeat("cd", 32)
	for name, change := range map[string]func(*DPPRecord){
		"GTIN":                     func(r *DPPRecord) { r.GTIN = "09506000134369" },
		"lot":                      func(r *DPPRecord) { r.Lot = "LOT-2" },
		"serial":                   func(r *DPPRecord) { r.Serial = "W-2" },
		"address":                  func(r *DPPRecord) { r.DigitalLink = untp.URL(r.GTIN, r.Lot, "W-2") },
		"name":                     func(r *DPPRecord) { r.ProductName = "Other" },
		"no name":                  func(r *DPPRecord) { r.ProductName = "" },
		"description":              func(r *DPPRecord) { r.Description = "Other" },
		"no description":           func(r *DPPRecord) { r.Description = "" },
		"Organization":             func(r *DPPRecord) { r.Org = "other" },
		"stage":                    func(r *DPPRecord) { r.Stream = "other" },
		"kind":                     func(r *DPPRecord) { r.Kind = "other" },
		"subject id":               func(r *DPPRecord) { r.SubjectID = "W-2" },
		"Config version":           func(r *DPPRecord) { r.ConfigVersion = "v2" },
		"a second later":           func(r *DPPRecord) { r.IssuedAt = "2026-11-04T11:00:01+01:00" },
		"no time of issue":         func(r *DPPRecord) { r.IssuedAt = "" },
		"group of a fact":          func(r *DPPRecord) { r.Facts[1].Group = "Other" },
		"label of a fact":          func(r *DPPRecord) { r.Facts[1].Label = "Other" },
		"value of a fact":          func(r *DPPRecord) { r.Facts[1].Value = float64(3) },
		"type of a value":          func(r *DPPRecord) { r.Facts[1].Value = "2" },
		"order of the facts":       func(r *DPPRecord) { slices.Reverse(r.Facts) },
		"a fact less":              func(r *DPPRecord) { r.Facts = r.Facts[1:] },
		"no facts":                 func(r *DPPRecord) { r.Facts = nil },
		"label of a file":          func(r *DPPRecord) { r.Files[1].Label = "Other" },
		"type of a file":           func(r *DPPRecord) { r.Files[1].Type = "image/png" },
		"size of a file":           func(r *DPPRecord) { r.Files[1].Size = 8 },
		"SHA-256 of a public file": func(r *DPPRecord) { r.Files[0].SHA256 = otherSHA256 },
		"SHA-256 of another file":  func(r *DPPRecord) { r.Files[1].SHA256 = otherSHA256 },
		"a file made public":       func(r *DPPRecord) { r.Files[1].Public = true },
		"a file closed":            func(r *DPPRecord) { r.Files[0].Public = false },
		"a file less":              func(r *DPPRecord) { r.Files = r.Files[:1] },
		"address of an input":      func(r *DPPRecord) { r.Inputs[1].DigitalLink = "/01/09506000134352/10/LOT-B/21/S-C" },
		"name of an input":         func(r *DPPRecord) { r.Inputs[0].ProductName = "Other" },
		"digest of an input":       func(r *DPPRecord) { r.Inputs[0].SignedDigest = untp.SHA256Multibase(otherSHA256) },
		"no digest of an input":    func(r *DPPRecord) { r.Inputs[0].SignedDigest = "" },
		"an input less":            func(r *DPPRecord) { r.Inputs = r.Inputs[:1] },
		"code of the category":     func(r *DPPRecord) { r.UNTP.Category.Code = "124" },
		"name of the category":     func(r *DPPRecord) { r.UNTP.Category.Name = "Other" },
		"address of the scheme":    func(r *DPPRecord) { r.UNTP.Category.Scheme.ID = "https://example.org/other" },
		"name of the scheme":       func(r *DPPRecord) { r.UNTP.Category.Scheme.Name = "Other" },
		"no category":              func(r *DPPRecord) { r.UNTP.Category = nil },
		"address of the facility":  func(r *DPPRecord) { r.UNTP.Facility.ID = "https://example.org/plants/2" },
		"name of the facility":     func(r *DPPRecord) { r.UNTP.Facility.Name = "Other" },
		"no facility":              func(r *DPPRecord) { r.UNTP.Facility = nil },
		"country":                  func(r *DPPRecord) { r.UNTP.Country = "FR" },
		"no UNTP values":           func(r *DPPRecord) { r.UNTP = nil },
	} {
		rec := record()
		rec.Signed = signed
		change(&rec)
		if err := checkSignedRecord(keys, rec); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for name, change := range map[string]func(*DPPRecord){
		"nothing changed":            func(*DPPRecord) {},
		"the same second, elsewhere": func(r *DPPRecord) { r.IssuedAt = "2026-11-04T10:00:00.9Z" },
		"what is not signed":         func(r *DPPRecord) { r.Title, r.Snapshot = "Other", map[string]any{} },
	} {
		rec := record()
		rec.Signed = signed
		change(&rec)
		if err := checkSignedRecord(keys, rec); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestRecordMustHoldTheVeryAddressThatWasSigned(t *testing.T) {
	keys := signingtest.Keys(t, signingOrigin)
	signed, err := signPassport(keys, signingOrigin, credentialRecord())
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(string) string{
		"another host":                     func(link string) string { return "https://other.example" + link },
		"another host without a scheme":    func(link string) string { return "//other.example" + link },
		"a host that goes on":              func(link string) string { return ".other.example" + link },
		"user info":                        func(link string) string { return "@other.example" + link },
		"user info with a scheme and host": func(link string) string { return "https://attesta.example@other.example" + link },
		"the origin that signed":           func(link string) string { return signingOrigin + link },
		"a query":                          func(link string) string { return link + "?format=json" },
		"a fragment":                       func(link string) string { return link + "#other" },
		"a trailing slash":                 func(link string) string { return link + "/" },
		"spaces around it":                 func(link string) string { return " " + link + " " },
		"nothing":                          func(string) string { return "" },
	} {
		own, input := credentialRecord(), credentialRecord()
		own.Signed, input.Signed = signed, signed
		own.DigitalLink = change(own.DigitalLink)
		input.Inputs[1].DigitalLink = change(input.Inputs[1].DigitalLink)
		if err := checkSignedRecord(keys, own); err == nil {
			t.Errorf("%s: accepted as %q", name, own.DigitalLink)
		}
		if err := checkSignedRecord(keys, input); err == nil {
			t.Errorf("%s: accepted for an input as %q", name, input.Inputs[1].DigitalLink)
		}
	}
}

func TestStoredPassportsAgreeWithTheirSignedText(t *testing.T) {
	testStoredPassportsAgreeWithTheirSignedText(t, memoryParcelStores)
}

func testStoredPassportsAgreeWithTheirSignedText(t *testing.T, stores func(*testing.T) (DomainStore, DPPStore)) {
	keys := signingtest.Keys(t, signingOrigin)
	full := credentialRecord()
	full.UNTP, full.Inputs[0].SignedDigest = statedUNTP(), helloMultibase
	records := []DPPRecord{full}
	set, demos := seedEmbeddedChains(t)
	for _, cfg := range set.Configs {
		page, err := demos.List(t.Context(), PassportQuery{Sources: []PassportSource{{Org: cfg.Org, Stream: cfg.Stream.Key}}, Limit: maxPassportPageLimit})
		if err != nil {
			t.Fatal(err)
		}
		if page.Next != "" || cfg.DPP != nil && len(page.Items) == 0 {
			t.Errorf("%s: %d Passports, and more after %q: want all of them", cfg.ID, len(page.Items), page.Next)
		}
		records = append(records, page.Items...)
	}
	_, stored := stores(t)
	for _, rec := range records {
		var err error
		if rec.Signed, err = signPassport(keys, signingOrigin, rec); err != nil {
			t.Fatal(err)
		}
		if err := stored.Create(t.Context(), rec); err != nil {
			t.Fatal(err)
		}
		got, err := stored.GetByIdentity(t.Context(), rec.GTIN, rec.Lot, rec.Serial)
		if err != nil {
			t.Fatal(err)
		}
		if err := checkSignedRecord(keys, got); err != nil {
			t.Errorf("%s/%s %s: %v", rec.Org, rec.Stream, rec.SubjectID, err)
		}
	}
}
