package org

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

func TestBuildDPPCredentialFromRecord(t *testing.T) {
	rec := DPPRecord{
		Org:         "synth",
		SubjectID:   "W-1",
		GTIN:        "09506000134352",
		Lot:         "LOT-1",
		Serial:      "W-1",
		ProductName: "Synth Widget",
		Description: "A synthetic widget",
		Snapshot: map[string]any{"color": "raw-only", "photo": map[string]any{"fileId": "secret-id"}},
		Facts:    []PassportFact{{Label: "Color", Value: "blue"}, {Group: "QA", Label: "Count", Value: float64(2)}},
		ConfigVersion: "v1",
		IssuedAt:      time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC).Format(time.RFC3339),
		DigitalLink:   untp.URL("09506000134352", "LOT-1", "W-1"),
	}
	cred := BuildDPPCredential("https://dl.example.com", rec)
	subject, ok := cred.CredentialSubject.(untp.Product)
	if !ok {
		t.Fatalf("subject type = %T", cred.CredentialSubject)
	}
	if subject.Name != "Synth Widget" || subject.BatchNumber != "LOT-1" || subject.ItemNumber != "W-1" {
		t.Fatalf("subject = %#v", subject)
	}
	if subject.Characteristics["org"] != "synth" || subject.Characteristics["subjectId"] != "W-1" {
		t.Fatalf("characteristics = %#v", subject.Characteristics)
	}
	if facts, _ := subject.Characteristics["facts"].([]PassportFact); !slices.Equal(facts, rec.Facts) {
		t.Fatalf("facts = %#v", subject.Characteristics["facts"])
	}
	if raw, has := subject.Characteristics["snapshot"]; has {
		t.Fatalf("the credential publishes the raw snapshot: %#v", raw)
	}
	if cred.ValidFrom != "2026-11-04T10:00:00Z" {
		t.Fatalf("validFrom = %q", cred.ValidFrom)
	}
}

func TestMemoryPassportStoreGetByIdentity(t *testing.T) {
	store := NewMemoryDPPStore()
	rec := DPPRecord{
		Org: "synth", Stream: "synth", SubjectID: "W1", GTIN: "09506000134352",
		Lot: "L1", Serial: "W1", Snapshot: map[string]any{"n": 1}, IssuedAt: "t",
		DigitalLink: untp.URL("09506000134352", "L1", "W1"),
	}
	if err := store.Create(t.Context(), rec); err != nil {
		t.Fatal(err)
	}
	got, err := store.GetByIdentity(t.Context(), "09506000134352", "L1", "W1")
	if err != nil {
		t.Fatal(err)
	}
	if got.SubjectID != "W1" || got.Snapshot["n"] != 1 {
		t.Fatalf("got = %#v", got)
	}
	if _, err := store.GetByIdentity(t.Context(), "09506000134352", "L1", "missing"); err != ErrNotFound {
		t.Fatalf("missing = %v", err)
	}
}

func TestBuildDPPCredentialLinksInputsWithoutEvents(t *testing.T) {
	rec := DPPRecord{
		Org: "synth", SubjectID: "W-1", GTIN: "09506000134352", Lot: "LOT-1", Serial: "W-1",
		IssuedAt:    time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC).Format(time.RFC3339),
		DigitalLink: untp.URL("09506000134352", "LOT-1", "W-1"),
		Inputs: []PassportInput{
			{Field: "a", DigitalLink: "/01/09506000134352/10/LOT-A/21/S-A", ProductName: "Alpha", Lot: "LOT-A"},
			{Field: "b", DigitalLink: "/01/09506000134352/10/LOT-B/21/S-B", Lot: "LOT-B"},
		},
	}
	cred := BuildDPPCredential("https://dl.example.com", rec)
	subject := cred.CredentialSubject.(untp.Product)
	if len(subject.RelatedDocument) != 2 {
		t.Fatalf("relatedDocument = %#v, want one per input", subject.RelatedDocument)
	}
	first, second := subject.RelatedDocument[0], subject.RelatedDocument[1]
	if first.LinkURL != "https://dl.example.com/01/09506000134352/10/LOT-A/21/S-A" || first.LinkName != "Alpha" {
		t.Fatalf("first input link = %#v", first)
	}
	if second.LinkName != "Input passport LOT-B" {
		t.Fatalf("fallback name = %q", second.LinkName)
	}
	for _, link := range subject.RelatedDocument {
		if link.LinkType != untp.LinkTypeDPP || link.MediaType != "application/json" {
			t.Fatalf("link = %#v, want dpp input", link)
		}
		if strings.HasSuffix(link.LinkURL, "/events") {
			t.Fatalf("org credential links events: %q", link.LinkURL)
		}
	}
}

func TestBuildDPPCredentialWithoutInputsHasNoRelatedDocument(t *testing.T) {
	cred := BuildDPPCredential("https://dl.example.com", DPPRecord{
		Org: "synth", GTIN: "09506000134352", Lot: "L1", Serial: "W1",
		DigitalLink: untp.URL("09506000134352", "L1", "W1"),
	})
	if subject := cred.CredentialSubject.(untp.Product); subject.RelatedDocument != nil {
		t.Fatalf("relatedDocument = %#v, want none", subject.RelatedDocument)
	}
}
