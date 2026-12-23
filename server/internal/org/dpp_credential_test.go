package org

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp/untptest"
)

const (
	credentialOrigin = "https://dl.example.com"
	helloSHA256      = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824"
	// The bytes 0x12 0x20 and then the digest, worked out apart from the code.
	helloMultibase = "uEiAs8k26X7CjDiboOyrFueKeGxYeXB-nQl5zBDNik4uYJA"
)

func credentialRecord() DPPRecord {
	return DPPRecord{
		Org: "synth", Stream: "widgets", Kind: "widget", SubjectID: "W-1",
		GTIN: "09506000134352", Lot: "LOT-1", Serial: "W-1",
		ProductName: "Synth Widget",
		Description: "A synthetic widget",
		Snapshot:    map[string]any{"color": "raw-only", "photo": map[string]any{"fileId": "secret-id"}},
		Title:       "Heading of the author",
		Facts:       []PassportFact{{Label: "Color", Value: "blue"}, {Group: "QA", Label: "Count", Value: float64(2)}},
		Files: []PassportFile{
			{Label: "Certificate", Type: mimePDF, Size: 5, SHA256: helloSHA256, Public: true, FileID: "secret-id"},
			{Label: "Contract", Type: mimePDF, Size: 7, SHA256: strings.Repeat("ab", 32), FileID: "secret-id-2"},
		},
		ConfigVersion: "v1",
		IssuedAt:      "2026-11-04T11:00:00+01:00",
		DigitalLink:   untp.URL("09506000134352", "LOT-1", "W-1"),
		Inputs: []PassportInput{
			{Field: "a", DigitalLink: "/01/09506000134352/10/LOT-A/21/S-A", ProductName: "Alpha", Lot: "LOT-A", Digest: "of-the-record"},
			{Field: "b", DigitalLink: "/01/09506000134352/10/LOT-B/21/S-B", Lot: "LOT-B"},
		},
	}
}

func credentialJSON(t *testing.T, rec DPPRecord) string {
	t.Helper()
	raw, err := json.Marshal(BuildDPPCredential(credentialOrigin, "did:web:dl.example.com", rec))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestBuildDPPCredentialFromRecord(t *testing.T) {
	const at = credentialOrigin + "/01/09506000134352/10/LOT-1/21/W-1"
	want := `{
		"@context": ["https://www.w3.org/ns/credentials/v2", "https://vocabulary.uncefact.org/untp/0.8.0/context/"],
		"type": ["DigitalProductPassport", "VerifiableCredential"],
		"id": "` + at + `",
		"issuer": {"type": ["Party"], "id": "did:web:dl.example.com", "name": "Attesta"},
		"validFrom": "2026-11-04T10:00:00Z",
		"name": "Digital Product Passport: Synth Widget",
		"credentialSubject": {
			"type": ["Product"],
			"id": "` + at + `",
			"name": "Synth Widget",
			"description": "A synthetic widget",
			"idScheme": {"type": ["IdentifierScheme"], "id": "https://id.gs1.org", "name": "GS1 Digital Link"},
			"idGranularity": "item",
			"batchNumber": "LOT-1",
			"itemNumber": "W-1",
			"productCategory": [{
				"type": ["Classification"], "code": "not-stated", "name": "Not stated",
				"idScheme": {"type": ["IdentifierScheme"], "id": "` + at + `#category-scheme-not-stated", "name": "Not stated"}
			}],
			"producedAtFacility": {"type": ["Facility"], "id": "` + at + `#facility-not-stated", "name": "Not stated"},
			"countryOfProduction": {"countryCode": "ZZ", "countryName": "Not stated"},
			"relatedDocument": [
				{"linkURL": "https://dl.example.com/01/09506000134352/10/LOT-A/21/S-A", "linkName": "Alpha", "linkType": "https://test.uncefact.org/vocabulary/link-type/dpp"},
				{"linkURL": "https://dl.example.com/01/09506000134352/10/LOT-B/21/S-B", "linkName": "Input passport LOT-B", "linkType": "https://test.uncefact.org/vocabulary/link-type/dpp"},
				{"linkURL": "` + at + `/file/` + helloSHA256 + `", "linkName": "Certificate", "mediaType": "application/pdf", "digestMultibase": "` + helloMultibase + `"}
			],
			"characteristics": {
				"type": ["Characteristics"],
				"organization": "synth",
				"stage": "widgets",
				"kind": "widget",
				"subjectId": "W-1",
				"configVersion": "v1",
				"gs1Element": "(01)09506000134352(10)LOT-1(21)W-1",
				"facts": [{"label": "Color", "value": "blue"}, {"group": "QA", "label": "Count", "value": 2}],
				"files": [
					{"label": "Certificate", "type": "application/pdf", "size": 5, "sha256": "` + helloSHA256 + `", "public": true},
					{"label": "Contract", "type": "application/pdf", "size": 7, "sha256": "` + strings.Repeat("ab", 32) + `", "public": false}
				]
			}
		}
	}`
	got := credentialJSON(t, credentialRecord())
	if !sameJSON(t, got, want) {
		t.Errorf("credential = %s\nwant %s", got, want)
	}
	if err := untptest.CheckCredential([]byte(got)); err != nil {
		t.Error(err)
	}
}

func sameJSON(t *testing.T, a, b string) bool {
	t.Helper()
	var x, y any
	if err := json.Unmarshal([]byte(a), &x); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(b), &y); err != nil {
		t.Fatal(err)
	}
	return reflect.DeepEqual(x, y)
}

func TestCredentialSaysWhatTheConfigStates(t *testing.T) {
	rec := credentialRecord()
	rec.UNTP = statedUNTP()
	got := credentialJSON(t, rec)
	if err := untptest.CheckCredential([]byte(got)); err != nil {
		t.Error(err)
	}
	for _, want := range []string{
		`"productCategory":[{"type":["Classification"],"code":"123","name":"Widgets","idScheme":{"type":["IdentifierScheme"],"id":"https://example.org/classes","name":"Example classes"}}]`,
		`"producedAtFacility":{"type":["Facility"],"id":"https://example.org/plants/1","name":"Plant"}`,
		`"countryOfProduction":{"countryCode":"IT"}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %s in %s", want, got)
		}
	}
	if strings.Contains(strings.ToLower(got), "not stated") {
		t.Errorf("says that something is not stated: %s", got)
	}

	rec.UNTP.Category, rec.UNTP.Country = nil, ""
	if got := credentialJSON(t, rec); !strings.Contains(got, `"name":"Plant"`) || !strings.Contains(got, `"code":"not-stated"`) || !strings.Contains(got, `"countryCode":"ZZ"`) {
		t.Errorf("one part of three: %s", got)
	}
}

func TestCredentialOfAPassportWithTheLeastItCanHold(t *testing.T) {
	got := credentialJSON(t, DPPRecord{GTIN: "09506000134352", Lot: "a/b", Serial: "50%", IssuedAt: "2026-11-04T10:00:00Z"})
	if err := untptest.CheckCredential([]byte(got)); err != nil {
		t.Error(err)
	}
	if !strings.Contains(got, `"name":"Digital Product Passport"`) || !strings.Contains(got, `"name":"Not stated","idScheme"`) {
		t.Errorf("a product without a name: %s", got)
	}
	for _, key := range []string{"relatedDocument", "facts", "files", "organization", "description"} {
		if strings.Contains(got, `"`+key+`"`) {
			t.Errorf("an empty %s in %s", key, got)
		}
	}
}

func TestLinksOfTheCredentialStayAtItsOrigin(t *testing.T) {
	for _, before := range []string{"https://other.example", "//other.example", ".other.example", "@other.example", ":80@other.example", `\\other.example`} {
		rec := credentialRecord()
		rec.DigitalLink = before + rec.DigitalLink
		for i := range rec.Inputs {
			rec.Inputs[i].DigitalLink = before + rec.Inputs[i].DigitalLink
		}
		credential := BuildDPPCredential(credentialOrigin, credentialOrigin, rec)
		subject := credential.CredentialSubject.(untp.Product)
		links := []string{credential.ID, subject.ID}
		for _, link := range subject.RelatedDocument {
			links = append(links, link.LinkURL)
		}
		if len(links) != 5 {
			t.Fatalf("%d links, want those of the Passport, two inputs and a file", len(links))
		}
		for _, link := range links {
			if !strings.HasPrefix(link, credentialOrigin+"/") {
				t.Errorf("%q leads to %s", before, link)
			}
		}
	}
}

// The page of a signed Passport is drawn from what this reads, so nothing may get lost on the way.
func TestReadDPPCredentialGivesBackWhatTheCredentialHolds(t *testing.T) {
	full := credentialRecord()
	full.UNTP = statedUNTP()
	full.Lot, full.Inputs[0].SignedDigest = "A/B 50%", helloMultibase
	full.DigitalLink = untp.URL(full.GTIN, full.Lot, full.Serial)
	want := full
	want.IssuedAt = "2026-11-04T10:00:00Z"
	// The credential does not hold these.
	want.Snapshot, want.Title = nil, ""
	want.Files = slices.Clone(full.Files)
	want.Files[0].FileID, want.Files[1].FileID = "", ""
	want.Inputs = []PassportInput{
		{DigitalLink: "/01/09506000134352/10/LOT-A/21/S-A", GTIN: "09506000134352", Lot: "LOT-A", Serial: "S-A", ProductName: "Alpha", SignedDigest: helloMultibase},
		{DigitalLink: "/01/09506000134352/10/LOT-B/21/S-B", GTIN: "09506000134352", Lot: "LOT-B", Serial: "S-B", ProductName: "Input passport LOT-B"},
	}
	least := DPPRecord{GTIN: full.GTIN, Lot: "L", Serial: "S", IssuedAt: "2026-11-04T10:00:00Z", DigitalLink: untp.URL(full.GTIN, "L", "S")}

	for name, tc := range map[string]struct{ rec, want DPPRecord }{
		"everything":                  {full, want},
		"the least a record can hold": {least, least},
	} {
		got, err := ReadDPPCredential([]byte(credentialJSON(t, tc.rec)))
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %v\n got %+v\nwant %+v", name, err, got, tc.want)
		}
	}
}

func TestReadDPPCredentialRefusesWhatIsNoPassport(t *testing.T) {
	good := credentialJSON(t, credentialRecord())
	for name, text := range map[string]string{
		"no JSON":              "text",
		"no address":           `{}`,
		"a broken address":     strings.Replace(good, `"id":"https://dl.example.com/01/`, `"id":"https://%zz/01/`, 1),
		"an address elsewhere": strings.Replace(good, `"id":"https://dl.example.com/01/`, `"id":"https://dl.example.com/02/`, 1),
		"an input elsewhere":   strings.Replace(good, "/10/LOT-A/", "/11/LOT-A/", 1),
		"a broken input":       strings.Replace(good, "https://dl.example.com/01/09506000134352/10/LOT-A/", "https://%zz/", 1),
	} {
		if got, err := ReadDPPCredential([]byte(text)); err == nil {
			t.Errorf("%s: read as %+v", name, got)
		}
	}
}

func TestCredentialIsTheSameBytesEachTime(t *testing.T) {
	rec := credentialRecord()
	rec.UNTP = statedUNTP()
	want := credentialJSON(t, rec)
	t.Setenv("PUBLIC_BASE_URL", "https://other.example")
	for range 20 {
		if got := credentialJSON(t, clonePassportRecord(rec)); got != want {
			t.Fatalf("got %s\nwant %s", got, want)
		}
	}
	if again := credentialRecord(); !slices.Equal(rec.Facts, again.Facts) || !slices.Equal(rec.Files, again.Files) {
		t.Errorf("the record changed: %+v", rec)
	}
}

// What a demo Passport says of itself passes the schema that UNTP publishes, for every Config.
func TestEmbeddedDemoPassportsFollowUNTP(t *testing.T) {
	set, dpps := seedEmbeddedChains(t)
	stated := 0
	for _, cfg := range set.Configs {
		page, err := dpps.List(t.Context(), PassportQuery{Sources: []PassportSource{{Org: cfg.Org, Stream: cfg.Stream.Key}}, Limit: maxPassportPageLimit})
		if err != nil {
			t.Fatal(err)
		}
		if cfg.DPP != nil && len(page.Items) == 0 {
			t.Errorf("%s: no Passport to check", cfg.ID)
		}
		for _, rec := range page.Items {
			raw := []byte(credentialJSON(t, rec))
			if err := untptest.CheckCredential(raw); err != nil {
				t.Errorf("%s %s: %v", cfg.ID, rec.SubjectID, err)
			}
			if rec.UNTP != nil {
				stated++
			}
		}
	}
	if stated == 0 {
		t.Error("no demo states its category, facility and country")
	}
}

func statedUNTP() *DPPUNTPConfig {
	return &DPPUNTPConfig{
		Category: &DPPCategoryConfig{Code: "123", Name: "Widgets", Scheme: DPPNamedURIConfig{ID: "https://example.org/classes", Name: "Example classes"}},
		Facility: &DPPNamedURIConfig{ID: "https://example.org/plants/1", Name: "Plant"},
		Country:  "IT",
	}
}

func TestUNTPBlockIsCheckedAtLoad(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*DPPUNTPConfig)
		want   string
	}{
		"complete":                 {func(*DPPUNTPConfig) {}, ""},
		"empty":                    {func(c *DPPUNTPConfig) { *c = DPPUNTPConfig{} }, ""},
		"no code":                  {func(c *DPPUNTPConfig) { c.Category.Code = " " }, "category needs a code and a name"},
		"no category name":         {func(c *DPPUNTPConfig) { c.Category.Name = "" }, "category needs a code and a name"},
		"no scheme":                {func(c *DPPUNTPConfig) { c.Category.Scheme = DPPNamedURIConfig{} }, "category.scheme needs a name"},
		"a scheme without address": {func(c *DPPUNTPConfig) { c.Category.Scheme.ID = "cpc" }, "category.scheme.id"},
		"no facility name":         {func(c *DPPUNTPConfig) { c.Facility.Name = "" }, "facility needs a name"},
		"a facility by path":       {func(c *DPPUNTPConfig) { c.Facility.ID = "/plants/1" }, "facility.id"},
		"a broken facility":        {func(c *DPPUNTPConfig) { c.Facility.ID = "https://%zz" }, "facility.id"},
		"a facility with a space":  {func(c *DPPUNTPConfig) { c.Facility.ID = "https://example.org/plant 1" }, "facility.id"},
		"a scheme without a host":  {func(c *DPPUNTPConfig) { c.Category.Scheme.ID = "https:///cpc" }, "category.scheme.id"},
		"e-mail in the code":       {func(c *DPPUNTPConfig) { c.Category.Code = "ada@example.org" }, "category holds an e-mail address"},
		"e-mail in the category":   {func(c *DPPUNTPConfig) { c.Category.Name = "Of ada@example.org" }, "category holds an e-mail address"},
		"e-mail in the scheme":     {func(c *DPPUNTPConfig) { c.Category.Scheme.Name = "ada@example.org" }, "category.scheme holds an e-mail address"},
		"e-mail in the facility":   {func(c *DPPUNTPConfig) { c.Facility.Name = "Plant of ada@example.org" }, "facility holds an e-mail address"},
		"e-mail in an address":     {func(c *DPPUNTPConfig) { c.Facility.ID = "https://example.org/ada%40example.org" }, "facility holds an e-mail address"},
		"e-mail as an address":     {func(c *DPPUNTPConfig) { c.Facility.ID = "mailto:ada@example.org" }, "facility holds an e-mail address"},
		"small letters":            {func(c *DPPUNTPConfig) { c.Country = "it" }, "country"},
		"three letters":            {func(c *DPPUNTPConfig) { c.Country = "ITA" }, "country"},
		"no ISO code":              {func(c *DPPUNTPConfig) { c.Country = "UK" }, "country"},
		"no country":               {func(c *DPPUNTPConfig) { c.Country = "ZZ" }, "country"},
		"a group of countries":     {func(c *DPPUNTPConfig) { c.Country = "EU" }, "country"},
		"no code at all":           {func(c *DPPUNTPConfig) { c.Country = "Italy" }, "country"},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := syntheticDPPConfig()
			cfg.DPP.UNTP = statedUNTP()
			tc.change(cfg.DPP.UNTP)
			err := ValidateDPPConfig(cfg)
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestCategoryCodeStaysAsItIsWritten(t *testing.T) {
	for _, code := range []string{"41601", "0123", "01.20", "1e3"} {
		cfg, err := ParseOrgConfigYAML([]byte(strings.Replace(makerConfig, "    files: [photos",
			"    untp: {category: {code: "+code+", name: Metals, scheme: {id: 'https://example.org/classes', name: Classes}}}\n    files: [photos", 1)))
		if err != nil {
			t.Fatal(err)
		}
		if got := cfg.DPP.UNTP.Category.Code; got != code {
			t.Errorf("code %q, want %q", got, code)
		}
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
