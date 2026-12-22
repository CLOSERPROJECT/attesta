package untp

import (
	"strings"
	"time"
)

// ProductIdentity is GS1 item identity plus display copy for UNTP Product subjects.
type ProductIdentity struct {
	Name        string
	Description string
	OwnerName   string
	BatchNumber string
	ItemNumber  string
	GTIN        string
	ValidFrom   time.Time
}

// DPPInput feeds BuildDPPCredential without Stream or living engine types.
type DPPInput struct {
	BaseURL          string
	Link             string
	Product          ProductIdentity
	Characteristics  map[string]interface{}
	RelatedDocuments []Link
}

func FormatRFC3339UTC(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func issuer(baseURL, ownerName string) CredentialIssuer {
	return CredentialIssuer{
		Type: []string{"CredentialIssuer"},
		ID:   baseURL,
		Name: strings.TrimSpace(ownerName),
	}
}

func BuildDPPCredential(in DPPInput) Credential {
	productID := AbsoluteURL(in.BaseURL, in.Link)
	name := strings.TrimSpace(in.Product.Name)
	characteristics := make(map[string]interface{}, len(in.Characteristics)+1)
	for key, value := range in.Characteristics {
		characteristics[key] = value
	}
	if element := GS1ElementString(in.Product.GTIN, in.Product.BatchNumber, in.Product.ItemNumber); element != "" {
		characteristics["gs1Element"] = element
	}
	subject := Product{
		Type:            []string{"Product"},
		ID:              productID,
		Name:            name,
		Description:     strings.TrimSpace(in.Product.Description),
		IDScheme:        IdentifierScheme{Type: []string{"IdentifierScheme"}, ID: GS1DigitalLinkScheme, Name: "GS1 Digital Link"},
		BatchNumber:     strings.TrimSpace(in.Product.BatchNumber),
		ItemNumber:      strings.TrimSpace(in.Product.ItemNumber),
		IDGranularity:   "item",
		RelatedDocument: in.RelatedDocuments,
		Characteristics: characteristics,
	}
	credential := Credential{
		Type:              []string{"DigitalProductPassport", "VerifiableCredential"},
		Context:           []string{VCCredentialsContext, VocabularyContext},
		ID:                productID,
		Issuer:            issuer(in.BaseURL, in.Product.OwnerName),
		Name:              "Digital Product Passport — " + name,
		CredentialSubject: subject,
		ValidFrom:         FormatRFC3339UTC(in.Product.ValidFrom),
	}
	return credential
}
