package untp

import (
	"strings"
	"testing"
	"time"
)

func TestSHA256Multibase(t *testing.T) {
	// The SHA-256 of "hello"; the bytes 0x12 0x20 and then the digest, worked out apart from the code.
	const hello, want = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824", "uEiAs8k26X7CjDiboOyrFueKeGxYeXB-nQl5zBDNik4uYJA"
	if got := SHA256Multibase(hello); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	for _, other := range []string{"", "abc123", "hello", hello + "00"} {
		if got := SHA256Multibase(other); got != "" {
			t.Errorf("SHA256Multibase(%q) = %q", other, got)
		}
	}
}

func TestBuildDPPCredential(t *testing.T) {
	statedCategory := NewClassification("41601", "Gallium", NewIdentifierScheme("https://example.org/classes", "Classes"))
	statedFacility := NewFacility("https://example.org/refinery", "Refinery")
	credential := BuildDPPCredential(DPPInput{
		BaseURL: "https://dl.example.com",
		Link:    "/01/09506000134352/10/LOT-001/21/SERIAL-001",
		Issuer:  "https://dl.example.com",
		Product: ProductIdentity{
			Name:        "Recycled Gallium Batch",
			BatchNumber: "LOT-001",
			ItemNumber:  "SERIAL-001",
			GTIN:        "09506000134352",
			ValidFrom:   time.Date(2026, 3, 6, 8, 0, 0, 0, time.UTC),
		},
		Category:        &statedCategory,
		Facility:        &statedFacility,
		Country:         &Country{CountryCode: "IT"},
		Characteristics: map[string]interface{}{"stage": "demo"},
	})
	if got, want := strings.Join(credential.Type, ","), "DigitalProductPassport,VerifiableCredential"; got != want {
		t.Fatalf("type = %q, want %q", got, want)
	}
	if credential.Issuer.ID != "https://dl.example.com" || credential.Issuer.Name != "Attesta" {
		t.Fatalf("issuer = %#v", credential.Issuer)
	}
	subject, ok := credential.CredentialSubject.(Product)
	if !ok {
		t.Fatalf("credentialSubject type = %T", credential.CredentialSubject)
	}
	if subject.BatchNumber != "LOT-001" || subject.ItemNumber != "SERIAL-001" {
		t.Fatalf("batch/serial = %#v", subject)
	}
	if subject.ProductCategory[0].Code != "41601" || subject.ProducedAtFacility.Name != "Refinery" || subject.CountryOfProduction.CountryCode != "IT" {
		t.Fatalf("what was stated is lost: %#v", subject)
	}
	stated := subject.Stated()
	if stated.Name != "Recycled Gallium Batch" || stated.Category.Code != "41601" || stated.Facility.Name != "Refinery" || stated.Country.CountryCode != "IT" {
		t.Errorf("stated = %+v", stated)
	}
	bare := BuildDPPCredential(DPPInput{Link: "/01/09506000134352/10/L/21/S"}).CredentialSubject.(Product)
	if got := bare.Stated(); got != (Stated{}) {
		t.Errorf("nobody stated %+v", got)
	}
	if got := subject.Characteristics["gs1Element"]; got != "(01)09506000134352(10)LOT-001(21)SERIAL-001" {
		t.Fatalf("gs1Element = %v", got)
	}
	if credential.ValidFrom != "2026-03-06T08:00:00Z" {
		t.Fatalf("validFrom = %q", credential.ValidFrom)
	}
}

func TestBuildLinksetAndFilter(t *testing.T) {
	link := "/01/09506000134352/10/LOT-001/21/SERIAL-001"
	linkset := BuildLinkset("https://dl.example.com", link, false)
	if len(linkset.Linkset) != 1 {
		t.Fatalf("contexts = %d", len(linkset.Linkset))
	}
	filtered, ok := FilterLinkset(linkset, "dpp")
	if !ok || filtered.Linkset[0].DPP == nil || filtered.Linkset[0].PIP != nil {
		t.Fatalf("filtered = %#v", filtered)
	}
	if scope, ok := LinksetScope("linkset"); !ok || scope != "all" {
		t.Fatalf("LinksetScope(linkset) = (%q, %v)", scope, ok)
	}
}
