package untp

import (
	"encoding/base64"
	"encoding/hex"
	"maps"
	"strings"
	"time"
)

// notStated stands where UNTP requires a value that nobody gave. Such a value is never guessed.
const (
	notStated            = "Not stated"
	notStatedCode        = "not-stated"
	notStatedCountryCode = "ZZ" // ISO 3166 gives it to no country
	categoryNotStated    = "#category-scheme-not-stated"
	facilityNotStated    = "#facility-not-stated"
)

// ProductIdentity is GS1 item identity plus display copy for UNTP Product subjects.
type ProductIdentity struct {
	Name        string
	Description string
	BatchNumber string
	ItemNumber  string
	GTIN        string
	ValidFrom   time.Time
}

// DPPInput feeds BuildDPPCredential without Stream or living engine types.
type DPPInput struct {
	BaseURL string
	Link    string
	// Issuer is the address or the DID of Attesta, which issues every credential.
	Issuer  string
	Product ProductIdentity
	// Category, Facility and Country are nil when they are not stated.
	Category         *Classification
	Facility         *Facility
	Country          *Country
	Characteristics  map[string]interface{}
	RelatedDocuments []Link
}

func FormatRFC3339UTC(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func NewIdentifierScheme(id, name string) IdentifierScheme {
	return IdentifierScheme{Type: []string{"IdentifierScheme"}, ID: id, Name: name}
}

func NewClassification(code, name string, scheme IdentifierScheme) Classification {
	return Classification{Type: []string{"Classification"}, Code: code, Name: name, IDScheme: scheme}
}

func NewFacility(id, name string) Facility {
	return Facility{Type: []string{"Facility"}, ID: id, Name: name}
}

// BuildDPPCredential depends on nothing but its input, so that the same Passport always gives the
// same JSON.
func BuildDPPCredential(in DPPInput) Credential {
	productID := AbsoluteURL(in.BaseURL, in.Link)
	title, name := "Digital Product Passport", strings.TrimSpace(in.Product.Name)
	if name == "" {
		name = notStated
	} else {
		title += ": " + name
	}
	category := NewClassification(notStatedCode, notStated, NewIdentifierScheme(productID+categoryNotStated, notStated))
	if in.Category != nil {
		category = *in.Category
	}
	facility := NewFacility(productID+facilityNotStated, notStated)
	if in.Facility != nil {
		facility = *in.Facility
	}
	country := Country{CountryCode: notStatedCountryCode, CountryName: notStated}
	if in.Country != nil {
		country = *in.Country
	}
	characteristics := map[string]interface{}{"type": []string{"Characteristics"}}
	maps.Copy(characteristics, in.Characteristics)
	if element := GS1ElementString(in.Product.GTIN, in.Product.BatchNumber, in.Product.ItemNumber); element != "" {
		characteristics["gs1Element"] = element
	}
	return Credential{
		Context:   []string{VCCredentialsContext, VocabularyContext},
		Type:      []string{"DigitalProductPassport", "VerifiableCredential"},
		ID:        productID,
		Issuer:    Party{Type: []string{"Party"}, ID: in.Issuer, Name: "Attesta"},
		ValidFrom: FormatRFC3339UTC(in.Product.ValidFrom),
		Name:      title,
		CredentialSubject: Product{
			Type:                []string{"Product"},
			ID:                  productID,
			Name:                name,
			Description:         strings.TrimSpace(in.Product.Description),
			IDScheme:            NewIdentifierScheme(GS1DigitalLinkScheme, "GS1 Digital Link"),
			IDGranularity:       "item",
			BatchNumber:         strings.TrimSpace(in.Product.BatchNumber),
			ItemNumber:          strings.TrimSpace(in.Product.ItemNumber),
			ProductCategory:     []Classification{category},
			ProducedAtFacility:  facility,
			CountryOfProduction: country,
			RelatedDocument:     in.RelatedDocuments,
			Characteristics:     characteristics,
		},
	}
}

// Stated is what somebody gave for a Product. The rest is empty or nil.
type Stated struct {
	Name     string
	Category *Classification
	Facility *Facility
	Country  *Country
}

// Stated is the reverse of what BuildDPPCredential writes where a value is missing.
func (p Product) Stated() (stated Stated) {
	if p.Name != notStated {
		stated.Name = p.Name
	}
	if len(p.ProductCategory) > 0 && p.ProductCategory[0].IDScheme.ID != p.ID+categoryNotStated {
		stated.Category = &p.ProductCategory[0]
	}
	if p.ProducedAtFacility.ID != p.ID+facilityNotStated {
		stated.Facility = &p.ProducedAtFacility
	}
	if p.CountryOfProduction.CountryCode != notStatedCountryCode {
		stated.Country = &p.CountryOfProduction
	}
	return stated
}

// SHA256Multibase writes a SHA-256 in hexadecimal as the W3C digestMultibase of a link: a multihash
// in base64url. It is empty when sha256 is something else.
func SHA256Multibase(sha256 string) string {
	digest, err := hex.DecodeString(sha256)
	if err != nil || len(digest) != 32 {
		return ""
	}
	multihash := append([]byte{0x12, 32}, digest...)
	return "u" + base64.RawURLEncoding.EncodeToString(multihash)
}
