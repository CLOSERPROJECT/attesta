package org

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

func TestMemoryDPPStoreContract(t *testing.T) {
	runDPPStoreContract(t, func(*testing.T) DPPStore { return NewMemoryDPPStore() })
}

func TestMongoDPPStoreContract(t *testing.T) {
	if os.Getenv("MONGODB_URI") == "" {
		t.Skip("MONGODB_URI not set")
	}
	db := contractMongoDB(t)
	runDPPStoreContract(t, func(t *testing.T) DPPStore {
		s := NewMongoDPPStore(db)
		if err := s.EnsureIndexes(t.Context()); err != nil {
			t.Fatal(err)
		}
		return s
	})
}

func runDPPStoreContract(t *testing.T, newStore func(t *testing.T) DPPStore) {
	cases := []struct {
		name string
		run  func(t *testing.T, s DPPStore, org string)
	}{
		{"list filters by source and kind, newest first", contractDPPListSourceKind},
		{"list pages by cursor across timestamp ties", contractDPPListCursor},
		{"list searches by identity prefix", contractDPPListSearch},
		{"list refuses a missing source or a bad cursor", contractDPPListInvalid},
		{"consumers name the upstream and round trip inputs", contractDPPConsumers},
		{"facts round trip in order, numbers as numbers", contractDPPFacts},
		{"files round trip with the id of the upload", contractDPPFiles},
		{"a stored record gives the same credential, byte for byte", contractDPPCredential},
		{"the signed text is stored once and read back as it was", contractDPPSigned},
		{"identity is unique across streams", contractDPPUniqueIdentity},
		{"delete by scope leaves other streams", contractDPPDeleteByScope},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.run(t, newStore(t), t.Name())
		})
	}
}

// contractPassport gives every (org, stream, n) its own identity: identity is global and cases share a database.
func contractPassport(org, stream, kind string, n int, issuedAt string) DPPRecord {
	subject := fmt.Sprintf("S-%d", n)
	return DPPRecord{
		Org: org, Stream: stream, SubjectID: subject, Kind: kind,
		GTIN: "09506000134352", Lot: org + "/" + stream + "-LOT-" + subject, Serial: subject,
		Snapshot: map[string]any{}, IssuedAt: issuedAt, DigitalLink: "/" + stream + "/" + subject,
	}
}

func contractDPPCreate(t *testing.T, s DPPStore, recs ...DPPRecord) {
	t.Helper()
	for _, r := range recs {
		if err := s.Create(t.Context(), r); err != nil {
			t.Fatalf("Create %s/%s: %v", r.Stream, r.SubjectID, err)
		}
	}
}

func contractSubjects(items []DPPRecord) []string {
	out := make([]string, len(items))
	for i, r := range items {
		out[i] = r.Stream + "/" + r.SubjectID
	}
	return out
}

func contractWantSubjects(t *testing.T, items []DPPRecord, want ...string) {
	t.Helper()
	got := contractSubjects(items)
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("subjects = %v, want %v", got, want)
	}
}

func contractDPPListSourceKind(t *testing.T, s DPPStore, org string) {
	contractDPPCreate(t, s,
		contractPassport(org, "a", "lot", 1, "2026-01-01T00:00:01Z"),
		contractPassport(org, "a", "truck", 2, "2026-01-01T00:00:03Z"),
		contractPassport(org, "a", "lot", 3, "2026-01-01T00:00:02Z"),
		contractPassport(org, "b", "lot", 4, "2026-01-01T00:00:09Z"),
		contractPassport(org+"-other", "a", "lot", 5, "2026-01-01T00:00:09Z"),
	)
	page, err := s.List(t.Context(), PassportQuery{Sources: []PassportSource{{Org: org, Stream: "a"}}})
	if err != nil || page.Next != "" {
		t.Fatalf("List = %v next=%q err=%v", contractSubjects(page.Items), page.Next, err)
	}
	contractWantSubjects(t, page.Items, "a/S-2", "a/S-3", "a/S-1")

	page, err = s.List(t.Context(), PassportQuery{Sources: []PassportSource{{Org: org, Stream: "a", Kind: "lot"}}})
	if err != nil {
		t.Fatal(err)
	}
	contractWantSubjects(t, page.Items, "a/S-3", "a/S-1")

	page, err = s.List(t.Context(), PassportQuery{Sources: []PassportSource{
		{Org: org, Stream: "a", Kind: "truck"}, {Org: org, Stream: "b"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	contractWantSubjects(t, page.Items, "b/S-4", "a/S-2")
}

func contractDPPListCursor(t *testing.T, s DPPStore, org string) {
	// S-1..S-4 share a timestamp, so only the id tiebreak orders them.
	for n := 1; n <= 5; n++ {
		ts := "2026-01-01T00:00:00Z"
		if n == 5 {
			ts = "2026-01-02T00:00:00Z"
		}
		contractDPPCreate(t, s, contractPassport(org, "a", "lot", n, ts))
	}
	q := PassportQuery{Sources: []PassportSource{{Org: org, Stream: "a"}}, Limit: 2}
	var seen []string
	for pages := 0; ; pages++ {
		if pages > 5 {
			t.Fatal("cursor never ended")
		}
		page, err := s.List(t.Context(), q)
		if err != nil {
			t.Fatal(err)
		}
		seen = append(seen, contractSubjects(page.Items)...)
		if page.Next == "" {
			break
		}
		if len(page.Items) != 2 {
			t.Fatalf("page of %d with a Next", len(page.Items))
		}
		q.Cursor = page.Next
	}
	if want := "[a/S-5 a/S-4 a/S-3 a/S-2 a/S-1]"; fmt.Sprint(seen) != want {
		t.Fatalf("paged = %v, want %s", seen, want)
	}
}

func contractDPPListSearch(t *testing.T, s DPPStore, org string) {
	contractDPPCreate(t, s,
		contractPassport(org, "a", "lot", 1, "2026-01-01T00:00:01Z"),
		contractPassport(org, "a", "lot", 2, "2026-01-01T00:00:02Z"),
	)
	src := []PassportSource{{Org: org, Stream: "a"}}
	for _, search := range []string{strings.ToLower(org) + "/a-lot-s-1", "S-1"} {
		page, err := s.List(t.Context(), PassportQuery{Sources: src, Search: search})
		if err != nil {
			t.Fatal(err)
		}
		contractWantSubjects(t, page.Items, "a/S-1")
	}
	page, err := s.List(t.Context(), PassportQuery{Sources: src, Search: org + "/a-lot"})
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("prefix search = %v err=%v", contractSubjects(page.Items), err)
	}
	page, err = s.List(t.Context(), PassportQuery{Sources: src, Search: "a-lot"})
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("search must be a prefix, got %v err=%v", contractSubjects(page.Items), err)
	}
	// Regex metacharacters are literals.
	page, err = s.List(t.Context(), PassportQuery{Sources: src, Search: ".*"})
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("metacharacter search = %v err=%v", contractSubjects(page.Items), err)
	}
}

func contractDPPListInvalid(t *testing.T, s DPPStore, org string) {
	if _, err := s.List(t.Context(), PassportQuery{}); err == nil {
		t.Fatal("List must refuse a query without sources")
	}
	q := PassportQuery{Sources: []PassportSource{{Org: org, Stream: "a"}}, Cursor: "!!"}
	if _, err := s.List(t.Context(), q); err == nil {
		t.Fatal("List must refuse a malformed cursor")
	}
}

func contractDPPConsumers(t *testing.T, s DPPStore, org string) {
	up := contractPassport(org, "up", "lot", 1, "2026-01-01T00:00:01Z")
	other := contractPassport(org, "up", "lot", 2, "2026-01-01T00:00:01Z")
	edge := func(p DPPRecord) PassportInput {
		return PassportInput{
			Field: "feed", Org: p.Org, Stream: p.Stream, Kind: p.Kind, SubjectID: p.SubjectID,
			DigitalLink: p.DigitalLink, GTIN: p.GTIN, Lot: p.Lot, Serial: p.Serial,
			IssuedAt: p.IssuedAt, Digest: "sha256:abc",
		}
	}
	old := contractPassport(org, "down", "batch", 1, "2026-01-01T00:00:05Z")
	old.Inputs = []PassportInput{edge(up)}
	recent := contractPassport(org, "down", "batch", 2, "2026-01-01T00:00:06Z")
	recent.Inputs = []PassportInput{edge(other), edge(up)}
	unrelated := contractPassport(org, "down", "batch", 3, "2026-01-01T00:00:07Z")
	unrelated.Inputs = []PassportInput{edge(other)}
	contractDPPCreate(t, s, up, other, old, recent, unrelated)

	got, err := s.ListConsumers(t.Context(), PassportKey{Org: org, Stream: "up", SubjectID: "S-1"})
	if err != nil {
		t.Fatal(err)
	}
	contractWantSubjects(t, got, "down/S-2", "down/S-1")
	if len(got[0].Inputs) != 2 || got[0].Inputs[1] != edge(up) {
		t.Fatalf("inputs did not round trip: %#v", got[0].Inputs)
	}
	none, err := s.ListConsumers(t.Context(), PassportKey{Org: org, Stream: "down", SubjectID: "S-1"})
	if err != nil || len(none) != 0 {
		t.Fatalf("consumers of a leaf = %v err=%v", contractSubjects(none), err)
	}
	for key, want := range map[PassportKey]int{
		{Org: org, Stream: "up", SubjectID: "S-1"}:   2,
		{Org: org, Stream: "up", SubjectID: "S-2"}:   2,
		{Org: org, Stream: "down", SubjectID: "S-1"}: 0,
	} {
		if n, err := s.CountConsumers(t.Context(), key); err != nil || n != want {
			t.Fatalf("CountConsumers(%v) = %d err=%v, want %d", key, n, err, want)
		}
	}
	stored, err := s.Get(t.Context(), Scope{Org: org, Stream: "down"}, "S-1")
	if err != nil || stored.Kind != "batch" || len(stored.Inputs) != 1 {
		t.Fatalf("Get = %#v err=%v", stored, err)
	}
}

func contractDPPFacts(t *testing.T, s DPPStore, org string) {
	rec := contractPassport(org, "a", "lot", 1, "2026-01-01T00:00:01Z")
	rec.Title = "Lot passport"
	rec.Facts = []PassportFact{
		{Label: "Weight", Value: 3.0}, {Label: "Approved", Value: false},
		{Group: "Test 2", Label: "Result", Value: "ok"}, {Group: "Test 1", Label: "Result", Value: "3"},
	}
	want := slices.Clone(rec.Facts)
	contractDPPCreate(t, s, rec)
	rec.Facts[0].Value = 4.0
	for range 2 {
		got, err := s.Get(t.Context(), Scope{Org: org, Stream: "a"}, "S-1")
		if err != nil || got.Title != "Lot passport" || !reflect.DeepEqual(got.Facts, want) {
			t.Fatalf("title %q facts %#v err=%v, want %#v", got.Title, got.Facts, err, want)
		}
		got.Facts[0].Value = 5.0
	}
}

func contractDPPFiles(t *testing.T, s DPPStore, org string) {
	rec := contractPassport(org, "a", "lot", 1, "2026-01-01T00:00:01Z")
	rec.Files = []PassportFile{
		{Label: "Report", Type: mimePDF, Size: 5 << 30, SHA256: "ab", Public: true, FileID: "f1"},
		{Label: "Contract", Type: mimePDF, Size: 1, SHA256: "cd", FileID: "f2"},
	}
	want := slices.Clone(rec.Files)
	contractDPPCreate(t, s, rec)
	rec.Files[1].Public = true
	for range 2 {
		got, err := s.Get(t.Context(), Scope{Org: org, Stream: "a"}, "S-1")
		if err != nil || !slices.Equal(got.Files, want) {
			t.Fatalf("files %+v err=%v, want %+v", got.Files, err, want)
		}
		got.Files[1].Public = true
	}
}

func contractDPPCredential(t *testing.T, s DPPStore, org string) {
	rec := credentialRecord()
	rec.Org, rec.Lot, rec.UNTP = org, org, statedUNTP()
	rec.DigitalLink = untp.URL(rec.GTIN, rec.Lot, rec.Serial)
	want := credentialJSON(t, rec)
	contractDPPCreate(t, s, rec)
	got, err := s.Get(t.Context(), Scope{Org: org, Stream: rec.Stream}, rec.SubjectID)
	if err != nil {
		t.Fatal(err)
	}
	if got := credentialJSON(t, got); got != want {
		t.Errorf("credential %s\nwant %s", got, want)
	}
}

func contractDPPSigned(t *testing.T, s DPPStore, org string) {
	up, down := contractPassport(org, "up", "lot", 1, "2026-01-01T00:00:01Z"), contractPassport(org, "down", "lot", 1, "2026-01-01T00:00:02Z")
	const signed = "eyJhbGciOiJFUzI1NiJ9.eyJpZCI6IjEifQ.c2lnbmF0dXJl"
	down.Signed = signed
	down.Inputs = []PassportInput{{Org: org, Stream: "up", SubjectID: "S-1", SignedDigest: "of-the-signed-text"}}
	contractDPPCreate(t, s, up, down)

	again := down
	again.Signed = "another"
	if err := s.Create(t.Context(), again); !errors.Is(err, ErrDPPExists) {
		t.Fatalf("a second signature = %v, want ErrDPPExists", err)
	}

	read := map[string]DPPRecord{}
	var err error
	if read["Get"], err = s.Get(t.Context(), Scope{Org: org, Stream: "down"}, "S-1"); err != nil {
		t.Fatal(err)
	}
	if read["GetByIdentity"], err = s.GetByIdentity(t.Context(), down.GTIN, down.Lot, down.Serial); err != nil {
		t.Fatal(err)
	}
	page, err := s.List(t.Context(), PassportQuery{Sources: []PassportSource{{Org: org, Stream: "down"}}})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("List = %v err=%v", contractSubjects(page.Items), err)
	}
	read["List"] = page.Items[0]
	consumers, err := s.ListConsumers(t.Context(), PassportKey{Org: org, Stream: "up", SubjectID: "S-1"})
	if err != nil || len(consumers) != 1 {
		t.Fatalf("ListConsumers = %v err=%v", contractSubjects(consumers), err)
	}
	read["ListConsumers"] = consumers[0]
	for by, rec := range read {
		if rec.Signed != signed || rec.Inputs[0].SignedDigest != "of-the-signed-text" {
			t.Errorf("%s: signed %q, inputs %+v", by, rec.Signed, rec.Inputs)
		}
	}
	unsigned, err := s.Get(t.Context(), Scope{Org: org, Stream: "up"}, "S-1")
	if err != nil || unsigned.Signed != "" {
		t.Errorf("unsigned = %q err=%v", unsigned.Signed, err)
	}
}

func contractDPPUniqueIdentity(t *testing.T, s DPPStore, org string) {
	first := contractPassport(org, "a", "lot", 1, "2026-01-01T00:00:01Z")
	contractDPPCreate(t, s, first)
	dup := first
	dup.Stream, dup.SubjectID = "b", "S-9"
	if err := s.Create(t.Context(), dup); !errors.Is(err, ErrDPPExists) {
		t.Fatalf("duplicate identity = %v, want ErrDPPExists", err)
	}
	if err := s.Create(t.Context(), first); !errors.Is(err, ErrDPPExists) {
		t.Fatalf("duplicate subject = %v, want ErrDPPExists", err)
	}
}

func contractDPPDeleteByScope(t *testing.T, s DPPStore, org string) {
	contractDPPCreate(t, s,
		contractPassport(org, "a", "lot", 1, "2026-01-01T00:00:01Z"),
		contractPassport(org, "b", "lot", 2, "2026-01-01T00:00:02Z"),
		contractPassport(org+"-other", "a", "lot", 3, "2026-01-01T00:00:03Z"),
	)
	if err := s.DeleteByScope(t.Context(), Scope{Org: org, Stream: "a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(t.Context(), Scope{Org: org, Stream: "a"}, "S-1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted passport = %v, want ErrNotFound", err)
	}
	for _, sc := range []Scope{{Org: org, Stream: "b"}, {Org: org + "-other", Stream: "a"}} {
		if _, err := s.Get(t.Context(), sc, map[string]string{"b": "S-2", "a": "S-3"}[sc.Stream]); err != nil {
			t.Fatalf("passport in %v was removed: %v", sc, err)
		}
	}
	if err := s.DeleteByScope(t.Context(), Scope{}); err == nil {
		t.Fatal("DeleteByScope must refuse an empty scope")
	}
}
